package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/mcxiaochenn/xiaomi-dipper-debian-server/panel/internal/fb"
	"github.com/mcxiaochenn/xiaomi-dipper-debian-server/panel/internal/input"
	"github.com/mcxiaochenn/xiaomi-dipper-debian-server/panel/internal/metrics"
	"github.com/mcxiaochenn/xiaomi-dipper-debian-server/panel/internal/ui"
	"github.com/mcxiaochenn/xiaomi-dipper-debian-server/panel/internal/web"
)

const stateFilePath = "/var/lib/mi8-panel/state.json"

type persistedState struct {
	Orientation string `json:"orientation"`
	AlwaysOn    bool   `json:"always_on"`
	BrightIdx   int    `json:"bright_idx"`
}

var orientations = []struct {
	name  string
	label string
	rot   int
}{
	{"portrait", "Portrait (1080x2248)", fb.RotPortrait},
	{"landscape", "Landscape (Keys Top)", fb.RotLandscapeCCW},
	{"landscape_flip", "Landscape (Flipped)", fb.RotLandscapeCW},
}

func orientationIndex(name string) int {
	for i, o := range orientations {
		if o.name == name {
			return i
		}
	}
	return 0
}

func loadPersistedState() persistedState {
	ps := persistedState{
		Orientation: strings.TrimSpace(os.Getenv("MI8_ORIENTATION")),
		BrightIdx:   1,
	}
	if b, err := os.ReadFile(stateFilePath); err == nil {
		_ = json.Unmarshal(b, &ps)
	}
	if ps.Orientation == "" {
		ps.Orientation = "portrait"
	}
	if ps.BrightIdx < 0 || ps.BrightIdx >= len(brightnessLevels) {
		ps.BrightIdx = 1
	}
	return ps
}

func savePersistedState(ps persistedState) {
	_ = os.MkdirAll(filepath.Dir(stateFilePath), 0755)
	if b, err := json.MarshalIndent(ps, "", "  "); err == nil {
		_ = os.WriteFile(stateFilePath, b, 0644)
	}
}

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

	ps := loadPersistedState()
	brightIdx := ps.BrightIdx
	orientIdx := orientationIndex(ps.Orientation)
	screenOn := true
	lastActivity := time.Now()
	st := ui.State{
		Page:          0,
		MenuIdx:       0,
		AlwaysOn:      ps.AlwaysOn,
		Orientation:   orientations[orientIdx].name,
		BrightnessTag: brightnessLevels[brightIdx].tag,
		WebPort:       webAddr,
	}

	setToast := func(msg string) {
		st.Toast = msg
		st.ToastUntil = time.Now().Add(4 * time.Second)
	}

	persistPrefs := func() {
		savePersistedState(persistedState{
			Orientation: orientations[orientIdx].name,
			AlwaysOn:    st.AlwaysOn,
			BrightIdx:   brightIdx,
		})
	}

	syncScreenState := func() {
		col.SetScreenState(metrics.ScreenState{
			ScreenOn:      screenOn,
			AlwaysOn:      st.AlwaysOn,
			Page:          st.Page,
			TotalPages:    ui.TotalPages,
			BrightnessTag: brightnessLevels[brightIdx].tag,
			BrightnessVal: brightnessLevels[brightIdx].val,
			Orientation:   orientations[orientIdx].name,
		})
	}

	flushScreen := func() {
		_ = screen.FlushRotated(rend.Render(col.Snapshot(), st), orientations[orientIdx].rot)
	}

	screen.SetBlank(true, brightnessLevels[brightIdx].val)
	syncScreenState()
	flushScreen()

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
			syncScreenState()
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
				if req.Val >= 0 && req.Val < ui.TotalPages {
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
				persistPrefs()
			case "brightness":
				brightIdx = (brightIdx + 1) % len(brightnessLevels)
				st.BrightnessTag = brightnessLevels[brightIdx].tag
				screen.SetBrightness(brightnessLevels[brightIdx].val)
				setToast(fmt.Sprintf("Brightness: %s (%d)", st.BrightnessTag, brightnessLevels[brightIdx].val))
				persistPrefs()
			case "rotate":
				orientIdx = (orientIdx + 1) % len(orientations)
				st.Orientation = orientations[orientIdx].name
				screenOn = true
				screen.SetBlank(true, brightnessLevels[brightIdx].val)
				setToast("Screen: " + orientations[orientIdx].label)
				persistPrefs()
			case "orientation":
				if req.Val >= 0 && req.Val < len(orientations) {
					orientIdx = req.Val
					st.Orientation = orientations[orientIdx].name
					screenOn = true
					screen.SetBlank(true, brightnessLevels[brightIdx].val)
					setToast("Screen: " + orientations[orientIdx].label)
					persistPrefs()
				}
			}
			syncScreenState()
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
				syncScreenState()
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
					persistPrefs()
					syncScreenState()
					redraw = true
				case input.KeyVolDown:
					st.AlwaysOn = !st.AlwaysOn
					if st.AlwaysOn {
						setToast("Mode: ALWAYS-ON (Pixel Bounce)")
					} else {
						setToast("Mode: Auto-blank 30s")
					}
					persistPrefs()
					syncScreenState()
					redraw = true
				}
			} else {
				switch ka.Code {
				case input.KeyPower:
					if st.Page == ui.PageActions {
						res := runQuickAction(ui.Actions[st.MenuIdx].Code, &st, setToast)
						if res == "blank" {
							screenOn = false
							screen.SetBlank(false, brightnessLevels[brightIdx].val)
						} else if res == "rotate" {
							orientIdx = (orientIdx + 1) % len(orientations)
							st.Orientation = orientations[orientIdx].name
							setToast("Screen: " + orientations[orientIdx].label)
							persistPrefs()
							redraw = true
						} else {
							redraw = true
						}
					} else {
						screenOn = false
						screen.SetBlank(false, brightnessLevels[brightIdx].val)
					}
					syncScreenState()
				case input.KeyVolUp:
					if st.Page == ui.PageActions {
						st.MenuIdx = (st.MenuIdx - 1 + len(ui.Actions)) % len(ui.Actions)
					} else {
						st.Page = (st.Page - 1 + ui.TotalPages) % ui.TotalPages
					}
					syncScreenState()
					redraw = true
				case input.KeyVolDown:
					if st.Page == ui.PageActions {
						st.MenuIdx = (st.MenuIdx + 1) % len(ui.Actions)
					} else {
						st.Page = (st.Page + 1) % ui.TotalPages
					}
					syncScreenState()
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
					syncScreenState()
				} else {
					redraw = true
				}
			}
		}

		if redraw && screenOn {
			flushScreen()
		}
	}
}

func runQuickAction(code string, st *ui.State, setToast func(string)) string {
	switch code {
	case "back":
		st.Page = 0
	case "rotate":
		return "rotate"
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
