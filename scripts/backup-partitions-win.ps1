<#
.SYNOPSIS
    Safe binary backup of 31 critical Xiaomi Mi 8 (dipper) partitions via TWRP ADB.
.DESCRIPTION
    Avoids PowerShell stdout redirection (`>`) which corrupts binary streams on Windows.
    Uses System.Diagnostics.Process.StandardOutput.BaseStream and verifies every
    partition with SHA256 against the device-side sha256sum.
.EXAMPLE
    .\backup-partitions-win.ps1 -Serial <YOUR_SERIAL> -OutDir .\backup
#>
param(
    [Parameter(Mandatory = $true)]
    [string]$Serial,

    [string]$OutDir = ".\backup"
)

$ErrorActionPreference = "Stop"

# Verify device is in TWRP/recovery with root shell
$devState = (adb -s $Serial get-state 2>&1).Trim()
if ($devState -ne "recovery") {
    throw "Device $Serial is in state '$devState'. Please boot into TWRP recovery first."
}

$product = (adb -s $Serial shell "getprop ro.product.device" 2>&1).Trim()
if ($product -and $product -ne "dipper") {
    throw "Safety abort: connected device is '$product', expected 'dipper'!"
}

New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
$OutDir = (Resolve-Path $OutDir).Path

$Partitions = @(
    "persist", "persistbak", "modemst1", "modemst2", "fsg", "fsc",
    "bluetooth", "modem", "vendor", "boot", "dtbo", "devinfo", "recovery",
    "abl_a", "abl_b", "aop_a", "aop_b", "cmnlib_a", "cmnlib_b",
    "cmnlib64_a", "cmnlib64_b", "hyp_a", "hyp_b", "keymaster_a", "keymaster_b",
    "tz_a", "tz_b", "xbl_a", "xbl_b", "xbl_config_a", "xbl_config_b"
)

$sumFile = Join-Path $OutDir "SHA256SUMS.txt"
"" | Set-Content -Path $sumFile -Encoding ASCII

foreach ($part in $Partitions) {
    $devPath = "/dev/block/bootdevice/by-name/$part"
    $exists = (adb -s $Serial shell "[ -e $devPath ] && echo YES || echo NO").Trim()
    if ($exists -ne "YES") {
        Write-Warning "Skipping missing partition: $part"
        continue
    }

    $outFile = Join-Path $OutDir "$part.img"
    Write-Host "Backing up $part -> $outFile ..." -NoNewline

    $psi = New-Object System.Diagnostics.ProcessStartInfo
    $psi.FileName = "adb"
    $psi.Arguments = "-s $Serial exec-out `"dd if=$devPath bs=4M 2>/dev/null`""
    $psi.UseShellExecute = $false
    $psi.RedirectStandardOutput = $true
    $psi.CreateNoWindow = $true

    $proc = [System.Diagnostics.Process]::Start($psi)
    $fs = [System.IO.File]::Open($outFile, [System.IO.FileMode]::Create)
    try {
        $proc.StandardOutput.BaseStream.CopyTo($fs)
    } finally {
        $fs.Close()
        $proc.WaitForExit()
    }

    $localHash = (Get-FileHash -Path $outFile -Algorithm SHA256).Hash.ToLower()
    $remoteHash = ((adb -s $Serial shell "sha256sum $devPath").Trim() -split '\s+')[0].ToLower()

    if ($localHash -ne $remoteHash) {
        throw "SHA256 MISMATCH for $part! local=$localHash remote=$remoteHash"
    }

    "$localHash  $part.img" | Add-Content -Path $sumFile -Encoding ASCII
    Write-Host " OK ($($localHash.Substring(0,12))...)" -ForegroundColor Green
}

Write-Host "`nAll partitions backed up and SHA256-verified in: $OutDir" -ForegroundColor Cyan
