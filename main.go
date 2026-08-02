package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"remoteworkagent/api"
	"remoteworkagent/auth"
	"remoteworkagent/config"
	"remoteworkagent/heartbeat"
	"remoteworkagent/idle"
	"remoteworkagent/localservice"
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
	if exe, err := os.Executable(); err == nil {
		config.SetConfigBaseDir(filepath.Dir(exe))
	}

	cfg0, err := config.LoadConfig()
	if err != nil {
		cfg0 = &config.AgentConfig{}
	}
	base0 := config.ResolveBaseURL(cfg0)
	localservice.UpdateIdentity(cfg0.DeviceID, cfg0.UserID, base0, false)
	if err := localservice.Serve(p.ctx, localservice.DefaultAddr); err != nil {
		logrus.WithError(err).Warn("Local status server (GET /status) could not start; agent UI live status will be unavailable")
	}

	logrus.Info("Agent service running; standby until paired (configure via agent-ui or agent_config.json)")

	for {
		if p.ctx.Err() != nil {
			logrus.Info("Service stopped.")
			return
		}

		cfg, err := config.LoadConfig()
		if err != nil {
			logrus.WithError(err).Error("Failed to load config; retry in 15s")
			sleepOrDone(p.ctx, 15*time.Second)
			continue
		}
		baseURL := config.ResolveBaseURL(cfg)

		if os.Getenv("AGENT_STDIN_PAIRING") == "1" && cfg.UserID == "" && cfg.PairingCode == "" && service.Interactive() {
			if err := promptAndSavePairingCode(cfg); err != nil {
				logrus.WithError(err).Warn("stdin pairing skipped or failed")
			}
			continue
		}

		authMgr, _ := auth.NewAuthManager()
		if err := maybeRegisterFromConfig(cfg, baseURL, authMgr); err != nil {
			logrus.WithError(err).Warn("Registration failed")
		}
		cfg, _ = config.LoadConfig()
		authMgr, _ = auth.NewAuthManager()
		baseURL = config.ResolveBaseURL(cfg)

		if !isPaired(cfg, authMgr.GetAccessToken()) {
			localservice.UpdateIdentity(cfg.DeviceID, cfg.UserID, baseURL, false)
			sleepOrDone(p.ctx, 10*time.Second)
			continue
		}

		logrus.WithFields(logrus.Fields{"deviceId": cfg.DeviceID, "baseURL": baseURL}).Info("Agent paired; starting telemetry loops")

		runPairedWork(p, cfg, baseURL, authMgr)

		cfg2, err := config.LoadConfig()
		if err != nil {
			cfg2 = &config.AgentConfig{}
		}
		localservice.UpdateIdentity(cfg2.DeviceID, cfg2.UserID, config.ResolveBaseURL(cfg2), false)
		logrus.Info("Telemetry stopped; standby (paired state cleared or logout)")
	}
}

func sleepOrDone(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func isPaired(cfg *config.AgentConfig, accessToken string) bool {
	return strings.TrimSpace(cfg.UserID) != "" && strings.TrimSpace(accessToken) != ""
}

func canAttemptRegisterViaConfig(cfg *config.AgentConfig) bool {
	return strings.TrimSpace(cfg.PairingCode) != ""
}

func maybeRegisterFromConfig(cfg *config.AgentConfig, baseURL string, authMgr *auth.AuthManager) error {
	if isPaired(cfg, authMgr.GetAccessToken()) || !canAttemptRegisterViaConfig(cfg) {
		return nil
	}
	return registerAgentDevice(cfg, baseURL, authMgr)
}

func registerAgentDevice(cfg *config.AgentConfig, baseURL string, authMgr *auth.AuthManager) error {
	deviceID := cfg.DeviceID
	if deviceID == "" {
		deviceID = uuid.New().String()
	}
	pairingCode := strings.ToUpper(strings.TrimSpace(cfg.PairingCode))
	if pairingCode == "" {
		return errors.New("register: pairingCode is required (userId-only registration is not supported)")
	}
	hostname, _ := os.Hostname()
	regReq := api.RegisterRequest{
		DeviceID:    deviceID,
		PairingCode: pairingCode,
		Hostname:    hostname,
		OS:          runtime.GOOS,
	}
	logrus.WithFields(logrus.Fields{
		"DeviceID": regReq.DeviceID, "PairingCode": regReq.PairingCode,
	}).Info("Registering device with pairing code")
	regResp, err := api.RegisterDevice(baseURL, regReq)
	if err != nil {
		return err
	}
	cfg.DeviceID = regResp.DeviceID
	cfg.UserID = regResp.UserID
	cfg.PairingCode = ""
	if err := config.SaveConfig(cfg); err != nil {
		return err
	}
	if err := authMgr.SaveTokens(regResp.AccessToken, regResp.RefreshToken); err != nil {
		return err
	}
	return nil
}

func runPairedWork(p *program, cfg *config.AgentConfig, baseURL string, authMgr *auth.AuthManager) {
	loopsCtx, cancelLoops := context.WithCancel(p.ctx)
	defer cancelLoops()

	p.flushCh = make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(4)

	go func() {
		defer wg.Done()
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-loopsCtx.Done():
				return
			case <-ticker.C:
				c2, err := config.LoadConfig()
				if err != nil {
					continue
				}
				a2, _ := auth.NewAuthManager()
				if !isPaired(c2, a2.GetAccessToken()) {
					cancelLoops()
					return
				}
			}
		}
	}()

	client := api.NewAPIClient(baseURL, authMgr.GetAccessToken())
	localservice.UpdateIdentity(cfg.DeviceID, cfg.UserID, baseURL, true)

	go func() {
		defer wg.Done()
		heartbeat.StartHeartbeatLoop(loopsCtx, client, cfg, authMgr, 30*time.Second)
	}()
	go func() {
		defer wg.Done()
		activityLoop(loopsCtx, client, cfg, authMgr, p.flushCh)
	}()
	go func() {
		defer wg.Done()
		idle.StartIdleLoop(loopsCtx, client, cfg, authMgr, 20*time.Second)
	}()

	wg.Wait()
	logrus.Info("Waiting for loops to finish after cancel...")
	close(p.flushCh)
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

func activityLoop(ctx context.Context, client *api.APIClient, cfg *config.AgentConfig, authMgr *auth.AuthManager, flushCh chan struct{}) {
	var lastTitle string
	var startTime time.Time
	var batch []models.ActivityLog
	var mu sync.Mutex
	batchInterval := 30 * time.Second
	flush := func() {
		mu.Lock()
		if len(batch) == 0 {
			mu.Unlock()
			return
		}
		toSend := make([]models.ActivityLog, len(batch))
		copy(toSend, batch)
		batch = nil
		mu.Unlock()
		payload := map[string]interface{}{
			"activities": toSend,
		}
		raw, _ := json.Marshal(toSend)
		sum := sha256.Sum256(raw)
		idemKey := fmt.Sprintf("act-%s-%s", cfg.DeviceID, hex.EncodeToString(sum[:8]))
		headers := map[string]string{"Idempotency-Key": idemKey}
		resp, err := api.TryWithRefreshHeaders(client, authMgr, "/api/v1/agent/activity", payload, "", headers)
		if err != nil {
			logrus.WithError(err).Error("[Activity Batch] Error:")
			mu.Lock()
			batch = append(toSend, batch...)
			mu.Unlock()
			return
		}
		logrus.WithField("response", string(resp)).Info("[Activity Batch] Success:")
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
