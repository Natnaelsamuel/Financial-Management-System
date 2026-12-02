package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoutes(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		pingError  error
		wantPings  int
		wantStatus int
		wantCode   string
		wantAllow  string
	}{
		{name: "liveness ignores database", method: http.MethodGet, path: "/healthz", pingError: errors.New("database down"), wantStatus: http.StatusOK},
		{name: "readiness", method: http.MethodGet, path: "/readyz", wantPings: 1, wantStatus: http.StatusOK},
		{name: "database unavailable", method: http.MethodGet, path: "/readyz", pingError: errors.New("sensitive connection details"), wantPings: 1, wantStatus: http.StatusServiceUnavailable, wantCode: "service_unavailable"},
		{name: "unknown route", method: http.MethodGet, path: "/sensitive-url-path", wantStatus: http.StatusNotFound, wantCode: "not_found"},
		{name: "wrong method", method: http.MethodPost, path: "/readyz", wantStatus: http.StatusMethodNotAllowed, wantCode: "method_not_allowed", wantAllow: "GET"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, nil))
			pings := 0
			handler := New(logger, func(ctx context.Context) error {
				pings++
				if _, hasDeadline := ctx.Deadline(); !hasDeadline {
					t.Error("database ping has no deadline")
				}
				return test.pingError
			})

			req := httptest.NewRequest(test.method, test.path+"?token=sensitive-query-value", nil)
			req.Header.Set(requestIDHeader, "client-provided-id")
			req.Header.Set("Authorization", "Bearer sensitive-auth-value")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)

			if pings != test.wantPings || response.Code != test.wantStatus {
				t.Fatalf("got %d pings and status %d, want %d pings and status %d", pings, response.Code, test.wantPings, test.wantStatus)
			}
			if got := response.Header().Get("Allow"); got != test.wantAllow {
				t.Errorf("Allow = %q, want %q", got, test.wantAllow)
			}
			if got := response.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q", got)
			}
			id := response.Header().Get(requestIDHeader)
			if id == "" || id == "client-provided-id" {
				t.Fatalf("expected server-generated request ID, got %q", id)
			}
			if test.wantCode == "" {
				var body statusResponse
				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.Status != "ok" {
					t.Fatalf("invalid success body: %s", response.Body)
				}
			} else {
				var body errorResponse
				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil ||
					body.Error.Code != test.wantCode || body.Error.RequestID != id ||
					body.Error.Message == "" || body.Error.Details == nil {
					t.Fatalf("invalid error body: %s", response.Body)
				}
			}

			var entry struct {
				RequestID string `json:"request_id"`
				Status    int    `json:"status"`
				Route     string `json:"route"`
			}
			if err := json.Unmarshal(logs.Bytes(), &entry); err != nil || entry.RequestID != id || entry.Status != test.wantStatus {
				t.Fatalf("invalid request log: %s", &logs)
			}
			if test.wantStatus != http.StatusNotFound && test.wantStatus != http.StatusMethodNotAllowed && entry.Route != test.path {
				t.Errorf("logged route = %q, want %q", entry.Route, test.path)
			}
			if strings.Contains(response.Body.String(), "sensitive") || strings.Contains(logs.String(), "sensitive") {
				t.Error("request or database details were exposed")
			}
		})
	}
}
