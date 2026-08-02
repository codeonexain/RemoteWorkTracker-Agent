package auth

import (
	"errors"
	"remoteworkagent/api"
	"remoteworkagent/config"
	"sync"
)

type AuthManager struct {
	AccessToken  string
	RefreshToken string
	mu           sync.Mutex
}

func NewAuthManager() (*AuthManager, error) {
	access, refresh, err := config.LoadTokens()
	if err != nil {

		return &AuthManager{}, nil
	}
	return &AuthManager{AccessToken: access, RefreshToken: refresh}, nil
}

func (a *AuthManager) SaveTokens(access, refresh string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.AccessToken = access
	a.RefreshToken = refresh
	return config.SaveTokens(access, refresh)
}

func (a *AuthManager) RefreshIfNeeded(baseURL string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.RefreshToken == "" {
		return errors.New("no refresh token available")
	}
	resp, err := api.RefreshToken(baseURL, a.RefreshToken)
	if err != nil {
		return err
	}
	a.AccessToken = resp.AccessToken
	a.RefreshToken = resp.RefreshToken
	return config.SaveTokens(resp.AccessToken, resp.RefreshToken)
}

func (a *AuthManager) GetAccessToken() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.AccessToken
}

func (a *AuthManager) GetRefreshToken() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.RefreshToken
}

// ClearStoredTokens removes device tokens from the OS store and clears in-memory tokens.
func (a *AuthManager) ClearStoredTokens() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.AccessToken = ""
	a.RefreshToken = ""
	return config.DeleteTokens()
}
