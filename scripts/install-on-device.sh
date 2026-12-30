#!/usr/bin/env bash
# ==============================================================================
# Xiaomi Mi 8 (dipper) Mainline Debian 13 Lightweight Server Installer
# Idempotent setup script for turning Mobian/Debian on dipper into a 24/7 server.
# ==============================================================================
set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "ERROR: Please run as root (sudo $0 ...)" >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

WITH_CN_MIRROR=0
LOCALE_ZH=0
DISABLE_DESKTOP=1
INSTALL_TOOLS=1

usage() {
  cat << 'EOF'
Usage: sudo ./scripts/install-on-device.sh [OPTIONS]

Options:
  --with-cn-mirror       Switch Debian 13 (Trixie) apt source to USTC mirror & disable Mobian repo
  --locale-zh            Configure Asia/Shanghai timezone and zh_CN.UTF-8 locale
  --keep-desktop         Keep greetd/Phosh GUI enabled (default: disable for pure TTY server)
  --skip-tools           Skip installing htop, tmux, curl, fake-hwclock, earlyoom
  -h, --help             Show this help message
EOF
}

while [ $# -gt 0 ]; do
  case "$1" in
    --with-cn-mirror) WITH_CN_MIRROR=1 ;;
    --locale-zh)      LOCALE_ZH=1 ;;
    --keep-desktop)   DISABLE_DESKTOP=0 ;;
    --skip-tools)     INSTALL_TOOLS=0 ;;
    -h|--help)        usage; exit 0 ;;
    *) echo "Unknown option: $1"; usage; exit 1 ;;
  esac
  shift
done

echo "[1/7] Installing APT, sysctl, udev, and droid-juicer configs..."
install -D -m 644 "$REPO_ROOT/config/apt/99mi8-apt.conf" /etc/apt/apt.conf.d/99mi8-apt.conf
install -D -m 644 "$REPO_ROOT/config/sysctl/99-mi8-server.conf" /etc/sysctl.d/99-mi8-server.conf
install -D -m 644 "$REPO_ROOT/config/zram/zram-generator.conf" /etc/systemd/zram-generator.conf
install -D -m 644 "$REPO_ROOT/config/earlyoom/earlyoom" /etc/default/earlyoom
install -D -m 644 "$REPO_ROOT/config/udev/99-dipper-typec-sink.rules" /etc/udev/rules.d/99-dipper-typec-sink.rules
install -D -m 644 "$REPO_ROOT/config/udev/99-dipper-ufs-stabilize.rules" /etc/udev/rules.d/99-dipper-ufs-stabilize.rules
install -D -m 644 "$REPO_ROOT/config/droid-juicer/config.toml" /etc/droid-juicer/config.toml

# Prevent apt upgrade from rebuilding unused stock initrd or hanging on initramfs-tools
if [ -f /etc/initramfs-tools/update-initramfs.conf ]; then
  sed -i 's/^update_initramfs=.*/update_initramfs=no/' /etc/initramfs-tools/update-initramfs.conf
fi
install -D -m 644 "$REPO_ROOT/config/droid-juicer/xiaomi,dipper.toml" /usr/share/droid-juicer/configs/xiaomi,dipper.toml
install -D -m 644 "$REPO_ROOT/config/droid-juicer/xiaomi,dipper.toml" /usr/share/droid-juicer/devices/xiaomi,dipper.toml

sysctl --system >/dev/null 2>&1 || true
udevadm control --reload-rules 2>/dev/null || true

if [ "$WITH_CN_MIRROR" -eq 1 ]; then
  echo "[2/7] Configuring USTC Debian 13 (Trixie) mirror..."
  if [ -f /etc/apt/sources.list.d/mobian.sources ]; then
    mv /etc/apt/sources.list.d/mobian.sources /etc/apt/sources.list.d/mobian.sources.disabled
  fi
  cat > /etc/apt/sources.list << 'EOF'
deb http://mirrors.ustc.edu.cn/debian/ trixie main contrib non-free non-free-firmware
deb http://mirrors.ustc.edu.cn/debian/ trixie-updates main contrib non-free non-free-firmware
deb http://mirrors.ustc.edu.cn/debian-security/ trixie-security main contrib non-free non-free-firmware
EOF
else
  echo "[2/7] Keeping existing APT sources (pass --with-cn-mirror for USTC mirror)..."
fi

if [ "$INSTALL_TOOLS" -eq 1 ]; then
  echo "[3/7] Installing essential tools, earlyoom & fake-hwclock (PM8998 RTC fallback)..."
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq
  apt-get install -y -qq htop tmux curl fake-hwclock python3 earlyoom
  fake-hwclock save || true
  systemctl enable --now earlyoom || true
else
  echo "[3/7] Skipping package installation..."
fi

if [ "$LOCALE_ZH" -eq 1 ]; then
  echo "[4/7] Configuring Asia/Shanghai timezone and zh_CN.UTF-8 locale..."
  ln -sf /usr/share/zoneinfo/Asia/Shanghai /etc/localtime
  echo "Asia/Shanghai" > /etc/timezone
  if grep -q "^# zh_CN.UTF-8 UTF-8" /etc/locale.gen 2>/dev/null; then
    sed -i 's/^# zh_CN.UTF-8 UTF-8/zh_CN.UTF-8 UTF-8/' /etc/locale.gen
    locale-gen zh_CN.UTF-8 >/dev/null 2>&1 || true
  fi
  cat > /etc/default/locale << 'EOF'
LANG=zh_CN.UTF-8
LC_ALL=zh_CN.UTF-8
EOF
else
  echo "[4/7] Keeping existing timezone & locale..."
fi

echo "[5/7] Deploying Mi 8 server daemons (UFS / Charge / Thermal / TTY Dashboard)..."
install -D -m 755 "$REPO_ROOT/services/bin/mi8-charge-guard.sh" /usr/local/bin/mi8-charge-guard.sh
install -D -m 755 "$REPO_ROOT/services/bin/mi8-thermal-guard.py" /usr/local/bin/mi8-thermal-guard.py
install -D -m 755 "$REPO_ROOT/services/bin/mi8-tty-dashboard.py" /usr/local/bin/mi8-tty-dashboard.py

install -D -m 644 "$REPO_ROOT/services/systemd/mi8-ufs-stabilize.service" /etc/systemd/system/mi8-ufs-stabilize.service
install -D -m 644 "$REPO_ROOT/services/systemd/mi8-cpuidle-stabilize.service" /etc/systemd/system/mi8-cpuidle-stabilize.service
install -D -m 644 "$REPO_ROOT/services/systemd/mi8-charge-guard.service" /etc/systemd/system/mi8-charge-guard.service
install -D -m 644 "$REPO_ROOT/services/systemd/mi8-charge-guard.timer" /etc/systemd/system/mi8-charge-guard.timer
install -D -m 644 "$REPO_ROOT/services/systemd/mi8-thermal-guard.service" /etc/systemd/system/mi8-thermal-guard.service
install -D -m 644 "$REPO_ROOT/services/systemd/mi8-tty-dashboard.service" /etc/systemd/system/mi8-tty-dashboard.service

# Prevent power button from shutting down server (used to wake AMOLED TTY dashboard)
mkdir -p /etc/systemd/logind.conf.d
cat > /etc/systemd/logind.conf.d/99-mi8-powerkey.conf << 'EOF'
[Login]
HandlePowerKey=ignore
EOF

systemctl daemon-reload
systemctl enable --now mi8-ufs-stabilize.service
systemctl enable --now mi8-cpuidle-stabilize.service
systemctl enable --now mi8-charge-guard.timer
systemctl enable --now mi8-thermal-guard.service

if [ "$DISABLE_DESKTOP" -eq 1 ]; then
  echo "[6/7] Disabling mobile GUI & unused telephony services..."
  for svc in greetd phosh ModemManager bluetooth q6voiced; do
    systemctl disable --now "$svc" 2>/dev/null || true
  done
  systemctl set-default multi-user.target
  systemctl disable --now getty@tty1.service 2>/dev/null || true
  systemctl enable --now mi8-tty-dashboard.service
else
  echo "[6/7] Keeping desktop environment enabled..."
fi

echo "[7/7] Disabling Wi-Fi power save in NetworkManager..."
mkdir -p /etc/NetworkManager/conf.d
cat > /etc/NetworkManager/conf.d/99-wifi-powersave-off.conf << 'EOF'
[connection]
wifi.powersave = 2
EOF

echo ""
echo "=========================================================="
echo " Installation complete! Run verification:"
echo "   sudo $REPO_ROOT/scripts/health-check.sh"
echo "=========================================================="
