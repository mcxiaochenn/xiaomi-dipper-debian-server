# `mi8-panel` — Go Native 1080p AMOLED Console & Embedded Web UI

Zero-CGO, single-binary ARM64 dashboard for **Xiaomi Mi 8 (`dipper`, SDM845)** driving `/dev/fb0` (`1080×2248`, `32bpp BGRX`, `stride=4352`) directly without X11 or Wayland.

## Features
- **4-Page 1080p AMOLED UI**: 60s live CPU & thermal dual-line chart, RAM / 8GB ZRAM / Disk / Battery bars, direct `/var/run/docker.sock` container view, native `/proc` Top 8 processes, 5-zone thermal bars, dynamic Web Console QR code, and physical 3-key Quick Actions menu.
- **Anti-Burn-In & Touch Guard**: Kernel-level `fts` touchscreen inhibit (`inhibited=1`), ultra-slow pixel-level vertical bounce (`2px / 5s`), and 30s auto-blank (or Always-ON showcase mode).
- **Embedded Cyberpunk Web UI (`:8080`)**: Canvas 60s live area chart, 4 SVG donut gauges, remote screen controls, and **`POST /api/notify`** webhook popup API.
- **LAN / Localhost Only Security**: Built-in IP allowlist middleware strictly permits only `localhost` (`127.0.0.0/8`, `::1`), RFC1918 LAN (`10/8`, `172.16/12`, `192.168/16`), and Tailscale (`100.64/10`); all public IPs receive `403 Forbidden`. Optional `MI8_API_TOKEN` Bearer auth is also supported.

## Cross-Compile (Windows / Linux / macOS)

```bash
cd panel
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o mi8-panel .
```

## Webhook Notification Example

```bash
curl -X POST http://<mi8-lan-ip>:8080/api/notify \
  -H 'Content-Type: application/json' \
  -d '{"title":"Task Done","body":"Build completed in 42s","level":"info","duration":20}'
```
