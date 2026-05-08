package heartbeat

import (
	"context"
	"remoteworkagent/api"
	"remoteworkagent/config"
	"time"

	"github.com/sirupsen/logrus"
)

func StartHeartbeatLoop(ctx context.Context, client *api.APIClient, cfg *config.AgentConfig, refreshToken string, interval time.Duration) {
	for {
		select {
		case <-ctx.Done():
			logrus.Info("Heartbeat loop shutting down.")
			return
		default:
			payload := map[string]interface{}{
				"deviceId":  cfg.DeviceID,
				"status":    "online",
				"timestamp": time.Now().Format(time.RFC3339),
			}
			resp, err := api.TryWithRefresh(client, cfg, "/api/v1/agent/heartbeat", payload, refreshToken)
			if err != nil {
				logrus.WithError(err).Error("[Heartbeat] Error:")
			} else {
				logrus.WithField("response", string(resp)).Info("[Heartbeat] Success:")
			}
			time.Sleep(interval)
		}
	}
}
