package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/mcxiaochenn/xiaomi-dipper-debian-server/panel/internal/fb"
	"github.com/mcxiaochenn/xiaomi-dipper-debian-server/panel/internal/input"
	"github.com/mcxiaochenn/xiaomi-dipper-debian-server/panel/internal/metrics"
	"github.com/mcxiaochenn/xiaomi-dipper-debian-server/panel/internal/ui"
	"github.com/mcxiaochenn/xiaomi-dipper-debian-server/panel/internal/web"
)

var brightnessLevels = []struct {
	val int
	tag string
}{
	{40, "LOW"},
	{256, "MID"},
	{600, "HIGH"},
}

func main() {
	webAddr := os.Getenv("MI8_PANEL_ADDR")
	if webAddr == "" {
		webAddr = ":8080"
	}

	screen, err := fb.Open()
	if err != nil {
		log.Fatalf("failed to open framebuffer: %v", err)
	}
	defer screen.Close()

	col := metrics.NewCollector()
	rend := ui.NewRenderer(screen.Width, screen.Height)

	stopCh := make(chan struct{})
	keyCh := make(chan input.KeyAction, 16)
	ctrlCh := make(chan web.ControlReq, 16)
	notifyCh := make(chan ui.Notification, 8)

	input.StartListener(keyCh, stopCh)

	go web.StartServer(webAddr, col, web.Callbacks{
		OnControl: func(req web.ControlReq) {
			select {
			case ctrlCh <- req:
			default:
			}
		},
		OnNotify: func(n ui.Notification) {
			select {
			case notifyCh <- n:
			default:
			}
		},
	})

	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	// Background 1Hz metrics sampler
	go func() {
		tk := time.NewTicker(1 * time.Second)
		defer tk.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-tk.C:
				col.Sample()
			}
		}
	}()

	brightIdx := 1
	screenOn := true
	lastActivity := time.Now()
	st := ui.State{
		Page:          0,
		MenuIdx:       0,
		AlwaysOn:      false,
		BrightnessTag: brightnessLevels[brightIdx].tag,
		WebPort:       webAddr,
	}

	setToast := func(msg string) {
		st.Toast = msg
		st.ToastUntil = time.Now().Add(4 * time.Second)
	}

	screen.SetBlank(true, brightnessLevels[brightIdx].val)
	_ = screen.Flush(rend.Render(col.Snapshot(), st))

	uiTick := time.NewTicker(1 * time.Second)
	defer uiTick.Stop()

	for {
		redraw := false
		select {
		case <-sigCh:
			close(stopCh)
			return

		case n := <-notifyCh:
			nn := n
			st.Notify = &nn
			lastActivity = time.Now()
			if !screenOn {
				screenOn = true
				screen.SetBlank(true, brightnessLevels[brightIdx].val)
			}
			redraw = true

		case req := <-ctrlCh:
			lastActivity = time.Now()
			switch req.Cmd {
			case "wake":
				screenOn = true
				screen.SetBlank(true, brightnessLevels[brightIdx].val)
			case "blank":
				screenOn = false
				screen.SetBlank(false, brightnessLevels[brightIdx].val)
			case "page":
				if req.Val >= 0 && req.Val <= 3 {
					st.Page = req.Val
				}
				screenOn = true
				screen.SetBlank(true, brightnessLevels[brightIdx].val)
			case "always_on":
				st.AlwaysOn = !st.AlwaysOn
				if st.AlwaysOn {
					setToast("Mode: ALWAYS-ON (Pixel Bounce)")
				} else {
					setToast("Mode: Auto-blank 30s")
				}
			case "brightness":
				brightIdx = (brightIdx + 1) % len(brightnessLevels)
				st.BrightnessTag = brightnessLevels[brightIdx].tag
				screen.SetBrightness(brightnessLevels[brightIdx].val)
				setToast(fmt.Sprintf("Brightness: %s (%d)", st.BrightnessTag, brightnessLevels[brightIdx].val))
			}
			redraw = screenOn

		case ka := <-keyCh:
			lastActivity = time.Now()
			// Dismiss active notification on any key
			if st.Notify != nil && time.Now().Before(st.Notify.ExpiresAt) {
				st.Notify = nil
				redraw = true
				break
			}
			if !screenOn {
				screenOn = true
				screen.SetBlank(true, brightnessLevels[brightIdx].val)
				redraw = true
				break
			}
			if ka.Long {
				switch ka.Code {
				case input.KeyVolUp:
					brightIdx = (brightIdx + 1) % len(brightnessLevels)
					st.BrightnessTag = brightnessLevels[brightIdx].tag
					screen.SetBrightness(brightnessLevels[brightIdx].val)
					setToast(fmt.Sprintf("Brightness: %s (%d)", st.BrightnessTag, brightnessLevels[brightIdx].val))
					redraw = true
				case input.KeyVolDown:
					st.AlwaysOn = !st.AlwaysOn
					if st.AlwaysOn {
						setToast("Mode: ALWAYS-ON (Pixel Bounce)")
					} else {
						setToast("Mode: Auto-blank 30s")
					}
					redraw = true
				}
			} else {
				switch ka.Code {
				case input.KeyPower:
					if st.Page == 3 {
						if runQuickAction(ui.Actions[st.MenuIdx].Code, &st, setToast) == "blank" {
							screenOn = false
							screen.SetBlank(false, brightnessLevels[brightIdx].val)
						} else {
							redraw = true
						}
					} else {
						screenOn = false
						screen.SetBlank(false, brightnessLevels[brightIdx].val)
					}
				case input.KeyVolUp:
					if st.Page == 3 {
						st.MenuIdx = (st.MenuIdx - 1 + len(ui.Actions)) % len(ui.Actions)
					} else {
						st.Page = (st.Page - 1 + 4) % 4
					}
					redraw = true
				case input.KeyVolDown:
					if st.Page == 3 {
						st.MenuIdx = (st.MenuIdx + 1) % len(ui.Actions)
					} else {
						st.Page = (st.Page + 1) % 4
					}
					redraw = true
				}
			}

		case now := <-uiTick.C:
			if st.Notify != nil && now.After(st.Notify.ExpiresAt) {
				st.Notify = nil
			}
			if screenOn {
				// Keep screen awake while notification is active
				notifyActive := st.Notify != nil && now.Before(st.Notify.ExpiresAt)
				if !st.AlwaysOn && !notifyActive && now.Sub(lastActivity) >= 30*time.Second {
					screenOn = false
					screen.SetBlank(false, brightnessLevels[brightIdx].val)
				} else {
					redraw = true
				}
			}
		}

		if redraw && screenOn {
			_ = screen.Flush(rend.Render(col.Snapshot(), st))
		}
	}
}

func runQuickAction(code string, st *ui.State, setToast func(string)) string {
	switch code {
	case "back":
		st.Page = 0
	case "blank":
		return "blank"
	case "wifi":
		setToast("Reconnecting Wi-Fi...")
		_ = exec.Command("nmcli", "device", "reapply", "wlan0").Start()
	case "ssh":
		_ = exec.Command("systemctl", "restart", "ssh").Start()
		setToast("SSH service restarted")
	case "chg":
		b, _ := os.ReadFile("/sys/class/power_supply/pmi8998-charger/charge_behaviour")
		nxt := "inhibit-charge"
		if strings.Contains(string(b), "[inhibit-charge]") {
			nxt = "auto"
		}
		if err := os.WriteFile("/sys/class/power_supply/pmi8998-charger/charge_behaviour", []byte(nxt+"\n"), 0644); err == nil {
			setToast("Charge -> " + nxt)
		} else {
			setToast("Charge toggle failed")
		}
	case "thermal":
		_ = exec.Command("systemctl", "restart", "mi8-thermal-guard").Start()
		setToast("Thermal guard restarted")
	case "reboot":
		if time.Now().Before(st.RebootConfirm) {
			setToast("Rebooting server...")
			_ = exec.Command("systemctl", "reboot").Start()
		} else {
			st.RebootConfirm = time.Now().Add(5 * time.Second)
		}
	}
	return "stay"
}
