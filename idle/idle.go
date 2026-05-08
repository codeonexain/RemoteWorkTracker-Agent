package idle

import (
	"context"
	"remoteworkagent/api"
	"remoteworkagent/config"
	"remoteworkagent/tracker"
	"time"

	"github.com/sirupsen/logrus"
)

func StartIdleLoop(ctx context.Context, client *api.APIClient, cfg *config.AgentConfig, refreshToken string, interval time.Duration) {
	for {
		select {
		case <-ctx.Done():
			logrus.Info("Idle loop shutting down.")
			return
		default:
			idleSec, _ := tracker.GetIdleDuration()
			payload := map[string]interface{}{
				"deviceId":     cfg.DeviceID,
				"idleDuration": idleSec,
			}
			resp, err := api.TryWithRefresh(client, cfg, "/api/v1/agent/idle", payload, refreshToken)
			if err != nil {
				logrus.WithError(err).Error("[Idle]")
			} else {
				logrus.WithField("response", string(resp)).Info("[Idle] Success")
			}
			time.Sleep(interval)
		}
	}
}
