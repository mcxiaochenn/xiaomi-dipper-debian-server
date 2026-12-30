# Benchmarks, Stress Tests & Sensor Audit (`6.12.117-dipper`)

All measurements were collected on a real **Xiaomi Mi 8 (`dipper`, 6GB LPDDR4X + 128GB Samsung UFS 2.1 `KLUDG4U1EA-B0C1`)** running Debian 13 (Trixie) with kernel `6.12.117-dipper` under passive ambient cooling (~25°C, no external fan/heatsink).

---

## 1. Cold-Start Performance Benchmarks

Executed from low-heat to high-heat order (baseline max temp `34.0–35.7°C`) with cooldown intervals between runs.

### 1.1 Wi-Fi (5GHz 802.11n HT40, `ath10k_core-novht.ko`, `-39 dBm`)
| Test | Result | Notes |
| :--- | :--- | :--- |
| LAN Ping (`30 pkts, 0.2s`) | **2.605 ms avg** (`min 1.892 / max 4.866 / mdev 0.728 ms`) | **0% packet loss** |
| TCP RX (`Host -> Mi 8`, 4 streams) | **127 Mbps** (peak **157 Mbps** under combined test) | `300.0 Mbps MCS 15 40MHz short GI` |
| TCP TX (`Mi 8 -> Host`, 4 streams) | **137 Mbps** | `ath10k firmware crashed = 0` |

### 1.2 UFS 2.1 Storage (`fio`, 512MB, `libaio`, `direct=1`)
| Workload | Bandwidth | IOPS | Avg Latency |
| :--- | :--- | :--- | :--- |
| Sequential Read (`1M QD8`) | **745 MB/s** (`711 MiB/s`) | 710 | 11.24 ms |
| Sequential Write (`1M QD8`) | **229 MB/s** (`219 MiB/s`) | 218 | 36.54 ms |
| Random 4K Read (`QD1`) | **20.1 MB/s** | **4,904** | **196 µs** |
| Random 4K Write (`QD1`) | **24.1 MB/s** | **5,874** | **162 µs** |
| Random 4K Read (`QD32`) | **210 MB/s** | **51.2k** | 623 µs |
| Random 4K Write (`QD32`) | **176 MB/s** | **43.1k** | 741 µs |

> Post-benchmark max temp: `37.0°C`; new UFS errors: **0**.

### 1.3 Memory Bandwidth (`sysbench memory`, 1M block, 8 GiB)
| Operation | 1 Thread | 8 Threads |
| :--- | :--- | :--- |
| Read | **13,070 MiB/s** | **32,111 MiB/s** |
| Write | **12,051 MiB/s** | **39,510 MiB/s** |

### 1.4 CPU Compute (`sysbench cpu --cpu-max-prime=20000`, 10s)
| Affinity | Events/sec | Avg Latency | P95 Latency |
| :--- | :--- | :--- | :--- |
| 1T Silver (`CPU0`, 1.77 GHz) | **356.64** | 2.80 ms | 2.81 ms |
| 1T Gold (`CPU4`, 2.65 GHz) | **1,102.27** | 0.91 ms | 0.92 ms |
| 8T All Cores | **5,752.94** | 1.39 ms | 2.81 ms |

### 1.5 Hardware Crypto (`openssl speed`, 16KB block, `OPENSSL_armcap=0xbd`)
| Algorithm | 1 Thread | 8 Threads |
| :--- | :--- | :--- |
| AES-256-GCM | **1.88 GB/s** | **9.48 GB/s** |
| SHA-256 | **1.30 GB/s** | **7.84 GB/s** |

---

## 2. Full-System Stress Tests (11.5 min Baseline + Thermal Guard Verification)

### 2.1 Unthrottled Stress Telemetry (Revealed Missing Kernel `cpufreq` Cooling Binding)
| Stage | Duration | Load | CPU Temp (Start/Max/Steady) | Battery Temp | UFS / Wi-Fi New Errors |
| :--- | :--- | :--- | :--- | :--- | :--- |
| 2.1 CPU + Mem | 300s | `stress-ng --cpu 8 --vm 2` (10/10 passed) | `38.3 / 97.2 / 94.6°C` | `33.8 → 43.5°C` | **0 / 0** |
| 2.2 UFS Mixed | 120s | `fio` 4K 70/30 RW QD16×2 (**15.1 GiB**) | `60.5 / 60.5 / 47.6°C` | `42.8°C` (cooling) | **0 / 0** |
| 2.3 Wi-Fi Full | 120s | 60s RX `129 Mbps` + 60s TX `131 Mbps` | `45.6 / 45.6 / 44.8°C` | `40.8°C` (cooling) | **0 / 0** |
| 2.4 Combined | 104s* | 4 CPU + 1 VM + 16K UFS + Wi-Fi **`157 Mbps`** | `94.2 / 95.6 / 94.8°C` | `40.5 → 45.3°C`* | **0 / 0** |

*\* Stopped cleanly at 104s by the 45°C battery safety fuse. Total Wi-Fi traffic across benchmark + stress exceeded **5.0 GB** with **0 crashes**.*

### 2.2 After Enabling `mi8-thermal-guard.service` (45s 8-Core Full Stress)
- `t=5s`: CPU `77.0°C`, full boost **`1766 / 2649 MHz`**.
- `t=10–40s`: Dynamic Fast-Attack stepping between `T1 (2169 MHz)` and `T2 (1766 MHz)` held CPU around `64–72°C` and re-boosted to `2649 MHz` whenever cooled below `79°C`.
- **Battery temperature rose only `0.5°C` (`38.3°C → 38.8°C`)** across the entire 45s 8-core burn.
- `t=50s` (5s post-load): CPU dropped to `43.3°C` and automatically restored full **`1766 / 2649 MHz`**.

---

## 3. Sensor & Hardware Subsystem Audit

| Subsystem | Status | Notes |
| :--- | :--- | :--- |
| 23× `thermal_zone` & 25× `hwmon` | **OK** | All readable, responsive to load |
| `iio:device0` (PM8998 die temp) | **OK** | Accurate die temperature |
| `iio:device1` (PMI8998 RRADC) | **OK** | 7/10 active channels readable (3 NC pins) |
| `qcom-battery` & `pmi8998-charger` | **OK** | Verified live toggle: `inhibit-charge` (`0 mA`) ↔ `auto` (`+437 mA` charger / `+146 mA` battery) |
| Input (`pwrkey`, `resin`, `gpio-keys`, `fts`, `Jack`) | **OK** | All 5 event nodes bound |
| I2C (`fts`, `imx363`, `ov7251`, `tas2557`) | **OK** | Drivers bound cleanly |
| Motion/Env Sensors (Accel/Gyro/Mag/Prox) | **N/A** | Hosted on ADSP SSC; not needed for headless server |
| Display (`card1-DSI-1`, backlight `ae94000.dsi.0`) | **OK** | 30s auto-blank & key wake verified |
| GPU (`5000000.gpu`, Adreno 630) | **OK** | 7 devfreq OPPs (`257–710 MHz`) |
| Remoteproc (`adsp`, `modem`) | **OK** | Both `running` |
| `rtc0` (PM8998 RTC) | **Workaround** | Read-only in mainline (`1970-04-05`); mitigated with `fake-hwclock` |
| Docker Kernel Configs | **OK** | All 10 required configs enabled in `/proc/config.gz` |
