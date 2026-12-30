#!/usr/bin/env python3
"""
Performance-laptop style thermal guard for Xiaomi Mi 8 (SDM845).
- Full boost below warning threshold (1766.4 MHz Silver / 2649.6 MHz Gold).
- Fast Attack (1s step-down on threshold breach), Smooth Release (3s hysteresis hold).
- Dual-trigger on both CPU junction temp and battery temp.
"""
import glob
import os
import signal
import subprocess
import sys
import time

POLICY0_MAX = "/sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq"
POLICY4_MAX = "/sys/devices/system/cpu/cpufreq/policy4/scaling_max_freq"
BAT_TEMP    = "/sys/class/power_supply/qcom-battery/temp"

# Tiers: (name, cpu_up_C, bat_up_C, cpu_dn_C, bat_dn_C, silver_khz, gold_khz)
# Ordered from full boost (0) to emergency (4)
TIERS = [
    ("T0_BOOST",     0.0,  0.0,  0.0,  0.0, 1766400, 2649600),
    ("T1_PERF",     86.0, 42.0, 79.0, 40.0, 1766400, 2169600),
    ("T2_STEADY",   91.0, 43.5, 84.0, 41.5, 1516800, 1766400),
    ("T3_PROTECT",  95.0, 44.5, 88.0, 42.5, 1228800, 1363200),
    ("T4_CRITICAL", 99.0, 46.0, 92.0, 44.0,  902400,  979200),
]

CPU_ZONES = []
for z in sorted(glob.glob("/sys/class/thermal/thermal_zone*")):
    try:
        t = open(os.path.join(z, "type")).read().strip()
        if t.startswith("cpu") or t.startswith("cluster"):
            CPU_ZONES.append(os.path.join(z, "temp"))
    except OSError:
        pass

def log(msg):
    subprocess.run(["logger", "-t", "mi8-thermal-guard", msg], check=False)

def write_val(path, val):
    try:
        with open(path, "w") as f:
            f.write(str(val))
    except OSError:
        pass

def read_temps():
    max_cpu = 0.0
    for zp in CPU_ZONES:
        try:
            v = int(open(zp).read().strip()) / 1000.0
            if v > max_cpu:
                max_cpu = v
        except (OSError, ValueError):
            pass
    try:
        bat = int(open(BAT_TEMP).read().strip()) / 10.0
    except (OSError, ValueError):
        bat = 30.0
    return max_cpu, bat

def apply_tier(idx, cpu_c, bat_c):
    name, _, _, _, _, f0, f4 = TIERS[idx]
    write_val(POLICY0_MAX, f0)
    write_val(POLICY4_MAX, f4)
    log(f"-> {name} (silver={f0//1000}MHz gold={f4//1000}MHz) cpu={cpu_c:.1f}C bat={bat_c:.1f}C")

def restore_and_exit(signum, frame):
    write_val(POLICY0_MAX, TIERS[0][5])
    write_val(POLICY4_MAX, TIERS[0][6])
    log("Stopped: restored max frequencies (1766/2649 MHz)")
    sys.exit(0)

signal.signal(signal.SIGTERM, restore_and_exit)
signal.signal(signal.SIGINT, restore_and_exit)

cur_tier = 0
cool_streak = 0
apply_tier(0, *read_temps())

while True:
    cpu_c, bat_c = read_temps()

    # Check if we need to throttle up (Fast Attack: immediate)
    target = cur_tier
    for i in range(len(TIERS) - 1, cur_tier, -1):
        if cpu_c >= TIERS[i][1] or bat_c >= TIERS[i][2]:
            target = i
            break

    if target > cur_tier:
        cur_tier = target
        cool_streak = 0
        apply_tier(cur_tier, cpu_c, bat_c)
    elif cur_tier > 0:
        # Check if cool enough to step down one tier (Smooth Release: 3s hold)
        _, _, _, cpu_dn, bat_dn, _, _ = TIERS[cur_tier]
        if cpu_c <= cpu_dn and bat_c <= bat_dn:
            cool_streak += 1
            if cool_streak >= 3:
                cur_tier -= 1
                cool_streak = 0
                apply_tier(cur_tier, cpu_c, bat_c)
        else:
            cool_streak = 0

    time.sleep(1)
