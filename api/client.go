package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/ioutil"
	"net/http"
	"remoteworkagent/config"
	"strings"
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
	return c.PostWithHeaders(path, payload, nil)
}

func (c *APIClient) PostWithHeaders(path string, payload interface{}, extraHeaders map[string]string) ([]byte, error) {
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
	httpClient := c.Client
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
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
		for k, v := range extraHeaders {
			if strings.TrimSpace(k) == "" || strings.TrimSpace(v) == "" {
				continue
			}
			req.Header.Set(k, v)
		}

		resp, err := httpClient.Do(req)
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

		body, err := ioutil.ReadAll(resp.Body)
		resp.Body.Close()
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

		if resp.StatusCode == http.StatusUnauthorized {
			return nil, fmt.Errorf("API error 401: %s", string(body))
		}

		if resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("server error: %s", string(body))
			time.Sleep(time.Duration(attempt+1) * time.Second)
			continue
		}

		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
		}

		return body, nil
	}
	return nil, fmt.Errorf("request failed after %d attempts: %v", c.MaxRetries, lastErr)
}

// TryWithRefresh posts with Bearer access token; on 401 refreshes via
// POST /api/v1/agent/refresh-token and retries once. Clears stored tokens if refresh fails.
// When authMgr is non-nil, refreshed tokens are written back into memory + disk.
func TryWithRefresh(client *APIClient, authMgr interface {
	SaveTokens(access, refresh string) error
	GetRefreshToken() string
}, endpoint string, payload map[string]interface{}, refreshToken string) ([]byte, error) {
	return TryWithRefreshHeaders(client, authMgr, endpoint, payload, refreshToken, nil)
}

func TryWithRefreshHeaders(client *APIClient, authMgr interface {
	SaveTokens(access, refresh string) error
	GetRefreshToken() string
}, endpoint string, payload map[string]interface{}, refreshToken string, extraHeaders map[string]string) ([]byte, error) {
	resp, err := client.PostWithHeaders(endpoint, payload, extraHeaders)
	if err == nil || !isUnauthorized(err) {
		return resp, err
	}

	rt := strings.TrimSpace(refreshToken)
	if authMgr != nil {
		if t := strings.TrimSpace(authMgr.GetRefreshToken()); t != "" {
			rt = t
		}
	}
	if rt == "" {
		_ = config.DeleteTokens()
		client.AccessToken = ""
		return nil, errors.New("unauthorized and no refresh token; tokens cleared")
	}

	refreshResp, rerr := RefreshToken(client.BaseURL, rt)
	if rerr != nil {
		_ = config.DeleteTokens()
		client.AccessToken = ""
		return nil, errors.New("token refresh failed: " + rerr.Error() + "; tokens cleared")
	}
	if authMgr != nil {
		_ = authMgr.SaveTokens(refreshResp.AccessToken, refreshResp.RefreshToken)
	} else {
		_ = config.SaveTokens(refreshResp.AccessToken, refreshResp.RefreshToken)
	}
	client.AccessToken = refreshResp.AccessToken
	return client.PostWithHeaders(endpoint, payload, extraHeaders)
}

func isUnauthorized(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "401") || strings.Contains(msg, "unauthorized")
}
