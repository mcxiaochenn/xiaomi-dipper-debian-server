# xiaomi-dipper-debian-server

[简体中文](./README.md) | **English**

Turn a retired **Xiaomi Mi 8 (`dipper`, Qualcomm SDM845)** into a rock-solid, **24/7 mainline Linux (Debian 13 Trixie) lightweight server**.

Built with an **AI-Agent-Native** workflow: alongside battle-tested kernel patches, system daemons, and idempotent setup scripts, this repo ships [`AGENTS.md`](./AGENTS.md) and [`AGENT_RUNBOOK.md`](./AGENT_RUNBOOK.md) — **just hand your starting state & goals to an AI Coding Agent, and let it handle probing, partition backup, flashing, firmware extraction, troubleshooting, and verification end-to-end.**

---

## Highlights & Solved Hardware Pitfalls

- **Zero-Error UFS 2.1 Storage**: `mi8-ufs-stabilize.service` disables Samsung UFS (`KLUDG4U1EA-B0C1`) `clkscale`, `clkgate`, `auto_hibern8`, and **Linux Runtime PM (`power/control=on` + `rpm_lvl=0`)**, eliminating the every-5-second `host_reset / dev_reset` loop and write hangs. Verified with **15.1 GiB** sustained mixed random I/O at **0 errors** and **745 MB/s** sequential read.
- **Crash-Free 5GHz Wi-Fi (`ath10k` Patch)**: Standard kernel patch disables 802.11ac VHT and safely purges incomplete A-MSDU fragments, permanently fixing the stock 2019 WCN3990 firmware `failed to extract amsdu: -11` → `firmware crashed!` bug. Verified over **5.0 GB** traffic at up to **157 Mbps** with **0 crashes**.
- **24/7 Anti-Swelling Battery Protection**: Kernel patch adds `charge_behaviour` (`auto` / `inhibit-charge`) to `qcom_pmi8998_charger`. Paired with `mi8-charge-guard` for **60%–80% hardware charge cycling + ≥ 43°C thermal charge cutoff + ≤ 25% low-battery failsafe**, plus a Type-C udev rule to prevent dock backfeeding.
- **Performance-Laptop Dynamic Thermal Guard**: Since mainline SDM845 `thermal_zone` lacks active `cpufreq` cooling bindings, `mi8-thermal-guard` implements a 5-tier **Fast Attack (1s step-down) / Smooth Release (3s hysteresis)** governor — full `1766 / 2649 MHz` boost below 86°C, precise throttling under sustained load, and instant recovery on cooldown.
- **Interactive AMOLED Console & Anti-Burn-In**: Disables mobile GUI (Phosh/greetd) for pure `multi-user.target`; TTY1 runs a **4-page 1Hz flicker-free color dashboard** (Overview / Docker & Top / Hardware & Sensors / Quick Actions menu) with live bandwidth, power draw, ZRAM usage, 3-button physical controls (Power sleep, Vol page/select, long-press brightness & Always-ON mode), kernel-level touchscreen inhibit, and ultra-slow TV-bounce anti-burn-in.
- **8GB ZRAM, Offline Clock & Container Ready**: Pre-configures 8GB `lzo-rle` ZRAM (`vm.page-cluster=0`); integrates `fake-hwclock` for the read-only PM8998 RTC; kernel enables `OVERLAY_FS`, `BRIDGE`, `VETH`, `NETFILTER`, `NF_TABLES`, `MEMCG`, and `USER_NS` for Docker & Tailscale out of the box.

---

## Option 1: AI-Agent-Native Workflow (Recommended)

Clone this repo and send the following prompt to any terminal-capable AI Coding Agent (**Antigravity, Codex, Cursor, OpenCode**, etc.):

```text
Read AGENTS.md and AGENT_RUNBOOK.md in full first. Strictly follow all safety red lines (lock Mi 8 serial + verify product==dipper, never touch protected partitions, pause for my confirmation before any flash/write). Please convert my Xiaomi Mi 8 into a 24/7 mainline Debian 13 lightweight server:
- Host OS: [Windows 11 + WSL2 / Linux]
- Current Phone State: [Unlocked BL, in Fastboot / TWRP / Android]
- Back up 31 critical partitions first: [Yes, strongly recommended]
- Target Wi-Fi: [SSID] / [Password]
- New Admin User: [username] / [password]
- Optional flags: [default / --with-cn-mirror --locale-zh]
Finish by running scripts/health-check.sh and reporting the verification summary.
```

---

## Option 2: Manual Deployment

1. **Back up 31 Critical Partitions (Strongly Recommended)**: Boot into TWRP. On Windows, use the binary-safe PowerShell script (with per-partition SHA256 verification):
   ```powershell
   .\scripts\backup-partitions-win.ps1 -Serial <YOUR_SERIAL> -OutDir .\backup
   ```
2. **Flash RootFS & Patched Kernel**:
   - Download Mobian SDM845 Debian 13 (Trixie) rootfs plus this repo's GitHub Release assets (`dipper-boot-6.12.117-server.img`, `modules-6.12.117-dipper.tar.gz`, `ath10k_core-novht.ko`), or build from source via [`patches/README.md`](./patches/README.md).
   - Flash ONLY `boot` and `userdata` via Fastboot (and optionally persistent TWRP to `recovery`).
3. **Extract Stock Firmware**: SSH over USB Gadget (`10.66.0.1`), install modules, and run `droid-juicer --device xiaomi,dipper` (see [`AGENT_RUNBOOK.md`](./AGENT_RUNBOOK.md) Step 4).
4. **Run One-Click Server Installer**:
   ```bash
   # On Xiaomi Mi 8
   sudo ./scripts/install-on-device.sh
   sudo reboot
   ```
5. **Verify Health**:
   ```bash
   sudo ./scripts/health-check.sh
   ```

---

## Benchmark Summary (Full Report: [`docs/benchmarks.md`](./docs/benchmarks.md))

| Subsystem | Measured Result | Stability |
| :--- | :--- | :--- |
| **CPU (SDM845 8-core)** | `sysbench` Silver 1T `356.6` / Gold 1T `1102.3` / 8T **`5752.9 events/s`** | 5-min full stress 10/10 passed; battery rose only `0.5°C` with thermal guard |
| **Hardware Crypto** | 8T AES-256-GCM **`9.48 GB/s`** / SHA-256 **`7.84 GB/s`** | 0 errors |
| **Memory (6GB LPDDR4X)** | 8T Read **`32.1 GiB/s`** / Write **`39.5 GiB/s`** | 0 errors |
| **UFS 2.1 Storage** | Seq Read **`745 MB/s`** / Write **`229 MB/s`**; 4K QD32 Read **`51.2k IOPS`** | **15.1 GiB** mixed random I/O, **0 new errors** |
| **5GHz Wi-Fi (HT40)** | Ping **`2.605 ms`** (0% loss); RX `127–157 Mbps` / TX `137 Mbps` | **5.0 GB** transferred, **0 `ath10k` crashes** |

---

## Credits & License

- **Upstream**: Built upon [Mobian (`linux-6.12-sdm845`)](https://mobian-project.org/) and [taygoth/dipper-mainline-port](https://github.com/taygoth/dipper-mainline-port).
- **Author**: ChenDusk (`mcxiaochen`) · Blog: [https://blog.mcxiaochen.top](https://blog.mcxiaochen.top)
- **License**:
  - Scripts, configs, and docs: [`MITNC-1.0 (MIT + No Claude)`](./LICENSE)
  - Kernel patches (`patches/kernel/`) and prebuilt kernel/module releases: [`GPL-2.0-only`](./LICENSE-GPL-2.0)
  - **Firmware Notice**: No proprietary Qualcomm/Xiaomi firmware blobs (`.mbn`/`.bin`) are distributed in this repository. Extract them legally from your own device via `droid-juicer`.
