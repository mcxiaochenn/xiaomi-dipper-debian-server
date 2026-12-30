# xiaomi-dipper-debian-server

**简体中文** | [English](./README_EN.md)

将闲置的 **小米 8（`dipper`，高通骁龙 845 / SDM845）** 改造成一台 **7×24 小时稳定运行的纯主线 Linux（Debian 13 Trixie）轻量级小服务器**。

本项目采用 **AI-Agent-Native** 开源范式：不仅提供经实机长时间压测验证的内核补丁、守护进程与一键部署脚本，更内置了完整的 [`AGENTS.md`](./AGENTS.md) 与 [`AGENT_RUNBOOK.md`](./AGENT_RUNBOOK.md)——**你只需给出目标与参数，剩下的探测、字库备份、刷机、排错与验收全部交给你的 AI Coding Agent 自动完成**。

---

## 核心特性与已根治的痛点

- **存储零报错（UFS 2.1 深度稳定化）**：通过 `mi8-ufs-stabilize.service` 禁用 Samsung UFS（`KLUDG4U1EA-B0C1`）的 `clkscale`、`clkgate`、`auto_hibern8` 及 **Linux Runtime PM（`power/control=on` + `rpm_lvl=0`）**，彻底根治每 5 秒触发一次 `host_reset / dev_reset` 及大写入卡死问题。实测高并发随机读写 **15.1 GiB 零报错**，顺序读 **745 MB/s**。
- **Wi-Fi 零崩溃（WCN3990 `ath10k` 内核补丁）**：提供标准内核补丁禁用 802.11ac VHT 并安全丢弃不完整 A-MSDU 分片，彻底解决小米 8 2019 原厂固件 `failed to extract amsdu: -11` → `firmware crashed!` 死穴。5GHz HT40 实测最高 **157 Mbps**，累计传输 **5.0 GB 零崩溃**。
- **7×24 电池防鼓包（硬件级 60%–80% 充电控制）**：为 `qcom_pmi8998_charger` 增加 `charge_behaviour`（`auto` / `inhibit-charge`）内核补丁，配合 `mi8-charge-guard` 实现 **60%–80% 自动通断 + ≥ 43°C 高温禁充 + ≤ 25% 低电兜底**；配套 Type-C udev 规则防止接扩展坞时反充。
- **性能本思路动态阶梯温控**：针对主线 SDM845 缺少 `cpufreq` 冷却绑定的问题，提供 5 档 **Fast Attack（1s 降档）/ Smooth Release（3s 滞回回血）** 动态温控守护（`mi8-thermal-guard`）——未达警告阈值（86°C）全速 `1766 / 2649 MHz` 顶满，触顶精准降频保电池，停载 5 秒自动回满血。
- **AMOLED 交互式极客控制台与防烧屏**：关闭臃肿桌面（Phosh/greetd），纯 `multi-user.target` 运行；TTY1 提供 **4 页 1Hz 零闪烁彩色仪表盘**（总览 / Docker 与 Top 进程 / 硬件传感器 / 免 SSH 快捷运维菜单），支持实时网速、整机功率、ZRAM 用量、三颗实体按键操控（短按电源息屏、音量翻页/选菜单、长按调亮度与切常亮摆件模式）、内核级屏蔽触屏防误触、以及老式电视超慢上下弹跳防烧屏。
- **8G ZRAM、离线时钟与容器就绪**：内置 8GB `lzo-rle` ZRAM（配 `vm.page-cluster=0` 零预读调优）扩展内存余量；集成 `fake-hwclock` 规避 PM8998 只读 RTC 离线重启变 1970 年的问题；内核完整开启 `OVERLAY_FS`、`BRIDGE`、`VETH`、`NETFILTER`、`NF_TABLES`、`MEMCG`、`USER_NS`，开箱即装 Docker / Tailscale。

---

## 方式一：AI-Agent-Native（推荐，30 秒上手）

如果你在使用 **Antigravity / Codex / Cursor / OpenCode** 等带终端能力的 AI Agent，只需克隆本仓库，将下方提示词填入你的信息发给 Agent 即可：

```text
请先完整阅读仓库里的 AGENTS.md 和 AGENT_RUNBOOK.md，然后严格遵守其中的安全红线（先锁定小米 8 序列号与 product==dipper、绝不破坏底层分区、高危写入前暂停让我确认），帮我把这台小米 8 刷入并调校为纯主线 Debian 13 轻量级 7×24 服务器：
- 宿主机系统：[Windows 11 + WSL2 / Linux]
- 手机当前状态：[已解锁 BL，处于 Fastboot / TWRP / Android]
- 是否先备份 31 个底层字库分区：[是，强烈建议]
- 目标 Wi-Fi：[SSID] / [密码]
- 新建管理员账号：[用户名] / [密码]
- 区域优化：[国内换 USTC 源 + 中文时区 / 保持默认]
完成后请运行 scripts/health-check.sh 并汇报验收结果。
```

---

## 方式二：人类工程师手动部署

1. **备份底层字库（强烈建议）**：进入 TWRP 后，Windows 用户运行防二进制截断备份脚本（自动逐分区 SHA256 校验）：
   ```powershell
   .\scripts\backup-partitions-win.ps1 -Serial <你的设备序列号> -OutDir .\backup
   ```
2. **刷入主线底包与内核**：
   - 下载官方 Mobian SDM845 Debian 13（Trixie）rootfs，以及本仓库 GitHub Releases 中的 `dipper-boot-6.12.117-server.img`、`modules-6.12.117-dipper.tar.gz`、`ath10k_core-novht.ko`（或按 [`patches/README.md`](./patches/README.md) 从源码复现编译）。
   - Fastboot 仅刷写 `boot` 与 `userdata`（可选刷持久化 TWRP 到 `recovery`）。
3. **提取原厂闭源固件**：通过 USB Gadget（`10.66.0.1`）SSH 登录后，部署内核模块并运行 `droid-juicer --device xiaomi,dipper`（详见 [`AGENT_RUNBOOK.md`](./AGENT_RUNBOOK.md) Step 4）。
4. **一键完成服务器调优**：
   ```bash
   # 在小米 8 上执行
   sudo ./scripts/install-on-device.sh --with-cn-mirror --locale-zh
   sudo reboot
   ```
5. **一键验收体检**：
   ```bash
   sudo ./scripts/health-check.sh
   ```

---

## 实测性能摘要（详见 [`docs/benchmarks.md`](./docs/benchmarks.md)）

| 维度 | 实测成绩 | 稳定性表现 |
| :--- | :--- | :--- |
| **CPU（8 核 SDM845）** | `sysbench` 单小核 `356.6` / 单大核 `1102.3` / 8 核 **`5752.9 events/s`** | 5 分钟满载 10/10 通过；启用温控后 45s 满载电池仅升温 `0.5°C` |
| **硬件加密（ARMv8 Crypto）** | 8 核 AES-256-GCM **`9.48 GB/s`** / SHA-256 **`7.84 GB/s`** | 零报错 |
| **内存（6GB LPDDR4X）** | 8 线程读 **`32.1 GiB/s`** / 写 **`39.5 GiB/s`** | 零报错 |
| **UFS 2.1 存储** | 顺序读 **`745 MB/s`** / 写 **`229 MB/s`**；4K QD32 读 **`51.2k IOPS`** | 15.1 GiB 持续混合随机读写 **0 新增错误** |
| **5GHz Wi-Fi（HT40）** | Ping **`2.605 ms`**（0% 丢包）；下行 `127–157 Mbps` / 上行 `137 Mbps` | 累计传输 **5.0 GB**，`ath10k` 崩溃次数 **`0`** |

---

## 目录结构

- [`AGENTS.md`](./AGENTS.md) / [`AGENT_RUNBOOK.md`](./AGENT_RUNBOOK.md) — AI Agent 入口与完整端到端自动化排故手册
- [`patches/`](./patches/README.md) — 面向 `linux-6.12-sdm845` 的 2 份标准内核 `.patch` 与内核配置片段
- [`services/`](./services/) — UFS 稳定化、硬件充放电保护、性能本动态温控、AMOLED 看板脚本与 systemd 单元
- [`config/`](./config/) — `droid-juicer`、`apt`、`sysctl`、`udev` 配置文件
- [`scripts/`](./scripts/) — 一键安装、Windows SHA256 安全字库备份、一键健康体检脚本
- [`docs/`](./docs/) — [完整压测与传感器体检报告](./docs/benchmarks.md) | [十大踩坑与排故大全](./docs/troubleshooting.md)

---

## 致谢与协议

- **上游项目**：感谢 [Mobian (`linux-6.12-sdm845`)](https://mobian-project.org/) 与 [taygoth/dipper-mainline-port](https://github.com/taygoth/dipper-mainline-port) 提供的 SDM845 / 小米 8 主线基础支持。
- **作者**：ChenDusk (`mcxiaochen`) · 个人博客：[https://blog.mcxiaochen.top](https://blog.mcxiaochen.top)
- **开源协议**：
  - 自研脚本、配置与文档：[`MITNC-1.0 (MIT + No Claude)`](./LICENSE)
  - 内核补丁（`patches/kernel/`）及 Release 预编译内核/模块：[`GPL-2.0-only`](./LICENSE-GPL-2.0)
  - **合规声明**：本仓库不包含任何高通/小米闭源固件（`.mbn`/`.bin`），请通过 `droid-juicer` 从您自己的设备合法提取。
