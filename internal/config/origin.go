package config

import (
	"context"
	"errors"
	"fmt"
)

const (
	// OriginVerifyReport trusts CloudFront viewer addresses only on requests
	// that carry the origin secret and serves the rest from the API Gateway
	// peer address.
	OriginVerifyReport = "report"
	// OriginVerifyEnforce additionally rejects API requests without the
	// origin secret (direct execute-api calls).
	OriginVerifyEnforce = "enforce"

	minOriginVerifySecretLength = 32
)

// resolveOriginVerifySecret reads the X-Origin-Verify value that CloudFront
// injects on API requests. In report mode a missing or unreadable parameter
// only leaves verification off (every request counts as unverified), so the
// API can deploy before the secret is seeded. Enforce mode fails closed.
func (c *Config) resolveOriginVerifySecret(ctx context.Context, resolve SecretResolver) error {
	if c.OriginVerifyParam == "" {
		return nil
	}
	if resolve == nil {
		return errors.New("ORIGIN_VERIFY_PARAM is set but no secret resolver is configured")
	}
	secret, err := resolve(ctx, c.OriginVerifyParam)
	if err != nil {
		if c.OriginVerifyMode == OriginVerifyEnforce {
			return fmt.Errorf("resolve origin verification secret from %s: %w", c.OriginVerifyParam, err)
		}
		return nil
	}
	c.OriginVerifySecret = secret
	return nil
}

func (c Config) validateOriginVerify() error {
	switch c.OriginVerifyMode {
	case "", OriginVerifyReport, OriginVerifyEnforce:
	default:
		return fmt.Errorf("ORIGIN_VERIFY_MODE must be %q or %q", OriginVerifyReport, OriginVerifyEnforce)
	}
	if c.OriginVerifySecret != "" && len(c.OriginVerifySecret) < minOriginVerifySecretLength {
		return fmt.Errorf("origin verification secret must be at least %d bytes", minOriginVerifySecretLength)
	}
	if c.OriginVerifyMode == OriginVerifyEnforce && c.OriginVerifySecret == "" {
		return errors.New("ORIGIN_VERIFY_MODE=enforce requires ORIGIN_VERIFY_PARAM to name a readable secret")
	}
	return nil
}
