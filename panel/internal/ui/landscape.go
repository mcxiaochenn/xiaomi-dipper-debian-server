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

// renderLandscape renders a 2248x1080 widescreen desk-ornament dashboard.
func (r *Renderer) renderLandscape(s metrics.Snapshot, st State) *image.RGBA {
	img := r.landCanvas
	fb.Clear(img, colBG)

	const safeW = 1980
	x := r.padX
	y := 24

	y = r.drawLandHeader(img, x, y, safeW, s, st)

	switch st.Page {
	case 0:
		r.drawLandOverview(img, x, y, safeW, s)
	case 1:
		r.drawLandThermalCores(img, x, y, safeW, s)
	case 2:
		r.drawLandDockerTop(img, x, y, safeW, s)
	case 3:
		r.drawLandHardwareQR(img, x, y, safeW, s, st.WebPort)
	case 4:
		r.drawLandActions(img, x, y, safeW, st)
	}

	// Footer hint bar
	hint := "PWR: Sleep  |  VOL+/-: Page  |  Hold V+: Bright  |  Hold V-: Always-ON"
	if st.Page == PageActions {
		hint = "VOL+/-: Select  |  PWR: Execute  |  Hold V+: Bright  |  Hold V-: Always-ON"
	}
	fb.DrawTextCenter(img, r.fonts.Face("mono", 22), x+safeW/2, 1054, hint, colDim)

	// Toast pill
	if st.Toast != "" && time.Now().Before(st.ToastUntil) {
		tw := 860
		tx := x + (safeW-tw)/2
		fb.FillRoundRect(img, tx, 956, tw, 62, 16, color.RGBA{20, 45, 60, 255})
		fb.StrokeRoundRect(img, tx, 956, tw, 62, 16, 2, colCyan)
		fb.DrawTextCenter(img, r.fonts.Face("bold", 28), x+safeW/2, 996, st.Toast, colWhite)
	}

	// Webhook notification overlay
	if st.Notify != nil && time.Now().Before(st.Notify.ExpiresAt) {
		r.drawLandNotifyOverlay(img, st.Notify)
	}

	return img
}

func (r *Renderer) drawLandHeader(img *image.RGBA, x, y, w int, s metrics.Snapshot, st State) int {
	const h = 114
	fb.FillRoundRect(img, x, y, w, h, 22, colCard)
	fb.StrokeRoundRect(img, x, y, w, h, 22, 2, colBorder)

	// Left: big clock + host/date meta
	fb.DrawText(img, r.fonts.Face("bold", 64), x+28, y+72, s.Timestamp.Format("15:04:05"), colCyan)
	fb.DrawText(img, r.fonts.Face("mono", 22), x+30, y+100,
		fmt.Sprintf("%s  |  %s  |  UP %s", s.Timestamp.Format("2006-01-02"), s.Hostname, fmtUptime(s.UptimeSec)), colDim)

	// Center: 6 Health pills
	keys := []string{"UFS", "CHG", "THM", "SSH", "DKR", "TS"}
	pillW := 130
	gap := 10
	px := x + 650
	py := y + 34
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
		fb.DrawTextCenter(img, r.fonts.Face("bold", 20), px+pillW/2, py+30, lbl, fg)
		px += pillW + gap
	}

	// Right: Page + Mode + Brightness
	modeStr := "AUTO 30s"
	modeCol := colDim
	if st.AlwaysOn {
		modeStr = "ALWAYS ON"
		modeCol = colMagenta
	}
	fb.DrawTextRight(img, r.fonts.Face("bold", 32), x+w-28, y+44, fmt.Sprintf("PAGE %d/%d", st.Page+1, TotalPages), colWhite)
	fb.DrawTextRight(img, r.fonts.Face("bold", 22), x+w-28, y+74, modeStr, modeCol)
	fb.DrawTextRight(img, r.fonts.Face("mono", 20), x+w-28, y+100, "BL:"+st.BrightnessTag+"  LANDSCAPE", colDim)

	return y + h + 18
}

func (r *Renderer) drawLandOverview(img *image.RGBA, x, y, w int, s metrics.Snapshot) {
	const leftW = 1120
	const gap = 24
	rightX := x + leftW + gap
	rightW := w - leftW - gap

	// Left Top Card: 60s Live CPU & Thermal Chart (h=560)
	ch := 560
	fb.FillRoundRect(img, x, y, leftW, ch, 22, colCard)
	fb.StrokeRoundRect(img, x, y, leftW, ch, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 28), x+30, y+46, "COMPUTE & THERMAL (60s LIVE)", colCyan)
	fb.DrawTextRight(img, r.fonts.Face("bold", 26), x+leftW-30, y+46, s.ThermalTier, tierColor(s.ThermalTier))

	fb.DrawText(img, r.fonts.Face("bold", 60), x+30, y+124, fmt.Sprintf("%.0f%%", s.CPUPct), pctColor(s.CPUPct, false))
	fb.DrawText(img, r.fonts.Face("mono", 24), x+180, y+118, "CPU", colDim)
	fb.DrawText(img, r.fonts.Face("bold", 60), x+300, y+124, fmt.Sprintf("%.1f°C", s.CPUMaxC), tempColor(s.CPUMaxC, 65, 85))
	fb.DrawText(img, r.fonts.Face("mono", 24), x+525, y+118, "MAX", colDim)
	fb.DrawTextRight(img, r.fonts.Face("mono", 24), x+leftW-30, y+100,
		fmt.Sprintf("S:%d/%d  G:%d/%d MHz", s.SilverCurMHz, s.SilverCapMHz, s.GoldCurMHz, s.GoldCapMHz), colWhite)
	fb.DrawTextRight(img, r.fonts.Face("mono", 22), x+leftW-30, y+132, "Load: "+s.LoadAvg, colDim)

	fb.DrawChart(img, x+30, y+166, leftW-60, 330,
		[][]float64{s.CPUHistory, s.TempHistory},
		[]color.RGBA{colCyan, colYellow},
		100.0,
	)
	fb.DrawText(img, r.fonts.Face("mono", 20), x+30, y+532, "--- CPU % (0-100)", colCyan)
	fb.DrawText(img, r.fonts.Face("mono", 20), x+280, y+532, "--- CPU Temp °C (0-100)", colYellow)
	fb.DrawTextRight(img, r.fonts.Face("mono", 20), x+leftW-30, y+532, "GPU "+fmt.Sprintf("%.1f°C", s.GPUC)+"  |  60s window", colDim)

	// Left Bottom Card: Power & Charge Guard (h=272)
	py := y + ch + 24
	ph := 272
	fb.FillRoundRect(img, x, py, leftW, ph, 22, colCard)
	fb.StrokeRoundRect(img, x, py, leftW, ph, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 28), x+30, py+46, "POWER & CHARGE GUARD", colCyan)
	chgCol := colCyan
	if s.ChgMode == "auto" {
		chgCol = colGreen
	}
	fb.DrawTextRight(img, r.fonts.Face("bold", 26), x+leftW-30, py+46, s.ChgMode+" [60-80%]", chgCol)

	r.drawLabeledBar(img, x+30, py+84, leftW-60, "BATTERY",
		fmt.Sprintf("%d%% (%s)  %.1f°C", s.BatPct, s.BatStatus, s.BatTempC),
		float64(s.BatPct), pctColor(float64(s.BatPct), true))

	pCol := colWhite
	if s.PowerWatts > 0 {
		pCol = colGreen
	}
	fb.DrawText(img, r.fonts.Face("bold", 42), x+30, py+230, fmt.Sprintf("%+.2f W", s.PowerWatts), pCol)
	fb.DrawText(img, r.fonts.Face("mono", 26), x+260, py+228,
		fmt.Sprintf("%+d mA   |   %.3f V   |   Type-C: %s   |   PMIC: %.1f°C", s.BatCurrMA, s.BatVoltV, s.TypeCRole, s.PMICC), colDim)

	// Right Top Card: Memory, 8G ZRAM & Disk (h=416)
	mh := 416
	fb.FillRoundRect(img, rightX, y, rightW, mh, 22, colCard)
	fb.StrokeRoundRect(img, rightX, y, rightW, mh, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 28), rightX+30, y+46, "MEMORY, ZRAM & STORAGE", colCyan)

	r.drawLabeledBar(img, rightX+30, y+92, rightW-60, "RAM",
		fmt.Sprintf("%d / %d MiB (%.0f%%)", s.MemUsedMB, s.MemTotalMB, s.MemPct),
		s.MemPct, pctColor(s.MemPct, false))
	r.drawLabeledBar(img, rightX+30, y+196, rightW-60, "8G ZRAM",
		fmt.Sprintf("%d MiB / %.1f GiB (%.0f%%)", s.ZramUsedMB, float64(s.ZramTotMB)/1024.0, s.ZramPct),
		s.ZramPct, colMagenta)
	r.drawLabeledBar(img, rightX+30, y+300, rightW-60, "DISK /",
		fmt.Sprintf("%.1f / %.1f GiB (%.0f%%)", s.DiskUsedGB, s.DiskTotGB, s.DiskPct),
		s.DiskPct, pctColor(s.DiskPct, false))

	// Right Bottom Card: Network & Docker (h=416)
	ny := y + mh + 24
	nh := 416
	fb.FillRoundRect(img, rightX, ny, rightW, nh, 22, colCard)
	fb.StrokeRoundRect(img, rightX, ny, rightW, nh, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 28), rightX+30, ny+46, "NETWORK & CONTAINERS", colCyan)
	fb.DrawTextRight(img, r.fonts.Face("bold", 26), rightX+rightW-30, ny+46,
		fmt.Sprintf("Docker: %d / %d", s.DockerRun, s.DockerTotal), colGreen)

	fb.DrawText(img, r.fonts.Face("mono", 26), rightX+30, ny+108,
		fmt.Sprintf("Wi-Fi : %s (%s)", s.WifiIP, s.WifiRSSI), colWhite)
	fb.DrawText(img, r.fonts.Face("bold", 38), rightX+30, ny+176,
		fmt.Sprintf("RX %s/s", fmtBytes(s.NetRxBps)), colGreen)
	fb.DrawText(img, r.fonts.Face("bold", 38), rightX+420, ny+176,
		fmt.Sprintf("TX %s/s", fmtBytes(s.NetTxBps)), colCyan)
	fb.DrawText(img, r.fonts.Face("mono", 24), rightX+30, ny+232,
		fmt.Sprintf("Total : RX %s  |  TX %s", fmtBytes(float64(s.NetRxTot)), fmtBytes(float64(s.NetTxTot))), colDim)
	altNet := "USB: " + s.USBIP
	if s.EthIP != "" && s.EthIP != "down" {
		altNet = "LAN: " + s.EthIP
	}
	fb.DrawText(img, r.fonts.Face("mono", 24), rightX+30, ny+282,
		fmt.Sprintf("TS: %-15s  %s", s.TSIP, altNet), colDim)
	fb.DrawText(img, r.fonts.Face("mono", 24), rightX+30, ny+334,
		fmt.Sprintf("SSH: ssh %s@%s", s.SSHUser, s.WifiIP), colWhite)
	fb.DrawText(img, r.fonts.Face("mono", 22), rightX+30, ny+382,
		fmt.Sprintf("UFS Err: %d  |  Wi-Fi Crash: %d  |  Idle: %d/%d", s.UFSErrCnt, s.WifiCrash, s.CPUIdleState1Off, s.CPUIdleCoreTotal), colDim)
}

func (r *Renderer) drawLandThermalCores(img *image.RGBA, x, y, w int, s metrics.Snapshot) {
	const gap = 24
	const h = 856
	halfW := (w - gap) / 2
	rightX := x + halfW + gap

	// Left Card: 8-Core CPU Matrix
	fb.FillRoundRect(img, x, y, halfW, h, 22, colCard)
	fb.StrokeRoundRect(img, x, y, halfW, h, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 28), x+28, y+46, "CPU CORES · FREQ, LOAD & TEMP", colCyan)
	fb.DrawTextRight(img, r.fonts.Face("bold", 26), x+halfW-28, y+46, s.ThermalTier, tierColor(s.ThermalTier))

	colW := (halfW - 56 - 20) / 2
	cLeft := x + 28
	cRight := cLeft + colW + 20

	silverCapCol := colDim
	if s.SilverCapMHz > 0 && s.SilverCapMHz < 1700 {
		silverCapCol = colYellow
	}
	goldCapCol := colDim
	if s.GoldCapMHz > 0 && s.GoldCapMHz < 2600 {
		goldCapCol = colYellow
	}
	fb.DrawText(img, r.fonts.Face("bold", 22), cLeft, y+92, "SILVER 0-3 (LITTLE)", colCyan)
	fb.DrawTextRight(img, r.fonts.Face("mono", 20), cLeft+colW, y+92, fmt.Sprintf("CAP %dM", s.SilverCapMHz), silverCapCol)
	fb.DrawText(img, r.fonts.Face("bold", 22), cRight, y+92, "GOLD 4-7 (BIG)", colMagenta)
	fb.DrawTextRight(img, r.fonts.Face("mono", 20), cRight+colW, y+92, fmt.Sprintf("CAP %dM", s.GoldCapMHz), goldCapCol)

	for _, core := range s.Cores {
		if core.ID < 0 || core.ID >= 8 {
			continue
		}
		cx := cLeft
		row := core.ID
		accent := colCyan
		if core.ID >= 4 {
			cx = cRight
			row = core.ID - 4
			accent = colMagenta
		}
		cy := y + 116 + row*180
		fb.FillRoundRect(img, cx, cy, colW, 162, 16, color.RGBA{18, 27, 44, 255})
		fb.StrokeRoundRect(img, cx, cy, colW, 162, 16, 2, colBorder)

		fb.DrawText(img, r.fonts.Face("bold", 30), cx+18, cy+44, fmt.Sprintf("CPU%d", core.ID), accent)
		fb.DrawTextRight(img, r.fonts.Face("bold", 30), cx+colW-18, cy+44, fmt.Sprintf("%.1f°C", core.TempC), tempColor(core.TempC, 65, 85))

		fb.DrawText(img, r.fonts.Face("mono", 24), cx+18, cy+96, fmt.Sprintf("%4d / %d MHz", core.CurMHz, core.MaxMHz), colWhite)
		fb.DrawTextRight(img, r.fonts.Face("bold", 28), cx+colW-18, cy+96, fmt.Sprintf("%.0f%%", core.UsagePct), pctColor(core.UsagePct, false))

		fb.DrawProgressBar(img, cx+18, cy+122, colW-36, 20, core.UsagePct, colBarBG, pctColor(core.UsagePct, false))
	}

	// Right Card: Full Device Thermals
	fb.FillRoundRect(img, rightX, y, halfW, h, 22, colCard)
	fb.StrokeRoundRect(img, rightX, y, halfW, h, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 28), rightX+28, y+46, "FULL DEVICE THERMALS", colCyan)
	fb.DrawTextRight(img, r.fonts.Face("bold", 28), rightX+halfW-28, y+46, fmt.Sprintf("PEAK %.1f°C", s.CPUMaxC), tempColor(s.CPUMaxC, 65, 85))

	tLeft := rightX + 28
	tRight := tLeft + colW + 20

	primaryCount := 8
	if len(s.Thermals) < primaryCount {
		primaryCount = len(s.Thermals)
	}
	for i := 0; i < primaryCount; i++ {
		tz := s.Thermals[i]
		cx := tLeft
		if i%2 == 1 {
			cx = tRight
		}
		ry := y + 86 + (i/2)*102
		barPct := tz.TempC
		if tz.Key == "qcom-battery" {
			barPct = tz.TempC * 2.0
		}
		r.drawCompactBar(img, cx, ry, colW, tz.Label, fmt.Sprintf("%.1f°C", tz.TempC), barPct, tempColor(tz.TempC, tz.WarnC, tz.CritC))
	}

	subY := y + 510
	fb.FillRect(img, rightX+28, subY, halfW-56, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 22), rightX+28, subY+34, "SOC & SUBSYSTEM SENSORS", colDim)

	if len(s.Thermals) > primaryCount {
		subs := s.Thermals[primaryCount:]
		for i, tz := range subs {
			if i >= 8 {
				break
			}
			cx := tLeft
			if i%2 == 1 {
				cx = tRight
			}
			py := subY + 52 + (i/2)*72
			fb.FillRoundRect(img, cx, py, colW, 58, 12, color.RGBA{18, 27, 44, 255})
			fb.StrokeRoundRect(img, cx, py, colW, 58, 12, 1, colBorder)
			fb.DrawText(img, r.fonts.Face("mono", 22), cx+16, py+37, truncate(tz.Label, 17), colWhite)
			fb.DrawTextRight(img, r.fonts.Face("bold", 24), cx+colW-16, py+37, fmt.Sprintf("%.1f°C", tz.TempC), tempColor(tz.TempC, tz.WarnC, tz.CritC))
		}
	}
}

func (r *Renderer) drawLandDockerTop(img *image.RGBA, x, y, w int, s metrics.Snapshot) {
	const gap = 24
	const h = 856
	halfW := (w - gap) / 2
	rightX := x + halfW + gap

	// Left: Docker Containers
	fb.FillRoundRect(img, x, y, halfW, h, 22, colCard)
	fb.StrokeRoundRect(img, x, y, halfW, h, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 28), x+28, y+48, "DOCKER CONTAINERS", colCyan)
	fb.DrawTextRight(img, r.fonts.Face("bold", 26), x+halfW-28, y+48,
		fmt.Sprintf("%d Running / %d Total", s.DockerRun, s.DockerTotal), colGreen)

	cy := y + 104
	if !s.DockerOK {
		fb.DrawText(img, r.fonts.Face("mono", 26), x+28, cy+40, "Docker socket unreachable", colRed)
	} else if len(s.Containers) == 0 {
		fb.DrawText(img, r.fonts.Face("mono", 26), x+28, cy+40, "No containers created yet.", colDim)
	} else {
		for i, ct := range s.Containers {
			if i >= 9 {
				break
			}
			dotCol := colGreen
			if ct.State != "running" {
				dotCol = colRed
			}
			fb.FillRoundRect(img, x+28, cy, halfW-56, 68, 14, color.RGBA{18, 27, 44, 255})
			fb.FillRoundRect(img, x+46, cy+23, 22, 22, 11, dotCol)
			fb.DrawText(img, r.fonts.Face("bold", 26), x+84, cy+43, truncate(ct.Name, 22), colWhite)
			fb.DrawTextRight(img, r.fonts.Face("mono", 22), x+halfW-46, cy+43, truncate(ct.Status, 24), colDim)
			cy += 80
		}
	}

	// Right: Top 8 Processes
	fb.FillRoundRect(img, rightX, y, halfW, h, 22, colCard)
	fb.StrokeRoundRect(img, rightX, y, halfW, h, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 28), rightX+28, y+48, "TOP PROCESSES (NATIVE /proc)", colCyan)

	py := y + 106
	fb.DrawText(img, r.fonts.Face("mono", 24), rightX+28, py, "PID", colDim)
	fb.DrawText(img, r.fonts.Face("mono", 24), rightX+170, py, "CPU%", colDim)
	fb.DrawText(img, r.fonts.Face("mono", 24), rightX+310, py, "MEM%", colDim)
	fb.DrawText(img, r.fonts.Face("mono", 24), rightX+450, py, "COMMAND", colDim)
	fb.FillRect(img, rightX+28, py+16, halfW-56, 2, colBorder)
	py += 68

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
		fb.DrawText(img, r.fonts.Face("mono", 26), rightX+28, py, fmt.Sprintf("%d", p.PID), colDim)
		fb.DrawText(img, r.fonts.Face("bold", 26), rightX+170, py, fmt.Sprintf("%5.1f", p.CPUPct), cc)
		fb.DrawText(img, r.fonts.Face("mono", 26), rightX+310, py, fmt.Sprintf("%5.1f", p.MemPct), colCyan)
		fb.DrawText(img, r.fonts.Face("mono", 26), rightX+450, py, truncate(p.Comm, 22), colWhite)
		py += 82
	}
}

func (r *Renderer) drawLandHardwareQR(img *image.RGBA, x, y, w int, s metrics.Snapshot, webPort string) {
	const leftW = 1120
	const gap = 24
	const h = 856
	rightX := x + leftW + gap
	rightW := w - leftW - gap

	// Left: Hardware & Kernel Stability
	fb.FillRoundRect(img, x, y, leftW, h, 22, colCard)
	fb.StrokeRoundRect(img, x, y, leftW, h, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 30), x+34, y+56, "HARDWARE & KERNEL STABILITY", colCyan)

	ufsCol := colGreen
	if s.UFSControl != "on" {
		ufsCol = colRed
	}
	fb.DrawText(img, r.fonts.Face("mono", 28), x+34, y+140,
		fmt.Sprintf("UFS RPM Control : %s (rpm_lvl=%s)", s.UFSControl, s.UFSRpmLvl), ufsCol)
	fb.DrawText(img, r.fonts.Face("mono", 28), x+34, y+212,
		fmt.Sprintf("UFS Boot Errors : %d  (0 delta = healthy)", s.UFSErrCnt), colWhite)

	idleCol := colGreen
	idleStr := fmt.Sprintf("%d/%d disabled (RCU safe)", s.CPUIdleState1Off, s.CPUIdleCoreTotal)
	if s.CPUIdleCoreTotal == 0 || s.CPUIdleState1Off < s.CPUIdleCoreTotal {
		idleCol = colYellow
		idleStr = fmt.Sprintf("%d/%d disabled (WARN)", s.CPUIdleState1Off, s.CPUIdleCoreTotal)
	}
	fb.DrawText(img, r.fonts.Face("mono", 28), x+34, y+284, "CPUidle state1  : "+idleStr, idleCol)

	fb.DrawText(img, r.fonts.Face("mono", 28), x+34, y+366,
		fmt.Sprintf("Wi-Fi Link      : %s  |  %s  |  %s", s.WifiFreq, s.WifiRate, s.WifiRSSI), colCyan)
	wcCol := colGreen
	if s.WifiCrash > 0 {
		wcCol = colRed
	}
	fb.DrawText(img, r.fonts.Face("mono", 28), x+34, y+438,
		fmt.Sprintf("ath10k Crashes  : %d  (novht patch active)", s.WifiCrash), wcCol)

	ethText := "down"
	ethCol := colDim
	if s.EthIP != "" && s.EthIP != "down" {
		ethText = fmt.Sprintf("%s (%s)", s.EthIP, s.EthIface)
		ethCol = colGreen
	}
	fb.DrawText(img, r.fonts.Face("mono", 28), x+34, y+520, "Ethernet LAN    : "+ethText, ethCol)
	fb.DrawText(img, r.fonts.Face("mono", 28), x+34, y+602,
		fmt.Sprintf("Thermal Peak    : CPU %.1f°C | GPU %.1f°C | Bat %.1f°C", s.CPUMaxC, s.GPUC, s.BatTempC), colYellow)
	fb.DrawText(img, r.fonts.Face("mono", 26), x+34, y+690, "Kernel          : "+s.Kernel, colDim)
	fb.DrawText(img, r.fonts.Face("mono", 24), x+34, y+760,
		fmt.Sprintf("Debian %s  |  Host: %s  |  Uptime: %s", s.DebianVer, s.Hostname, fmtUptime(s.UptimeSec)), colDim)

	// Right: Web Console QR
	fb.FillRoundRect(img, rightX, y, rightW, h, 22, colCard)
	fb.StrokeRoundRect(img, rightX, y, rightW, h, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 30), rightX+34, y+56, "SCAN FOR WEB CONSOLE", colCyan)

	webURL := fmt.Sprintf("http://%s%s", s.WifiIP, webPort)
	qrSize := 440
	fb.DrawQRCode(img, rightX+(rightW-qrSize)/2, y+104, qrSize, webURL)
	fb.DrawTextCenter(img, r.fonts.Face("bold", 30), rightX+rightW/2, y+612, "Embedded Web UI", colWhite)
	fb.DrawTextCenter(img, r.fonts.Face("mono", 28), rightX+rightW/2, y+664, webURL, colGreen)
	fb.DrawTextCenter(img, r.fonts.Face("mono", 22), rightX+rightW/2, y+724, "Live 8-core, thermals & screen status", colDim)
	fb.DrawTextCenter(img, r.fonts.Face("mono", 22), rightX+rightW/2, y+766, "Webhook: POST /api/notify", colYellow)
}

func (r *Renderer) drawLandActions(img *image.RGBA, x, y, w int, st State) {
	const h = 856
	fb.FillRoundRect(img, x, y, w, h, 22, colCard)
	fb.StrokeRoundRect(img, x, y, w, h, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("bold", 32), x+34, y+56, "QUICK ACTIONS (PHYSICAL KEYS)", colCyan)
	fb.DrawText(img, r.fonts.Face("mono", 24), x+34, y+98, "Use VOL+ / VOL- to select, press POWER to execute.", colDim)

	colW := (w - 68 - 28) / 2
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
		col := i % 2
		row := i / 2
		bx := x + 34 + col*(colW+28)
		by := y + 136 + row*148
		fb.FillRoundRect(img, bx, by, colW, 124, 18, bg)
		fb.StrokeRoundRect(img, bx, by, colW, 124, 18, 3, border)
		prefix := "   "
		if selected {
			prefix = ">  "
		}
		fb.DrawText(img, r.fonts.Face("bold", 30), bx+28, by+74, prefix+act.Label, txt)
	}

	if time.Now().Before(st.RebootConfirm) {
		fb.FillRoundRect(img, x+34, y+736, w-68, 92, 16, color.RGBA{90, 16, 26, 255})
		fb.StrokeRoundRect(img, x+34, y+736, w-68, 92, 16, 3, colRed)
		fb.DrawTextCenter(img, r.fonts.Face("bold", 32), x+w/2, y+794, "!! PRESS POWER AGAIN TO CONFIRM REBOOT !!", colWhite)
	}
}

func (r *Renderer) drawLandNotifyOverlay(img *image.RGBA, n *Notification) {
	wAll := img.Bounds().Dx()
	hAll := img.Bounds().Dy()
	fb.FillRect(img, 0, 0, wAll, hAll, color.RGBA{0, 0, 0, 195})
	border := colCyan
	switch strings.ToLower(n.Level) {
	case "warn", "warning":
		border = colYellow
	case "alert", "error", "crit":
		border = colRed
	}
	const w, h = 1120, 620
	x := (wAll - w) / 2
	y := (hAll - h) / 2
	fb.FillRoundRect(img, x, y, w, h, 32, color.RGBA{14, 22, 36, 255})
	fb.StrokeRoundRect(img, x, y, w, h, 32, 4, border)

	rem := int(time.Until(n.ExpiresAt).Seconds()) + 1
	fb.DrawText(img, r.fonts.Face("bold", 28), x+44, y+68, "NOTIFICATION", border)
	fb.DrawTextRight(img, r.fonts.Face("mono", 26), x+w-44, y+68, fmt.Sprintf("%ds", rem), colDim)
	fb.FillRect(img, x+44, y+92, w-88, 2, colBorder)

	fb.DrawText(img, r.fonts.Face("cjk", 44), x+44, y+175, truncate(n.Title, 32), colWhite)

	lines := wrapRunes(n.Body, 30)
	by := y + 255
	for i, l := range lines {
		if i >= 5 {
			break
		}
		fb.DrawText(img, r.fonts.Face("cjk", 34), x+44, by, l, colDim)
		by += 54
	}

	fb.DrawTextCenter(img, r.fonts.Face("mono", 24), x+w/2, y+h-44, "Press any physical key to dismiss", colDim)
}
