// Package localservice exposes a loopback HTTP API for the tray/settings UI (optional).
package localservice

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// DefaultAddr is 127.0.0.1:38475 — loopback only.
const DefaultAddr = "127.0.0.1:38475"

// Snapshot is returned by GET /status.
type Snapshot struct {
	DeviceID       string `json:"deviceId"`
	UserID         string `json:"userId"`
	BaseURL        string `json:"baseURL"`
	Paired         bool   `json:"paired"`
	LoopsRunning   bool   `json:"loopsRunning"`
	LastHeartbeat  string `json:"lastHeartbeat,omitempty"`
	HeartbeatError string `json:"heartbeatError,omitempty"`
}

var mu sync.RWMutex
var snap Snapshot

// UpdateIdentity sets device and API identity (call when the agent is configured).
// loopsRunning is true when heartbeat/activity/idle loops are active (paired with valid tokens).
func UpdateIdentity(deviceID, userID, baseURL string, loopsRunning bool) {
	mu.Lock()
	defer mu.Unlock()
	snap.DeviceID = deviceID
	snap.UserID = userID
	snap.BaseURL = baseURL
	snap.Paired = strings.TrimSpace(userID) != ""
	snap.LoopsRunning = loopsRunning
}

// MarkHeartbeatOK records a successful heartbeat time and clears error.
func MarkHeartbeatOK() {
	mu.Lock()
	defer mu.Unlock()
	snap.LastHeartbeat = time.Now().UTC().Format(time.RFC3339)
	snap.HeartbeatError = ""
}

// MarkHeartbeatErr records the last heartbeat failure.
func MarkHeartbeatErr(msg string) {
	mu.Lock()
	defer mu.Unlock()
	snap.HeartbeatError = msg
}

func getSnapshot() Snapshot {
	mu.RLock()
	defer mu.RUnlock()
	return snap
}

// Serve starts GET /status on addr until ctx is cancelled (loopback recommended).
func Serve(ctx context.Context, addr string) error {
	if addr == "" {
		addr = DefaultAddr
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(getSnapshot())
	})
	srv := &http.Server{Addr: addr, Handler: mux}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		_ = ln.Close()
	}()
	go func() {
		_ = srv.Serve(ln)
	}()
	return nil
}
