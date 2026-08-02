// Agent UI: desktop settings app (user session). Pairing, API URL, local agent status.
// Build: go build -o agent-ui.exe ./cmd/agent-ui
// Requires CGO + a C compiler on Windows for Fyne; install MinGW/TDM-gcc if build fails.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/google/uuid"

	"remoteworkagent/api"
	"remoteworkagent/auth"
	"remoteworkagent/config"
	"remoteworkagent/localservice"
)

func main() {
	if exe, err := os.Executable(); err == nil {
		config.SetConfigBaseDir(filepath.Dir(exe))
	}

	a := app.NewWithID("com.remotework.agent.ui")
	w := a.NewWindow("Remote Work Agent")
	w.Resize(fyne.NewSize(560, 480))

	statusBox := widget.NewLabel("Loading…")
	statusBox.Wrapping = fyne.TextWrapWord
	hostname, _ := os.Hostname()
	hostLine := widget.NewLabel(fmt.Sprintf("This PC: %s · %s", hostname, runtime.GOOS))

	refreshStatus := func() {
		client := &http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get("http://" + localservice.DefaultAddr + "/status")
		if err != nil {
			statusBox.SetText("Agent service not reachable at http://" + localservice.DefaultAddr + "/status\n\n" +
				"Start the Remote Work Agent Windows service, then click Refresh.\n\n" + err.Error())
			return
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			statusBox.SetText("HTTP " + resp.Status + "\n" + string(body))
			return
		}
		var s localservice.Snapshot
		if json.Unmarshal(body, &s) != nil {
			statusBox.SetText(string(body))
			return
		}
		paired := s.Paired
		if !paired && strings.TrimSpace(s.UserID) != "" {
			paired = true
		}
		pairedLine := "Not paired — use the Pairing tab."
		if paired && s.LoopsRunning {
			pairedLine = "Paired · telemetry active."
		} else if paired {
			pairedLine = "Paired (telemetry may resume within ~15 seconds)."
		}
		statusBox.SetText(fmt.Sprintf(
			"Status: %s\n\n"+
				"Backend: %s\n\n"+
				"Device ID: %s\n\n"+
				"User ID: %s\n\n"+
				"Last heartbeat: %s\n\n"+
				"Heartbeat error: %s",
			pairedLine,
			orDash(s.BaseURL),
			orDash(s.DeviceID),
			orDash(s.UserID),
			orDash(s.LastHeartbeat),
			orDash(s.HeartbeatError),
		))
	}

	logoutMsg := widget.NewLabel("")
	logoutMsg.Wrapping = fyne.TextWrapWord
	logoutBtn := widget.NewButton("Logout (unlink this device)", func() {
		logoutMsg.SetText("")
		cfg, err := config.LoadConfig()
		if err != nil {
			logoutMsg.SetText(err.Error())
			return
		}
		config.ClearPairingState(cfg)
		if err := config.SaveConfig(cfg); err != nil {
			logoutMsg.SetText(err.Error())
			return
		}
		am, _ := auth.NewAuthManager()
		if err := am.ClearStoredTokens(); err != nil {
			logoutMsg.SetText("Config cleared but failed to erase tokens: " + err.Error())
			refreshStatus()
			return
		}
		logoutMsg.SetText("Unlinked locally. Agent returns to standby within ~15 seconds (no restart needed).")
		refreshStatus()
	})

	home := container.NewVBox(
		widget.NewLabel("Connection and identity reported by the running agent service."),
		hostLine,
		widget.NewButton("Refresh from agent", refreshStatus),
		logoutBtn,
		logoutMsg,
		statusBox,
	)

	pairingEntry := widget.NewPasswordEntry()
	pairingEntry.SetPlaceHolder("Pairing code from mobile app")
	pairOut := widget.NewLabel("")
	pairOut.Wrapping = fyne.TextWrapWord
	pairBtn := widget.NewButton("Register this device", func() {
		pairOut.SetText("Working…")
		msg := runPairing(strings.TrimSpace(pairingEntry.Text), refreshStatus)
		pairOut.SetText(msg)
	})
	pairTab := container.NewVBox(
		widget.NewLabel("Get a code from the mobile app (employee account), then enter it here."),
		pairingEntry,
		pairBtn,
		pairOut,
	)

	cfg0, _ := config.LoadConfig()
	baseEntry := widget.NewEntry()
	baseEntry.SetText(cfg0.BaseURL)
		baseEntry.SetPlaceHolder("http://localhost:5000")
	settingsMsg := widget.NewLabel("")
	settingsMsg.Wrapping = fyne.TextWrapWord
	saveBaseBtn := widget.NewButton("Save API base URL", func() {
		cfg, err := config.LoadConfig()
		if err != nil {
			settingsMsg.SetText(err.Error())
			return
		}
		cfg.BaseURL = strings.TrimSpace(baseEntry.Text)
		if err := config.SaveConfig(cfg); err != nil {
			settingsMsg.SetText(err.Error())
			return
		}
		settingsMsg.SetText("Saved. Restart the agent service to apply if it was already running.")
	})
	testBtn := widget.NewButton("Test connection (GET /health)", func() {
		base := strings.TrimSpace(baseEntry.Text)
		if base == "" {
			base = config.ResolveBaseURL(&config.AgentConfig{})
		} else {
			base = config.ResolveBaseURL(&config.AgentConfig{BaseURL: base})
		}
		c := &http.Client{Timeout: 8 * time.Second}
		resp, err := c.Get(strings.TrimRight(base, "/") + "/health")
		if err != nil {
			settingsMsg.SetText("Health check failed: " + err.Error())
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		settingsMsg.SetText(fmt.Sprintf("%s — %s", resp.Status, string(b)))
	})
	setTab := container.NewVBox(
		widget.NewLabel("Override API origin (optional). Env REMOTE_WORK_AGENT_API_URL still wins if set."),
		baseEntry,
		container.NewGridWithColumns(2, saveBaseBtn, testBtn),
		settingsMsg,
	)

	about := widget.NewLabel(fmt.Sprintf(
		"Remote Work Agent — settings\n\n"+
			"- The agent service loads agent_config.json from the folder next to its executable (same as this UI).\n"+
			"- Unpaired installs stay running in standby until you pair.\n"+
			"- Local status API: GET http://%s/status (when the service is running).",
		localservice.DefaultAddr,
	))
	about.Wrapping = fyne.TextWrapWord

	tabs := container.NewAppTabs(
		container.NewTabItem("Home", container.NewPadded(home)),
		container.NewTabItem("Pairing", container.NewPadded(pairTab)),
		container.NewTabItem("API settings", container.NewPadded(setTab)),
		container.NewTabItem("About", container.NewPadded(about)),
	)
	w.SetContent(tabs)

	refreshStatus()
	w.ShowAndRun()
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func runPairing(code string, onSuccess func()) string {
	if code == "" {
		return "Enter a pairing code."
	}
	cfg, err := config.LoadConfig()
	if err != nil {
		return err.Error()
	}
	baseURL := config.ResolveBaseURL(cfg)
	deviceID := cfg.DeviceID
	if deviceID == "" {
		deviceID = uuid.New().String()
	}
	host, _ := os.Hostname()
	regResp, err := api.RegisterDevice(baseURL, api.RegisterRequest{
		DeviceID:    deviceID,
		PairingCode: strings.ToUpper(code),
		Hostname:    host,
		OS:          runtime.GOOS,
	})
	if err != nil {
		return "Registration failed: " + err.Error()
	}
	authMgr, _ := auth.NewAuthManager()
	if authMgr != nil {
		_ = authMgr.SaveTokens(regResp.AccessToken, regResp.RefreshToken)
	}
	cfg.DeviceID = regResp.DeviceID
	cfg.UserID = regResp.UserID
	cfg.PairingCode = ""
	if err := config.SaveConfig(cfg); err != nil {
		return "Registered but could not save config: " + err.Error()
	}
	if onSuccess != nil {
		onSuccess()
	}
	return fmt.Sprintf("Success. Device %s linked to user %s — the agent picks this up automatically within ~15 seconds.",
		regResp.DeviceID, regResp.UserID)
}
