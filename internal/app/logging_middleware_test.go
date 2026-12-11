package app

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aws/aws-lambda-go/lambdacontext"
	"micup.live/server/internal/logging"
)

func newBufferLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(buf, nil)).With("service", "test")
}

func decodeLogRecords(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var records []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("log line is not JSON: %q: %v", line, err)
		}
		records = append(records, record)
	}
	return records
}

func TestLoggingMiddlewareAccessLogLevels(t *testing.T) {
	tests := []struct {
		name      string
		path      string
		status    int
		wantLevel string
		wantLines int
	}{
		{"success is info", "/api/v1/ping", http.StatusOK, "INFO", 1},
		{"client error is warn", "/api/v1/ping", http.StatusNotFound, "WARN", 1},
		{"server error is error", "/api/v1/ping", http.StatusInternalServerError, "ERROR", 1},
		{"healthy healthz is quiet", "/healthz", http.StatusOK, "", 0},
		{"failing healthz is logged", "/healthz", http.StatusServiceUnavailable, "ERROR", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			handler := loggingMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
			}))
			req := httptest.NewRequest(http.MethodGet, tt.path+"?token=secret-value", nil)
			req = req.WithContext(logging.WithLogger(req.Context(), newBufferLogger(&buf)))
			handler.ServeHTTP(httptest.NewRecorder(), req)

			if strings.Contains(buf.String(), "secret-value") {
				t.Fatalf("query string leaked into logs: %s", buf.String())
			}
			records := decodeLogRecords(t, &buf)
			if len(records) != tt.wantLines {
				t.Fatalf("got %d log lines, want %d: %v", len(records), tt.wantLines, records)
			}
			if tt.wantLines == 0 {
				return
			}
			record := records[0]
			if record["level"] != tt.wantLevel || record["msg"] != "http request" ||
				record["method"] != http.MethodGet || record["path"] != tt.path ||
				record["status"] != float64(tt.status) || record["service"] != "test" {
				t.Fatalf("unexpected record: %v", record)
			}
			if id, _ := record["request_id"].(string); id == "" {
				t.Fatalf("missing request_id: %v", record)
			}
			if _, ok := record["duration_ms"]; !ok {
				t.Fatalf("missing duration_ms: %v", record)
			}
			if record["client_ip"] != "192.0.2.1" {
				t.Fatalf("client_ip = %v", record["client_ip"])
			}
		})
	}
}

func TestLoggingMiddlewareInjectsRequestScopedLogger(t *testing.T) {
	var buf bytes.Buffer
	handler := loggingMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logging.FromContext(r.Context()).Info("inside handler", "user_id", "u1")
		w.WriteHeader(http.StatusNoContent)
	}))
	ctx := lambdacontext.NewContext(
		logging.WithLogger(context.Background(), newBufferLogger(&buf)),
		&lambdacontext.LambdaContext{AwsRequestID: "aws-req-42"},
	)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/things", nil).WithContext(ctx)
	handler.ServeHTTP(httptest.NewRecorder(), req)

	records := decodeLogRecords(t, &buf)
	if len(records) != 2 {
		t.Fatalf("got %d records, want 2: %v", len(records), records)
	}
	for _, record := range records {
		if record["request_id"] != "aws-req-42" || record["method"] != http.MethodPost || record["path"] != "/api/v1/things" {
			t.Fatalf("record missing correlation fields: %v", record)
		}
	}
	if records[0]["msg"] != "inside handler" || records[0]["user_id"] != "u1" {
		t.Fatalf("unexpected handler record: %v", records[0])
	}
}

func TestRequestIDFallsBackToRandomValue(t *testing.T) {
	first, second := requestID(context.Background()), requestID(context.Background())
	if len(first) != 16 || first == second {
		t.Fatalf("expected distinct 16-char IDs, got %q and %q", first, second)
	}
}
