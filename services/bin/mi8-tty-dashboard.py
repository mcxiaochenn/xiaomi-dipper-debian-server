#!/usr/bin/env python3
import os, time, select, socket, subprocess, glob

BLANK_TIMEOUT = 30
REFRESH_INTERVAL = 10
FB_BLANK = "/sys/class/graphics/fb0/blank"
BL_PATH = "/sys/class/backlight/ae94000.dsi.0/brightness"
TTY_DEV = "/dev/tty1"

def read_first(path, default="?"):
    try:
        return open(path).read().strip()
    except Exception:
        return default

def get_ip(iface):
    try:
        out = subprocess.check_output(["ip", "-4", "-o", "addr", "show", "dev", iface], text=True, stderr=subprocess.DEVNULL)
        return out.split()[3]
    except Exception:
        return "down"

def get_temp():
    for tz in sorted(glob.glob("/sys/class/thermal/thermal_zone*")):
        t = read_first(os.path.join(tz, "type"), "")
        if "cpu" in t.lower() or "tsens" in t.lower():
            try:
                return f"{int(read_first(os.path.join(tz, 'temp')))/1000:.1f}C"
            except Exception:
                pass
    try:
        return f"{int(read_first('/sys/class/power_supply/qcom-battery/temp'))/10:.1f}C (bat)"
    except Exception:
        return "?"

def get_ssh_user():
    env_user = os.environ.get("MI8_SSH_USER", "").strip()
    if env_user:
        return env_user
    try:
        for line in open("/etc/group"):
            if line.startswith("sudo:"):
                members = [u.strip() for u in line.strip().split(":")[-1].split(",") if u.strip()]
                if members:
                    return members[0]
    except Exception:
        pass
    return "root"

def render_screen():
    now = time.strftime("%Y-%m-%d %H:%M:%S %Z")
    host = socket.gethostname()
    load = read_first("/proc/loadavg").split()[:3]
    uptime_s = int(float(read_first("/proc/uptime", "0").split()[0]))
    uh, rem = divmod(uptime_s, 3600)
    um = rem // 60
    mem = {}
    for line in open("/proc/meminfo"):
        k, v = line.split(":", 1)
        mem[k] = int(v.strip().split()[0]) // 1024
    mem_used = mem.get("MemTotal", 0) - mem.get("MemAvailable", 0)
    mem_tot = mem.get("MemTotal", 0)
    st = os.statvfs("/")
    disk_tot = st.f_blocks * st.f_frsize / (1024**3)
    disk_used = (st.f_blocks - st.f_bfree) * st.f_frsize / (1024**3)

    cap = read_first("/sys/class/power_supply/qcom-battery/capacity")
    bat_st = read_first("/sys/class/power_supply/qcom-battery/status")
    bat_t = read_first("/sys/class/power_supply/qcom-battery/temp", "0")
    try: bat_tc = f"{int(bat_t)/10:.1f}C"
    except: bat_tc = "?"
    beh = read_first("/sys/class/power_supply/pmi8998-charger/charge_behaviour", "pending-boot")
    if "[" in beh:
        beh = beh.split("[", 1)[1].split("]", 1)[0]

    lines = [
        "\033[2J\033[H",
        "",
        "============================================",
        f"  Mi 8 Mainline Linux Server ({host})",
        "============================================",
        f"  Time    : {now}",
        f"  Uptime  : {uh}h {um}m",
        f"  Kernel  : {os.uname().release}",
        "--------------------------------------------",
        f"  Wi-Fi   : {get_ip('wlan0')}",
        f"  USB-Net : {get_ip('usb0')}",
        f"  SSH     : ssh {get_ssh_user()}@{get_ip('wlan0').split('/')[0]}",
        "--------------------------------------------",
        f"  Load    : {' '.join(load)}   Temp: {get_temp()}",
        f"  Memory  : {mem_used} / {mem_tot} MiB",
        f"  Disk /  : {disk_used:.1f} / {disk_tot:.1f} GiB",
        "--------------------------------------------",
        f"  Battery : {cap}% ({bat_st})  Temp: {bat_tc}",
        f"  ChgMode : {beh} (Target: 60%-80%)",
        "============================================",
        "  [Power/Vol key: Wake | Auto-blank: 30s]",
        "",
    ]
    try:
        with open(TTY_DEV, "w") as f:
            f.write("\n".join(lines))
    except Exception:
        pass

def set_screen(on: bool):
    try:
        with open(FB_BLANK, "w") as f:
            f.write("0\n" if on else "4\n")
    except Exception:
        pass
    if on:
        try:
            with open(BL_PATH, "w") as f:
                f.write("256\n")
        except Exception:
            pass

def main():
    fds = []
    for p in ("/dev/input/event0", "/dev/input/event1", "/dev/input/event2"):
        try:
            fds.append(os.open(p, os.O_RDONLY | os.O_NONBLOCK))
        except Exception:
            pass

    screen_on = True
    last_activity = time.monotonic()
    last_render = 0.0
    set_screen(True)
    render_screen()
    last_render = time.monotonic()

    while True:
        r, _, _ = select.select(fds, [], [], 1.0)
        now = time.monotonic()
        if r:
            for fd in r:
                try:
                    os.read(fd, 4096)
                except Exception:
                    pass
            last_activity = now
            if not screen_on:
                screen_on = True
                set_screen(True)
            render_screen()
            last_render = now
        elif screen_on:
            if now - last_activity >= BLANK_TIMEOUT:
                screen_on = False
                set_screen(False)
            elif now - last_render >= REFRESH_INTERVAL:
                render_screen()
                last_render = now

if __name__ == "__main__":
    main()
