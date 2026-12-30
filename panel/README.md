# `mi8-panel` — Go Native 1080p AMOLED Console & Embedded Web UI

Zero-CGO, single-binary ARM64 dashboard for **Xiaomi Mi 8 (`dipper`, SDM845)** driving `/dev/fb0` (`1080×2248`, `32bpp BGRX`, `stride=4352`) directly without X11 or Wayland.

## Features
- **5-Page 1080p AMOLED UI**: 60s live CPU & thermal dual-line chart, dedicated **Page 2 Per-Core 8-CPU (Silver/Gold) & Full Device Thermals** dashboard, RAM / 8GB ZRAM / Disk / Battery bars, direct `/var/run/docker.sock` container view, native `/proc` Top 8 processes, hardware stability (UFS / Wi-Fi / CPUidle `state1` / LAN) & dynamic Web Console QR code, and physical 3-key Quick Actions menu.
- **Portrait & Widescreen Landscape Desk Mode**: Supports `1080×2248` portrait and `2248×1080` widescreen landscape (Keys-Top / Flipped) with one-click switching from Web UI or physical Quick Actions menu, persistent preferences (`/var/lib/mi8-panel/state.json`), and safe `msm` DRM blanking debounce.
- **Embedded Cyberpunk Web UI (`:8080`)**: Canvas 60s live area chart, 8-core live matrix, all-sensor thermal grid, 4 SVG donut gauges, remote screen controls with **real-time screen power / Always-ON / brightness / page status indicators**, and **`POST /api/notify`** webhook popup API.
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
