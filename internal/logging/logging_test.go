package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"log/slog"
	"strings"
	"testing"

	"github.com/aws/aws-lambda-go/lambdacontext"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func decodeLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var records []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("line is not JSON: %q: %v", line, err)
		}
		records = append(records, record)
	}
	return records
}

func TestFormatSelection(t *testing.T) {
	tests := []struct {
		name     string
		env      map[string]string
		wantJSON bool
	}{
		{"local defaults to text", nil, false},
		{"lambda defaults to json", map[string]string{"AWS_LAMBDA_FUNCTION_NAME": "api"}, true},
		{"explicit json locally", map[string]string{"LOG_FORMAT": "json"}, true},
		{"explicit text in lambda", map[string]string{"AWS_LAMBDA_FUNCTION_NAME": "api", "LOG_FORMAT": "TEXT"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			New(&buf, "svc", env(tt.env)).Info("hello", "k", "v")
			out := strings.TrimSpace(buf.String())
			if got := strings.HasPrefix(out, "{"); got != tt.wantJSON {
				t.Fatalf("json output = %v, want %v: %s", got, tt.wantJSON, out)
			}
			if !strings.Contains(out, "svc") || !strings.Contains(out, "hello") {
				t.Fatalf("output missing service or message: %s", out)
			}
		})
	}
}

func TestInvalidFormatWarnsAndFallsBack(t *testing.T) {
	var buf bytes.Buffer
	New(&buf, "svc", env(map[string]string{"LOG_FORMAT": "xml", "AWS_LAMBDA_FUNCTION_NAME": "api"})).Info("hello")
	records := decodeLines(t, &buf)
	if len(records) != 2 || records[0]["level"] != "WARN" || records[1]["msg"] != "hello" {
		t.Fatalf("unexpected records: %v", records)
	}
}

func TestParseLevel(t *testing.T) {
	tests := []struct {
		in      string
		want    slog.Level
		wantErr bool
	}{
		{"", slog.LevelInfo, false},
		{"debug", slog.LevelDebug, false},
		{" INFO ", slog.LevelInfo, false},
		{"warn", slog.LevelWarn, false},
		{"warning", slog.LevelWarn, false},
		{"Error", slog.LevelError, false},
		{"trace", slog.LevelInfo, true},
	}
	for _, tt := range tests {
		got, err := ParseLevel(tt.in)
		if got != tt.want || (err != nil) != tt.wantErr {
			t.Errorf("ParseLevel(%q) = %v, %v; want %v, err=%v", tt.in, got, err, tt.want, tt.wantErr)
		}
	}
}

func TestLevelFiltering(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf, "svc", env(map[string]string{"LOG_FORMAT": "json", "LOG_LEVEL": "warn"}))
	logger.Debug("debug")
	logger.Info("info")
	logger.Warn("warn")
	logger.Error("error")
	records := decodeLines(t, &buf)
	if len(records) != 2 || records[0]["msg"] != "warn" || records[1]["msg"] != "error" {
		t.Fatalf("unexpected records: %v", records)
	}
}

func TestInvalidLevelWarnsAndUsesInfo(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf, "svc", env(map[string]string{"LOG_FORMAT": "json", "LOG_LEVEL": "loud"}))
	logger.Debug("hidden")
	logger.Info("shown")
	records := decodeLines(t, &buf)
	if len(records) != 2 || records[0]["level"] != "WARN" || records[1]["msg"] != "shown" {
		t.Fatalf("unexpected records: %v", records)
	}
}

func TestJSONFields(t *testing.T) {
	var buf bytes.Buffer
	New(&buf, "api", env(map[string]string{"LOG_FORMAT": "json"})).Error("boom", "user_id", "u1", "error", "bad")
	records := decodeLines(t, &buf)
	if len(records) != 1 {
		t.Fatalf("records = %v", records)
	}
	want := map[string]any{"service": "api", "level": "ERROR", "msg": "boom", "user_id": "u1", "error": "bad"}
	for key, value := range want {
		if records[0][key] != value {
			t.Errorf("field %q = %v, want %v", key, records[0][key], value)
		}
	}
	if _, ok := records[0]["time"]; !ok {
		t.Error("missing time field")
	}
}

func TestContextPropagation(t *testing.T) {
	var buf bytes.Buffer
	base := New(&buf, "svc", env(map[string]string{"LOG_FORMAT": "json"}))
	ctx := WithLogger(context.Background(), base)
	ctx = With(ctx, "request_id", "req-1")
	ctx = With(ctx, "job_id", "job-1")
	FromContext(ctx).Info("work")
	records := decodeLines(t, &buf)
	if len(records) != 1 || records[0]["request_id"] != "req-1" || records[0]["job_id"] != "job-1" || records[0]["service"] != "svc" {
		t.Fatalf("unexpected records: %v", records)
	}
}

func TestFromContextFallsBackToDefault(t *testing.T) {
	var buf bytes.Buffer
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	slog.SetDefault(New(&buf, "fallback", env(map[string]string{"LOG_FORMAT": "json"})))

	FromContext(context.Background()).Info("a")
	//nolint:staticcheck // Exercising the nil-context guard on purpose.
	FromContext(nil).Info("b")
	if records := decodeLines(t, &buf); len(records) != 2 || records[0]["service"] != "fallback" {
		t.Fatalf("unexpected records: %v", records)
	}
}

func TestInitRoutesStandardLogThroughSlog(t *testing.T) {
	var buf bytes.Buffer
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	slog.SetDefault(New(&buf, "svc", env(map[string]string{"LOG_FORMAT": "json"})))

	log.Print("legacy line")
	records := decodeLines(t, &buf)
	if len(records) != 1 || records[0]["msg"] != "legacy line" || records[0]["service"] != "svc" {
		t.Fatalf("unexpected records: %v", records)
	}
}

func TestInitSetsDefault(t *testing.T) {
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	t.Setenv("LOG_FORMAT", "json")
	t.Setenv("LOG_LEVEL", "debug")
	logger := Init("svc")
	if slog.Default() != logger {
		t.Fatal("Init did not install the logger as the slog default")
	}
	if !logger.Enabled(context.Background(), slog.LevelDebug) {
		t.Fatal("LOG_LEVEL=debug was not honored")
	}
}

func TestLogf(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf, "svc", env(map[string]string{"LOG_FORMAT": "json"}))
	Logf(logger, slog.LevelWarn)("loaded %s (version %d)", "name", 3)
	records := decodeLines(t, &buf)
	if len(records) != 1 || records[0]["level"] != "WARN" || records[0]["msg"] != "loaded name (version 3)" {
		t.Fatalf("unexpected records: %v", records)
	}
}

func TestWithInvocation(t *testing.T) {
	var buf bytes.Buffer
	base := WithLogger(context.Background(), New(&buf, "svc", env(map[string]string{"LOG_FORMAT": "json"})))

	// Outside Lambda the context is unchanged.
	if got := WithInvocation(base); FromContext(got) != FromContext(base) {
		t.Fatal("WithInvocation changed the logger outside Lambda")
	}
	if LambdaRequestID(base) != "" {
		t.Fatal("unexpected Lambda request ID outside Lambda")
	}

	lambdaCtx := lambdacontext.NewContext(base, &lambdacontext.LambdaContext{AwsRequestID: "aws-req-1"})
	if got := LambdaRequestID(lambdaCtx); got != "aws-req-1" {
		t.Fatalf("LambdaRequestID = %q", got)
	}
	FromContext(WithInvocation(lambdaCtx)).Info("handled")
	records := decodeLines(t, &buf)
	if len(records) != 1 || records[0]["request_id"] != "aws-req-1" {
		t.Fatalf("unexpected records: %v", records)
	}
}
