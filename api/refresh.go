package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type RefreshRequest struct {
	RefreshToken string `json:"refreshToken"`
}

type RefreshResponse struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
}

func RefreshToken(baseURL, refreshToken string) (*RefreshResponse, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	url := baseURL + "/api/v1/agent/refresh-token"
	payload := RefreshRequest{RefreshToken: refreshToken}
	jsonData, err := json.Marshal(payload)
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
		return nil, fmt.Errorf("refresh failed: %s", resp.Status)
	}
	var refreshResp RefreshResponse
	err = json.NewDecoder(resp.Body).Decode(&refreshResp)
	if err != nil {
		return nil, err
	}
	return &refreshResp, nil
}
