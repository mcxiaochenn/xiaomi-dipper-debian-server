# AGENT_RUNBOOK.md — Xiaomi Mi 8 (`dipper`) Mainline Debian Server Automated Playbook

> **Audience**: Autonomous AI Coding Agents with terminal access (Windows PowerShell + WSL2, or native Linux/macOS host).
> **Goal**: Take a user's unlocked Xiaomi Mi 8 (`dipper`, SDM845, A-only partition layout) from stock MIUI/Android or partial Linux state to a verified, rock-solid 24/7 mainline Debian 13 (Trixie) server.
> **Philosophy**: The user provides the **starting state & desired outcome** (Wi-Fi, username/password, backup preference); the Agent handles **all probing, flashing, firmware extraction, tuning, troubleshooting, and verification**.

---

## 0. Absolute Safety Red Lines (NON-NEGOTIABLE)

1. **Protected Partitions Blacklist**: NEVER touch `persist`, `persistbak`, `vendor`, `modem`, `modemst1`, `modemst2`, `fsg`, `fsc`, `bluetooth`, `xbl*`, `abl*`, `aop*`, `tz*`, `hyp*`, `cmnlib*`, `keymaster*`, `devinfo`. Wi-Fi/ADSP firmware extraction depends on `vendor`/`modem`, and IMEI/MAC calibration depends on `persist`/`modemst*`.
2. **Device Serial Lock**: Always run `adb devices` / `fastboot devices` first, confirm the exact serial of the Mi 8, verify `fastboot -s <SERIAL> getvar product` returns `dipper` (or `adb -s <SERIAL> shell getprop ro.product.device` returns `dipper`), and pass `-s <SERIAL>` on every subsequent command.
3. **Mandatory Confirmation Gate**: Before executing any `fastboot flash/erase`, `dd`, `mkfs`, `e2fsck -fy`, or partition/fstab modification, **pause** and present:
   - Exact command(s) to execute
   - Target device serial & partition
   - Rollback plan
   Wait for explicit user confirmation before proceeding.
4. **Label Every Command**: Always prefix commands with `[Host]` or `[Mi 8]` so the user knows where each step executes.
5. **No Blind Guessing**: Always run read-only diagnostics first, change one variable at a time, and verify with a concrete signal before advancing.

---

## 1. Step 0 — User Intake (Ask Only What's Missing)

Before doing anything destructive, confirm these 5 items with the user (skip any already provided):
1. **Host OS**: Windows (+ WSL2) or Linux?
2. **Current Phone State**: Booted Android / Fastboot / TWRP / Already in Linux SSH? Is bootloader already unlocked?
3. **Data & Backup**: Confirm user data on `userdata` does not need to be kept; strongly recommend backing up the 31 critical partitions first (via `scripts/backup-partitions-win.ps1` or `dd`).
4. **Target Network & Credentials**:
   - Wi-Fi SSID & Password (5GHz recommended; `ath10k` VHT-disabled patch gives 130–157 Mbps rock-solid)
   - Desired Linux non-root admin username & password (plus whether to deploy host SSH public key)
   - Whether in mainland China (use `--with-cn-mirror --locale-zh` for USTC mirror + `Asia/Shanghai` + `zh_CN.UTF-8`)
5. **Optional Extras**: Persistent TWRP in `recovery` partition? Tailscale or Docker?

---

## 2. Deterministic Execution State Machine

### Step 1: Read-Only Environment Probe `[Host]`
Verify available tools and connected device:
```bash
# [Host]
fastboot devices
adb devices
```
Verify product is `dipper`:
```bash
# [Host] In Fastboot:
fastboot -s <SERIAL> getvar product
# Expected: product: dipper

# [Host] In TWRP/ADB:
adb -s <SERIAL> shell getprop ro.product.device
# Expected: dipper
```

### Step 2: 31-Partition Critical Backup (SHA256-Verified) `[Host]`
Boot TWRP temporarily (`fastboot -s <SERIAL> boot twrp-3.7.0_9-0-dipper.img`) or flash persistent TWRP to the independent 64MB `recovery` partition (after user confirmation):
- **Windows Host**: Run `.\scripts\backup-partitions-win.ps1 -Serial <SERIAL> -OutDir .\backup`
  - ⚠️ **CRITICAL WINDOWS PITFALL**: NEVER use PowerShell `adb exec-out ... > file.img`. PowerShell's `>` corrupts binary streams (UTF-16/CRLF mangling). Always use `StandardOutput.BaseStream.CopyTo` as implemented in `backup-partitions-win.ps1`.
- **Verification Signal**: Every partition prints `OK` with matching local & device-side SHA256, and `backup/SHA256SUMS.txt` is complete.

### Step 3: Download & Flash Mainline Debian (Mobian) + Patched Kernel `[Host]`
1. Obtain:
   - Official Mobian SDM845 Debian 13 (Trixie) rootfs (`mobian-sdm845-phosh-13.0.img.xz` or `.tar.xz`)
   - This repository's GitHub Release assets:
     - `dipper-boot-6.12.117-server.img` (includes patched `qcom_pmi8998_charger.ko` in zstd initramfs + CDC ECM USB Gadget + Docker configs)
     - `modules-6.12.117-dipper.tar.gz`
     - `ath10k_core-novht.ko`
   *(Or compile from source using `patches/README.md`.)*
2. **Pause for User Confirmation**, then flash ONLY `boot` and `userdata` (and optionally `recovery` for persistent TWRP):
   ```bash
   # [Host]
   fastboot -s <SERIAL> flash boot dipper-boot-6.12.117-server.img
   fastboot -s <SERIAL> flash userdata mobian-dipper-13.0.rootfs.img
   # Optional persistent TWRP:
   fastboot -s <SERIAL> flash recovery twrp-3.7.0_9-0-dipper.img
   fastboot -s <SERIAL> reboot
   ```
   - **Rollback Plan**: Reflash `backup/boot.img` and `backup/recovery.img` via Fastboot.

### Step 4: First Boot Connectivity, Firmware Extraction & Kernel Modules `[Host] + [Mi 8]`
1. Connect via **USB Gadget Ethernet** (`10.66.0.1`, default Mobian user `mobian` / pass `1234`):
   - **Linux Host**: `usb0` / `enx*` appears natively via `cdc_ether`. Assign `10.66.0.2/24` and `ssh mobian@10.66.0.1`.
   - **Windows Host**: If Windows only sees a COM serial port and lacks RNDIS driver, attach the USB Gadget (`0525:a4a2`) to **WSL2** via `usbipd bind --busid <BUSID> --force && usbipd attach --wsl --busid <BUSID>`, then inside WSL2 run `modprobe cdc_ether && ip addr add 10.66.0.2/24 dev eth* && ip link set eth* up`. (If `usb0` shows `DOWN` after reboot, physically replug the USB cable once.)
2. **Install Patched Modules** (`[Mi 8]`):
   - Extract `modules-6.12.117-dipper.tar.gz` to `/lib/modules/6.12.117-dipper/`.
   - Overwrite `/lib/modules/6.12.117-dipper/kernel/drivers/net/wireless/ath/ath10k/ath10k_core.ko` with `ath10k_core-novht.ko`.
   - Run `depmod -a 6.12.117-dipper`.
3. **Configure `droid-juicer` & Extract Stock Firmware** (`[Mi 8]`):
   - Copy `config/droid-juicer/config.toml` (`commands = []` so it NEVER overwrites `boot`!) to `/etc/droid-juicer/config.toml`.
   - Copy `config/droid-juicer/xiaomi,dipper.toml` to BOTH `/usr/share/droid-juicer/configs/` and `/usr/share/droid-juicer/devices/`.
   - Run `sudo droid-juicer --device xiaomi,dipper` and verify `/lib/firmware/updates/qcom/sdm845/dipper/wlanmdsp.mbn` exists.
4. **Connect Wi-Fi** (`[Mi 8]`):
   ```bash
   sudo nmcli dev wifi connect "<SSID>" password "<PASSWORD>"
   ip -4 -br a show wlan0
   ```
   - **Verification Signal**: `wlan0` obtains a LAN IPv4 address and `ping -c 3 223.5.5.5` (or `1.1.1.1`) succeeds with 0% loss.

### Step 5: Deploy Server Tuning Suite & User Accounts `[Mi 8]`
1. Create the user's requested admin account (add to `sudo,plugdev,users,video,render,input`), deploy SSH public key to `/root/.ssh/authorized_keys` and `/home/<USER>/.ssh/authorized_keys`, and lock default `mobian` (`passwd -l mobian && usermod -s /usr/sbin/nologin mobian`).
2. Clone or copy this repository onto `[Mi 8]` and run:
   ```bash
   # [Mi 8]
   sudo ./scripts/install-on-device.sh --with-cn-mirror --locale-zh
   # (Omit --with-cn-mirror / --locale-zh for non-China/English setups)
   ```
   This atomically installs & enables:
   - `mi8-ufs-stabilize.service` (disables UFS `clkscale`, `clkgate`, `auto_hibern8`, and **Runtime PM `power/control=on` + `rpm_lvl=0`**)
   - `mi8-charge-guard.timer` (hardware 60%–80% charge limit + 43°C high-temp inhibit + 25% emergency failsafe)
   - `mi8-thermal-guard.service` (performance-laptop 5-tier dynamic thermal throttling)
   - `mi8-tty-dashboard.service` (AMOLED TTY1 status dashboard, 30s auto-blank, wake on Power/Vol keys)
   - `99-dipper-typec-sink.rules` (forces `power_role=sink` on PD docks to stop battery backfeeding)
   - `99mi8-apt.conf` (`APT::Sandbox::User "root"` + IPv4), `99-mi8-server.conf` (silences console `printk` spam), and `fake-hwclock` (PM8998 read-only RTC fallback).
3. Reboot once (`sudo reboot`) so the new kernel modules and `multi-user.target` load cleanly.

### Step 6: Automated Acceptance & Verification `[Mi 8]`
Run the built-in health check:
```bash
# [Mi 8]
sudo ./scripts/health-check.sh
```
**Acceptance Criteria**: `FAIL=0`, UFS stabilized (`power/control=on`, `rpm_lvl=0`), `wlan0` UP with `ath10k` crashes = `0`, `charge_behaviour` active, `mi8-thermal-guard` active, `fake-hwclock` saved, `systemd --failed = 0`.

---

## 3. Known Pitfalls & Auto-Recovery Decision Tree

| Symptom / Error | Root Cause | Agent Auto-Recovery Action |
| :--- | :--- | :--- |
| **UFS resets every 5s (`ufshcd_err_handler`, `host_reset`, `dev_reset`), idle load ~1.05** | Samsung `KLUDG4U1EA-B0C1` fails waking from Linux Runtime PM (`rpm_lvl=3`, `power/control=auto`). | Ensure `mi8-ufs-stabilize.service` writes `on` to `power/control` AND `0` to `rpm_lvl`, `clkscale_enable`, `clkgate_enable`, `auto_hibern8`. Verify 30s idle `ufshcd_err_handler` delta = `0`. |
| **Wi-Fi stalls & dies after 1–9 MB download (`failed to extract amsdu: -11`, `firmware crashed!`)** | 2019 stock WCN3990 firmware splits oversized 802.11ac VHT A-MSDU frames across HTT indications. | Deploy `ath10k_core-novht.ko` (from `patches/kernel/0002-*.patch`), run `depmod -a`, reboot. Verify 30MB+ download with `ath10k_crash=0`. |
| **`apt-get` fails with permission/network error (`_apt` cannot connect)** | Android paranoid network / socket restriction on `_apt` sandbox user. | Install `config/apt/99mi8-apt.conf` (`APT::Sandbox::User "root";` + `Acquire::ForceIPv4 "true";`). |
| **TTY1 spammed with kernel logs** | Default `kernel.printk` level too verbose on framebuffer console. | Install `config/sysctl/99-mi8-server.conf` (`kernel.printk = 1 4 1 7`) and run `sysctl --system`. |
| **Hard reboot causes corrupt ext4 files / `apt` parse errors / broken `.nmconnection`** | Unclean shutdown during heavy write. | Boot persistent TWRP (Power + Vol Up), ask user confirmation, run `adb -s <SERIAL> shell e2fsck -fy /dev/block/bootdevice/by-name/userdata`, remove corrupt files, recreate clean config. |
| **Windows Device Manager shows only USB Serial (COMx), no RNDIS network** | Windows lacks unsigned RNDIS INF for Linux `g_ether` gadget. | Use `CONFIG_USB_ETH_EEM=n` (CDC ECM) in boot image + attach USB gadget to WSL2 via `usbipd` and `modprobe cdc_ether`. |
| **WSL2 runs out of space unpacking 6GB sparse rootfs** | WSL2 `/tmp` is small tmpfs (~3–4 GB). | Always use `/var/tmp/` inside WSL2 for kernel builds and rootfs extraction. |
| **`qcom_pmi8998_charger` `rmmod && modprobe` fails with `-EEXIST: Couldn't set wake irq`** | Driver cannot cleanly re-register wake IRQ at runtime. | Repack patched `qcom_pmi8998_charger.ko` directly into the `boot.img` zstd initramfs (already done in Release `dipper-boot-6.12.117-server.img`). |
| **CPU hits 95–97°C under sustained load; `cooling_device` stays at `0`** | Mainline `sdm845` `thermal_zone` lacks active `cpufreq` cdev binding. | Enable `mi8-thermal-guard.service` (5-tier Fast Attack / Smooth Release dynamic throttling). |
| **Hardware clock `rtc0` resets to `1970-04-05` after offline boot** | PM8998 RTC is read-only on mainline Linux. | Install and enable `fake-hwclock` (handled automatically by `install-on-device.sh`). |
| **`apt upgrade` hangs at `update-initramfs` & new SSH stalls at `KEXINIT`** | `udev` upgrade resets UFS PM + `initramfs-tools` rebuilds unused stock initrd + `libssl3t64` upgrade mismatches running `sshd`. | Install `config/udev/99-dipper-ufs-stabilize.rules` and set `update_initramfs=no` in `/etc/initramfs-tools/update-initramfs.conf` (now automated in `install-on-device.sh`). |
