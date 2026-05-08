package models

import (
	"encoding/json"
	"testing"
)

func TestActivityLogJSON(t *testing.T) {
	log := ActivityLog{
		DeviceID:    "dev1",
		UserID:      "user1",
		App:         "Chrome",
		WindowTitle: "Test Window",
		StartTime:   "2024-01-01T00:00:00Z",
		EndTime:     "2024-01-01T00:02:00Z",
		Duration:    120,
		IsIdle:      false,
	}
	data, err := json.Marshal(log)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	var out ActivityLog
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if out.DeviceID != log.DeviceID || out.UserID != log.UserID || out.App != log.App {
		t.Errorf("Unmarshal mismatch: got %+v, want %+v", out, log)
	}
}
