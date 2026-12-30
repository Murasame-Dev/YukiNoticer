package app

import "testing"

func TestLocalURL(t *testing.T) {
	for addr, want := range map[string]string{
		"[::]:8080":      "http://localhost:8080",
		"0.0.0.0:8080":   "http://localhost:8080",
		"127.0.0.1:9123": "http://localhost:9123",
		"192.0.2.1:8081": "http://192.0.2.1:8081",
	} {
		if got := localURL(addr); got != want {
			t.Errorf("localURL(%s)=%s, want %s", addr, got, want)
		}
	}
}
