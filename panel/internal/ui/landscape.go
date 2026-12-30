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

var zhWeekdays = [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}

func fmtDateZH(t time.Time) string {
	return fmt.Sprintf("%d年%02d月%02d日 %s", t.Year(), int(t.Month()), t.Day(), zhWeekdays[t.Weekday()])
}

func fmtBrightZH(tag string) string {
	switch tag {
	case "LOW":
		return "低"
	case "HIGH":
		return "高"
	default:
		return "中"
	}
}

func fmtChgZH(mode string) string {
	switch mode {
	case "auto":
		return "充电中"
	case "inhibit-charge":
		return "停充保护"
	default:
		return mode
	}
}

func thermalLabelZH(key, fallback string) string {
	switch key {
	case "cluster0-thermal":
		return "小核集群 (Silver)"
	case "cluster1-thermal":
		return "大核集群 (Gold)"
	case "gpu-top-thermal":
		return "GPU 顶部 (Adreno)"
	case "gpu-bottom-thermal":
		return "GPU 底部"
	case "qcom-battery":
		return "电池温度"
	case "pm8998-thermal":
		return "PM8998 主电源"
	case "mem-thermal":
		return "LPDDR4X 内存"
	case "wlan-thermal":
		return "Wi-Fi 射频"
	case "aoss0-thermal":
		return "AOSS 0 子系统"
	case "aoss1-thermal":
		return "AOSS 1 子系统"
	case "modem-thermal":
		return "基带 Modem"
	case "q6-modem-thermal":
		return "Q6 基带"
	case "q6-hvx-thermal":
		return "Q6 HVX 协处理"
	case "camera-thermal":
		return "相机 ISP"
	case "video-thermal":
		return "视频编解码"
	default:
		return fallback
	}
}

func actionLabelZH(code, fallback string) string {
	switch code {
	case "back":
		return "返回主仪表 (第1页)"
	case "rotate":
		return "旋转屏幕 (竖屏 / 横屏)"
	case "blank":
		return "立即关闭屏幕"
	case "wifi":
		return "重新连接 Wi-Fi (wlan0)"
	case "ssh":
		return "重启 SSH 服务"
	case "chg":
		return "切换充电模式 (auto/停充)"
	case "thermal":
		return "重启温控守护服务"
	case "reboot":
		return "安全重启服务器 [连按两次电源]"
	default:
		return fallback
	}
}

// renderLandscape renders a 2248x1080 widescreen desk-ornament dashboard with large clock, date and Chinese labels.
func (r *Renderer) renderLandscape(s metrics.Snapshot, st State) *image.RGBA {
	img := r.landCanvas
	fb.Clear(img, colBG)

	const safeW = 1980
	x := r.padX
	y := 20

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
	hint := "电源键:息屏   |   音量+/-:切页   |   长按音量+:亮度   |   长按音量-:常亮"
	if st.Page == PageActions {
		hint = "音量+/-:选择菜单   |   电源键:执行   |   长按音量+:亮度   |   长按音量-:常亮"
	}
	fb.DrawTextCenter(img, r.fonts.Face("cjk", 24), x+safeW/2, 1054, hint, colDim)

	// Toast pill
	if st.Toast != "" && time.Now().Before(st.ToastUntil) {
		tw := 900
		tx := x + (safeW-tw)/2
		fb.FillRoundRect(img, tx, 954, tw, 64, 16, color.RGBA{20, 45, 60, 255})
		fb.StrokeRoundRect(img, tx, 954, tw, 64, 16, 2, colCyan)
		fb.DrawTextCenter(img, r.fonts.Face("cjk-bold", 30), x+safeW/2, 996, st.Toast, colWhite)
	}

	// Webhook notification overlay
	if st.Notify != nil && time.Now().Before(st.Notify.ExpiresAt) {
		r.drawLandNotifyOverlay(img, st.Notify)
	}

	return img
}

func (r *Renderer) drawLandHeader(img *image.RGBA, x, y, w int, s metrics.Snapshot, st State) int {
	const h = 156
	fb.FillRoundRect(img, x, y, w, h, 24, colCard)
	fb.StrokeRoundRect(img, x, y, w, h, 24, 2, colBorder)

	// Left: Extra-large desk clock
	fb.DrawText(img, r.fonts.Face("bold", 98), x+28, y+112, s.Timestamp.Format("15:04:05"), colCyan)

	// Mid-left: Large Chinese Date + Weekday & Host/Uptime
	fb.DrawText(img, r.fonts.Face("cjk-bold", 42), x+500, y+70, fmtDateZH(s.Timestamp), colWhite)
	fb.DrawText(img, r.fonts.Face("cjk", 26), x+500, y+120,
		fmt.Sprintf("%s  ·  Debian %s  ·  已运行 %s", s.Hostname, s.DebianVer, fmtUptime(s.UptimeSec)), colDim)

	// Mid-right: 6 Health pills in 2x3 compact grid
	keys := []string{"UFS", "CHG", "THM", "SSH", "DKR", "TS"}
	pillW := 130
	gapX := 10
	gapY := 14
	baseX := x + 1220
	for i, k := range keys {
		col := i % 3
		row := i / 3
		px := baseX + col*(pillW+gapX)
		py := y + 25 + row*(46+gapY)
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
	}

	// Right: Page + Mode + Brightness
	modeStr := "30秒自动息屏"
	modeCol := colDim
	if st.AlwaysOn {
		modeStr = "常亮防烧屏"
		modeCol = colMagenta
	}
	fb.DrawTextRight(img, r.fonts.Face("cjk-bold", 36), x+w-28, y+52, fmt.Sprintf("第 %d/%d 页", st.Page+1, TotalPages), colWhite)
	fb.DrawTextRight(img, r.fonts.Face("cjk-bold", 26), x+w-28, y+94, modeStr, modeCol)
	fb.DrawTextRight(img, r.fonts.Face("cjk", 24), x+w-28, y+132, "亮度:"+fmtBrightZH(st.BrightnessTag)+" · 横屏", colDim)

	return y + h + 18
}

func (r *Renderer) drawLandOverview(img *image.RGBA, x, y, w int, s metrics.Snapshot) {
	const leftW = 1130
	const gap = 24
	rightX := x + leftW + gap
	rightW := w - leftW - gap

	// Left Top Card: 60s Live CPU & Thermal Chart (h=540)
	ch := 540
	fb.FillRoundRect(img, x, y, leftW, ch, 22, colCard)
	fb.StrokeRoundRect(img, x, y, leftW, ch, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("cjk-bold", 32), x+30, y+50, "算力与温度 (60s 实时)", colCyan)
	fb.DrawTextRight(img, r.fonts.Face("bold", 28), x+leftW-30, y+50, s.ThermalTier, tierColor(s.ThermalTier))

	fb.DrawText(img, r.fonts.Face("bold", 74), x+30, y+136, fmt.Sprintf("%.0f%%", s.CPUPct), pctColor(s.CPUPct, false))
	fb.DrawText(img, r.fonts.Face("cjk", 26), x+215, y+130, "总负载", colDim)
	fb.DrawText(img, r.fonts.Face("bold", 74), x+335, y+136, fmt.Sprintf("%.1f°C", s.CPUMaxC), tempColor(s.CPUMaxC, 65, 85))
	fb.DrawText(img, r.fonts.Face("cjk", 26), x+615, y+130, "峰值", colDim)
	fb.DrawTextRight(img, r.fonts.Face("cjk", 26), x+leftW-30, y+104,
		fmt.Sprintf("小核 %d/%d  ·  大核 %d/%d MHz", s.SilverCurMHz, s.SilverCapMHz, s.GoldCurMHz, s.GoldCapMHz), colWhite)
	fb.DrawTextRight(img, r.fonts.Face("mono", 24), x+leftW-30, y+138, "Load: "+s.LoadAvg, colDim)

	fb.DrawChart(img, x+30, y+174, leftW-60, 304,
		[][]float64{s.CPUHistory, s.TempHistory},
		[]color.RGBA{colCyan, colYellow},
		100.0,
	)
	fb.DrawText(img, r.fonts.Face("cjk", 22), x+30, y+512, "--- CPU 负载 % (0-100)", colCyan)
	fb.DrawText(img, r.fonts.Face("cjk", 22), x+320, y+512, "--- CPU 峰值温度 °C (0-100)", colYellow)
	fb.DrawTextRight(img, r.fonts.Face("cjk", 22), x+leftW-30, y+512, fmt.Sprintf("GPU %.1f°C  |  60秒窗口", s.GPUC), colDim)

	// Left Bottom Card: Power & Charge Guard (h=262)
	py := y + ch + 22
	ph := 262
	fb.FillRoundRect(img, x, py, leftW, ph, 22, colCard)
	fb.StrokeRoundRect(img, x, py, leftW, ph, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("cjk-bold", 32), x+30, py+48, "电源与电池保护", colCyan)
	chgCol := colCyan
	if s.ChgMode == "auto" {
		chgCol = colGreen
	}
	fb.DrawTextRight(img, r.fonts.Face("cjk-bold", 28), x+leftW-30, py+48, fmtChgZH(s.ChgMode)+" [60-80%]", chgCol)

	r.drawLabeledBarZH(img, x+30, py+84, leftW-60, "电池电量",
		fmt.Sprintf("%d%% (%s)   %.1f°C", s.BatPct, s.BatStatus, s.BatTempC),
		float64(s.BatPct), pctColor(float64(s.BatPct), true))

	pCol := colWhite
	if s.PowerWatts > 0 {
		pCol = colGreen
	}
	fb.DrawText(img, r.fonts.Face("bold", 48), x+30, py+228, fmt.Sprintf("%+.2f W", s.PowerWatts), pCol)
	fb.DrawText(img, r.fonts.Face("mono", 28), x+285, py+226,
		fmt.Sprintf("%+d mA  |  %.3f V  |  Type-C: %s  |  PMIC %.1f°C", s.BatCurrMA, s.BatVoltV, s.TypeCRole, s.PMICC), colDim)

	// Right Top Card: Memory, 8G ZRAM & Disk (h=401)
	mh := 401
	fb.FillRoundRect(img, rightX, y, rightW, mh, 22, colCard)
	fb.StrokeRoundRect(img, rightX, y, rightW, mh, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("cjk-bold", 32), rightX+30, y+50, "内存 / ZRAM / 存储", colCyan)

	r.drawLabeledBarZH(img, rightX+30, y+92, rightW-60, "物理内存 RAM",
		fmt.Sprintf("%d / %d MiB (%.0f%%)", s.MemUsedMB, s.MemTotalMB, s.MemPct),
		s.MemPct, pctColor(s.MemPct, false))
	r.drawLabeledBarZH(img, rightX+30, y+192, rightW-60, "8GB 压缩内存 ZRAM",
		fmt.Sprintf("%d MiB / %.1f GiB (%.0f%%)", s.ZramUsedMB, float64(s.ZramTotMB)/1024.0, s.ZramPct),
		s.ZramPct, colMagenta)
	r.drawLabeledBarZH(img, rightX+30, y+292, rightW-60, "UFS 系统盘 /",
		fmt.Sprintf("%.1f / %.1f GiB (%.0f%%)", s.DiskUsedGB, s.DiskTotGB, s.DiskPct),
		s.DiskPct, pctColor(s.DiskPct, false))

	// Right Bottom Card: Network & Docker (h=401)
	ny := y + mh + 22
	nh := 401
	fb.FillRoundRect(img, rightX, ny, rightW, nh, 22, colCard)
	fb.StrokeRoundRect(img, rightX, ny, rightW, nh, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("cjk-bold", 32), rightX+30, ny+50, "网络与容器", colCyan)
	fb.DrawTextRight(img, r.fonts.Face("bold", 28), rightX+rightW-30, ny+50,
		fmt.Sprintf("Docker: %d / %d", s.DockerRun, s.DockerTotal), colGreen)

	fb.DrawText(img, r.fonts.Face("mono", 28), rightX+30, ny+108,
		fmt.Sprintf("Wi-Fi : %s (%s)", s.WifiIP, s.WifiRSSI), colWhite)
	fb.DrawText(img, r.fonts.Face("bold", 42), rightX+30, ny+176,
		fmt.Sprintf("RX %s/s", fmtBytes(s.NetRxBps)), colGreen)
	fb.DrawText(img, r.fonts.Face("bold", 42), rightX+415, ny+176,
		fmt.Sprintf("TX %s/s", fmtBytes(s.NetTxBps)), colCyan)
	fb.DrawText(img, r.fonts.Face("cjk", 25), rightX+30, ny+232,
		fmt.Sprintf("累计  : RX %s  |  TX %s", fmtBytes(float64(s.NetRxTot)), fmtBytes(float64(s.NetTxTot))), colDim)
	altNet := "USB: " + s.USBIP
	if s.EthIP != "" && s.EthIP != "down" {
		altNet = "有线: " + s.EthIP
	}
	fb.DrawText(img, r.fonts.Face("cjk", 25), rightX+30, ny+280,
		fmt.Sprintf("TS: %s   |   %s", s.TSIP, altNet), colDim)
	fb.DrawText(img, r.fonts.Face("mono", 26), rightX+30, ny+328,
		fmt.Sprintf("SSH: ssh %s@%s", s.SSHUser, s.WifiIP), colWhite)
	fb.DrawText(img, r.fonts.Face("mono", 22), rightX+30, ny+372,
		fmt.Sprintf("UFS Err:%d  |  Wi-Fi Crash:%d  |  Idle:%d/%d", s.UFSErrCnt, s.WifiCrash, s.CPUIdleState1Off, s.CPUIdleCoreTotal), colDim)
}

func (r *Renderer) drawLandThermalCores(img *image.RGBA, x, y, w int, s metrics.Snapshot) {
	const gap = 24
	const h = 824
	halfW := (w - gap) / 2
	rightX := x + halfW + gap

	// Left Card: 8-Core CPU Matrix
	fb.FillRoundRect(img, x, y, halfW, h, 22, colCard)
	fb.StrokeRoundRect(img, x, y, halfW, h, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("cjk-bold", 32), x+28, y+50, "8核频率 / 负载 / 温度", colCyan)
	fb.DrawTextRight(img, r.fonts.Face("bold", 28), x+halfW-28, y+50, s.ThermalTier, tierColor(s.ThermalTier))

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
	fb.DrawText(img, r.fonts.Face("cjk-bold", 24), cLeft, y+96, "小核 0-3 (Silver)", colCyan)
	fb.DrawTextRight(img, r.fonts.Face("cjk", 22), cLeft+colW, y+96, fmt.Sprintf("上限 %dM", s.SilverCapMHz), silverCapCol)
	fb.DrawText(img, r.fonts.Face("cjk-bold", 24), cRight, y+96, "大核 4-7 (Gold)", colMagenta)
	fb.DrawTextRight(img, r.fonts.Face("cjk", 22), cRight+colW, y+96, fmt.Sprintf("上限 %dM", s.GoldCapMHz), goldCapCol)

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
		cy := y + 118 + row*172
		fb.FillRoundRect(img, cx, cy, colW, 154, 16, color.RGBA{18, 27, 44, 255})
		fb.StrokeRoundRect(img, cx, cy, colW, 154, 16, 2, colBorder)

		fb.DrawText(img, r.fonts.Face("bold", 32), cx+18, cy+44, fmt.Sprintf("CPU%d", core.ID), accent)
		fb.DrawTextRight(img, r.fonts.Face("bold", 32), cx+colW-18, cy+44, fmt.Sprintf("%.1f°C", core.TempC), tempColor(core.TempC, 65, 85))

		fb.DrawText(img, r.fonts.Face("mono", 26), cx+18, cy+94, fmt.Sprintf("%4d / %d MHz", core.CurMHz, core.MaxMHz), colWhite)
		fb.DrawTextRight(img, r.fonts.Face("bold", 30), cx+colW-18, cy+94, fmt.Sprintf("%.0f%%", core.UsagePct), pctColor(core.UsagePct, false))

		fb.DrawProgressBar(img, cx+18, cy+116, colW-36, 20, core.UsagePct, colBarBG, pctColor(core.UsagePct, false))
	}

	// Right Card: Full Device Thermals
	fb.FillRoundRect(img, rightX, y, halfW, h, 22, colCard)
	fb.StrokeRoundRect(img, rightX, y, halfW, h, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("cjk-bold", 32), rightX+28, y+50, "全机传感器温度", colCyan)
	fb.DrawTextRight(img, r.fonts.Face("cjk-bold", 30), rightX+halfW-28, y+50, fmt.Sprintf("峰值 %.1f°C", s.CPUMaxC), tempColor(s.CPUMaxC, 65, 85))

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
		ry := y + 84 + (i/2)*96
		barPct := tz.TempC
		if tz.Key == "qcom-battery" {
			barPct = tz.TempC * 2.0
		}
		r.drawCompactBarZH(img, cx, ry, colW, thermalLabelZH(tz.Key, tz.Label), fmt.Sprintf("%.1f°C", tz.TempC), barPct, tempColor(tz.TempC, tz.WarnC, tz.CritC))
	}

	subY := y + 482
	fb.FillRect(img, rightX+28, subY, halfW-56, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("cjk-bold", 24), rightX+28, subY+36, "SoC 与芯片子系统温度", colDim)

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
			py := subY + 54 + (i/2)*68
			fb.FillRoundRect(img, cx, py, colW, 56, 12, color.RGBA{18, 27, 44, 255})
			fb.StrokeRoundRect(img, cx, py, colW, 56, 12, 1, colBorder)
			fb.DrawText(img, r.fonts.Face("cjk", 24), cx+16, py+37, truncate(thermalLabelZH(tz.Key, tz.Label), 14), colWhite)
			fb.DrawTextRight(img, r.fonts.Face("bold", 26), cx+colW-16, py+37, fmt.Sprintf("%.1f°C", tz.TempC), tempColor(tz.TempC, tz.WarnC, tz.CritC))
		}
	}
}

func (r *Renderer) drawLandDockerTop(img *image.RGBA, x, y, w int, s metrics.Snapshot) {
	const gap = 24
	const h = 824
	halfW := (w - gap) / 2
	rightX := x + halfW + gap

	// Left: Docker Containers
	fb.FillRoundRect(img, x, y, halfW, h, 22, colCard)
	fb.StrokeRoundRect(img, x, y, halfW, h, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("cjk-bold", 32), x+28, y+50, "Docker 容器列表", colCyan)
	fb.DrawTextRight(img, r.fonts.Face("cjk-bold", 26), x+halfW-28, y+50,
		fmt.Sprintf("运行 %d / 共 %d", s.DockerRun, s.DockerTotal), colGreen)

	cy := y + 104
	if !s.DockerOK {
		fb.DrawText(img, r.fonts.Face("cjk", 28), x+28, cy+40, "无法连接 Docker Socket", colRed)
	} else if len(s.Containers) == 0 {
		fb.DrawText(img, r.fonts.Face("cjk", 28), x+28, cy+40, "当前暂无运行中的容器", colDim)
	} else {
		for i, ct := range s.Containers {
			if i >= 9 {
				break
			}
			dotCol := colGreen
			if ct.State != "running" {
				dotCol = colRed
			}
			fb.FillRoundRect(img, x+28, cy, halfW-56, 66, 14, color.RGBA{18, 27, 44, 255})
			fb.FillRoundRect(img, x+46, cy+22, 22, 22, 11, dotCol)
			fb.DrawText(img, r.fonts.Face("bold", 28), x+84, cy+43, truncate(ct.Name, 20), colWhite)
			fb.DrawTextRight(img, r.fonts.Face("mono", 24), x+halfW-46, cy+43, truncate(ct.Status, 22), colDim)
			cy += 76
		}
	}

	// Right: Top 8 Processes
	fb.FillRoundRect(img, rightX, y, halfW, h, 22, colCard)
	fb.StrokeRoundRect(img, rightX, y, halfW, h, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("cjk-bold", 32), rightX+28, y+50, "高负载进程 (原生 /proc)", colCyan)

	py := y + 106
	fb.DrawText(img, r.fonts.Face("mono", 26), rightX+28, py, "PID", colDim)
	fb.DrawText(img, r.fonts.Face("mono", 26), rightX+170, py, "CPU%", colDim)
	fb.DrawText(img, r.fonts.Face("mono", 26), rightX+320, py, "MEM%", colDim)
	fb.DrawText(img, r.fonts.Face("cjk", 26), rightX+470, py, "进程名", colDim)
	fb.FillRect(img, rightX+28, py+16, halfW-56, 2, colBorder)
	py += 66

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
		fb.DrawText(img, r.fonts.Face("mono", 28), rightX+28, py, fmt.Sprintf("%d", p.PID), colDim)
		fb.DrawText(img, r.fonts.Face("bold", 28), rightX+170, py, fmt.Sprintf("%5.1f", p.CPUPct), cc)
		fb.DrawText(img, r.fonts.Face("mono", 28), rightX+320, py, fmt.Sprintf("%5.1f", p.MemPct), colCyan)
		fb.DrawText(img, r.fonts.Face("mono", 28), rightX+470, py, truncate(p.Comm, 20), colWhite)
		py += 78
	}
}

func (r *Renderer) drawLandHardwareQR(img *image.RGBA, x, y, w int, s metrics.Snapshot, webPort string) {
	const leftW = 1130
	const gap = 24
	const h = 824
	rightX := x + leftW + gap
	rightW := w - leftW - gap

	// Left: Hardware & Kernel Stability
	fb.FillRoundRect(img, x, y, leftW, h, 22, colCard)
	fb.StrokeRoundRect(img, x, y, leftW, h, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("cjk-bold", 34), x+34, y+56, "硬件与内核稳定性自检", colCyan)

	ufsCol := colGreen
	if s.UFSControl != "on" {
		ufsCol = colRed
	}
	fb.DrawText(img, r.fonts.Face("cjk", 30), x+34, y+138,
		fmt.Sprintf("UFS 电源策略 : %s (rpm_lvl=%s)", s.UFSControl, s.UFSRpmLvl), ufsCol)
	fb.DrawText(img, r.fonts.Face("cjk", 30), x+34, y+208,
		fmt.Sprintf("UFS 错误计数 : %d  (开机后 0 新增即健康)", s.UFSErrCnt), colWhite)

	idleCol := colGreen
	idleStr := fmt.Sprintf("%d/%d 已禁用 (防 RCU 死锁生效)", s.CPUIdleState1Off, s.CPUIdleCoreTotal)
	if s.CPUIdleCoreTotal == 0 || s.CPUIdleState1Off < s.CPUIdleCoreTotal {
		idleCol = colYellow
		idleStr = fmt.Sprintf("%d/%d 已禁用 (建议检查)", s.CPUIdleState1Off, s.CPUIdleCoreTotal)
	}
	fb.DrawText(img, r.fonts.Face("cjk", 30), x+34, y+278, "CPUidle 护栏 : "+idleStr, idleCol)

	fb.DrawText(img, r.fonts.Face("cjk", 30), x+34, y+358,
		fmt.Sprintf("Wi-Fi 链路   : %s  |  %s  |  %s", s.WifiFreq, s.WifiRate, s.WifiRSSI), colCyan)
	wcCol := colGreen
	if s.WifiCrash > 0 {
		wcCol = colRed
	}
	fb.DrawText(img, r.fonts.Face("cjk", 30), x+34, y+428,
		fmt.Sprintf("Wi-Fi 崩溃数 : %d  (ath10k novht 补丁已生效)", s.WifiCrash), wcCol)

	ethText := "未连接"
	ethCol := colDim
	if s.EthIP != "" && s.EthIP != "down" {
		ethText = fmt.Sprintf("%s (%s)", s.EthIP, s.EthIface)
		ethCol = colGreen
	}
	fb.DrawText(img, r.fonts.Face("cjk", 30), x+34, y+508, "有线扩展坞   : "+ethText, ethCol)
	fb.DrawText(img, r.fonts.Face("cjk", 30), x+34, y+588,
		fmt.Sprintf("全机峰值温度 : CPU %.1f°C | GPU %.1f°C | 电池 %.1f°C", s.CPUMaxC, s.GPUC, s.BatTempC), colYellow)
	fb.DrawText(img, r.fonts.Face("mono", 28), x+34, y+674, "Kernel: "+s.Kernel, colDim)
	fb.DrawText(img, r.fonts.Face("cjk", 26), x+34, y+742,
		fmt.Sprintf("系统: Debian %s  |  主机: %s  |  运行: %s", s.DebianVer, s.Hostname, fmtUptime(s.UptimeSec)), colDim)

	// Right: Web Console QR
	fb.FillRoundRect(img, rightX, y, rightW, h, 22, colCard)
	fb.StrokeRoundRect(img, rightX, y, rightW, h, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("cjk-bold", 34), rightX+34, y+56, "扫码打开 Web 控制台", colCyan)

	webURL := fmt.Sprintf("http://%s%s", s.WifiIP, webPort)
	qrSize := 430
	fb.DrawQRCode(img, rightX+(rightW-qrSize)/2, y+102, qrSize, webURL)
	fb.DrawTextCenter(img, r.fonts.Face("cjk-bold", 32), rightX+rightW/2, y+598, "内嵌赛博控制台", colWhite)
	fb.DrawTextCenter(img, r.fonts.Face("mono", 28), rightX+rightW/2, y+650, webURL, colGreen)
	fb.DrawTextCenter(img, r.fonts.Face("cjk", 24), rightX+rightW/2, y+708, "实时 8 核 / 全机温度 / 屏幕遥控", colDim)
	fb.DrawTextCenter(img, r.fonts.Face("mono", 24), rightX+rightW/2, y+752, "Webhook: POST /api/notify", colYellow)
}

func (r *Renderer) drawLandActions(img *image.RGBA, x, y, w int, st State) {
	const h = 824
	fb.FillRoundRect(img, x, y, w, h, 22, colCard)
	fb.StrokeRoundRect(img, x, y, w, h, 22, 2, colBorder)
	fb.DrawText(img, r.fonts.Face("cjk-bold", 34), x+34, y+56, "物理按键快捷菜单", colCyan)
	fb.DrawText(img, r.fonts.Face("cjk", 26), x+34, y+98, "按 音量+ / 音量- 移动光标，按 电源键 执行选定操作。", colDim)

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
		by := y + 132 + row*142
		fb.FillRoundRect(img, bx, by, colW, 120, 18, bg)
		fb.StrokeRoundRect(img, bx, by, colW, 120, 18, 3, border)
		prefix := "   "
		if selected {
			prefix = ">  "
		}
		fb.DrawText(img, r.fonts.Face("cjk-bold", 32), bx+28, by+72, prefix+actionLabelZH(act.Code, act.Label), txt)
	}

	if time.Now().Before(st.RebootConfirm) {
		fb.FillRoundRect(img, x+34, y+712, w-68, 88, 16, color.RGBA{90, 16, 26, 255})
		fb.StrokeRoundRect(img, x+34, y+712, w-68, 88, 16, 3, colRed)
		fb.DrawTextCenter(img, r.fonts.Face("cjk-bold", 34), x+w/2, y+768, "!! 请再次按下电源键确认重启服务器 !!", colWhite)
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
	const w, h = 1160, 620
	x := (wAll - w) / 2
	y := (hAll - h) / 2
	fb.FillRoundRect(img, x, y, w, h, 32, color.RGBA{14, 22, 36, 255})
	fb.StrokeRoundRect(img, x, y, w, h, 32, 4, border)

	rem := int(time.Until(n.ExpiresAt).Seconds()) + 1
	fb.DrawText(img, r.fonts.Face("cjk-bold", 30), x+44, y+68, "系统通知", border)
	fb.DrawTextRight(img, r.fonts.Face("mono", 28), x+w-44, y+68, fmt.Sprintf("%ds", rem), colDim)
	fb.FillRect(img, x+44, y+94, w-88, 2, colBorder)

	fb.DrawText(img, r.fonts.Face("cjk-bold", 48), x+44, y+178, truncate(n.Title, 28), colWhite)

	lines := wrapRunes(n.Body, 28)
	by := y + 258
	for i, l := range lines {
		if i >= 5 {
			break
		}
		fb.DrawText(img, r.fonts.Face("cjk", 36), x+44, by, l, colDim)
		by += 56
	}

	fb.DrawTextCenter(img, r.fonts.Face("cjk", 26), x+w/2, y+h-44, "按任意物理按键关闭通知", colDim)
}

func (r *Renderer) drawLabeledBarZH(img *image.RGBA, x, y, w int, label, valText string, pct float64, fg color.RGBA) {
	fb.DrawText(img, r.fonts.Face("cjk-bold", 28), x, y+28, label, colWhite)
	fb.DrawTextRight(img, r.fonts.Face("mono", 26), x+w, y+28, valText, colDim)
	fb.DrawProgressBar(img, x, y+44, w, 28, pct, colBarBG, fg)
}

func (r *Renderer) drawCompactBarZH(img *image.RGBA, x, y, w int, label, valText string, pct float64, fg color.RGBA) {
	fb.DrawText(img, r.fonts.Face("cjk-bold", 24), x, y+26, truncate(label, 14), colWhite)
	fb.DrawTextRight(img, r.fonts.Face("bold", 26), x+w, y+26, valText, fg)
	fb.DrawProgressBar(img, x, y+40, w, 20, pct, colBarBG, fg)
}
