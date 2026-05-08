package config

import (
	"encoding/json"
	"io/ioutil"
	"os"
)

type AgentConfig struct {
	DeviceID    string `json:"deviceId"`
	UserID      string `json:"userId"`
	PairingCode string `json:"pairingCode,omitempty"`
}

const (
	configFile = "agent_config.json"
)

func LoadConfig() (*AgentConfig, error) {
	if _, err := os.Stat(configFile); os.IsNotExist(err) {
		return &AgentConfig{}, nil
	}
	data, err := ioutil.ReadFile(configFile)
	if err != nil {
		return nil, err
	}
	var cfg AgentConfig
	err = json.Unmarshal(data, &cfg)
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}

func SaveConfig(cfg *AgentConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return ioutil.WriteFile(configFile, data, 0600)
}
