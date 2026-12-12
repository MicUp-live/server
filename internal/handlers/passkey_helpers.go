package handlers

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

// extractSessionID reads the WebAuthn ceremony ID from the X-Session-ID header.
// The query-string form was retired so ceremony IDs stay out of access logs.
func extractSessionID(r *http.Request) string {
	return strings.TrimSpace(r.Header.Get(headerSessionID))
}

func passkeyFriendlyName(raw string) string {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "Passkey Device"
	}
	if runes := []rune(name); len(runes) > maxPasskeyFriendlyName {
		name = string(runes[:maxPasskeyFriendlyName])
	}
	return name
}

// attachCallerMatches requires the bearer caller to be the ceremony's user, with
// the stored user, the caller's token, and the ceremony all on one auth epoch.
func attachCallerMatches(existing, caller *models.User, meta passkeyRegistrationMeta) bool {
	if existing == nil || existing.Deleting || caller == nil || meta.UserID == "" {
		return false
	}
	return caller.ID == meta.UserID && existing.ID == meta.UserID &&
		caller.AuthEpoch == meta.AuthEpoch && existing.AuthEpoch == meta.AuthEpoch
}

func toPasskeyInfo(c *models.PasskeyCredential) passkeyInfoResponse {
	lastUsed := ""
	if !c.LastUsedAt.IsZero() {
		lastUsed = c.LastUsedAt.UTC().Format(time.RFC3339)
	}
	return passkeyInfoResponse{
		ID:           c.ID,
		FriendlyName: c.FriendlyName,
		CreatedAt:    c.CreatedAt.UTC().Format(time.RFC3339),
		LastUsedAt:   lastUsed,
	}
}

func toWebAuthnCredential(c *models.PasskeyCredential) webauthn.Credential {
	credID, err := base64.RawURLEncoding.DecodeString(c.ID)
	if err != nil {
		credID, err = base64.URLEncoding.DecodeString(c.ID)
		if err != nil {
			credID = []byte(c.ID)
		}
	}
	transports := make([]protocol.AuthenticatorTransport, 0, len(c.Transports))
	for _, t := range c.Transports {
		transports = append(transports, protocol.AuthenticatorTransport(t))
	}
	return webauthn.Credential{
		ID:              credID,
		PublicKey:       c.PublicKey,
		AttestationType: c.AttestationType,
		Transport:       transports,
		Flags: webauthn.CredentialFlags{
			UserPresent:    c.UserPresent,
			UserVerified:   c.UserVerified,
			BackupEligible: c.BackupEligible,
			BackupState:    c.BackupState,
		},
		Authenticator: webauthn.Authenticator{
			AAGUID:    c.AAGUID,
			SignCount: c.SignCount,
		},
	}
}

func newRandomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// recordPasskeyUse persists the verified assertion's counters on the matched credential.
func (h *PasskeyHandler) recordPasskeyUse(ctx context.Context, matched *models.PasskeyCredential, credential *webauthn.Credential) error {
	return h.passkeyStore.RecordPasskeyUse(ctx, matched, store.PasskeyUsage{
		SignCount:      credential.Authenticator.SignCount,
		BackupEligible: credential.Flags.BackupEligible,
		BackupState:    credential.Flags.BackupState,
	})
}

// passkeyUnavailable reports a credential revoked or an account deleted mid-ceremony.
func passkeyUnavailable(err error) bool {
	return errors.Is(err, store.ErrPasskeyChanged) || errors.Is(err, store.ErrAccountDeleting)
}
