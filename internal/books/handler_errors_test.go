package books

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lancewilhelm/delb/internal/httpapi"
)

func TestBookHandlerErrorResponses(t *testing.T) {
	wrapped := fmt.Errorf("synthetic route failure: %w", httpapi.NewErrorWithData(
		http.StatusConflict, "Synthetic conflict", map[string]any{"revision": 4},
	))
	failure := errors.New("synthetic database failure")
	for _, test := range []struct {
		name     string
		err      error
		fallback string
		status   int
		response string
		wantLog  bool
	}{
		{
			name: "wrapped HTTP error overrides fallback", err: wrapped, fallback: "Failed to save",
			status:   http.StatusConflict,
			response: `{"data":{"revision":4},"message":"Synthetic conflict","statusCode":409,"statusMessage":"Synthetic conflict","success":false}`,
		},
		{
			name: "default 500", err: failure,
			status:   http.StatusInternalServerError,
			response: `{"message":"Internal Server Error","statusCode":500,"statusMessage":"Internal Server Error","success":false}`,
			wantLog:  true,
		},
		{
			name: "custom 500", err: failure, fallback: "Failed to save",
			status:   http.StatusInternalServerError,
			response: `{"message":"Failed to save","statusCode":500,"statusMessage":"Failed to save","success":false}`,
			wantLog:  true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, nil)).With("component", "books")
			svc := NewService(ServiceOptions{Logger: logger})
			response := httptest.NewRecorder()
			const logLabel = "synthetic action failed"
			if test.fallback == "" {
				svc.writeErr(response, logLabel, test.err)
			} else {
				svc.writeErrWithFallback(response, logLabel, test.fallback, test.err)
			}
			if got := strings.TrimSpace(response.Body.String()); response.Code != test.status || got != test.response {
				t.Fatalf("HTTP response = %d %s, want %d %s", response.Code, got, test.status, test.response)
			}
			if got := response.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
				t.Fatalf("Content-Type = %q", got)
			}
			if !test.wantLog {
				if logs.Len() != 0 {
					t.Fatalf("HTTP error was logged: %s", logs.String())
				}
				return
			}

			var log struct {
				Level     string `json:"level"`
				Message   string `json:"msg"`
				Error     string `json:"error"`
				Component string `json:"component"`
			}
			if err := json.Unmarshal(logs.Bytes(), &log); err != nil {
				t.Fatalf("expected one log entry: %v", err)
			}
			if log.Level != "ERROR" || log.Message != logLabel || log.Error != test.err.Error() || log.Component != "books" {
				t.Fatalf("unexpected log entry: %+v", log)
			}
		})
	}
}
