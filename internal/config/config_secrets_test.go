package config

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const testResolvedSecret = "resolved-ssm-signing-secret-with-32-plus-bytes"

func setSecretTestEnv(t *testing.T, legacy, param string) {
	t.Helper()
	t.Setenv("APP_ENV", Development)
	t.Setenv("PORT", "")
	t.Setenv("CORS_ALLOW_ORIGIN", "")
	t.Setenv("EMAIL_TRANSPORT", "")
	t.Setenv("DEVELOPER_KEY_SCOPE_MODE", "")
	t.Setenv("AUTH_SECRET", legacy)
	t.Setenv("AUTH_SECRET_PARAM", param)
	setTestPostgresEnv(t)
}

func TestLoadEnvironmentWithSecretsSkipsResolverWithoutParam(t *testing.T) {
	setSecretTestEnv(t, testAuthSecret, "")
	called := false
	cfg, err := LoadEnvironmentWithSecrets(context.Background(), func(context.Context, string) (string, error) {
		called = true
		return "", errors.New("unexpected")
	})
	if err != nil {
		t.Fatalf("LoadEnvironmentWithSecrets: %v", err)
	}
	if called {
		t.Fatal("resolver called without AUTH_SECRET_PARAM; local development must not reach AWS")
	}
	if cfg.AuthSecret != testAuthSecret || cfg.AuthSecretParam != "" {
		t.Fatal("AUTH_SECRET not taken from the environment")
	}
}

func TestLoadEnvironmentWithSecretsResolvesParam(t *testing.T) {
	setSecretTestEnv(t, testAuthSecret, " /micup/production/auth-secret ")
	var gotName string
	cfg, err := LoadEnvironmentWithSecrets(context.Background(), func(_ context.Context, name string) (string, error) {
		gotName = name
		return testResolvedSecret, nil
	})
	if err != nil {
		t.Fatalf("LoadEnvironmentWithSecrets: %v", err)
	}
	if gotName != "/micup/production/auth-secret" {
		t.Fatalf("resolver name = %q; want trimmed parameter name", gotName)
	}
	if cfg.AuthSecret != testResolvedSecret {
		t.Fatal("AuthSecret not replaced by the resolved value")
	}
}

func TestLoadEnvironmentWithSecretsWorksWithoutLegacyEnv(t *testing.T) {
	setSecretTestEnv(t, "", "/micup/production/auth-secret")
	cfg, err := LoadEnvironmentWithSecrets(context.Background(), func(context.Context, string) (string, error) {
		return testResolvedSecret, nil
	})
	if err != nil || cfg.AuthSecret != testResolvedSecret {
		t.Fatalf("LoadEnvironmentWithSecrets err=%v; want SSM-only secret to load", err)
	}
}

func TestLoadEnvironmentWithSecretsErrors(t *testing.T) {
	setSecretTestEnv(t, "", "/micup/production/auth-secret")

	if _, err := LoadEnvironment(); err == nil || !strings.Contains(err.Error(), "no secret resolver") {
		t.Fatalf("LoadEnvironment error = %v; want missing resolver error", err)
	}

	_, err := LoadEnvironmentWithSecrets(context.Background(), func(context.Context, string) (string, error) {
		return "", errors.New("ParameterNotFound")
	})
	if err == nil || !strings.Contains(err.Error(), "/micup/production/auth-secret") || !strings.Contains(err.Error(), "ParameterNotFound") {
		t.Fatalf("error = %v; want wrapped resolver error naming the parameter", err)
	}

	_, err = LoadEnvironmentWithSecrets(context.Background(), func(context.Context, string) (string, error) {
		return "too-short", nil
	})
	if err == nil || !strings.Contains(err.Error(), "AUTH_SECRET must be at least 32 bytes") {
		t.Fatalf("error = %v; want length validation of the resolved secret", err)
	}
}

func TestLoadEnvironmentWithSecretsFailsClosedIgnoringPlaintextEnv(t *testing.T) {
	// A leftover AUTH_SECRET environment value must never mask an SSM failure.
	setSecretTestEnv(t, testAuthSecret, "/micup/production/auth-secret")
	_, err := LoadEnvironmentWithSecrets(context.Background(), func(context.Context, string) (string, error) {
		return "", errors.New("AccessDeniedException")
	})
	if err == nil || !strings.Contains(err.Error(), "AccessDeniedException") {
		t.Fatalf("error = %v; want the resolver error, not a plaintext fallback", err)
	}
	if strings.Contains(err.Error(), testAuthSecret) {
		t.Fatal("error leaked the AUTH_SECRET environment value")
	}
}
