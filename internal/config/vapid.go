package config

import (
	"context"
	"errors"
)

const defaultVAPIDSubject = "mailto:contact@micup.live"

// resolveVAPIDPrivateKey reads the optional VAPID P-256 private key from SSM.
// When VAPID_PRIVATE_KEY_PARAM is unset (local dev), VAPID_PRIVATE_KEY from the
// environment is used if present. A missing or unreadable parameter leaves Web
// Push gracefully disabled so deploys succeed before the secret is seeded.
func (c *Config) resolveVAPIDPrivateKey(ctx context.Context, resolve SecretResolver) error {
	if c.VAPIDPrivateKeyParam == "" {
		return nil
	}
	if resolve == nil {
		return errors.New("VAPID_PRIVATE_KEY_PARAM is set but no secret resolver is configured")
	}
	c.VAPIDPrivateKey = ""
	secret, err := resolve(ctx, c.VAPIDPrivateKeyParam)
	if err != nil {
		return nil
	}
	c.VAPIDPrivateKey = secret
	return nil
}
