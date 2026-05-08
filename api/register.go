package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type RegisterRequest struct {
	DeviceID    string `json:"deviceId"`
	UserID      string `json:"userId,omitempty"`
	PairingCode string `json:"pairingCode,omitempty"`
	Hostname    string `json:"hostname"`
	OS          string `json:"os"`
}

type RegisterResponse struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	DeviceID     string `json:"deviceId"`
	UserID       string `json:"userId"`
}

func RegisterDevice(baseURL string, req RegisterRequest) (*RegisterResponse, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	url := baseURL + "/api/v1/agent/register"
	jsonData, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("registration failed: %s", resp.Status)
	}
	var regResp RegisterResponse
	err = json.NewDecoder(resp.Body).Decode(&regResp)
	if err != nil {
		return nil, err
	}
	return &regResp, nil
}
