#!/usr/bin/env bash
# ==============================================================================
# Xiaomi Mi 8 (dipper) Mainline Linux Server Health & Acceptance Check
# Read-only diagnostic script verifying UFS, Wi-Fi, Power, Thermal, RTC & Docker
# ==============================================================================
set -u

PASS=0
WARN=0
FAIL=0

ok()   { echo "  [PASS] $*"; PASS=$((PASS + 1)); }
warn() { echo "  [WARN] $*"; WARN=$((WARN + 1)); }
fail() { echo "  [FAIL] $*"; FAIL=$((FAIL + 1)); }

echo "================================================================"
echo " Xiaomi Mi 8 (dipper) Server Health Check"
echo " Host: $(hostname) | Kernel: $(uname -r) | Uptime: $(uptime -p)"
echo "================================================================"

echo "[1] UFS Storage Stabilization"
UFS=/sys/bus/platform/devices/1d84000.ufshc
if [ -d "$UFS" ]; then
  pc=$(cat "$UFS/power/control" 2>/dev/null || echo "?")
  rl=$(cat "$UFS/rpm_lvl" 2>/dev/null || echo "?")
  cs=$(cat "$UFS/clkscale_enable" 2>/dev/null || echo "?")
  cg=$(cat "$UFS/clkgate_enable" 2>/dev/null || echo "?")
  hb=$(cat "$UFS/auto_hibern8" 2>/dev/null || echo "?")
  if [ "$pc" = "on" ] && [ "$rl" = "0" ] && [ "$cs" = "0" ] && [ "$cg" = "0" ] && [ "$hb" = "0" ]; then
    ok "UFS stabilized (power/control=on rpm_lvl=0 clkscale=0 clkgate=0 hib8=0)"
  else
    fail "UFS not fully stabilized (control=$pc rpm=$rl clkscale=$cs clkgate=$cg hib8=$hb)"
  fi
else
  warn "UFS sysfs node not found"
fi

echo "[2] Wi-Fi (ath10k_snoc) & Firmware"
if ip link show wlan0 >/dev/null 2>&1; then
  ip4=$(ip -4 -o addr show wlan0 | awk '{print $4}' | head -n 1)
  crash=$(dmesg | grep -c "firmware crashed" || true)
  if [ -n "$ip4" ] && [ "$crash" -eq 0 ]; then
    ok "wlan0 UP ($ip4), ath10k firmware crashes = 0"
  elif [ "$crash" -gt 0 ]; then
    fail "ath10k firmware crashed $crash times (apply ath10k_core-novht patch!)"
  else
    warn "wlan0 present but has no IPv4 address"
  fi
else
  fail "wlan0 interface missing (check droid-juicer firmware extraction)"
fi

echo "[3] Battery & Hardware Charge Limit"
CHG=/sys/class/power_supply/pmi8998-charger/charge_behaviour
BAT=/sys/class/power_supply/qcom-battery
if [ -r "$CHG" ] && [ -d "$BAT" ]; then
  beh=$(cat "$CHG")
  cap=$(cat "$BAT/capacity" 2>/dev/null || echo "?")
  tmp=$(cat "$BAT/temp" 2>/dev/null || echo "0")
  ok "Battery ${cap}%, temp $((tmp/10)).$((tmp%10))C, charge_behaviour='$beh'"
else
  fail "pmi8998-charger charge_behaviour missing (patched module required)"
fi

echo "[4] Thermal Guard & Temperatures"
if systemctl is-active --quiet mi8-thermal-guard.service; then
  f0=$(($(cat /sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq 2>/dev/null || echo 0) / 1000))
  f4=$(($(cat /sys/devices/system/cpu/cpufreq/policy4/scaling_max_freq 2>/dev/null || echo 0) / 1000))
  max_c=0
  for z in /sys/class/thermal/thermal_zone*; do
    t=$(cat "$z/temp" 2>/dev/null || echo 0)
    [ "$t" -gt "$max_c" ] && max_c=$t
  done
  ok "mi8-thermal-guard active | max_temp=$((max_c/1000)).$(((max_c%1000)/100))C | caps=${f0}/${f4} MHz"
else
  warn "mi8-thermal-guard.service is not active"
fi

echo "[5] Systemd Services & Offline Clock"
failed_cnt=$(systemctl --failed --no-pager --plain | grep -c "failed" || true)
if [ "$failed_cnt" -eq 0 ]; then
  ok "systemd failed units = 0"
else
  fail "systemd has $failed_cnt failed unit(s)"
fi

for svc in mi8-ufs-stabilize.service mi8-cpuidle-stabilize.service mi8-charge-guard.timer mi8-tty-dashboard.service earlyoom.service; do
  if systemctl is-active --quiet "$svc"; then
    ok "$svc is active"
  else
    warn "$svc is NOT active"
  fi
done

if [ -f /etc/fake-hwclock.data ]; then
  ok "fake-hwclock configured ($(cat /etc/fake-hwclock.data))"
else
  warn "fake-hwclock not installed (PM8998 rtc0 resets to 1970 on offline boot)"
fi

echo "[6] Container Kernel Readiness (/proc/config.gz)"
if [ -r /proc/config.gz ]; then
  missing=0
  for cfg in CONFIG_OVERLAY_FS CONFIG_BRIDGE CONFIG_VETH CONFIG_NETFILTER CONFIG_NF_TABLES CONFIG_MEMCG CONFIG_CGROUP_PIDS CONFIG_USER_NS; do
    if ! zcat /proc/config.gz | grep -qE "^${cfg}=(y|m)$"; then
      warn "Missing kernel config: $cfg"
      missing=$((missing + 1))
    fi
  done
  [ "$missing" -eq 0 ] && ok "All core Docker/container kernel configs enabled"
else
  warn "/proc/config.gz not available"
fi

echo "================================================================"
echo " Summary: PASS=$PASS  WARN=$WARN  FAIL=$FAIL"
echo "================================================================"
[ "$FAIL" -eq 0 ]
