package config

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const (
	testOriginParam  = "/micup/production/origin-verify"
	testOriginSecret = "resolved-origin-verify-secret-with-32-plus-bytes"
)

func setOriginTestEnv(t *testing.T, param, mode string) {
	t.Helper()
	setSecretTestEnv(t, testAuthSecret, "")
	t.Setenv("ORIGIN_VERIFY_PARAM", param)
	t.Setenv("ORIGIN_VERIFY_MODE", mode)
}

func originResolver(value string, err error) SecretResolver {
	return func(_ context.Context, name string) (string, error) {
		if name != testOriginParam {
			return "", errors.New("unexpected parameter " + name)
		}
		return value, err
	}
}

func TestOriginVerifyDefaultsToReportWithoutParam(t *testing.T) {
	setOriginTestEnv(t, "", "")
	cfg, err := LoadEnvironmentWithSecrets(context.Background(), originResolver("", errors.New("must not be called")))
	if err != nil {
		t.Fatalf("LoadEnvironmentWithSecrets: %v", err)
	}
	if cfg.OriginVerifyMode != OriginVerifyReport || cfg.OriginVerifySecret != "" {
		t.Fatalf("mode=%q secret set=%v; want report with no secret", cfg.OriginVerifyMode, cfg.OriginVerifySecret != "")
	}
}

func TestOriginVerifyResolvesParam(t *testing.T) {
	setOriginTestEnv(t, " "+testOriginParam+" ", "ENFORCE")
	cfg, err := LoadEnvironmentWithSecrets(context.Background(), originResolver(testOriginSecret, nil))
	if err != nil {
		t.Fatalf("LoadEnvironmentWithSecrets: %v", err)
	}
	if cfg.OriginVerifyMode != OriginVerifyEnforce || cfg.OriginVerifySecret != testOriginSecret {
		t.Fatal("origin secret not resolved in enforce mode")
	}
}

func TestOriginVerifyReportModeToleratesMissingSecret(t *testing.T) {
	// The first deploy creates the KeyValueStore before anyone can seed it, so
	// report mode must start without the parameter.
	setOriginTestEnv(t, testOriginParam, OriginVerifyReport)
	cfg, err := LoadEnvironmentWithSecrets(context.Background(), originResolver("", errors.New("ParameterNotFound")))
	if err != nil {
		t.Fatalf("report mode failed on a missing origin secret: %v", err)
	}
	if cfg.OriginVerifySecret != "" {
		t.Fatal("unexpected origin secret")
	}
}

func TestOriginVerifyEnforceFailsClosed(t *testing.T) {
	setOriginTestEnv(t, testOriginParam, OriginVerifyEnforce)
	_, err := LoadEnvironmentWithSecrets(context.Background(), originResolver("", errors.New("ParameterNotFound")))
	if err == nil || !strings.Contains(err.Error(), testOriginParam) || !strings.Contains(err.Error(), "ParameterNotFound") {
		t.Fatalf("error = %v; want the wrapped resolver error", err)
	}

	setOriginTestEnv(t, "", OriginVerifyEnforce)
	if _, err := LoadEnvironmentWithSecrets(context.Background(), nil); err == nil || !strings.Contains(err.Error(), "ORIGIN_VERIFY_MODE=enforce") {
		t.Fatalf("error = %v; want enforce without a secret rejected", err)
	}
}

func TestOriginVerifyValidation(t *testing.T) {
	setOriginTestEnv(t, "", "sometimes")
	if _, err := LoadEnvironment(); err == nil || !strings.Contains(err.Error(), "ORIGIN_VERIFY_MODE must be") {
		t.Fatalf("error = %v; want invalid mode rejected", err)
	}

	setOriginTestEnv(t, testOriginParam, OriginVerifyReport)
	_, err := LoadEnvironmentWithSecrets(context.Background(), originResolver("short", nil))
	if err == nil || !strings.Contains(err.Error(), "at least 32 bytes") {
		t.Fatalf("error = %v; want short secret rejected", err)
	}

	setOriginTestEnv(t, testOriginParam, OriginVerifyReport)
	if _, err := LoadEnvironment(); err == nil || !strings.Contains(err.Error(), "no secret resolver") {
		t.Fatalf("error = %v; want missing resolver rejected", err)
	}
}
