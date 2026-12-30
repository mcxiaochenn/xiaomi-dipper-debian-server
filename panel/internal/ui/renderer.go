package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"github.com/mcxiaochenn/xiaomi-dipper-debian-server/panel/internal/fb"
	"github.com/mcxiaochenn/xiaomi-dipper-debian-server/panel/internal/metrics"
)

var (
	colBG      = color.RGBA{0, 0, 0, 255}
	colCard    = color.RGBA{12, 18, 30, 255}
	colBorder  = color.RGBA{30, 41, 59, 255}
	colBarBG   = color.RGBA{26, 36, 54, 255}
	colWhite   = color.RGBA{241, 245, 249, 255}
	colDim     = color.RGBA{148, 163, 184, 255}
	colCyan    = color.RGBA{0, 240, 255, 255}
	colGreen   = color.RGBA{0, 230, 118, 255}
	colYellow  = color.RGBA{255, 179, 0, 255}
	colRed     = color.RGBA{255, 61, 87, 255}
	colMagenta = color.RGBA{217, 70, 239, 255}
)

type Notification struct {
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Level     string    `json:"level"` // info | warn | alert
	ExpiresAt time.Time `json:"expires_at"`
}

type ActionItem struct {
	Code  string
	Label string
}

var Actions = []ActionItem{
	{"back", "Back to Overview (Page 1)"},
	{"blank", "Turn Screen Off Now"},
	{"wifi", "Reconnect Wi-Fi (wlan0)"},
	{"ssh", "Restart SSH Service"},
	{"chg", "Toggle Charge (auto / inhibit)"},
	{"thermal", "Restart Thermal Guard"},
	{"reboot", "Safe Reboot Server [Press PWR Twice]"},
}

type State struct {
	Page          int
	MenuIdx       int
	AlwaysOn      bool
	BrightnessTag string
	Toast         string
	ToastUntil    time.Time
	RebootConfirm time.Time
	Notify        *Notification
	WebPort       string
}

type Renderer struct {
	fonts      *fb.FontBank
	canvas     *image.RGBA
	padY       int
	padDir     int
	lastBounce time.Time
}

func NewRenderer(w, h int) *Renderer {
	return &Renderer{
		fonts:      fb.NewFontBank(),
		canvas:     image.NewRGBA(image.Rect(0, 0, w, h)),
		padY:       110, // clear Mi 8 notch (~88px)
		padDir:     1,
		lastBounce: time.Now(),
	}
}

func (r *Renderer) stepBounce() {
	now := time.Now()
	if now.Sub(r.lastBounce) >= 5*time.Second {
		r.lastBounce = now
		r.padY += r.padDir * 2 // ultra-slow 2px every 5s
		if r.padY >= 260 {
			r.padY = 260
			r.padDir = -1
		} else if r.padY <= 110 {
			r.padY = 110
			r.padDir = 1
		}
	}
}

func (r *Renderer) Render(s metrics.Snapshot, st State) *image.RGBA {
	r.stepBounce()
	img := r.canvas
	fb.Clear(img, colBG)

	y := r.padY
	y = r.drawHeader(img, y, s, st)

	switch st.Page {
	case 0:
		r.drawOverview(img, y, s)
	case 1:
		r.drawDockerTop(img, y, s)
	case 2:
		r.drawHardwareQR(img, y, s, st.WebPort)
	case 3:
		r.drawActions(img, y, st)
	}

	// Footer hint bar
	fy := r.padY + 1835
	hint := "PWR: Sleep  |  VOL+/-: Page  |  Hold V+: Bright  |  Hold V-: Always-ON"
	if st.Page == 3 {
		hint = "VOL+/-: Select  |  PWR: Execute  |  Hold V+: Bright  |  Hold V-: Always-ON"
	}
	fb.DrawTextCenter(img, r.fonts.Face("mono", 22), 540, fy, hint, colDim)

	// Toast pill
	if st.Toast != "" && time.Now().Before(st.ToastUntil) {
		fb.FillRoundRect(img, 140, fy-95, 800, 62, 16, color.RGBA{20, 45, 60, 255})
		fb.StrokeRoundRect(img, 140, fy-95, 800, 62, 16, 2, colCyan)
		fb.DrawTextCenter(img, r.fonts.Face("bold", 28), 540, fy-54, st.Toast, colWhite)
	}

	// Webhook notification overlay
	if st.Notify != nil && time.Now().Before(st.Notify.ExpiresAt) {
		r.drawNotifyOverlay(img, st.Notify)
	}

	return img
}

func (r *Renderer) drawHeader(img *image.RGBA, y int, s metrics.Snapshot, st State) int {
	const x, w, h = 40, 1000, 235
	fb.FillRoundRect(img, x, y, w, h, 24, colCard)
	fb.StrokeRoundRect(img, x, y, w, h, 24, 2, colBorder)

	// Big live clock
	fb.DrawText(img, r.fonts.Face("bold", 78), x+34, y+92, s.Timestamp.Format("15:04:05"), colCyan)
	fb.DrawText(img, r.fonts.Face("mono", 26), x+38, y+132,
		fmt.Sprintf("%s  |  %s  |  Debian %s", s.Timestamp.Format("2006-01-02"), s.Hostname, s.DebianVer), colDim)

	// Right badges: Page + Mode + Brightness
	modeStr := "AUTO 30s"
	modeCol := colDim
	if st.AlwaysOn {
		modeStr = "ALWAYS ON"
		modeCol = colMagenta
	}
	fb.DrawTextRight(img, r.fonts.Face("bold", 34), x+w-34, y+58, fmt.Sprintf("PAGE %d/4", st.Page+1), colWhite)
	fb.DrawTextRight(img, r.fonts.Face("bold", 24), x+w-34, y+96, modeStr, modeCol)
	fb.DrawTextRight(img, r.fonts.Face("mono", 22), x+w-34, y+128, "BL:"+st.BrightnessTag+"  UP:"+fmtUptime(s.UptimeSec), colDim)

	// 6 Health pills row
	keys := []string{"UFS", "CHG", "THM", "SSH", "DKR", "TS"}
	pillW := 146
	gap := 11
	px := x + 34
	py := y + 162
	for _, k := range keys {
		ok := s.Health[k]
		bg := color.RGBA{10, 48, 32, 255}
		fg := colGreen
		if !ok {
			bg = color.RGBA{58, 16, 24, 255}
			fg = colRed
		}
		fb.FillRoundRect(img, px, py, pillW, 46, 12, bg)
		fb.StrokeRoundRect(img, px, py, pillW, 46, 12, 2, fg)
		lbl := k + " OK"
		if !ok {
			lbl = k + " --"
		}
		fb.DrawTextCenter(img, r.fonts.Face("bold", 22), px+pillW/2, py+31, lbl, fg)
		px += pillW + gap
	}
	return y + h + 26
}

func (r *Renderer) drawOverview(img *image.RGBA, y int, s metrics.Snapshot) {
	const x, w = 40, 1000

	// Card 1: 60s Live CPU & Thermal Chart
	ch := 470
	fb.FillRoundRect(img, x, y, w, ch, 24, colCard)
	fb.StrokeRoundRect(img, x, y, w, ch, 24, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 28), x+34, y+48, "COMPUTE & THERMAL (60s LIVE)", colCyan)
	fb.DrawTextRight(img, r.fonts.Face("bold", 26), x+w-34, y+48, s.ThermalTier, tierColor(s.ThermalTier))

	// Big KPI numbers
	fb.DrawText(img, r.fonts.Face("bold", 54), x+34, y+115, fmt.Sprintf("%.0f%%", s.CPUPct), pctColor(s.CPUPct, false))
	fb.DrawText(img, r.fonts.Face("mono", 22), x+165, y+110, "CPU", colDim)
	fb.DrawText(img, r.fonts.Face("bold", 54), x+280, y+115, fmt.Sprintf("%.1fC", s.CPUMaxC), tempColor(s.CPUMaxC, 65, 85))
	fb.DrawText(img, r.fonts.Face("mono", 22), x+465, y+110, "MAX", colDim)
	fb.DrawTextRight(img, r.fonts.Face("mono", 24), x+w-34, y+98,
		fmt.Sprintf("S:%d/%d  G:%d/%d MHz", s.SilverCurMHz, s.SilverCapMHz, s.GoldCurMHz, s.GoldCapMHz), colWhite)
	fb.DrawTextRight(img, r.fonts.Face("mono", 22), x+w-34, y+128, "Load: "+s.LoadAvg, colDim)

	// Dual-line chart
	fb.DrawChart(img, x+34, y+160, w-68, 250,
		[][]float64{s.CPUHistory, s.TempHistory},
		[]color.RGBA{colCyan, colYellow},
		100.0,
	)
	fb.DrawText(img, r.fonts.Face("mono", 20), x+34, y+444, "--- CPU % (0-100)", colCyan)
	fb.DrawText(img, r.fonts.Face("mono", 20), x+290, y+444, "--- CPU Temp C (0-100)", colYellow)
	fb.DrawTextRight(img, r.fonts.Face("mono", 20), x+w-34, y+444, "60s window", colDim)
	y += ch + 26

	// Card 2: Memory, 8G ZRAM & Disk
	mh := 365
	fb.FillRoundRect(img, x, y, w, mh, 24, colCard)
	fb.StrokeRoundRect(img, x, y, w, mh, 24, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 28), x+34, y+48, "MEMORY, ZRAM & STORAGE", colCyan)

	r.drawLabeledBar(img, x+34, y+86, w-68, "RAM",
		fmt.Sprintf("%d / %d MiB (%.0f%%)", s.MemUsedMB, s.MemTotalMB, s.MemPct),
		s.MemPct, pctColor(s.MemPct, false))
	r.drawLabeledBar(img, x+34, y+176, w-68, "ZRAM",
		fmt.Sprintf("%d MiB / %.1f GiB (%.0f%%)", s.ZramUsedMB, float64(s.ZramTotMB)/1024.0, s.ZramPct),
		s.ZramPct, colMagenta)
	r.drawLabeledBar(img, x+34, y+266, w-68, "DISK /",
		fmt.Sprintf("%.1f / %.1f GiB (%.0f%%)", s.DiskUsedGB, s.DiskTotGB, s.DiskPct),
		s.DiskPct, pctColor(s.DiskPct, false))
	y += mh + 26

	// Card 3: Network & Docker
	nh := 315
	fb.FillRoundRect(img, x, y, w, nh, 24, colCard)
	fb.StrokeRoundRect(img, x, y, w, nh, 24, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 28), x+34, y+48, "NETWORK & CONTAINERS", colCyan)
	fb.DrawTextRight(img, r.fonts.Face("bold", 26), x+w-34, y+48,
		fmt.Sprintf("Docker: %d / %d", s.DockerRun, s.DockerTotal), colGreen)

	fb.DrawText(img, r.fonts.Face("mono", 28), x+34, y+104,
		fmt.Sprintf("Wi-Fi : %s  (%s)", s.WifiIP, s.WifiRSSI), colWhite)
	fb.DrawText(img, r.fonts.Face("bold", 34), x+34, y+162,
		fmt.Sprintf("RX %s/s", fmtBytes(s.NetRxBps)), colGreen)
	fb.DrawText(img, r.fonts.Face("bold", 34), x+410, y+162,
		fmt.Sprintf("TX %s/s", fmtBytes(s.NetTxBps)), colCyan)
	fb.DrawText(img, r.fonts.Face("mono", 24), x+34, y+212,
		fmt.Sprintf("Total : RX %s  |  TX %s", fmtBytes(float64(s.NetRxTot)), fmtBytes(float64(s.NetTxTot))), colDim)
	fb.DrawText(img, r.fonts.Face("mono", 24), x+34, y+254,
		fmt.Sprintf("Tailscale: %-15s  USB: %s", s.TSIP, s.USBIP), colDim)
	fb.DrawText(img, r.fonts.Face("mono", 24), x+34, y+292,
		fmt.Sprintf("SSH: ssh %s@%s", s.SSHUser, s.WifiIP), colWhite)
	y += nh + 26

	// Card 4: Power & Battery Guard
	ph := 275
	fb.FillRoundRect(img, x, y, w, ph, 24, colCard)
	fb.StrokeRoundRect(img, x, y, w, ph, 24, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 28), x+34, y+48, "POWER & CHARGE GUARD", colCyan)
	chgCol := colCyan
	if s.ChgMode == "auto" {
		chgCol = colGreen
	}
	fb.DrawTextRight(img, r.fonts.Face("bold", 26), x+w-34, y+48, s.ChgMode+" [60-80%]", chgCol)

	r.drawLabeledBar(img, x+34, y+86, w-68, "BATTERY",
		fmt.Sprintf("%d%% (%s)  %.1fC", s.BatPct, s.BatStatus, s.BatTempC),
		float64(s.BatPct), pctColor(float64(s.BatPct), true))

	pCol := colWhite
	if s.PowerWatts > 0 {
		pCol = colGreen
	}
	fb.DrawText(img, r.fonts.Face("bold", 38), x+34, y+230,
		fmt.Sprintf("%+.2f W", s.PowerWatts), pCol)
	fb.DrawText(img, r.fonts.Face("mono", 26), x+240, y+228,
		fmt.Sprintf("%+d mA   |   %.3f V   |   Type-C: %s", s.BatCurrMA, s.BatVoltV, s.TypeCRole), colDim)
}

func (r *Renderer) drawDockerTop(img *image.RGBA, y int, s metrics.Snapshot) {
	const x, w = 40, 1000

	// Card 1: Docker Containers
	dh := 730
	fb.FillRoundRect(img, x, y, w, dh, 24, colCard)
	fb.StrokeRoundRect(img, x, y, w, dh, 24, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 30), x+34, y+52, "DOCKER CONTAINERS (unix socket)", colCyan)
	fb.DrawTextRight(img, r.fonts.Face("bold", 28), x+w-34, y+52,
		fmt.Sprintf("%d Running / %d Total", s.DockerRun, s.DockerTotal), colGreen)

	cy := y + 108
	if !s.DockerOK {
		fb.DrawText(img, r.fonts.Face("mono", 28), x+34, cy+40, "Docker socket unreachable (/var/run/docker.sock)", colRed)
	} else if len(s.Containers) == 0 {
		fb.DrawText(img, r.fonts.Face("mono", 28), x+34, cy+40, "No containers created yet.", colDim)
		fb.DrawText(img, r.fonts.Face("mono", 24), x+34, cy+90, "Try: docker run -d --name kuma ...", colDim)
	} else {
		for i, ct := range s.Containers {
			if i >= 8 {
				break
			}
			dotCol := colGreen
			if ct.State != "running" {
				dotCol = colRed
			}
			fb.FillRoundRect(img, x+34, cy, w-68, 66, 14, color.RGBA{18, 27, 44, 255})
			fb.FillRoundRect(img, x+52, cy+22, 22, 22, 11, dotCol)
			fb.DrawText(img, r.fonts.Face("bold", 26), x+92, cy+42, truncate(ct.Name, 22), colWhite)
			fb.DrawTextRight(img, r.fonts.Face("mono", 22), x+w-52, cy+42, truncate(ct.Status, 26), colDim)
			cy += 76
		}
	}
	y += dh + 28

	// Card 2: Top 8 Processes
	ph := 750
	fb.FillRoundRect(img, x, y, w, ph, 24, colCard)
	fb.StrokeRoundRect(img, x, y, w, ph, 24, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 30), x+34, y+52, "TOP PROCESSES (NATIVE /proc)", colCyan)

	py := y + 105
	fb.DrawText(img, r.fonts.Face("mono", 24), x+34, py, "PID", colDim)
	fb.DrawText(img, r.fonts.Face("mono", 24), x+180, py, "CPU%", colDim)
	fb.DrawText(img, r.fonts.Face("mono", 24), x+320, py, "MEM%", colDim)
	fb.DrawText(img, r.fonts.Face("mono", 24), x+460, py, "COMMAND", colDim)
	fb.FillRect(img, x+34, py+16, w-68, 2, colBorder)
	py += 64

	for i, p := range s.TopProcs {
		if i >= 8 {
			break
		}
		cc := colWhite
		if p.CPUPct >= 50 {
			cc = colRed
		} else if p.CPUPct >= 15 {
			cc = colYellow
		}
		fb.DrawText(img, r.fonts.Face("mono", 26), x+34, py, fmt.Sprintf("%d", p.PID), colDim)
		fb.DrawText(img, r.fonts.Face("bold", 26), x+180, py, fmt.Sprintf("%5.1f", p.CPUPct), cc)
		fb.DrawText(img, r.fonts.Face("mono", 26), x+320, py, fmt.Sprintf("%5.1f", p.MemPct), colCyan)
		fb.DrawText(img, r.fonts.Face("mono", 26), x+460, py, truncate(p.Comm, 22), colWhite)
		py += 70
	}
}

func (r *Renderer) drawHardwareQR(img *image.RGBA, y int, s metrics.Snapshot, webPort string) {
	const x, w = 40, 1000

	// Card 1: Thermal Sensors Bar Chart
	th := 540
	fb.FillRoundRect(img, x, y, w, th, 24, colCard)
	fb.StrokeRoundRect(img, x, y, w, th, 24, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 30), x+34, y+52, "THERMAL ZONES & SILICON", colCyan)

	r.drawLabeledBar(img, x+34, y+88, w-68, "Cluster0 (Silver)", fmt.Sprintf("%.1f C", s.Cluster0C), s.Cluster0C, tempColor(s.Cluster0C, 65, 85))
	r.drawLabeledBar(img, x+34, y+174, w-68, "Cluster1 (Gold)", fmt.Sprintf("%.1f C", s.Cluster1C), s.Cluster1C, tempColor(s.Cluster1C, 65, 85))
	r.drawLabeledBar(img, x+34, y+260, w-68, "GPU (Adreno 630)", fmt.Sprintf("%.1f C", s.GPUC), s.GPUC, tempColor(s.GPUC, 60, 80))
	r.drawLabeledBar(img, x+34, y+346, w-68, "PM8998 PMIC", fmt.Sprintf("%.1f C", s.PMICC), s.PMICC, tempColor(s.PMICC, 55, 75))
	r.drawLabeledBar(img, x+34, y+432, w-68, "Battery", fmt.Sprintf("%.1f C", s.BatTempC), s.BatTempC*2.0, tempColor(s.BatTempC, 40, 44))
	y += th + 26

	// Card 2: Storage & Wi-Fi Stability
	sh := 340
	fb.FillRoundRect(img, x, y, w, sh, 24, colCard)
	fb.StrokeRoundRect(img, x, y, w, sh, 24, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 30), x+34, y+52, "UFS 2.1 & WI-FI STABILITY", colCyan)

	fb.DrawText(img, r.fonts.Face("mono", 26), x+34, y+112,
		fmt.Sprintf("UFS RPM Control : %s (rpm_lvl=%s)", s.UFSControl, s.UFSRpmLvl), colGreen)
	fb.DrawText(img, r.fonts.Face("mono", 26), x+34, y+158,
		fmt.Sprintf("UFS Boot Errors : %d  (0 delta = healthy)", s.UFSErrCnt), colWhite)
	fb.DrawText(img, r.fonts.Face("mono", 26), x+34, y+216,
		fmt.Sprintf("Wi-Fi Link      : %s  |  %s  |  %s", s.WifiFreq, s.WifiRate, s.WifiRSSI), colCyan)
	wcCol := colGreen
	if s.WifiCrash > 0 {
		wcCol = colRed
	}
	fb.DrawText(img, r.fonts.Face("mono", 26), x+34, y+262,
		fmt.Sprintf("ath10k Crashes  : %d  (novht patch active)", s.WifiCrash), wcCol)
	fb.DrawText(img, r.fonts.Face("mono", 24), x+34, y+308,
		fmt.Sprintf("Kernel          : %s", s.Kernel), colDim)
	y += sh + 26

	// Card 3: Web Console QR Code
	qh := 560
	fb.FillRoundRect(img, x, y, w, qh, 24, colCard)
	fb.StrokeRoundRect(img, x, y, w, qh, 24, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 30), x+34, y+52, "SCAN FOR WEB CONSOLE", colCyan)

	webURL := fmt.Sprintf("http://%s%s", s.WifiIP, webPort)
	fb.DrawQRCode(img, x+46, y+98, 410, webURL)
	fb.DrawText(img, r.fonts.Face("bold", 30), x+495, y+165, "Embedded Web UI", colWhite)
	fb.DrawText(img, r.fonts.Face("mono", 26), x+495, y+218, webURL, colGreen)
	fb.DrawText(img, r.fonts.Face("mono", 22), x+495, y+280, "Live metrics & Docker", colDim)
	fb.DrawText(img, r.fonts.Face("mono", 22), x+495, y+316, "Remote screen control", colDim)
	fb.DrawText(img, r.fonts.Face("mono", 22), x+495, y+352, "Webhook Notify API:", colDim)
	fb.DrawText(img, r.fonts.Face("mono", 22), x+495, y+388, "POST /api/notify", colYellow)
}

func (r *Renderer) drawActions(img *image.RGBA, y int, st State) {
	const x, w = 40, 1000
	ah := 1480
	fb.FillRoundRect(img, x, y, w, ah, 24, colCard)
	fb.StrokeRoundRect(img, x, y, w, ah, 24, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 34), x+34, y+60, "QUICK ACTIONS (PHYSICAL KEYS)", colCyan)
	fb.DrawText(img, r.fonts.Face("mono", 24), x+34, y+104, "Use VOL+ / VOL- to select, press POWER to execute.", colDim)

	iy := y + 160
	for i, act := range Actions {
		selected := (i == st.MenuIdx)
		bg := color.RGBA{18, 27, 44, 255}
		border := colBorder
		txt := colWhite
		if selected {
			bg = color.RGBA{12, 64, 82, 255}
			border = colCyan
			txt = colCyan
		}
		if act.Code == "reboot" && selected {
			bg = color.RGBA{72, 18, 28, 255}
			border = colRed
			txt = colRed
		}
		fb.FillRoundRect(img, x+34, iy, w-68, 128, 18, bg)
		fb.StrokeRoundRect(img, x+34, iy, w-68, 128, 18, 3, border)
		prefix := "   "
		if selected {
			prefix = ">  "
		}
		fb.DrawText(img, r.fonts.Face("bold", 34), x+64, iy+76, prefix+act.Label, txt)
		iy += 152
	}

	if time.Now().Before(st.RebootConfirm) {
		fb.FillRoundRect(img, x+34, y+1260, w-68, 140, 18, color.RGBA{90, 16, 26, 255})
		fb.StrokeRoundRect(img, x+34, y+1260, w-68, 140, 18, 3, colRed)
		fb.DrawTextCenter(img, r.fonts.Face("bold", 34), x+w/2, y+1342, "!! PRESS POWER AGAIN TO CONFIRM REBOOT !!", colWhite)
	}
}

func (r *Renderer) drawNotifyOverlay(img *image.RGBA, n *Notification) {
	// Dim backdrop
	fb.FillRect(img, 0, 0, img.Bounds().Dx(), img.Bounds().Dy(), color.RGBA{0, 0, 0, 195})
	border := colCyan
	switch strings.ToLower(n.Level) {
	case "warn", "warning":
		border = colYellow
	case "alert", "error", "crit":
		border = colRed
	}
	const x, y, w, h = 70, 620, 940, 740
	fb.FillRoundRect(img, x, y, w, h, 32, color.RGBA{14, 22, 36, 255})
	fb.StrokeRoundRect(img, x, y, w, h, 32, 4, border)

	rem := int(time.Until(n.ExpiresAt).Seconds()) + 1
	fb.DrawText(img, r.fonts.Face("bold", 28), x+44, y+68, "NOTIFICATION", border)
	fb.DrawTextRight(img, r.fonts.Face("mono", 26), x+w-44, y+68, fmt.Sprintf("%ds", rem), colDim)
	fb.FillRect(img, x+44, y+92, w-88, 2, colBorder)

	fb.DrawText(img, r.fonts.Face("cjk", 44), x+44, y+175, truncate(n.Title, 28), colWhite)

	// Wrap body lines (22 runes per line for CJK/mixed safety)
	lines := wrapRunes(n.Body, 24)
	by := y + 260
	for i, l := range lines {
		if i >= 6 {
			break
		}
		fb.DrawText(img, r.fonts.Face("cjk", 34), x+44, by, l, colDim)
		by += 56
	}

	fb.DrawTextCenter(img, r.fonts.Face("mono", 24), x+w/2, y+h-48, "Press any physical key to dismiss", colDim)
}

func (r *Renderer) drawLabeledBar(img *image.RGBA, x, y, w int, label, valText string, pct float64, fg color.RGBA) {
	fb.DrawText(img, r.fonts.Face("bold", 26), x, y+24, label, colWhite)
	fb.DrawTextRight(img, r.fonts.Face("mono", 24), x+w, y+24, valText, colDim)
	fb.DrawProgressBar(img, x, y+40, w, 26, pct, colBarBG, fg)
}

func pctColor(pct float64, invert bool) color.RGBA {
	if invert {
		if pct <= 25 {
			return colRed
		}
		if pct <= 55 {
			return colYellow
		}
		return colGreen
	}
	if pct >= 85 {
		return colRed
	}
	if pct >= 65 {
		return colYellow
	}
	return colGreen
}

func tempColor(t, warn, crit float64) color.RGBA {
	if t >= crit {
		return colRed
	}
	if t >= warn {
		return colYellow
	}
	return colGreen
}

func tierColor(t string) color.RGBA {
	switch {
	case strings.HasPrefix(t, "T0"):
		return colGreen
	case strings.HasPrefix(t, "T1"):
		return colCyan
	case strings.HasPrefix(t, "T2"):
		return colYellow
	default:
		return colRed
	}
}

func fmtUptime(sec int64) string {
	d := sec / 86400
	h := (sec % 86400) / 3600
	m := (sec % 3600) / 60
	if d > 0 {
		return fmt.Sprintf("%dd%dh", d, h)
	}
	return fmt.Sprintf("%dh%dm", h, m)
}

func fmtBytes(b float64) string {
	units := []string{"B", "K", "M", "G", "T"}
	i := 0
	for b >= 1024 && i < len(units)-1 {
		b /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%.0fB", b)
	}
	return fmt.Sprintf("%.1f%s", b, units[i])
}

func truncate(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes-1]) + "~"
}

func wrapRunes(s string, width int) []string {
	var out []string
	for _, para := range strings.Split(s, "\n") {
		rs := []rune(para)
		for len(rs) > width {
			out = append(out, string(rs[:width]))
			rs = rs[width:]
		}
		out = append(out, string(rs))
	}
	return out
}
