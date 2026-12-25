// Package tokenkey derives purpose-bound HMAC keys from AUTH_SECRET.
//
// Every token family (access tokens, deletion recovery, email verification,
// password reset, re-authentication, and singer cancel/edit capabilities) signs
// with its own HKDF-SHA256 subkey, so a token minted for one purpose can never
// verify as another. The root secret itself never signs anything.
package tokenkey

import (
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"time"
)

// HKDF info labels. Each label is a distinct signing domain; changing a label
// invalidates every token issued under it.
const (
	PurposeAccessToken       = "micup.live/token/access/v1"
	PurposeDeletionRecovery  = "micup.live/token/deletion-recovery/v1"
	PurposeEmailVerification = "micup.live/token/email-verification/v1"
	PurposePasswordReset     = "micup.live/token/password-reset/v1"
	PurposeReauth            = "micup.live/token/reauth/v1"
	PurposeQueueCancel       = "micup.live/token/queue-cancel/v1"
	PurposeQueueEdit         = "micup.live/token/queue-edit/v1"
	PurposeSingerDevice      = "micup.live/token/singer-device/v1"
)

// MinSecretBytes is the shortest root secret accepted for key derivation.
const MinSecretBytes = 32

var hkdfSalt = []byte("micup.live/auth-secret/hkdf/v1")

// LegacyAcceptedUntil ends the rollout window in which keys built with
// NewWithLegacy also verify tokens signed directly with the root secret
// (the pre-HKDF scheme). Nothing is ever signed with the root secret.
var LegacyAcceptedUntil = time.Date(2027, time.January, 15, 0, 0, 0, 0, time.UTC)

var (
	// ErrMissingSecret means the root secret is unset or too short. Callers fail closed.
	ErrMissingSecret = errors.New("token signing secret is missing or shorter than 32 bytes")
	// ErrInvalidToken is returned for malformed tokens and bad signatures.
	ErrInvalidToken = errors.New("invalid token signature")
)

// Key signs and verifies tokens for one purpose. The zero Key signs nothing
// and verifies nothing.
type Key struct {
	derived []byte
	legacy  []byte
	now     func() time.Time
}

// Derive returns the HKDF-SHA256 subkey of secret for purpose.
func Derive(secret []byte, purpose string) ([]byte, error) {
	if len(secret) < MinSecretBytes {
		return nil, ErrMissingSecret
	}
	if strings.TrimSpace(purpose) == "" {
		return nil, errors.New("token key purpose is required")
	}
	return hkdf.Key(sha256.New, secret, hkdfSalt, purpose, sha256.Size)
}

// New derives the signing key for purpose.
func New(secret []byte, purpose string) (Key, error) {
	derived, err := Derive(secret, purpose)
	if err != nil {
		return Key{}, err
	}
	return Key{derived: derived, now: time.Now}, nil
}

// NewWithLegacy derives the signing key for purpose and, until
// LegacyAcceptedUntil, also verifies tokens signed with the raw root secret so
// links and singer tokens issued before the HKDF rollout keep working.
func NewWithLegacy(secret []byte, purpose string) (Key, error) {
	k, err := New(secret, purpose)
	if err != nil {
		return Key{}, err
	}
	k.legacy = append([]byte(nil), secret...)
	return k, nil
}

// Valid reports whether the key can sign.
func (k Key) Valid() bool { return len(k.derived) > 0 }

// Sign returns "<base64url(payload)>.<base64url(HMAC)>", or "" for an invalid key.
func (k Key) Sign(payload []byte) string {
	if !k.Valid() {
		return ""
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	return encoded + "." + base64.RawURLEncoding.EncodeToString(mac(k.derived, encoded))
}

// Open verifies token and returns its decoded payload.
func (k Key) Open(token string) ([]byte, error) {
	if !k.Valid() {
		return nil, ErrMissingSecret
	}
	encoded, signature, ok := strings.Cut(strings.TrimSpace(token), ".")
	if !ok || strings.Contains(signature, ".") {
		return nil, ErrInvalidToken
	}
	sig, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil || !k.verify(encoded, sig) {
		return nil, ErrInvalidToken
	}
	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, ErrInvalidToken
	}
	return payload, nil
}

func (k Key) verify(encoded string, sig []byte) bool {
	if hmac.Equal(sig, mac(k.derived, encoded)) {
		return true
	}
	return k.acceptsLegacy() && hmac.Equal(sig, mac(k.legacy, encoded))
}

func (k Key) acceptsLegacy() bool {
	if len(k.legacy) == 0 {
		return false
	}
	now := time.Now
	if k.now != nil {
		now = k.now
	}
	return now().Before(LegacyAcceptedUntil)
}

func mac(key []byte, encoded string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(encoded))
	return h.Sum(nil)
}
