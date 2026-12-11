package app

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"micup.live/server/internal/config"
	"micup.live/server/internal/handlers"
)

// TestRouterAuthLogsOmitEmailAndCarryUserID_Postgres guards the structured
// logging contract: auth logs identify users by user_id and request_id and
// never contain the raw email address.
func TestRouterAuthLogsOmitEmailAndCarryUserID_Postgres(t *testing.T) {
	_, pgStore := openIsolatedContractPostgresStore(t)
	var buf bytes.Buffer
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))

	router, err := NewRouter(config.Config{
		Environment:           config.Development,
		AuthSecret:            "test-signing-secret-with-at-least-32-bytes",
		PublicBaseURL:         "http://localhost:3000",
		AuthRateLimit:         100,
		PublicRequestLimit:    100,
		DeveloperKeyScopeMode: handlers.DeveloperKeyScopeEnforce,
	}, Dependencies{
		Auth:          pgStore,
		Passkeys:      pgStore,
		DeveloperKeys: pgStore,
		Events:        pgStore,
		Songbooks:     pgStore,
		Requests:      pgStore,
		EmailSender:   &capturingEmailSender{},
	})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}

	const address = "logs-pii@example.com"
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/login",
		Body: json.RawMessage(`{"email":"` + address + `","password":"secure-pass"}`),
	}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unknown login = %d; want 401", rec.Code)
	}
	regRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/register",
		Body: json.RawMessage(`{"email":"` + address + `","password":"secure-password","display_name":"Log Check"}`),
	})
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register = %d: %s", regRec.Code, regRec.Body.String())
	}
	userID := extractAuthTokens(t, regRec).User.ID

	output := buf.String()
	if strings.Contains(strings.ToLower(output), address) || strings.Contains(output, "Log Check") {
		t.Fatalf("logs contain PII:\n%s", output)
	}
	var registered map[string]any
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("log line is not JSON: %q", line)
		}
		if record["msg"] == "registered new account" {
			registered = record
		}
	}
	if registered == nil || registered["user_id"] != userID || registered["request_id"] == nil || registered["category"] != "auth" {
		t.Fatalf("missing structured registration record for %s: %v", userID, registered)
	}
}
