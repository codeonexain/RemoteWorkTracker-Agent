package idle

import (
	"context"
	"remoteworkagent/api"
	"remoteworkagent/auth"
	"remoteworkagent/config"
	"remoteworkagent/tracker"
	"time"

	"github.com/sirupsen/logrus"
)

const idleReportThresholdSec = 60

func StartIdleLoop(ctx context.Context, client *api.APIClient, cfg *config.AgentConfig, authMgr *auth.AuthManager, interval time.Duration) {
	for {
		select {
		case <-ctx.Done():
			logrus.Info("Idle loop shutting down.")
			return
		default:
			idleSec, _ := tracker.GetIdleDuration()
			if idleSec < idleReportThresholdSec {
				time.Sleep(interval)
				continue
			}
			payload := map[string]interface{}{
				"deviceId":     cfg.DeviceID,
				"userId":       cfg.UserID,
				"idleDuration": idleSec,
			}
			resp, err := api.TryWithRefresh(client, authMgr, "/api/v1/agent/idle", payload, "")
			if err != nil {
				logrus.WithError(err).Error("[Idle]")
			} else {
				logrus.WithField("response", string(resp)).Info("[Idle] Success")
			}
			time.Sleep(interval)
		}
	}
}
