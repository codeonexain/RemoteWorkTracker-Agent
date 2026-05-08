package main

import (
	"bufio"
	"context"
	"errors"
	"os"
	"os/signal"
	"remoteworkagent/api"
	"remoteworkagent/auth"
	"remoteworkagent/config"
	"remoteworkagent/heartbeat"
	"remoteworkagent/idle"
	"remoteworkagent/models"
	"remoteworkagent/tracker"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/kardianos/service"
	"github.com/sirupsen/logrus"
)

const (
	baseURL = "http://localhost:3000"
)

type program struct {
	ctx     context.Context
	cancel  context.CancelFunc
	wait    sync.WaitGroup
	flushCh chan struct{}
}

func isDryRunMode() bool {
	for _, arg := range os.Args[1:] {
		if arg == "--dry-run" || arg == "dry-run" {
			return true
		}
	}
	return false
}

func isServiceControlArg(arg string) bool {
	switch arg {
	case "install", "uninstall", "start", "stop", "restart", "status":
		return true
	default:
		return false
	}
}

func (p *program) Start(s service.Service) error {
	logrus.Info("Service starting...")
	p.ctx, p.cancel = context.WithCancel(context.Background())
	p.flushCh = make(chan struct{})
	p.wait.Add(1)
	go p.run()
	return nil
}
func (p *program) run() {
	defer p.wait.Done()
	if isDryRunMode() {
		logrus.Info("Dry-run mode enabled: backend/API calls are disabled; logging local readings only.")
		runDryRunLoops(p.ctx)
		return
	}
	cfg, err := config.LoadConfig()
	if err != nil {
		logrus.WithError(err).Fatal("Failed to load config")
	}
	if cfg.UserID == "" && cfg.PairingCode == "" {
		if err := promptAndSavePairingCode(cfg); err != nil {
			logrus.WithError(err).Error("Agent onboarding incomplete")
			return
		}
	}
	authMgr, err := auth.NewAuthManager()
	if err != nil {
		logrus.WithError(err).Warn("No tokens found, will register device.")
	}
	if cfg.DeviceID == "" || (authMgr == nil || authMgr.GetAccessToken() == "") || (cfg.UserID == "" && cfg.PairingCode == "") {
		deviceId := uuid.New().String()
		userId := cfg.UserID
		pairingCode := cfg.PairingCode
		hostname, _ := os.Hostname()
		regReq := api.RegisterRequest{
			DeviceID:    deviceId,
			UserID:      userId,
			PairingCode: pairingCode,
			Hostname:    hostname,
			OS:          runtime.GOOS,
		}
		if regReq.UserID == "" && regReq.PairingCode == "" {
			logrus.Error("Registration requires userId or pairingCode in agent_config.json")
			return
		}
		logrus.WithFields(logrus.Fields{
			"DeviceID":    regReq.DeviceID,
			"UserID":      regReq.UserID,
			"PairingCode": regReq.PairingCode,
			"Hostname":    regReq.Hostname,
			"OS":          regReq.OS,
		}).Info("Registering device with payload")
		regResp, err := api.RegisterDevice(baseURL, regReq)
		if err != nil {
			logrus.WithError(err).Fatal("Device registration failed")
		}
		cfg.DeviceID = regResp.DeviceID
		cfg.UserID = regResp.UserID
		cfg.PairingCode = ""
		_ = config.SaveConfig(cfg)

		cfg, _ = config.LoadConfig()
		if authMgr == nil {
			authMgr, _ = auth.NewAuthManager()
		}
		if authMgr != nil {
			_ = authMgr.SaveTokens(regResp.AccessToken, regResp.RefreshToken)
		} else {
			logrus.Error("AuthManager is nil after registration; cannot save tokens. Agent will exit.")
			return
		}
	}
	logrus.WithField("deviceId", cfg.DeviceID).Info("Agent initialized")
	if authMgr == nil {
		logrus.Error("AuthManager is nil after registration; cannot continue. Agent will exit.")
		return
	}
	client := api.NewAPIClient(baseURL, authMgr.GetAccessToken())
	p.wait.Add(3)
	go func() {
		defer p.wait.Done()
		heartbeat.StartHeartbeatLoop(p.ctx, client, cfg, authMgr.GetAccessToken(), 30*time.Second)
	}()
	go func() { defer p.wait.Done(); activityLoop(p.ctx, client, cfg, authMgr, p.flushCh) }()
	go func() {
		defer p.wait.Done()
		idle.StartIdleLoop(p.ctx, client, cfg, authMgr.GetAccessToken(), 20*time.Second)
	}()
	<-p.ctx.Done()
	logrus.Info("Service context cancelled, waiting for loops to finish...")
	close(p.flushCh)
	p.wait.Wait()
	logrus.Info("Service stopped.")
}

func runDryRunLoops(ctx context.Context) {
	var dryWait sync.WaitGroup
	dryWait.Add(3)

	go func() {
		defer dryWait.Done()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				logrus.Info("[DryRun Heartbeat] loop shutting down.")
				return
			case t := <-ticker.C:
				logrus.WithField("timestamp", t.Format(time.RFC3339)).Info("[DryRun Heartbeat] online")
			}
		}
	}()

	go func() {
		defer dryWait.Done()
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				logrus.Info("[DryRun Idle] loop shutting down.")
				return
			case <-ticker.C:
				idleSec, err := tracker.GetIdleDuration()
				if err != nil {
					logrus.WithError(err).Warn("[DryRun Idle] idle read failed")
					continue
				}
				logrus.WithField("idleDurationSec", idleSec).Info("[DryRun Idle] reading")
			}
		}
	}()

	go func() {
		defer dryWait.Done()
		var lastTitle string
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				logrus.Info("[DryRun Activity] loop shutting down.")
				return
			case <-ticker.C:
				title, err := tracker.GetActiveWindowTitle()
				if err != nil {
					logrus.WithError(err).Warn("[DryRun Activity] active window read failed")
					continue
				}
				if title != lastTitle {
					logrus.WithField("windowTitle", title).Info("[DryRun Activity] window changed")
					lastTitle = title
				}
			}
		}
	}()

	<-ctx.Done()
	dryWait.Wait()
}
func (p *program) Stop(s service.Service) error {
	logrus.Info("Service stopping...")
	if p.cancel != nil {
		p.cancel()
	}
	return nil
}
func main() {
	logrus.SetFormatter(&logrus.TextFormatter{FullTimestamp: true})
	logrus.SetOutput(os.Stdout)
	logrus.SetLevel(logrus.DebugLevel)
	logrus.Debug("Debug logging enabled")

	if isDryRunMode() {
		logrus.Info("Running in terminal dry-run mode. Press Ctrl+C to stop.")
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		runDryRunLoops(ctx)
		return
	}

	svcConfig := &service.Config{
		Name:        "RemoteWorkAgent",
		DisplayName: "Remote Work Agent",
		Description: "Tracks user activity and sends logs to backend.",
	}
	prg := &program{}
	s, err := service.New(prg, svcConfig)
	if err != nil {
		logrus.WithError(err).Fatal("Failed to create service")
	}
	if len(os.Args) > 1 && isServiceControlArg(os.Args[1]) {
		err = service.Control(s, os.Args[1])
		if err != nil {
			logrus.WithError(err).Fatal("Service control error")
		}
		return
	}
	if service.Interactive() {
		logrus.Info("Running in terminal mode. Press Ctrl+C to stop.")
		go func() {
			c := make(chan os.Signal, 1)
			signal.Notify(c, os.Interrupt, syscall.SIGTERM)
			<-c
			prg.Stop(s)
		}()
	}
	err = s.Run()
	if err != nil {
		logrus.WithError(err).Fatal("Service run error")
	}
}

func promptAndSavePairingCode(cfg *config.AgentConfig) error {
	if !service.Interactive() {
		return errors.New("pairing code is required in agent_config.json for non-interactive runs")
	}

	reader := bufio.NewReader(os.Stdin)
	logrus.Info("First-time onboarding: enter your pairing code from the web app")
	logrus.Info("Pairing code:")
	code, err := reader.ReadString('\n')
	if err != nil {
		return err
	}

	pairingCode := strings.ToUpper(strings.TrimSpace(code))
	if pairingCode == "" {
		return errors.New("empty pairing code")
	}

	cfg.PairingCode = pairingCode
	if err := config.SaveConfig(cfg); err != nil {
		return err
	}
	logrus.Info("Pairing code saved to local config")
	return nil
}

func tryWithRefresh(client *api.APIClient, endpoint string, payload map[string]interface{}, refreshToken string) ([]byte, error) {
	resp, err := client.Post(endpoint, payload)
	if err != nil && isUnauthorized(err) && refreshToken != "" {
		refreshResp, rerr := api.RefreshToken(baseURL, refreshToken)
		if rerr != nil {
			return nil, errors.New("token refresh failed: " + rerr.Error())
		}
		_ = config.SaveTokens(refreshResp.AccessToken, refreshResp.RefreshToken)
		client.AccessToken = refreshResp.AccessToken
		return client.Post(endpoint, payload)
	}
	return resp, err
}
func isUnauthorized(err error) bool {
	return err != nil && (contains(err.Error(), "401") || contains(err.Error(), "unauthorized"))
}
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || (len(s) > len(substr) && (s[:len(substr)] == substr || contains(s[1:], substr))))
}
func activityLoop(ctx context.Context, client *api.APIClient, cfg *config.AgentConfig, authMgr *auth.AuthManager, flushCh chan struct{}) {
	var lastTitle string
	var startTime time.Time
	var batch []models.ActivityLog
	var mu sync.Mutex
	batchInterval := 30 * time.Second
	flush := func() {
		if len(batch) == 0 {
			return
		}
		mu.Lock()
		toSend := make([]models.ActivityLog, len(batch))
		copy(toSend, batch)
		batch = nil
		mu.Unlock()
		payload := map[string]interface{}{
			"activities": toSend,
		}
		resp, err := api.TryWithRefresh(client, cfg, "/api/v1/agent/activity", payload, authMgr.GetAccessToken())
		if err != nil {
			logrus.WithError(err).Error("[Activity Batch] Error:")
		} else {
			logrus.WithField("response", string(resp)).Info("[Activity Batch] Success:")
		}
	}
	go func() {
		ticker := time.NewTicker(batchInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				flush()
			case <-flushCh:
				flush()
				return
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			logrus.Info("Activity loop shutting down.")
			return
		default:
			title, _ := tracker.GetActiveWindowTitle()
			if title != lastTitle {
				if lastTitle != "" {
					mu.Lock()
					batch = append(batch, models.ActivityLog{
						DeviceID:    cfg.DeviceID,
						UserID:      cfg.UserID,
						App:         lastTitle,
						WindowTitle: lastTitle,
						StartTime:   startTime.Format(time.RFC3339),
						EndTime:     time.Now().Format(time.RFC3339),
						Duration:    int(time.Since(startTime).Seconds()),
					})
					mu.Unlock()
				}
				lastTitle = title
				startTime = time.Now()
			}
			time.Sleep(5 * time.Second)
		}
	}
}
