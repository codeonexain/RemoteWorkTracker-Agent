package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const tokenFileName = ".agent_tokens.json"

type tokenStore struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
}

func tokenFilePath() string {
	if configBaseDir != "" {
		return filepath.Join(configBaseDir, tokenFileName)
	}
	return tokenFileName
}

// SaveTokensFile writes tokens next to agent_config.json so Windows service
// and interactive UI can share them (Credential Manager is per-account).
func SaveTokensFile(accessToken, refreshToken string) error {
	data, err := json.Marshal(tokenStore{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
	})
	if err != nil {
		return err
	}
	return os.WriteFile(tokenFilePath(), data, 0600)
}

func LoadTokensFile() (accessToken, refreshToken string, err error) {
	data, err := os.ReadFile(tokenFilePath())
	if err != nil {
		return "", "", err
	}
	var tokens tokenStore
	if err := json.Unmarshal(data, &tokens); err != nil {
		return "", "", err
	}
	return tokens.AccessToken, tokens.RefreshToken, nil
}

func DeleteTokensFile() error {
	err := os.Remove(tokenFilePath())
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
