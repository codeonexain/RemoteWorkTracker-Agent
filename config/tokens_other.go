//go:build !windows

package config

import (
	"encoding/json"
	"os"
)

const tokenFile = ".agent_tokens.json"

type tokenStore struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
}

func SaveTokens(accessToken, refreshToken string) error {
	data, err := json.Marshal(tokenStore{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
	})
	if err != nil {
		return err
	}
	return os.WriteFile(tokenFile, data, 0600)
}

func LoadTokens() (accessToken, refreshToken string, err error) {
	data, err := os.ReadFile(tokenFile)
	if err != nil {
		return "", "", err
	}
	var tokens tokenStore
	if err := json.Unmarshal(data, &tokens); err != nil {
		return "", "", err
	}
	return tokens.AccessToken, tokens.RefreshToken, nil
}
