package web

import "testing"

func TestIsLocalOrPrivate(t *testing.T) {
	allowed := []string{
		"127.0.0.1:54321",
		"[::1]:12345",
		"192.168.0.3:8080",
		"10.66.0.2:4444",
		"172.16.5.9:9999",
		"100.100.10.2:5555",
		"[fe80::1]:8080",
		"[fd00::1]:8080",
	}
	for _, a := range allowed {
		if !isLocalOrPrivate(a) {
			t.Errorf("expected allowed for %s", a)
		}
	}
	blocked := []string{
		"8.8.8.8:1234",
		"1.1.1.1:443",
		"203.0.113.5:8080",
		"[2400:3200::1]:8080",
		"invalid",
	}
	for _, b := range blocked {
		if isLocalOrPrivate(b) {
			t.Errorf("expected blocked for %s", b)
		}
	}
}
