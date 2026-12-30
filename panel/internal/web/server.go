package web

import (
	_ "embed"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/mcxiaochenn/xiaomi-dipper-debian-server/panel/internal/metrics"
	"github.com/mcxiaochenn/xiaomi-dipper-debian-server/panel/internal/ui"
)

//go:embed index.html
var indexHTML []byte

type ControlReq struct {
	Cmd string `json:"cmd"`
	Val int    `json:"val"`
}

type NotifyReq struct {
	Title    string `json:"title"`
	Body     string `json:"body"`
	Level    string `json:"level"`
	Duration int    `json:"duration"`
}

type Callbacks struct {
	OnControl func(ControlReq)
	OnNotify  func(ui.Notification)
}

var allowedCIDRs []*net.IPNet

func init() {
	for _, s := range []string{
		"127.0.0.0/8",    // IPv4 loopback
		"::1/128",        // IPv6 loopback
		"10.0.0.0/8",     // RFC1918 private & USB gadget
		"172.16.0.0/12",  // RFC1918 private
		"192.168.0.0/16", // RFC1918 LAN
		"100.64.0.0/10",  // CGNAT / Tailscale VPN
		"fc00::/7",       // IPv6 ULA
		"fe80::/10",      // IPv6 link-local
	} {
		if _, n, err := net.ParseCIDR(s); err == nil {
			allowedCIDRs = append(allowedCIDRs, n)
		}
	}
}

func isLocalOrPrivate(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil {
		return false
	}
	for _, n := range allowedCIDRs {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func StartServer(addr string, col *metrics.Collector, cb Callbacks) {
	token := strings.TrimSpace(os.Getenv("MI8_API_TOKEN"))
	authOK := func(r *http.Request) bool {
		if token == "" {
			return true
		}
		h := strings.TrimSpace(r.Header.Get("Authorization"))
		return h == "Bearer "+token || r.URL.Query().Get("token") == token
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(indexHTML)
	})

	mux.HandleFunc("/api/stats", func(w http.ResponseWriter, r *http.Request) {
		if !authOK(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(col.Snapshot())
	})

	mux.HandleFunc("/api/control", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !authOK(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req ControlReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if cb.OnControl != nil {
			cb.OnControl(req)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	mux.HandleFunc("/api/notify", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !authOK(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req NotifyReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if req.Title == "" {
			req.Title = "Notification"
		}
		if req.Duration <= 0 || req.Duration > 300 {
			req.Duration = 20
		}
		if cb.OnNotify != nil {
			cb.OnNotify(ui.Notification{
				Title:     req.Title,
				Body:      req.Body,
				Level:     req.Level,
				ExpiresAt: time.Now().Add(time.Duration(req.Duration) * time.Second),
			})
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	guard := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLocalOrPrivate(r.RemoteAddr) {
			http.Error(w, "forbidden: LAN/localhost/Tailscale only", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})

	srv := &http.Server{
		Addr:         addr,
		Handler:      guard,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 5 * time.Second,
	}
	_ = srv.ListenAndServe()
}
