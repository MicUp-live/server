package handlers

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	"micup.live/server/internal/models"
)

func TestReauthVerifyRefusesCeremoniesFromAnotherUserOrEpoch(t *testing.T) {
	alice := testUser(t, "alice", "alice@example.com", "", "epoch-1")
	mallory := testUser(t, "mallory", "mallory@example.com", "", "m-epoch")
	h := newPasskeyHarness(t, alice, mallory)
	h.passDB.creds[alice.ID] = []*models.PasskeyCredential{{ID: base64.RawURLEncoding.EncodeToString([]byte("cred-a")), UserID: alice.ID, PublicKey: []byte{1}}}

	options := h.auth.RequireAuth(h.passkeys.ReauthOptions)
	verify := h.auth.RequireAuth(h.passkeys.ReauthVerify)
	start := func() string {
		t.Helper()
		rec := serve(t, options, http.MethodPost, "/api/v1/auth/reauth/passkey/options", nil, h.bearer(alice))
		if rec.Code != http.StatusOK {
			t.Fatalf("reauth options = %d: %s", rec.Code, rec.Body.String())
		}
		id, _ := decodeBody(t, rec)["session_id"].(string)
		return id
	}

	if rec := serve(t, options, http.MethodPost, "/api/v1/auth/reauth/passkey/options", nil, h.bearer(mallory)); rec.Code != http.StatusBadRequest {
		t.Fatalf("reauth options without passkeys = %d; want 400", rec.Code)
	}
	if rec := serve(t, verify, http.MethodPost, "/api/v1/auth/reauth/passkey/verify", map[string]any{}, h.bearer(alice)); rec.Code != http.StatusBadRequest {
		t.Fatalf("reauth verify without X-Session-ID = %d; want 400", rec.Code)
	}
	rec := serve(t, verify, http.MethodPost, "/api/v1/auth/reauth/passkey/verify", map[string]any{}, mergeHeaders(h.bearer(mallory), map[string]string{headerSessionID: start()}))
	if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "reauth_token") {
		t.Fatalf("reauth verify as another user = %d: %s", rec.Code, rec.Body.String())
	}

	sessionID := start()
	h.authDB.setEpoch(alice.ID, "epoch-2")
	rotated := h.bearer(&models.User{ID: alice.ID, AuthEpoch: "epoch-2"})
	rec = serve(t, verify, http.MethodPost, "/api/v1/auth/reauth/passkey/verify", map[string]any{}, mergeHeaders(rotated, map[string]string{headerSessionID: sessionID}))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("reauth verify across an epoch change = %d: %s", rec.Code, rec.Body.String())
	}

	// A registration ceremony cannot be replayed as a re-authentication.
	h.authDB.setEpoch(alice.ID, "epoch-1")
	regSession := h.startAttach(alice)
	rec = serve(t, verify, http.MethodPost, "/api/v1/auth/reauth/passkey/verify", map[string]any{}, mergeHeaders(h.bearer(alice), map[string]string{headerSessionID: regSession}))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("registration session used for reauth = %d: %s", rec.Code, rec.Body.String())
	}
}
