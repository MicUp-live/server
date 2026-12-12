package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"micup.live/server/internal/logging"
	"micup.live/server/internal/models"
)

const (
	passkeyReauthPurpose   = "reauth"
	errPasskeyReauthFailed = "Passkey confirmation failed. Please try again."
)

// passkeyReauthMeta pins a re-authentication ceremony to the signed-in user
// and the auth epoch it started under.
type passkeyReauthMeta struct {
	Purpose     string                `json:"purpose"`
	UserID      string                `json:"user_id"`
	AuthEpoch   string                `json:"auth_epoch,omitempty"`
	SessionData *webauthn.SessionData `json:"session_data"`
}

// ReauthOptions starts a passkey assertion that proves the signed-in user is
// present before an email or password change (M3).
func (h *PasskeyHandler) ReauthOptions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := UserFromContext(ctx)
	if user == nil || user.Deleting {
		writeAuthError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	creds, err := h.loadUserWebAuthnCredentials(ctx, user.ID)
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "failed to load credentials")
		return
	}
	if len(creds) == 0 {
		writeAuthError(w, http.StatusBadRequest, "no passkeys are registered for this account")
		return
	}
	wUser := &webauthnUser{id: []byte(user.ID), name: user.Email, displayName: user.DisplayName, credentials: creds}
	assertion, sessionData, err := h.getWebAuthn(r).BeginLogin(wUser, webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		logging.FromContext(ctx).Error("failed to begin passkey re-authentication", "category", "passkey", "error", err)
		writeAuthError(w, http.StatusInternalServerError, errPasskeyReauthFailed)
		return
	}
	metaBytes, err := json.Marshal(passkeyReauthMeta{Purpose: passkeyReauthPurpose, UserID: user.ID, AuthEpoch: user.AuthEpoch, SessionData: sessionData})
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "serialize session")
		return
	}
	sessionID := newRandomToken()
	if err := h.passkeyStore.SaveWebAuthnSession(ctx, &models.WebAuthnSession{
		SessionID:   sessionID,
		UserID:      user.ID,
		Challenge:   sessionData.Challenge,
		SessionData: metaBytes,
		ExpiresAt:   time.Now().UTC().Add(webAuthnSessionTTL),
	}); err != nil {
		writeAuthError(w, http.StatusInternalServerError, "failed to save re-authentication session")
		return
	}
	writeAuthJSON(w, http.StatusOK, map[string]interface{}{"session_id": sessionID, "options": assertion})
}

// ReauthVerify checks the assertion and returns a short-lived reauth_token
// accepted by PATCH /auth/me for email and password changes. Refusals use 403
// so the client does not mistake them for an expired access token.
func (h *PasskeyHandler) ReauthVerify(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := UserFromContext(ctx)
	if user == nil || user.Deleting {
		writeAuthError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	sessionID := extractSessionID(r)
	if sessionID == "" {
		writeAuthError(w, http.StatusBadRequest, errSessionHeaderRequired)
		return
	}
	meta, ok := h.consumeReauthSession(ctx, sessionID, user)
	if !ok {
		writeAuthError(w, http.StatusForbidden, "re-authentication session is invalid or expired")
		return
	}
	parsed, err := protocol.ParseCredentialRequestResponse(r)
	if err != nil {
		writeAuthError(w, http.StatusBadRequest, "invalid assertion response")
		return
	}
	if status, msg := h.verifyReauthAssertion(r, user, meta, parsed); status != 0 {
		writeAuthError(w, status, msg)
		return
	}
	token, err := h.authHandler.NewReauthToken(user)
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, errPasskeyReauthFailed)
		return
	}
	logging.FromContext(ctx).Info("passkey re-authentication verified", "category", "passkey", "user_id", user.ID)
	writeAuthJSON(w, http.StatusOK, map[string]interface{}{
		"reauth_token": token,
		"expires_in":   int(reauthTokenLifetime.Seconds()),
	})
}

func (h *PasskeyHandler) consumeReauthSession(ctx context.Context, sessionID string, user *models.User) (passkeyReauthMeta, bool) {
	var meta passkeyReauthMeta
	session, err := h.passkeyStore.ConsumeWebAuthnSession(ctx, sessionID)
	if err != nil || json.Unmarshal(session.SessionData, &meta) != nil || meta.SessionData == nil {
		return passkeyReauthMeta{}, false
	}
	if meta.Purpose != passkeyReauthPurpose || meta.UserID != user.ID || meta.AuthEpoch != user.AuthEpoch {
		logging.FromContext(ctx).Warn("passkey re-authentication refused: session mismatch", "category", "passkey", "user_id", user.ID)
		return passkeyReauthMeta{}, false
	}
	return meta, true
}

func (h *PasskeyHandler) verifyReauthAssertion(r *http.Request, user *models.User, meta passkeyReauthMeta, parsed *protocol.ParsedCredentialAssertionData) (int, string) {
	ctx := r.Context()
	stored, err := h.passkeyStore.ListPasskeyCredentialsForUser(ctx, user.ID)
	if err != nil {
		return http.StatusInternalServerError, "failed to load credentials"
	}
	wUser, matched := matchLoginCredential(user, stored, parsed)
	if matched == nil {
		return http.StatusForbidden, errPasskeyReauthFailed
	}
	credential, err := h.getWebAuthn(r).ValidateLogin(wUser, *meta.SessionData, parsed)
	if err != nil {
		logging.FromContext(ctx).Warn("passkey re-authentication rejected", "category", "passkey", "user_id", user.ID, "error", err)
		return http.StatusForbidden, errPasskeyReauthFailed
	}
	err = h.recordPasskeyUse(ctx, matched, credential)
	if passkeyUnavailable(err) {
		return http.StatusForbidden, "passkey is no longer available"
	}
	if err != nil {
		logging.FromContext(ctx).Error("failed to record passkey use", "category", "passkey", "error", err)
		return http.StatusInternalServerError, errPasskeyReauthFailed
	}
	return 0, ""
}
