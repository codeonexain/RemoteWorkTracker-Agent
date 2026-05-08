package models

type ActivityLog struct {
	DeviceID    string `json:"deviceId"`
	UserID      string `json:"userId"`
	App         string `json:"app"`
	WindowTitle string `json:"windowTitle"`
	StartTime   string `json:"startTime"`
	EndTime     string `json:"endTime"`
	Duration    int    `json:"duration"`
	IsIdle      bool   `json:"isIdle,omitempty"`
}
