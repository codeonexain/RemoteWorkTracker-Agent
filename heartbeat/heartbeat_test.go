package heartbeat

import (
	"context"
	"remoteworkagent/api"
	"remoteworkagent/config"
	"testing"
	"time"
)

func TestStartHeartbeatLoop_Stop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	client := api.NewAPIClient("http://localhost:3000", "token")
	cfg := &config.AgentConfig{DeviceID: "dev", UserID: "user"}
	stopped := make(chan struct{})
	go func() {
		StartHeartbeatLoop(ctx, client, cfg, "refresh", 10*time.Millisecond)
		close(stopped)
	}()
	time.Sleep(30 * time.Millisecond)
	cancel()
	select {
	case <-stopped:
		// Success
	case <-time.After(100 * time.Millisecond):
		t.Error("Heartbeat loop did not stop in time")
	}
}
