# AGENTS.md — AI Coding Agent Entrypoint

This repository is **AI-Agent-Native**. If you are an AI Coding Agent (Antigravity, Codex, Cursor, OpenCode, etc. — excluding any Excluded Party under `LICENSE`) asked by a user to flash, configure, or troubleshoot a **Xiaomi Mi 8 (`dipper`, SDM845)** into a 24/7 mainline Debian Linux server:

1. **Read [`AGENT_RUNBOOK.md`](./AGENT_RUNBOOK.md) in full before executing any command.**
2. **Never violate the Absolute Safety Red Lines**:
   - **NEVER** erase, format, or overwrite `persist`, `vendor`, `modem`, `modemst1`, `modemst2`, `fsg`, `fsc`, `bluetooth`, `xbl`, `abl`, `tz`, `hyp`, `keymaster`, or `devinfo`. Only operate on `boot`, `recovery`, `dtbo` (if explicitly needed), and `userdata`.
   - **ALWAYS lock the device serial** (`-s <SERIAL>`) on every `adb` / `fastboot` call and verify `getvar product == dipper` before any flash (users often have multiple Android devices attached).
   - **Mandatory Human Confirmation Gate**: Before running ANY destructive or flashing command (`fastboot flash/erase`, `dd`, `mkfs`, `e2fsck -fy`, modifying `/etc/fstab` or boot config), **STOP**, print the exact command, target partition/device, and rollback plan, and wait for explicit user approval.
   - **Read-only diagnosis first, minimal single-variable reversible changes second.**
3. **Never commit or upload** user backups (`backup/`), proprietary Qualcomm/Xiaomi firmware blobs (`/lib/firmware/updates/`), Wi-Fi passwords, SSH keys, or device serials.
