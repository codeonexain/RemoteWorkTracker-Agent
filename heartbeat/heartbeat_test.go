package heartbeat

import (
	"context"
	"net/http"
	"remoteworkagent/api"
	"remoteworkagent/config"
	"testing"
	"time"
)

func TestStartHeartbeatLoop_Stop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	client := api.NewAPIClient("http://127.0.0.1:1", "token")
	client.MaxRetries = 1
	client.Client = &http.Client{Timeout: 50 * time.Millisecond}
	cfg := &config.AgentConfig{DeviceID: "dev", UserID: "user"}
	stopped := make(chan struct{})
	go func() {
		StartHeartbeatLoop(ctx, client, cfg, nil, 10*time.Millisecond)
		close(stopped)
	}()
	time.Sleep(80 * time.Millisecond)
	cancel()
	select {
	case <-stopped:
		// Success
	case <-time.After(2 * time.Second):
		t.Error("Heartbeat loop did not stop in time")
	}
}
