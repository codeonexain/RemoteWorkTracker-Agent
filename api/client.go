package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/ioutil"
	"net/http"
	"remoteworkagent/config"
	"time"

	"github.com/sirupsen/logrus"
)

type APIClient struct {
	BaseURL     string
	AccessToken string
	Client      *http.Client
	MaxRetries  int
}

func NewAPIClient(baseURL, accessToken string) *APIClient {
	return &APIClient{
		BaseURL:     baseURL,
		AccessToken: accessToken,
		Client:      &http.Client{Timeout: 10 * time.Second},
		MaxRetries:  3,
	}
}

func (c *APIClient) Post(path string, payload interface{}) ([]byte, error) {
	url := c.BaseURL + path
	jsonData, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	logrus.WithFields(logrus.Fields{
		"method":  "POST",
		"url":     url,
		"payload": string(jsonData),
	}).Debug("API request prepared")

	var lastErr error
	for attempt := 0; attempt < c.MaxRetries; attempt++ {
		logrus.WithFields(logrus.Fields{
			"url":     url,
			"attempt": attempt + 1,
		}).Debug("API request attempt")
		req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		if c.AccessToken != "" {
			req.Header.Set("Authorization", "Bearer "+c.AccessToken)
		}

		resp, err := c.Client.Do(req)
		if err != nil {
			lastErr = err
			logrus.WithFields(logrus.Fields{
				"url":     url,
				"attempt": attempt + 1,
				"error":   err,
			}).Debug("API request transport error")
			time.Sleep(time.Duration(attempt+1) * time.Second)
			continue
		}
		defer resp.Body.Close()

		body, err := ioutil.ReadAll(resp.Body)
		if err != nil {
			lastErr = err
			logrus.WithFields(logrus.Fields{
				"url":     url,
				"attempt": attempt + 1,
				"error":   err,
			}).Debug("API response read error")
			time.Sleep(time.Duration(attempt+1) * time.Second)
			continue
		}
		logrus.WithFields(logrus.Fields{
			"url":         url,
			"status_code": resp.StatusCode,
			"body":        string(body),
		}).Debug("API response received")

		if resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("server error: %s", string(body))
			time.Sleep(time.Duration(attempt+1) * time.Second)
			continue
		}

		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("API error: %s", string(body))
		}

		return body, nil
	}
	return nil, fmt.Errorf("request failed after %d attempts: %v", c.MaxRetries, lastErr)
}

func TryWithRefresh(client *APIClient, cfg *config.AgentConfig, endpoint string, payload map[string]interface{}, refreshToken string) ([]byte, error) {
	resp, err := client.Post(endpoint, payload)
	if err != nil && isUnauthorized(err) && refreshToken != "" {
		refreshResp, rerr := RefreshToken(client.BaseURL, refreshToken)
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
