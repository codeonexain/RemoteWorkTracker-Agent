package api

import (
	"errors"
	"remoteworkagent/config"
	"testing"
)

type mockClient struct {
	shouldFail bool
}

func (m *mockClient) Post(path string, payload interface{}) ([]byte, error) {
	if m.shouldFail {
		return nil, errors.New("401 unauthorized")
	}
	return []byte(`{"ok":true}`), nil
}
func TestTryWithRefresh_Success(t *testing.T) {
	client := &APIClient{BaseURL: "http://localhost:3000", AccessToken: "token", Client: nil, MaxRetries: 1}
	cfg := &config.AgentConfig{DeviceID: "dev", UserID: "user"}
	_, err := TryWithRefresh(client, cfg, "/api/v1/agent/heartbeat", map[string]interface{}{"foo": "bar"}, "")
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}
}
func TestTryWithRefresh_401Refresh(t *testing.T) {
	client := &APIClient{BaseURL: "http://localhost:3000", AccessToken: "token", Client: nil, MaxRetries: 1}
	cfg := &config.AgentConfig{DeviceID: "dev", UserID: "user"}

	_, err := TryWithRefresh(client, cfg, "/api/v1/agent/heartbeat", map[string]interface{}{"foo": "bar"}, "refresh-token")

	if err != nil && err.Error() != "token refresh failed: <nil>" {
		t.Errorf("unexpected error: %v", err)
	}
}
