package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveAndLoadConfig(t *testing.T) {
	cfg := &AgentConfig{DeviceID: "dev123", UserID: "user456"}
	file := "test_agent_config.json"
	defer os.Remove(file)

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	f, err := os.Open(file)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer f.Close()
	var loaded AgentConfig
	if err := json.NewDecoder(f).Decode(&loaded); err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if loaded.DeviceID != cfg.DeviceID || loaded.UserID != cfg.UserID {
		t.Errorf("Loaded config mismatch: got %+v, want %+v", loaded, cfg)
	}
}

func TestLoadConfigClearsLegacySampleUserID(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { SetConfigBaseDir("") })
	SetConfigBaseDir(dir)
	raw := []byte(`{"deviceId":"","userId":"` + legacySampleUserID + `","pairingCode":"ABCD1234","baseUrl":""}`)
	if err := os.WriteFile(filepath.Join(dir, configFile), raw, 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UserID != "" {
		t.Fatalf("expected empty userId, got %q", cfg.UserID)
	}
	data, err := os.ReadFile(filepath.Join(dir, configFile))
	if err != nil {
		t.Fatal(err)
	}
	var saved AgentConfig
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.UserID != "" {
		t.Fatalf("persisted config still had userId: %q", saved.UserID)
	}
}

func TestSaveTokensAndLoadTokens(t *testing.T) {

	access, refresh := "access-token", "refresh-token"
	err := SaveTokens(access, refresh)
	if err != nil {
		t.Skip("Skipping token test: Credential Manager not available")
	}
	a, r, err := LoadTokens()
	if err != nil {
		t.Errorf("LoadTokens failed: %v", err)
	}
	if a != access || r != refresh {
		t.Errorf("Tokens mismatch: got %s/%s, want %s/%s", a, r, access, refresh)
	}
}
