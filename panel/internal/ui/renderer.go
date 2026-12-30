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

const (
	TotalPages  = 5
	PageActions = 4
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
	{"rotate", "Rotate Screen (Portrait / Landscape)"},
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
	Orientation   string // "portrait" | "landscape" | "landscape_flip"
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
	landCanvas *image.RGBA
	padY       int
	padDir     int
	padX       int
	padXDir    int
	lastBounce time.Time
}

func NewRenderer(w, h int) *Renderer {
	return &Renderer{
		fonts:      fb.NewFontBank(),
		canvas:     image.NewRGBA(image.Rect(0, 0, w, h)),
		landCanvas: image.NewRGBA(image.Rect(0, 0, h, w)),
		padY:       110, // clear Mi 8 notch (~88px)
		padDir:     1,
		padX:       124, // clear Mi 8 notch (~88px) in landscape
		padXDir:    1,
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
		r.padX += r.padXDir * 2
		if r.padX >= 158 {
			r.padX = 158
			r.padXDir = -1
		} else if r.padX <= 110 {
			r.padX = 110
			r.padXDir = 1
		}
	}
}

func (r *Renderer) Render(s metrics.Snapshot, st State) *image.RGBA {
	r.stepBounce()
	if st.Orientation == "landscape" || st.Orientation == "landscape_flip" {
		return r.renderLandscape(s, st)
	}
	img := r.canvas
	fb.Clear(img, colBG)

	y := r.padY
	y = r.drawHeader(img, y, s, st)

	switch st.Page {
	case 0:
		r.drawOverview(img, y, s)
	case 1:
		r.drawThermalAndCores(img, y, s)
	case 2:
		r.drawDockerTop(img, y, s)
	case 3:
		r.drawHardwareQR(img, y, s, st.WebPort)
	case 4:
		r.drawActions(img, y, st)
	}

	// Footer hint bar
	fy := r.padY + 1835
	hint := "PWR: Sleep  |  VOL+/-: Page  |  Hold V+: Bright  |  Hold V-: Always-ON"
	if st.Page == PageActions {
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
	fb.DrawTextRight(img, r.fonts.Face("bold", 34), x+w-34, y+58, fmt.Sprintf("PAGE %d/%d", st.Page+1, TotalPages), colWhite)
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
	fb.DrawText(img, r.fonts.Face("bold", 54), x+280, y+115, fmt.Sprintf("%.1f°C", s.CPUMaxC), tempColor(s.CPUMaxC, 65, 85))
	fb.DrawText(img, r.fonts.Face("mono", 22), x+485, y+110, "MAX", colDim)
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
	fb.DrawText(img, r.fonts.Face("mono", 20), x+290, y+444, "--- CPU Temp °C (0-100)", colYellow)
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
	altNetLabel := "USB"
	altNetIP := s.USBIP
	if s.EthIP != "" && s.EthIP != "down" {
		altNetLabel = "LAN"
		altNetIP = s.EthIP
	}
	fb.DrawText(img, r.fonts.Face("mono", 24), x+34, y+254,
		fmt.Sprintf("Tailscale: %-15s  %s: %s", s.TSIP, altNetLabel, altNetIP), colDim)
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
		fmt.Sprintf("%d%% (%s)  %.1f°C", s.BatPct, s.BatStatus, s.BatTempC),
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

func (r *Renderer) drawThermalAndCores(img *image.RGBA, y int, s metrics.Snapshot) {
	const x, w = 40, 1000

	// Card 1: 8-Core CPU Freq, Load & Temp
	ch := 650
	fb.FillRoundRect(img, x, y, w, ch, 24, colCard)
	fb.StrokeRoundRect(img, x, y, w, ch, 24, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 28), x+34, y+48, "CPU CORES · FREQ, LOAD & TEMP", colCyan)
	fb.DrawTextRight(img, r.fonts.Face("bold", 26), x+w-34, y+48, s.ThermalTier, tierColor(s.ThermalTier))

	// Cluster column headers
	const colW = 452
	leftX := x + 34
	rightX := x + 34 + colW + 28
	silverCapCol := colDim
	if s.SilverCapMHz > 0 && s.SilverCapMHz < 1700 {
		silverCapCol = colYellow
	}
	goldCapCol := colDim
	if s.GoldCapMHz > 0 && s.GoldCapMHz < 2600 {
		goldCapCol = colYellow
	}
	fb.DrawText(img, r.fonts.Face("bold", 22), leftX, y+92, "SILVER 0-3 (LITTLE)", colCyan)
	fb.DrawTextRight(img, r.fonts.Face("mono", 20), leftX+colW, y+92, fmt.Sprintf("CAP %d MHz", s.SilverCapMHz), silverCapCol)
	fb.DrawText(img, r.fonts.Face("bold", 22), rightX, y+92, "GOLD 4-7 (BIG)", colMagenta)
	fb.DrawTextRight(img, r.fonts.Face("mono", 20), rightX+colW, y+92, fmt.Sprintf("CAP %d MHz", s.GoldCapMHz), goldCapCol)

	for _, core := range s.Cores {
		if core.ID < 0 || core.ID >= 8 {
			continue
		}
		cx := leftX
		row := core.ID
		accent := colCyan
		if core.ID >= 4 {
			cx = rightX
			row = core.ID - 4
			accent = colMagenta
		}
		cy := y + 112 + row*130
		fb.FillRoundRect(img, cx, cy, colW, 118, 16, color.RGBA{18, 27, 44, 255})
		fb.StrokeRoundRect(img, cx, cy, colW, 118, 16, 2, colBorder)

		fb.DrawText(img, r.fonts.Face("bold", 26), cx+18, cy+38, fmt.Sprintf("CPU%d", core.ID), accent)
		fb.DrawTextCenter(img, r.fonts.Face("mono", 24), cx+colW/2+10, cy+38, fmt.Sprintf("%4d MHz", core.CurMHz), colWhite)
		fb.DrawTextRight(img, r.fonts.Face("bold", 24), cx+colW-18, cy+38, fmt.Sprintf("%.1f°C", core.TempC), tempColor(core.TempC, 65, 85))

		fb.DrawText(img, r.fonts.Face("mono", 20), cx+18, cy+74, "LOAD", colDim)
		fb.DrawTextRight(img, r.fonts.Face("bold", 24), cx+colW-18, cy+74, fmt.Sprintf("%.0f%%", core.UsagePct), pctColor(core.UsagePct, false))
		fb.DrawProgressBar(img, cx+18, cy+88, colW-36, 16, core.UsagePct, colBarBG, pctColor(core.UsagePct, false))
	}
	y += ch + 26

	// Card 2: Full Device Thermals (All Sensors)
	th := 824
	fb.FillRoundRect(img, x, y, w, th, 24, colCard)
	fb.StrokeRoundRect(img, x, y, w, th, 24, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 28), x+34, y+48, "FULL DEVICE THERMALS", colCyan)
	fb.DrawTextRight(img, r.fonts.Face("bold", 28), x+w-34, y+48, fmt.Sprintf("PEAK %.1f°C", s.CPUMaxC), tempColor(s.CPUMaxC, 65, 85))

	// Primary 8 sensors as 4x2 bar matrix
	primaryCount := 8
	if len(s.Thermals) < primaryCount {
		primaryCount = len(s.Thermals)
	}
	for i := 0; i < primaryCount; i++ {
		tz := s.Thermals[i]
		cx := leftX
		if i%2 == 1 {
			cx = rightX
		}
		ry := y + 82 + (i/2)*96
		barPct := tz.TempC
		if tz.Key == "qcom-battery" {
			barPct = tz.TempC * 2.0
		}
		r.drawCompactBar(img, cx, ry, colW, tz.Label, fmt.Sprintf("%.1f°C", tz.TempC), barPct, tempColor(tz.TempC, tz.WarnC, tz.CritC))
	}

	// Secondary SoC subsystem sensors grid
	subY := y + 480
	fb.FillRect(img, x+34, subY, w-68, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 22), x+34, subY+34, "SOC & SUBSYSTEM SENSORS", colDim)

	if len(s.Thermals) > primaryCount {
		subs := s.Thermals[primaryCount:]
		for i, tz := range subs {
			if i >= 8 {
				break
			}
			cx := leftX
			if i%2 == 1 {
				cx = rightX
			}
			py := subY + 52 + (i/2)*70
			fb.FillRoundRect(img, cx, py, colW, 56, 12, color.RGBA{18, 27, 44, 255})
			fb.StrokeRoundRect(img, cx, py, colW, 56, 12, 1, colBorder)
			fb.DrawText(img, r.fonts.Face("mono", 22), cx+18, py+36, truncate(tz.Label, 18), colWhite)
			fb.DrawTextRight(img, r.fonts.Face("bold", 24), cx+colW-18, py+36, fmt.Sprintf("%.1f°C", tz.TempC), tempColor(tz.TempC, tz.WarnC, tz.CritC))
		}
	}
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

	// Card 1: Hardware & Kernel Stability
	sh := 560
	fb.FillRoundRect(img, x, y, w, sh, 24, colCard)
	fb.StrokeRoundRect(img, x, y, w, sh, 24, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 30), x+34, y+54, "HARDWARE & KERNEL STABILITY", colCyan)

	ufsCol := colGreen
	if s.UFSControl != "on" {
		ufsCol = colRed
	}
	fb.DrawText(img, r.fonts.Face("mono", 26), x+34, y+118,
		fmt.Sprintf("UFS RPM Control : %s (rpm_lvl=%s)", s.UFSControl, s.UFSRpmLvl), ufsCol)
	fb.DrawText(img, r.fonts.Face("mono", 26), x+34, y+168,
		fmt.Sprintf("UFS Boot Errors : %d  (0 delta = healthy)", s.UFSErrCnt), colWhite)

	idleCol := colGreen
	idleStr := fmt.Sprintf("%d/%d disabled (RCU safe)", s.CPUIdleState1Off, s.CPUIdleCoreTotal)
	if s.CPUIdleCoreTotal == 0 || s.CPUIdleState1Off < s.CPUIdleCoreTotal {
		idleCol = colYellow
		idleStr = fmt.Sprintf("%d/%d disabled (WARN)", s.CPUIdleState1Off, s.CPUIdleCoreTotal)
	}
	fb.DrawText(img, r.fonts.Face("mono", 26), x+34, y+224,
		"CPUidle state1  : "+idleStr, idleCol)

	fb.DrawText(img, r.fonts.Face("mono", 26), x+34, y+280,
		fmt.Sprintf("Wi-Fi Link      : %s  |  %s  |  %s", s.WifiFreq, s.WifiRate, s.WifiRSSI), colCyan)
	wcCol := colGreen
	if s.WifiCrash > 0 {
		wcCol = colRed
	}
	fb.DrawText(img, r.fonts.Face("mono", 26), x+34, y+330,
		fmt.Sprintf("ath10k Crashes  : %d  (novht patch active)", s.WifiCrash), wcCol)

	ethText := "down"
	ethCol := colDim
	if s.EthIP != "" && s.EthIP != "down" {
		ethText = fmt.Sprintf("%s (%s)", s.EthIP, s.EthIface)
		ethCol = colGreen
	}
	fb.DrawText(img, r.fonts.Face("mono", 26), x+34, y+386,
		"Ethernet LAN    : "+ethText, ethCol)
	fb.DrawText(img, r.fonts.Face("mono", 26), x+34, y+442,
		fmt.Sprintf("Thermal Peak    : CPU %.1f°C | GPU %.1f°C | Bat %.1f°C", s.CPUMaxC, s.GPUC, s.BatTempC), colYellow)
	fb.DrawText(img, r.fonts.Face("mono", 24), x+34, y+502,
		fmt.Sprintf("Kernel          : %s", s.Kernel), colDim)
	y += sh + 28

	// Card 2: Web Console QR Code
	qh := 600
	fb.FillRoundRect(img, x, y, w, qh, 24, colCard)
	fb.StrokeRoundRect(img, x, y, w, qh, 24, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 30), x+34, y+54, "SCAN FOR WEB CONSOLE", colCyan)

	webURL := fmt.Sprintf("http://%s%s", s.WifiIP, webPort)
	fb.DrawQRCode(img, x+46, y+110, 430, webURL)
	fb.DrawText(img, r.fonts.Face("bold", 30), x+510, y+175, "Embedded Web UI", colWhite)
	fb.DrawText(img, r.fonts.Face("mono", 26), x+510, y+230, webURL, colGreen)
	fb.DrawText(img, r.fonts.Face("mono", 22), x+510, y+295, "Live 8-core & thermals", colDim)
	fb.DrawText(img, r.fonts.Face("mono", 22), x+510, y+335, "Remote screen & status", colDim)
	fb.DrawText(img, r.fonts.Face("mono", 22), x+510, y+375, "Webhook Notify API:", colDim)
	fb.DrawText(img, r.fonts.Face("mono", 22), x+510, y+415, "POST /api/notify", colYellow)
}

func (r *Renderer) drawActions(img *image.RGBA, y int, st State) {
	const x, w = 40, 1000
	ah := 1480
	fb.FillRoundRect(img, x, y, w, ah, 24, colCard)
	fb.StrokeRoundRect(img, x, y, w, ah, 24, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 34), x+34, y+60, "QUICK ACTIONS (PHYSICAL KEYS)", colCyan)
	fb.DrawText(img, r.fonts.Face("mono", 24), x+34, y+104, "Use VOL+ / VOL- to select, press POWER to execute.", colDim)

	iy := y + 148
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
		fb.FillRoundRect(img, x+34, iy, w-68, 114, 18, bg)
		fb.StrokeRoundRect(img, x+34, iy, w-68, 114, 18, 3, border)
		prefix := "   "
		if selected {
			prefix = ">  "
		}
		fb.DrawText(img, r.fonts.Face("bold", 32), x+64, iy+68, prefix+act.Label, txt)
		iy += 134
	}

	if time.Now().Before(st.RebootConfirm) {
		fb.FillRoundRect(img, x+34, y+1270, w-68, 130, 18, color.RGBA{90, 16, 26, 255})
		fb.StrokeRoundRect(img, x+34, y+1270, w-68, 130, 18, 3, colRed)
		fb.DrawTextCenter(img, r.fonts.Face("bold", 34), x+w/2, y+1348, "!! PRESS POWER AGAIN TO CONFIRM REBOOT !!", colWhite)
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

func (r *Renderer) drawCompactBar(img *image.RGBA, x, y, w int, label, valText string, pct float64, fg color.RGBA) {
	fb.DrawText(img, r.fonts.Face("bold", 22), x, y+24, truncate(label, 18), colWhite)
	fb.DrawTextRight(img, r.fonts.Face("bold", 24), x+w, y+24, valText, fg)
	fb.DrawProgressBar(img, x, y+38, w, 20, pct, colBarBG, fg)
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
