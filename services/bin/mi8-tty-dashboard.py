#!/usr/bin/env python3
"""
Xiaomi Mi 8 (dipper) AMOLED TTY1 Interactive Console & 1Hz Dashboard (v2.0)
- 4 pages: Overview / Docker & Top / Hardware & Sensors / Quick Actions
- 1Hz flicker-free in-place redraw (\033[H + \033[K + \033[J) with 3s cache for slow probes
- Ultra-slow TV/DVD vertical bounce anti-burn-in (1 row / 15s, notch & corner safe)
- Kernel-level touchscreen inhibit (fts -> inhibited=1) to prevent touch wake
- Physical 3-key controls (Power / Vol+ / Vol- short & long press)
"""
import glob
import os
import select
import socket
import struct
import subprocess
import time

BLANK_TIMEOUT = 30.0
REFRESH_INTERVAL = 1.0   # 1Hz live UI refresh
BOUNCE_INTERVAL = 15.0   # ultra-slow vertical bounce: 1 row every 15s
LONG_PRESS_SEC = 1.2
MIN_PAD = 2              # clear Mi 8 notch
MAX_PAD = 18             # 52 rows total - 32 card rows - 2 bottom margin

FB_BLANK = "/sys/class/graphics/fb0/blank"
BL_PATH = "/sys/class/backlight/ae94000.dsi.0/brightness"
TTY_DEV = "/dev/tty1"

INPUT_EVENT_FMT = "llHHi"
INPUT_EVENT_SIZE = struct.calcsize(INPUT_EVENT_FMT)
EV_KEY = 1
KEY_VOLUMEDOWN = 114
KEY_VOLUMEUP = 115
KEY_POWER = 116

BRIGHTNESS_LEVELS = [(40, "LOW"), (256, "MID"), (600, "HIGH")]

# ANSI colors (high contrast on pure-black AMOLED)
RST  = "\033[0m"
BOLD = "\033[1m"
DIM  = "\033[90m"
CYN  = "\033[96m"
GRN  = "\033[92m"
YLW  = "\033[93m"
RED  = "\033[91m"
MAG  = "\033[95m"
WHT  = "\033[97m"
REV  = "\033[7m"

# Runtime state
_prev_cpu = None
_prev_net = None
_pad_y = MIN_PAD
_pad_dir = 1
_last_bounce = 0.0
_cache = {}

# UI state
page_idx = 0           # 0..3
menu_idx = 0           # 0..6 on Page 4
always_on = False
bright_idx = 1         # default 256 (MID)
status_msg = ""
status_until = 0.0
reboot_confirm_until = 0.0

ACTIONS = [
    ("back",    "Back to Overview (Page 1)"),
    ("blank",   "Turn Screen Off Now"),
    ("wifi",    "Reconnect Wi-Fi (wlan0)"),
    ("ssh",     "Restart SSH Service"),
    ("chg",     "Toggle Charge (auto/inhibit)"),
    ("thermal", "Restart Thermal Guard"),
    ("reboot",  "Safe Reboot Server [2x PWR]"),
]

def read_first(path, default="?"):
    try:
        with open(path) as f:
            return f.read().strip()
    except Exception:
        return default

def cached(key, ttl, fn):
    now = time.monotonic()
    ent = _cache.get(key)
    if ent and (now - ent[0] < ttl):
        return ent[1]
    val = fn()
    _cache[key] = (now, val)
    return val

def inhibit_touchscreen():
    for d in glob.glob("/sys/class/input/input*"):
        if read_first(os.path.join(d, "name"), "").lower() == "fts":
            try:
                with open(os.path.join(d, "inhibited"), "w") as f:
                    f.write("1\n")
            except Exception:
                pass

def set_brightness():
    val = BRIGHTNESS_LEVELS[bright_idx][0]
    try:
        with open(BL_PATH, "w") as f:
            f.write(f"{val}\n")
    except Exception:
        pass

def set_screen(on: bool):
    try:
        with open(FB_BLANK, "w") as f:
            f.write("0\n" if on else "4\n")
    except Exception:
        pass
    if on:
        set_brightness()

def set_toast(msg, duration=4.0):
    global status_msg, status_until
    status_msg = msg
    status_until = time.monotonic() + duration

def step_bounce(now: float):
    global _pad_y, _pad_dir, _last_bounce
    if _last_bounce == 0.0:
        _last_bounce = now
        return
    if now - _last_bounce >= BOUNCE_INTERVAL:
        _last_bounce = now
        _pad_y += _pad_dir
        if _pad_y >= MAX_PAD:
            _pad_y = MAX_PAD
            _pad_dir = -1
        elif _pad_y <= MIN_PAD:
            _pad_y = MIN_PAD
            _pad_dir = 1

def fmt_bytes(b):
    for unit in ("B", "K", "M", "G", "T"):
        if abs(b) < 1024.0:
            return f"{b:.1f}{unit}" if unit != "B" else f"{int(b)}B"
        b /= 1024.0
    return f"{b:.1f}P"

def get_ssh_user():
    env_user = os.environ.get("MI8_SSH_USER", "").strip()
    if env_user:
        return env_user
    try:
        with open("/etc/group") as f:
            for line in f:
                if line.startswith("sudo:"):
                    m = [u.strip() for u in line.strip().split(":")[-1].split(",") if u.strip()]
                    if m:
                        return m[0]
    except Exception:
        pass
    return "root"

def get_cpu_pct():
    global _prev_cpu
    try:
        parts = [int(x) for x in read_first("/proc/stat").splitlines()[0].split()[1:8]]
        idle = parts[3] + parts[4]
        total = sum(parts)
        if _prev_cpu is None:
            _prev_cpu = (idle, total)
            return 0
        di, dt = idle - _prev_cpu[0], total - _prev_cpu[1]
        _prev_cpu = (idle, total)
        return max(0, min(100, int((dt - di) * 100 / dt))) if dt > 0 else 0
    except Exception:
        return 0

def get_net_stats(iface="wlan0"):
    global _prev_net
    now = time.monotonic()
    rx_b = tx_b = 0
    try:
        with open("/proc/net/dev") as f:
            for line in f:
                if line.strip().startswith(iface + ":"):
                    cols = line.split(":", 1)[1].split()
                    rx_b, tx_b = int(cols[0]), int(cols[8])
                    break
    except Exception:
        return 0.0, 0.0, 0, 0
    if _prev_net is None:
        _prev_net = (now, rx_b, tx_b)
        return 0.0, 0.0, rx_b, tx_b
    dt = max(0.2, now - _prev_net[0])
    rx_s = max(0.0, (rx_b - _prev_net[1]) / dt)
    tx_s = max(0.0, (tx_b - _prev_net[2]) / dt)
    _prev_net = (now, rx_b, tx_b)
    return rx_s, tx_s, rx_b, tx_b

def get_zone_temps():
    res = {"cpu_max": 0.0, "c0": 0.0, "c1": 0.0, "gpu": 0.0, "pmic": 0.0}
    for tz in glob.glob("/sys/class/thermal/thermal_zone*"):
        ty = read_first(os.path.join(tz, "type"), "")
        try:
            v = int(read_first(os.path.join(tz, "temp"), "0")) / 1000.0
        except Exception:
            continue
        if ty.startswith("cpu") or ty.startswith("cluster"):
            if v > res["cpu_max"]:
                res["cpu_max"] = v
        if ty == "cluster0-thermal":
            res["c0"] = v
        elif ty == "cluster1-thermal":
            res["c1"] = v
        elif ty == "gpu-top-thermal":
            res["gpu"] = v
        elif ty == "pm8998-thermal":
            res["pmic"] = v
    return res

def get_freq_and_tier():
    try:
        f0 = int(read_first("/sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq", "0")) // 1000
        f4 = int(read_first("/sys/devices/system/cpu/cpufreq/policy4/scaling_max_freq", "0")) // 1000
        c0 = int(read_first("/sys/devices/system/cpu/cpufreq/policy0/scaling_cur_freq", "0")) // 1000
        c4 = int(read_first("/sys/devices/system/cpu/cpufreq/policy4/scaling_cur_freq", "0")) // 1000
    except Exception:
        return 0, 0, 0, 0, "?"
    if f4 >= 2600:
        tier = f"{GRN}T0 BOOST{RST}"
    elif f4 >= 2100:
        tier = f"{CYN}T1 PERF{RST}"
    elif f4 >= 1700:
        tier = f"{YLW}T2 STEADY{RST}"
    elif f4 >= 1300:
        tier = f"{RED}T3 PROT{RST}"
    else:
        tier = f"{RED}T4 CRIT{RST}"
    return f0, f4, c0, c4, tier

def get_ip(iface):
    try:
        out = subprocess.check_output(
            ["ip", "-4", "-o", "addr", "show", "dev", iface],
            text=True, stderr=subprocess.DEVNULL, timeout=1.5
        )
        return out.split()[3]
    except Exception:
        return "down"

def get_wifi_link():
    def _probe():
        info = {"ssid": "-", "freq": "-", "rssi": "-", "rate": "-"}
        try:
            out = subprocess.check_output(["iw", "dev", "wlan0", "link"], text=True, stderr=subprocess.DEVNULL, timeout=1.5)
            for l in out.splitlines():
                l = l.strip()
                if l.startswith("SSID:"):
                    info["ssid"] = l.split(":", 1)[1].strip()[:18]
                elif l.startswith("freq:"):
                    info["freq"] = l.split(":", 1)[1].strip().split(".")[0] + "MHz"
                elif l.startswith("signal:"):
                    info["rssi"] = l.split(":", 1)[1].strip()
                elif l.startswith("rx bitrate:"):
                    info["rate"] = " ".join(l.split(":", 1)[1].strip().split()[:2])
        except Exception:
            pass
        return info
    return cached("wifi_link", 3.0, _probe)

def get_health_flags():
    def _probe():
        def is_act(svc):
            return subprocess.run(["systemctl", "is-active", "--quiet", svc], timeout=1.5).returncode == 0
        ufs_ok = read_first("/sys/bus/platform/devices/1d84000.ufshc/power/control") == "on"
        return {
            "UFS": ufs_ok,
            "CHG": is_act("mi8-charge-guard.timer"),
            "THM": is_act("mi8-thermal-guard.service"),
            "SSH": is_act("ssh.service"),
            "DKR": is_act("docker.service"),
            "TS":  is_act("tailscaled.service"),
        }
    return cached("health", 5.0, _probe)

def get_ssh_sessions():
    def _probe():
        try:
            out = subprocess.check_output(["who"], text=True, stderr=subprocess.DEVNULL, timeout=1.5)
            return len([l for l in out.splitlines() if l.strip()])
        except Exception:
            return 0
    return cached("who", 3.0, _probe)

def get_docker_list():
    def _probe():
        try:
            out = subprocess.check_output(
                ["docker", "ps", "-a", "--format", "{{.Names}}|{{.Status}}"],
                text=True, stderr=subprocess.DEVNULL, timeout=2.0
            )
            rows = []
            for l in out.splitlines():
                if "|" in l:
                    n, s = l.split("|", 1)
                    rows.append((n.strip(), s.strip()))
            return rows
        except Exception:
            return None
    return cached("docker_ps", 3.0, _probe)

def get_top_procs():
    def _probe():
        try:
            out = subprocess.check_output(
                ["ps", "-eo", "pid,pcpu,pmem,comm", "--sort=-pcpu"],
                text=True, stderr=subprocess.DEVNULL, timeout=1.5
            )
            lines = out.splitlines()[1:8]
            return [l.strip() for l in lines if l.strip()]
        except Exception:
            return []
    return cached("top_procs", 2.0, _probe)

def get_kernel_err_counts():
    def _probe():
        try:
            out = subprocess.check_output(["dmesg"], text=True, stderr=subprocess.DEVNULL, timeout=2.0)
            ufs = out.count("ufshcd_err_handler started")
            wifi = out.count("firmware crashed")
            return ufs, wifi
        except Exception:
            return 0, 0
    return cached("kerrs", 5.0, _probe)

def get_failed_units():
    def _probe():
        try:
            out = subprocess.check_output(
                ["systemctl", "--failed", "--no-pager", "--plain", "--no-legend"],
                text=True, stderr=subprocess.DEVNULL, timeout=1.5
            )
            return len([l for l in out.splitlines() if l.strip()])
        except Exception:
            return 0
    return cached("failed", 5.0, _probe)

def make_bar(pct, width=16, invert=False):
    pct = max(0, min(100, int(pct)))
    filled = int(round(pct * width / 100.0))
    if invert:
        col = RED if pct <= 25 else (YLW if pct <= 55 else GRN)
    else:
        col = RED if pct >= 85 else (YLW if pct >= 65 else GRN)
    return f"{DIM}[{RST}{col}{'#' * filled}{DIM}{'.' * (width - filled)}]{RST}"

def temp_color(val, warn=65.0, crit=85.0):
    col = RED if val >= crit else (YLW if val >= warn else GRN)
    return f"{col}{val:.1f}C{RST}"

def get_battery():
    try: cap = int(read_first("/sys/class/power_supply/qcom-battery/capacity", "0"))
    except Exception: cap = 0
    st = read_first("/sys/class/power_supply/qcom-battery/status", "?")
    try: tc = int(read_first("/sys/class/power_supply/qcom-battery/temp", "0")) / 10.0
    except Exception: tc = 0.0
    try: ma = int(read_first("/sys/class/power_supply/qcom-battery/current_now", "0")) // 1000
    except Exception: ma = 0
    try: v = int(read_first("/sys/class/power_supply/qcom-battery/voltage_now", "0")) / 1000000.0
    except Exception: v = 0.0
    watts = (v * ma) / 1000.0
    beh = read_first("/sys/class/power_supply/pmi8998-charger/charge_behaviour", "?")
    if "[" in beh:
        beh = beh.split("[", 1)[1].split("]", 1)[0]
    return cap, st, tc, ma, v, watts, beh

def build_header(title):
    now = time.strftime("%H:%M:%S")
    mode_tag = f"{MAG}ON{RST}" if always_on else f"{DIM}30s{RST}"
    bl_tag = BRIGHTNESS_LEVELS[bright_idx][1]
    p_tag = f"{page_idx + 1}/4"
    return [
        f" {CYN}{BOLD}+=========================================+{RST}",
        f" {CYN}{BOLD}|{RST} {WHT}{BOLD}{title:<21}{RST} {CYN}{p_tag}{RST} {mode_tag} {DIM}{bl_tag:>4}{RST} {CYN}{BOLD}|{RST}",
        f" {CYN}{BOLD}+=========================================+{RST}",
        f"  {DIM}Time:{RST} {CYN}{time.strftime('%Y-%m-%d')} {WHT}{BOLD}{now}{RST}  {DIM}Host:{RST} {WHT}{socket.gethostname()}{RST}",
    ]

def build_page_overview():
    lines = build_header("MI 8 SERVER OVERVIEW")
    uptime_s = int(float(read_first("/proc/uptime", "0").split()[0]))
    ud, rem = divmod(uptime_s, 86400)
    uh, rem = divmod(rem, 3600)
    um = rem // 60
    up_str = f"{ud}d {uh}h {um}m" if ud > 0 else f"{uh}h {um}m"
    load = " ".join(read_first("/proc/loadavg", "0 0 0").split()[:3])

    cpu_pct = get_cpu_pct()
    zt = get_zone_temps()
    f0, f4, _, _, tier = get_freq_and_tier()

    mem = {}
    try:
        with open("/proc/meminfo") as f:
            for l in f:
                k, v = l.split(":", 1)
                mem[k] = int(v.strip().split()[0]) // 1024
    except Exception:
        pass
    mem_tot = max(1, mem.get("MemTotal", 1))
    mem_used = mem_tot - mem.get("MemAvailable", 0)
    mem_pct = int(mem_used * 100 / mem_tot)
    swap_tot = mem.get("SwapTotal", 0)
    swap_used = max(0, swap_tot - mem.get("SwapFree", 0))
    swap_pct = int(swap_used * 100 / swap_tot) if swap_tot > 0 else 0
    swap_tot_g = swap_tot / 1024.0

    st = os.statvfs("/")
    disk_tot = st.f_blocks * st.f_frsize / (1024 ** 3)
    disk_used = (st.f_blocks - st.f_bfree) * st.f_frsize / (1024 ** 3)
    disk_pct = int(disk_used * 100 / max(0.1, disk_tot))

    rx_s, tx_s, rx_t, tx_t = get_net_stats("wlan0")
    wifi_ip = get_ip("wlan0")
    ts_ip = get_ip("tailscale0")
    wl = get_wifi_link()
    flags = get_health_flags()
    flag_str = " ".join(f"{GRN if ok else RED}{k}{RST}" for k, ok in flags.items())
    dkr = get_docker_list()
    dkr_run = len([r for r in dkr if r[1].startswith("Up")]) if dkr is not None else 0
    dkr_tot = len(dkr) if dkr is not None else 0

    cap, bat_st, bat_tc, bat_ma, bat_v, watts, beh = get_battery()
    w_str = f"{GRN}+{watts:.2f}W{RST}" if watts > 0 else f"{WHT}{watts:.2f}W{RST}"
    beh_col = CYN if beh == "inhibit-charge" else GRN

    lines += [
        f"  {DIM}Up  :{RST} {WHT}{up_str:<10}{RST} {DIM}Load:{RST} {WHT}{load}{RST}",
        f"  {DIM}HLTH:{RST} {flag_str}  {DIM}SSH:{RST}{WHT}{get_ssh_sessions()}{RST}",
        "",
        f" {CYN}+--[ COMPUTE & STORAGE ]------------------+{RST}",
        f"  {DIM}CPU :{RST} {make_bar(cpu_pct)} {WHT}{cpu_pct:3d}%{RST} {temp_color(zt['cpu_max'])}",
        f"  {DIM}Freq:{RST} {WHT}S {f0}/G {f4}MHz{RST} {tier}",
        f"  {DIM}Mem :{RST} {make_bar(mem_pct)} {WHT}{mem_pct:3d}%{RST} {WHT}{mem_used}/{mem_tot}M{RST}",
        f"  {DIM}ZRAM:{RST} {make_bar(swap_pct)} {WHT}{swap_pct:3d}%{RST} {WHT}{swap_used}M/{swap_tot_g:.1f}G{RST}",
        f"  {DIM}Disk:{RST} {make_bar(disk_pct)} {WHT}{disk_pct:3d}%{RST} {WHT}{disk_used:.1f}/{disk_tot:.0f}G{RST}",
        "",
        f" {CYN}+--[ NETWORK & DOCKER ]-------------------+{RST}",
        f"  {DIM}WiFi:{RST} {GRN if wifi_ip!='down' else RED}{wifi_ip:<15}{RST} {DIM}{wl['rssi']}{RST}",
        f"  {DIM}Rate:{RST} {GRN}D {fmt_bytes(rx_s)}/s{RST}  {CYN}U {fmt_bytes(tx_s)}/s{RST}",
        f"  {DIM}Tot :{RST} {DIM}RX {fmt_bytes(rx_t)} | TX {fmt_bytes(tx_t)}{RST}",
        f"  {DIM}VPN :{RST} {GRN if ts_ip!='down' else DIM}{ts_ip.split('/')[0]:<15}{RST} {DIM}DKR:{RST}{WHT}{dkr_run}/{dkr_tot}{RST}",
        f"  {DIM}SSH :{RST} {WHT}ssh {get_ssh_user()}@{wifi_ip.split('/')[0]}{RST}",
        "",
        f" {CYN}+--[ POWER & GUARD ]----------------------+{RST}",
        f"  {DIM}Bat :{RST} {make_bar(cap, invert=True)} {WHT}{cap:3d}%{RST} {temp_color(bat_tc, 40.0, 44.0)}",
        f"  {DIM}Pwr :{RST} {w_str} ({bat_ma:+d}mA {bat_v:.2f}V) {WHT}{bat_st[:7]}{RST}",
        f"  {DIM}Mode:{RST} {beh_col}{beh}{RST} {DIM}[Target 60%-80%]{RST}",
    ]
    return lines

def build_page_docker_top():
    lines = build_header("DOCKER & TOP PROCS")
    dkr = get_docker_list()
    failed = get_failed_units()
    lines += [
        f"  {DIM}Systemd Failed Units:{RST} {GRN if failed==0 else RED}{failed}{RST}",
        "",
        f" {CYN}+--[ DOCKER CONTAINERS ]------------------+{RST}",
    ]
    if dkr is None:
        lines.append(f"  {DIM}Docker daemon not reachable{RST}")
    elif not dkr:
        lines.append(f"  {DIM}(No containers created yet){RST}")
        lines.append(f"  {DIM}Tip: docker run -d ...{RST}")
    else:
        for name, st in dkr[:8]:
            up = st.startswith("Up")
            col = GRN if up else RED
            lines.append(f"  {col}*{RST} {WHT}{name[:16]:<16}{RST} {DIM}{st[:20]}{RST}")
    while len(lines) < 16:
        lines.append("")

    lines += [
        f" {CYN}+--[ TOP PROCESSES (BY CPU) ]-------------+{RST}",
        f"  {DIM}{'PID':>6} {'CPU%':>5} {'MEM%':>5}  {'COMMAND'}{RST}",
    ]
    for row in get_top_procs()[:7]:
        cols = row.split(None, 3)
        if len(cols) == 4:
            pid, pcpu, pmem, cmd = cols
            ccol = RED if float(pcpu) >= 50 else (YLW if float(pcpu) >= 15 else WHT)
            lines.append(f"  {DIM}{pid:>6}{RST} {ccol}{pcpu:>5}{RST} {CYN}{pmem:>5}{RST}  {WHT}{cmd[:18]}{RST}")
    while len(lines) < 27:
        lines.append("")
    return lines

def build_page_hardware():
    lines = build_header("HARDWARE & SENSORS")
    zt = get_zone_temps()
    f0, f4, c0, c4, tier = get_freq_and_tier()
    cap, bat_st, bat_tc, bat_ma, bat_v, watts, beh = get_battery()
    ufs_err, wifi_crash = get_kernel_err_counts()
    wl = get_wifi_link()
    ufs_ctrl = read_first("/sys/bus/platform/devices/1d84000.ufshc/power/control")
    ufs_rpm = read_first("/sys/bus/platform/devices/1d84000.ufshc/rpm_lvl")
    tc_role = read_first("/sys/class/typec/port0/power_role", "?")
    if "[" in tc_role:
        tc_role = tc_role.split("[", 1)[1].split("]", 1)[0]

    lines += [
        f"  {DIM}Kernel:{RST} {WHT}{os.uname().release}{RST}  {DIM}Deb:{RST}{WHT}{read_first('/etc/debian_version')}{RST}",
        "",
        f" {CYN}+--[ THERMAL & CPU CLOCKS ]---------------+{RST}",
        f"  {DIM}Cluster0:{RST} {temp_color(zt['c0']):<15} {DIM}Cur:{RST}{WHT}{c0:4d}/{f0}MHz{RST}",
        f"  {DIM}Cluster1:{RST} {temp_color(zt['c1']):<15} {DIM}Cur:{RST}{WHT}{c4:4d}/{f4}MHz{RST}",
        f"  {DIM}GPU Top :{RST} {temp_color(zt['gpu'], 60, 80):<15} {DIM}PMIC:{RST}{temp_color(zt['pmic'], 55, 75)}",
        f"  {DIM}Battery :{RST} {temp_color(bat_tc, 40, 44):<15} {DIM}Tier:{RST}{tier}",
        "",
        f" {CYN}+--[ STORAGE (UFS 2.1) ]------------------+{RST}",
        f"  {DIM}RPM Ctrl:{RST} {GRN if ufs_ctrl=='on' else RED}{ufs_ctrl}{RST} (lvl={ufs_rpm})  {DIM}Hib8:{RST}0",
        f"  {DIM}Boot Err:{RST} {WHT}{ufs_err}{RST} {DIM}(stable when constant){RST}",
        "",
        f" {CYN}+--[ WI-FI (WCN3990 / ath10k) ]-----------+{RST}",
        f"  {DIM}SSID    :{RST} {WHT}{wl['ssid']}{RST}",
        f"  {DIM}Link    :{RST} {CYN}{wl['freq']}{RST}  {WHT}{wl['rate']}{RST}  {DIM}{wl['rssi']}{RST}",
        f"  {DIM}Crashes :{RST} {GRN if wifi_crash==0 else RED}{wifi_crash}{RST} {DIM}(novht patch active){RST}",
        "",
        f" {CYN}+--[ POWER & TYPE-C ]---------------------+{RST}",
        f"  {DIM}Battery :{RST} {WHT}{cap}%{RST} {bat_st}  {WHT}{bat_v:.3f}V{RST}",
        f"  {DIM}Current :{RST} {WHT}{bat_ma:+d} mA{RST} ({watts:+.2f} W)",
        f"  {DIM}Charger :{RST} {CYN}{beh}{RST}  {DIM}Type-C:{RST} {WHT}{tc_role}{RST}",
        f"  {DIM}Clock   :{RST} {DIM}fake-hwclock {read_first('/etc/fake-hwclock.data', 'none')[:16]}{RST}",
    ]
    return lines

def build_page_actions():
    lines = build_header("QUICK ACTIONS MENU")
    lines += [
        f"  {DIM}VOL+/VOL-: Select | PWR: Execute{RST}",
        "",
        f" {CYN}+--[ SERVER CONTROLS ]--------------------+{RST}",
    ]
    for i, (_, label) in enumerate(ACTIONS):
        if i == menu_idx:
            lines.append(f"  {CYN}{BOLD}>{RST} {REV}{WHT} {label:<36} {RST}")
        else:
            lines.append(f"    {WHT}{label}{RST}")
    lines.append("")
    if time.monotonic() < reboot_confirm_until:
        lines.append(f"  {RED}{BOLD}!! PRESS POWER AGAIN TO REBOOT !!{RST}")
    elif time.monotonic() < status_until and status_msg:
        lines.append(f"  {GRN}{BOLD}>> {status_msg[:37]}{RST}")
    else:
        lines.append(f"  {DIM}Tip: Long VOL+ = Brightness{RST}")
        lines.append(f"  {DIM}     Long VOL- = Always-ON / 30s{RST}")
    while len(lines) < 27:
        lines.append("")
    return lines

def run_action(code):
    global page_idx, reboot_confirm_until
    if code == "back":
        page_idx = 0
        return "stay"
    if code == "blank":
        return "blank"
    if code == "wifi":
        set_toast("Reconnecting Wi-Fi...")
        subprocess.Popen(["nmcli", "device", "reapply", "wlan0"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        return "stay"
    if code == "ssh":
        subprocess.Popen(["systemctl", "restart", "ssh"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        set_toast("SSH service restarted")
        return "stay"
    if code == "chg":
        beh = read_first("/sys/class/power_supply/pmi8998-charger/charge_behaviour", "")
        nxt = "auto" if "[inhibit-charge]" in beh else "inhibit-charge"
        try:
            with open("/sys/class/power_supply/pmi8998-charger/charge_behaviour", "w") as f:
                f.write(nxt + "\n")
            set_toast(f"Charge -> {nxt}")
        except Exception:
            set_toast("Charge toggle failed")
        return "stay"
    if code == "thermal":
        subprocess.Popen(["systemctl", "restart", "mi8-thermal-guard"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        set_toast("Thermal guard restarted")
        return "stay"
    if code == "reboot":
        now = time.monotonic()
        if now < reboot_confirm_until:
            set_toast("Rebooting now...")
            subprocess.Popen(["systemctl", "reboot"])
        else:
            reboot_confirm_until = now + 5.0
        return "stay"
    return "stay"

def render_screen(now_mono: float):
    step_bounce(now_mono)
    if page_idx == 0:
        body = build_page_overview()
    elif page_idx == 1:
        body = build_page_docker_top()
    elif page_idx == 2:
        body = build_page_hardware()
    else:
        body = build_page_actions()

    footer = (
        f"  {DIM}[VOL:Move | PWR:Run | Hold V+:BL V-:ON]{RST}"
        if page_idx == 3 else
        f"  {DIM}[PWR:Off | VOL:Page | Hold V+:BL V-:ON]{RST}"
    )
    toast_line = []
    if page_idx != 3 and time.monotonic() < status_until and status_msg:
        toast_line = [f"  {YLW}{BOLD}>> {status_msg[:37]}{RST}"]

    full = (
        ["" for _ in range(_pad_y)]
        + body
        + [f" {CYN}{BOLD}+=========================================+{RST}"]
        + toast_line
        + [footer]
    )
    frame = "\033[?25l\033[H" + "\n".join(l + "\033[K" for l in full) + "\033[J"
    try:
        with open(TTY_DEV, "w") as f:
            f.write(frame)
    except Exception:
        pass

def drain_key_events(fd):
    events = []
    while True:
        try:
            data = os.read(fd, INPUT_EVENT_SIZE * 16)
        except BlockingIOError:
            break
        except Exception:
            break
        if not data:
            break
        n = len(data) // INPUT_EVENT_SIZE
        for i in range(n):
            _, _, ev_type, ev_code, ev_val = struct.unpack_from(INPUT_EVENT_FMT, data, i * INPUT_EVENT_SIZE)
            if ev_type == EV_KEY and ev_val in (0, 1):
                events.append((ev_code, ev_val))
    return events

def main():
    global page_idx, menu_idx, always_on, bright_idx
    inhibit_touchscreen()
    get_cpu_pct()
    get_net_stats("wlan0")

    fds = []
    for p in ("/dev/input/event0", "/dev/input/event1", "/dev/input/event2"):
        try:
            fds.append(os.open(p, os.O_RDONLY | os.O_NONBLOCK))
        except Exception:
            pass

    screen_on = True
    now = time.monotonic()
    last_activity = now
    set_screen(True)
    render_screen(now)
    last_render = now

    key_down_at = {}     # key_code -> press_time
    long_fired = set()   # key_code already fired long-press

    while True:
        r, _, _ = select.select(fds, [], [], 0.2)
        now = time.monotonic()
        need_redraw = False

        # 1. Process key press/release events
        for fd in r:
            for code, val in drain_key_events(fd):
                if code not in (KEY_POWER, KEY_VOLUMEUP, KEY_VOLUMEDOWN):
                    continue
                if val == 1:  # Key Down
                    key_down_at[code] = now
                    long_fired.discard(code)
                    last_activity = now
                    if not screen_on:
                        screen_on = True
                        set_screen(True)
                        # Mark as handled so release won't immediately trigger page/off
                        long_fired.add(code)
                        need_redraw = True
                elif val == 0:  # Key Up -> Short Press if long press didn't fire
                    t0 = key_down_at.pop(code, None)
                    if t0 is None or code in long_fired:
                        long_fired.discard(code)
                        continue
                    last_activity = now
                    if code == KEY_POWER:
                        if page_idx == 3:
                            res = run_action(ACTIONS[menu_idx][0])
                            if res == "blank":
                                screen_on = False
                                set_screen(False)
                            else:
                                need_redraw = True
                        else:
                            screen_on = False
                            set_screen(False)
                    elif code == KEY_VOLUMEUP:
                        if page_idx == 3:
                            menu_idx = (menu_idx - 1) % len(ACTIONS)
                        else:
                            page_idx = (page_idx - 1) % 4
                        need_redraw = True
                    elif code == KEY_VOLUMEDOWN:
                        if page_idx == 3:
                            menu_idx = (menu_idx + 1) % len(ACTIONS)
                        else:
                            page_idx = (page_idx + 1) % 4
                        need_redraw = True

        # 2. Check ongoing long-press triggers
        if screen_on:
            for code, t0 in list(key_down_at.items()):
                if code not in long_fired and (now - t0 >= LONG_PRESS_SEC):
                    long_fired.add(code)
                    last_activity = now
                    if code == KEY_VOLUMEUP:
                        bright_idx = (bright_idx + 1) % len(BRIGHTNESS_LEVELS)
                        set_brightness()
                        set_toast(f"Brightness: {BRIGHTNESS_LEVELS[bright_idx][1]} ({BRIGHTNESS_LEVELS[bright_idx][0]})")
                        need_redraw = True
                    elif code == KEY_VOLUMEDOWN:
                        always_on = not always_on
                        set_toast("Mode: ALWAYS-ON (Bounce)" if always_on else "Mode: Auto-blank 30s")
                        need_redraw = True

        # 3. Screen blank timer & 1Hz refresh
        if screen_on:
            if (not always_on) and (now - last_activity >= BLANK_TIMEOUT):
                screen_on = False
                set_screen(False)
            elif need_redraw or (now - last_render >= REFRESH_INTERVAL):
                render_screen(now)
                last_render = now

if __name__ == "__main__":
    main()
