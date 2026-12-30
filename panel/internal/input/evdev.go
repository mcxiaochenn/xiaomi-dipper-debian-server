package input

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	EVKey        = 1
	KeyVolDown   = 114
	KeyVolUp     = 115
	KeyPower     = 116
	longPressDur = 1200 * time.Millisecond
)

type KeyAction struct {
	Code int
	Long bool
}

type rawEvent struct {
	Sec   int64
	Usec  int64
	Type  uint16
	Code  uint16
	Value int32
}

// InhibitTouchscreen silences fts touchscreen at kernel input layer so touch never wakes screen.
func InhibitTouchscreen() {
	devs, _ := filepath.Glob("/sys/class/input/input*")
	for _, d := range devs {
		b, err := os.ReadFile(filepath.Join(d, "name"))
		if err != nil {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(string(b)), "fts") {
			_ = os.WriteFile(filepath.Join(d, "inhibited"), []byte("1\n"), 0644)
		}
	}
}

// StartListener monitors physical key event devices and emits short/long press actions.
func StartListener(out chan<- KeyAction, stop <-chan struct{}) {
	InhibitTouchscreen()

	var mu sync.Mutex
	downAt := make(map[int]time.Time)
	longFired := make(map[int]bool)

	// Long-press ticker
	go func() {
		tk := time.NewTicker(100 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-stop:
				return
			case now := <-tk.C:
				mu.Lock()
				for code, t0 := range downAt {
					if !longFired[code] && now.Sub(t0) >= longPressDur {
						longFired[code] = true
						select {
						case out <- KeyAction{Code: code, Long: true}:
						default:
						}
					}
				}
				mu.Unlock()
			}
		}
	}()

	for _, devPath := range []string{"/dev/input/event0", "/dev/input/event1", "/dev/input/event2"} {
		go func(path string) {
			f, err := os.Open(path)
			if err != nil {
				return
			}
			defer f.Close()
			buf := make([]byte, 24)
			for {
				select {
				case <-stop:
					return
				default:
				}
				n, err := f.Read(buf)
				if err != nil || n < 24 {
					time.Sleep(200 * time.Millisecond)
					continue
				}
				var ev rawEvent
				ev.Type = binary.LittleEndian.Uint16(buf[16:18])
				ev.Code = binary.LittleEndian.Uint16(buf[18:20])
				ev.Value = int32(binary.LittleEndian.Uint32(buf[20:24]))

				code := int(ev.Code)
				if ev.Type != EVKey || (code != KeyPower && code != KeyVolUp && code != KeyVolDown) {
					continue
				}

				mu.Lock()
				if ev.Value == 1 {
					downAt[code] = time.Now()
					longFired[code] = false
				} else if ev.Value == 0 {
					_, wasDown := downAt[code]
					wasLong := longFired[code]
					delete(downAt, code)
					delete(longFired, code)
					if wasDown && !wasLong {
						select {
						case out <- KeyAction{Code: code, Long: false}:
						default:
						}
					}
				}
				mu.Unlock()
			}
		}(devPath)
	}
}
