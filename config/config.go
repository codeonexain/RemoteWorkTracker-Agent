package config

import (
	"encoding/json"
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
)

type AgentConfig struct {
	DeviceID    string `json:"deviceId"`
	UserID      string `json:"userId"`
	PairingCode string `json:"pairingCode,omitempty"`
	BaseURL     string `json:"baseUrl,omitempty"`
}

// ResolveBaseURL returns the API origin without a trailing slash.
// Precedence: REMOTE_WORK_AGENT_API_URL, then config baseUrl, then localhost.
func ResolveBaseURL(cfg *AgentConfig) string {
	if v := strings.TrimSpace(os.Getenv("REMOTE_WORK_AGENT_API_URL")); v != "" {
		return strings.TrimRight(v, "/")
	}
	if cfg != nil {
		if u := strings.TrimSpace(cfg.BaseURL); u != "" {
			return strings.TrimRight(u, "/")
		}
	}
	return "http://localhost:5000"
}

const (
	configFile = "agent_config.json"
	// legacySampleUserID was shipped as a placeholder; never treat as a real user.
	legacySampleUserID = "dde118a6-6453-4a96-8062-1875e1582646"
)

// configBaseDir when set (e.g. agent-ui next to exe) loads agent_config.json from that directory.
var configBaseDir string

// SetConfigBaseDir sets the directory containing agent_config.json. Empty uses process CWD.
func SetConfigBaseDir(dir string) {
	configBaseDir = dir
}

func configFilePath() string {
	if configBaseDir != "" {
		return filepath.Join(configBaseDir, configFile)
	}
	return configFile
}

func LoadConfig() (*AgentConfig, error) {
	p := configFilePath()
	if _, err := os.Stat(p); os.IsNotExist(err) {
		return &AgentConfig{}, nil
	}
	data, err := ioutil.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var cfg AgentConfig
	err = json.Unmarshal(data, &cfg)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(strings.TrimSpace(cfg.UserID), legacySampleUserID) {
		cfg.UserID = ""
		_ = SaveConfig(&cfg)
	}
	return &cfg, nil
}

func SaveConfig(cfg *AgentConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return ioutil.WriteFile(configFilePath(), data, 0600)
}

// ClearPairingState empties persisted device and user linkage (after logout).
func ClearPairingState(cfg *AgentConfig) {
	cfg.UserID = ""
	cfg.DeviceID = ""
	cfg.PairingCode = ""
}
