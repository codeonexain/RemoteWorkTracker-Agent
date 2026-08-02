package heartbeat

import (
	"context"
	"remoteworkagent/api"
	"remoteworkagent/auth"
	"remoteworkagent/config"
	"remoteworkagent/localservice"
	"time"

	"github.com/sirupsen/logrus"
)

func StartHeartbeatLoop(ctx context.Context, client *api.APIClient, cfg *config.AgentConfig, authMgr *auth.AuthManager, interval time.Duration) {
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
			resp, err := api.TryWithRefresh(client, authMgr, "/api/v1/agent/heartbeat", payload, "")
			if err != nil {
				localservice.MarkHeartbeatErr(err.Error())
				logrus.WithError(err).Error("[Heartbeat] Error:")
			} else {
				localservice.MarkHeartbeatOK()
				logrus.WithField("response", string(resp)).Info("[Heartbeat] Success:")
			}
			time.Sleep(interval)
		}
	}
}
