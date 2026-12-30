# Troubleshooting & Root-Cause Handbook

Real-world issues encountered while turning Xiaomi Mi 8 (`dipper`, SDM845) into a 24/7 mainline Debian 13 server, along with verified root causes and fixes.

---

### 1. UFS Resets Every 5 Seconds (`ufshcd_err_handler`, `host_reset`, `dev_reset`)
- **Symptoms**: Idle `load average` stuck around `1.0+`, `dmesg` flooded with `UFS_DBG_RD_REG_*` / `saved_uic_err = 64` every 5 seconds, or hard I/O hangs during `apt` installs.
- **Root Cause**: Samsung UFS (`KLUDG4U1EA-B0C1`) on SDM845 fails to resume cleanly from Linux Runtime PM (`power/control=auto`, `rpm_lvl=3` = Hibern8 + Sleep). Disabling only `clkscale/clkgate/auto_hibern8` is **not** enough if Runtime PM remains `auto`.
- **Fix**: `mi8-ufs-stabilize.service` writes `on` to `power/control` and `0` to `rpm_lvl`, `clkscale_enable`, `clkgate_enable`, `auto_hibern8`. Verified **0 new errors** over 15.1 GiB random I/O.

### 2. Wi-Fi Stalls & Dies After 1–9 MB Download (`failed to extract amsdu: -11`, `firmware crashed!`)
- **Symptoms**: `ping` and SSH work, but `apt-get` or `curl` freezes after a few megabytes and `dmesg` prints `ath10k_snoc: failed to extract amsdu: -11` followed by `firmware crashed!`.
- **Root Cause**: Stock 2019 WCN3990 firmware (`WLAN.HL.2.0.c3-00534`) splits oversized 802.11ac VHT A-MSDU frames across HTT in-order RX indications. Module parameters like `cryptmode=1` or `frame_mode=2` do not fix it.
- **Fix**: Apply `patches/kernel/0002-wifi-ath10k-disable-vht-and-avoid-amsdu-recovery-crash.patch` (or deploy `ath10k_core-novht.ko`). Keeps 5GHz 802.11n HT40 at 300 Mbps link rate (127–157 Mbps real TCP) with **0 crashes** across 5.0 GB+.

### 3. `apt-get` Cannot Connect / Resolve Domains (While `curl` or `ping` Works)
- **Symptoms**: `apt-get update` fails with temporary resolution or socket errors under `_apt`.
- **Root Cause**: Kernel Android paranoid networking / sandboxed `_apt` user socket restrictions + flaky IPv6 routes.
- **Fix**: Install `config/apt/99mi8-apt.conf` (`APT::Sandbox::User "root";` and `Acquire::ForceIPv4 "true";`).

### 4. Windows PowerShell `adb exec-out ... > part.img` Produces Corrupt Backups
- **Symptoms**: Restored images fail to boot or SHA256 never matches device-side `sha256sum`.
- **Root Cause**: PowerShell redirection `>` decodes stdout as text and mangles binary bytes.
- **Fix**: Always use `scripts/backup-partitions-win.ps1`, which copies `Process.StandardOutput.BaseStream` directly to a `FileStream` and verifies SHA256 per partition.

### 5. Windows Only Sees USB Serial (`COMx`), No USB Ethernet Gadget
- **Symptoms**: Device Manager shows `USB 串行设备 (COMx)` with no Microsoft RNDIS option.
- **Fix**: Boot image is compiled with `CONFIG_USB_ETH_EEM=n` (CDC ECM). Attach the gadget (`0525:a4a2`) to WSL2 using `usbipd bind --busid <ID> --force && usbipd attach --wsl --busid <ID>`, then run `modprobe cdc_ether` inside WSL2. (If `usb0` stays `DOWN` after a phone reboot, replug the USB cable once.)

### 6. `droid-juicer` Overwrites Custom `boot` Partition or Cannot Find `xiaomi,dipper.toml`
- **Fix**: Set `commands = []` in `/etc/droid-juicer/config.toml` so `droid-juicer` never invokes `zz-qcom-bootimg`, and place `xiaomi,dipper.toml` in **both** `/usr/share/droid-juicer/configs/` and `/usr/share/droid-juicer/devices/`.

### 7. `qcom_pmi8998_charger` Fails to Reload at Runtime (`-EEXIST: Couldn't set wake irq`)
- **Fix**: Do not `rmmod && modprobe qcom_pmi8998_charger` at runtime; repack the patched `.ko` into the `boot.img` zstd initramfs (already included in the Release `dipper-boot-6.12.117-server.img`).

### 8. CPU Hits 97°C Under Sustained Load (`cooling_device` Stays at `0`)
- **Root Cause**: Mainline `sdm845` `thermal_zone` trip points (90°C/95°C) lack active `cpufreq` cooling device bindings.
- **Fix**: Enable `mi8-thermal-guard.service` for 5-tier performance-laptop style dynamic throttling (`86 / 91 / 95 / 99°C` CPU & `42 / 43.5 / 44.5 / 46°C` battery triggers).

### 9. Hardware Clock (`rtc0`) Resets to `1970-04-05` After Offline Reboot
- **Root Cause**: Mainline `qcom-pm8xxx-rtc` is read-only on PM8998.
- **Fix**: Install and enable `fake-hwclock` (included in `scripts/install-on-device.sh`).

### 10. Ext4 Corruption After Unclean Hard Reboot
- **Symptoms**: Broken `.nmconnection`, malformed `/etc/apt/sources.list.d/*` files containing fragments of other files.
- **Fix**: Boot persistent TWRP (Power + Vol Up), run `adb -s <SERIAL> shell e2fsck -fy /dev/block/bootdevice/by-name/userdata`, remove corrupted files, and recreate them cleanly.

### 11. `apt upgrade` Hangs at `update-initramfs` / New SSH Stalls at `KEXINIT`
- **Symptoms**: Running a large `apt-get upgrade` upgrades `udev`, `libssl3t64`, `console-setup`, and `initramfs-tools`, then hangs at `update-initramfs: Generating /boot/initrd.img-6.12-sdm845`; TTY font shrinks (`setupcon`), and new SSH connections stall after `SSH2_MSG_KEXINIT sent` (old `sshd` vs newly upgraded `libssl3t64`).
- **Root Cause**: `udev` upgrade triggers `udevadm trigger` (which can reset UFS `power/control` if not locked by udev rules), and `initramfs-tools` tries to regenerate an unused stock initrd.
- **Fix**:
  1. Install `config/udev/99-dipper-ufs-stabilize.rules` so UFS stays locked at `power/control=on` & `rpm_lvl=0` even across `udev` upgrades.
  2. Set `update_initramfs=no` in `/etc/initramfs-tools/update-initramfs.conf` (custom kernel lives in the Android `boot` partition, not `/boot/initrd.img-*`).
  3. If already stuck, reboot (verify `boot` SHA256 & `e2fsck -fn` in TWRP if desired), then run `sudo dpkg --configure -a`.

### 12. Heavy JVM / Multi-Threaded Workloads Freeze All User-Space Processes (ZRAM Thrashing + UFS Dirty-Page Stall)
- **Symptoms**: Under sudden high memory + write I/O load (e.g., launching a modded Minecraft Fabric/C2ME server right after large file extraction), TCP handshakes on wired Ethernet may still succeed, yet `sshd`, `mi8-panel`, and `journald` become completely unresponsive until a hard power-button reboot.
- **Root Cause**:
  1. With `5.5 GiB` RAM + `8 GiB` ZRAM and `vm.swappiness=100`, actively scanned heaps (such as JVM GC) pushed into ZRAM trigger severe compress/decompress thrashing while the kernel OOM killer never fires because ZRAM still reports free swap.
  2. Default `vm.dirty_ratio=15` (~840 MB) allows hundreds of megabytes of dirty pages to accumulate and then flush simultaneously into the shallow-queue UFS (`nr_requests=31`), stalling all user-space processes waiting on I/O.
- **Fix**:
  1. Apply the updated `config/sysctl/99-mi8-server.conf` (`vm.swappiness=60`, `vm.watermark_scale_factor=100`, `vm.min_free_kbytes=65536`, `vm.dirty_background_bytes=64M`, `vm.dirty_bytes=192M`).
  2. Install and enable `earlyoom` with `config/earlyoom/earlyoom` (`-m 6,3 -s 65,50`, protecting `sshd`/`mi8-panel`/`mi8-thermal-guard`/`tailscaled`/`NetworkManager`/`dockerd`/`tmux` and preferring runaway `java`/`node` processes).
  3. For JVM servers on SDM845, cap heap and worker threads (e.g., `-Xms512M -Xmx2G -XX:ActiveProcessorCount=4`).

### 13. Sustained High Load Freezes System with `rcu_preempt detected stalls` & Unresponsive CPU Core
- **Symptoms**: After 20–30+ minutes of sustained multi-threaded workload (e.g., Minecraft Chunky pre-generation) with normal memory (~49%, ZRAM 0 MB) and normal temperature (~51°C), `load average` spikes above `20`, `kworker/events` and new `sshd-auth` processes spin at >100% CPU, and user-space apps freeze while `journalctl -b -1 -k` logs `rcu: INFO: rcu_preempt detected stalls on CPUs/tasks: <N>-...0` with `Sending NMI ... to CPUs <N>` receiving **no NMI backtrace** from the stalled core.
- **Root Cause**: Mainline Linux `6.12` on SDM845 (`PSCI OSI` mode) enables deep rail power-collapse `cpuidle/state1` (`little-rail-power-collapse`, latency `811 us`, and `big-rail-power-collapse`, latency `885 us`). Under prolonged heavy load and frequent wakeups, a core can fail to wake from `state1` power-collapse, hanging RCU grace periods system-wide.
- **Fix**: Deploy and enable `services/systemd/mi8-cpuidle-stabilize.service`, which writes `1` to `/sys/devices/system/cpu/cpu*/cpuidle/state1/disable` on boot while keeping `state0` (`ARM WFI`, latency `1 us`) active. For latency-sensitive servers, pin the workload to the 4 big cores (`taskset -c 4-7`) so the 4 little cores remain dedicated to SSH/OS daemons.
