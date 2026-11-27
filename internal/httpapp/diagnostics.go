package httpapp

import (
	"context"
	"encoding/json"
	"net/http"
)

// Diagnostics is served ONLY on a separately validated loopback listener.
func Diagnostics(ping func(context.Context) error, loginReady ...bool) http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("alive\n"))
	})
	m.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		db := "unavailable"
		if ping != nil && ping(r.Context()) == nil {
			db = "reachable"
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		login, status := "compatibility_pending", http.StatusServiceUnavailable
		if len(loginReady) > 0 && loginReady[0] && db == "reachable" {
			login, status = "ready", http.StatusOK
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"mysql": db, "login": login})
	})
	return m
}
