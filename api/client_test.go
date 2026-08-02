package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTryWithRefresh_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Fatalf("missing Bearer token, got %q", r.Header.Get("Authorization"))
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	client := NewAPIClient(srv.URL, "token")
	client.MaxRetries = 1
	_, err := TryWithRefresh(client, nil, "/api/v1/agent/heartbeat", map[string]interface{}{"foo": "bar"}, "")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestTryWithRefresh_401Refresh(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if strings.HasSuffix(r.URL.Path, "/refresh-token") {
			_ = json.NewEncoder(w).Encode(RefreshResponse{
				AccessToken:  "new-access",
				RefreshToken: "new-refresh",
			})
			return
		}
		if calls == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer new-access" {
			t.Fatalf("expected refreshed Bearer, got %q", r.Header.Get("Authorization"))
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	client := NewAPIClient(srv.URL, "token")
	client.MaxRetries = 1

	_, err := TryWithRefresh(client, nil, "/api/v1/agent/heartbeat", map[string]interface{}{"foo": "bar"}, "refresh-token")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client.AccessToken != "new-access" {
		t.Fatalf("expected access token updated, got %q", client.AccessToken)
	}
}
