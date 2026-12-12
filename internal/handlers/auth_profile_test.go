package handlers

import (
	"net/http"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func (h *securityHarness) patchMe(caller map[string]string, body map[string]any) (int, map[string]any) {
	h.t.Helper()
	rec := serve(h.t, h.auth.RequireAuth(h.auth.UpdateMe), http.MethodPatch, pathMe, body, caller)
	return rec.Code, decodeBody(h.t, rec)
}

func TestCredentialChangesRequireReauthentication(t *testing.T) {
	alice := testUser(t, "alice", "alice@example.com", "old-password-1", "epoch-1")
	h := newSecurityHarness(t, alice)
	caller := h.bearer(alice)

	for name, body := range map[string]map[string]any{
		"password without proof":       {"password": "new-password-1"},
		"email without proof":          {"email": "alice@new.example.com"},
		"password with wrong password": {"password": "new-password-1", "current_password": "guess-1234"},
		"email with forged reauth":     {"email": "alice@new.example.com", "reauth_token": "forged.token"},
	} {
		code, resp := h.patchMe(caller, body)
		if code != http.StatusForbidden || resp["code"] != reauthRequiredCode {
			t.Fatalf("%s = %d %v; want 403 reauth_required", name, code, resp)
		}
	}
	if h.authDB.credentialChanges != 0 {
		t.Fatal("a credential change committed without re-authentication")
	}

	// Profile-only edits need no proof and keep the session.
	code, resp := h.patchMe(caller, map[string]any{"display_name": "Alice Cooper", "email": "Alice@Example.com"})
	if code != http.StatusOK || resp["display_name"] != "Alice Cooper" || resp["access_token"] != nil {
		t.Fatalf("profile edit = %d %v", code, resp)
	}
	if !h.authenticates(caller) {
		t.Fatal("a profile-only edit revoked the caller's session")
	}
}

func TestPasswordChangeRotatesEpochAndKeepsCallerSignedIn(t *testing.T) {
	alice := testUser(t, "alice", "alice@example.com", "old-password-1", "epoch-1")
	h := newSecurityHarness(t, alice)
	caller := h.bearer(alice)
	otherDevice := h.bearer(alice)

	code, resp := h.patchMe(caller, map[string]any{"password": "new-password-1", "current_password": "old-password-1"})
	if code != http.StatusOK {
		t.Fatalf("password change = %d %v", code, resp)
	}
	stored, _ := h.authDB.GetUser(t.Context(), alice.ID)
	if stored.AuthEpoch == "epoch-1" || stored.AuthEpoch == "" {
		t.Fatalf("auth_epoch not rotated: %q", stored.AuthEpoch)
	}
	if bcrypt.CompareHashAndPassword([]byte(stored.PasswordHash), []byte("new-password-1")) != nil {
		t.Fatal("new password not stored")
	}
	if h.authenticates(caller) || h.authenticates(otherDevice) {
		t.Fatal("access tokens from the previous epoch still authenticate")
	}
	token, _ := resp["access_token"].(string)
	if token == "" || h.authDB.authSessions != 1 {
		t.Fatalf("caller was not re-issued a session: %v (sessions=%d)", resp, h.authDB.authSessions)
	}
	if !h.authenticates(map[string]string{"Authorization": "Bearer " + token}) {
		t.Fatal("the re-issued access token does not authenticate")
	}
	if user, _ := resp["user"].(map[string]any); user["id"] != alice.ID {
		t.Fatalf("response user = %v", resp["user"])
	}
}

func TestEmailChangeRotatesEpochAndUnverifiesEmail(t *testing.T) {
	alice := testUser(t, "alice", "alice@example.com", "old-password-1", "epoch-1")
	alice.EmailVerified = true
	h := newSecurityHarness(t, alice)
	caller := h.bearer(alice)

	code, resp := h.patchMe(caller, map[string]any{"email": "Alice@New.Example.com", "current_password": "old-password-1"})
	if code != http.StatusOK || resp["access_token"] == nil {
		t.Fatalf("email change = %d %v", code, resp)
	}
	stored, _ := h.authDB.GetUser(t.Context(), alice.ID)
	if stored.Email != "alice@new.example.com" || stored.EmailVerified || stored.AuthEpoch == "epoch-1" {
		t.Fatalf("stored = %+v", stored)
	}
	if h.authenticates(caller) {
		t.Fatal("pre-change access token still authenticates")
	}
}

func TestPasskeyOnlyAccountsReauthenticateWithReauthToken(t *testing.T) {
	alice := testUser(t, "alice", "alice@example.com", "", "epoch-1")
	bob := testUser(t, "bob", "bob@example.com", "", "bob-epoch")
	h := newSecurityHarness(t, alice, bob)
	caller := h.bearer(alice)

	code, resp := h.patchMe(caller, map[string]any{"password": "first-password-1", "current_password": "anything-1"})
	if code != http.StatusForbidden || !strings.Contains(resp["detail"].(string), "passkey") {
		t.Fatalf("passkey-only user with current_password = %d %v", code, resp)
	}

	bobProof, _ := h.auth.NewReauthToken(bob)
	if code, _ := h.patchMe(caller, map[string]any{"password": "first-password-1", "reauth_token": bobProof}); code != http.StatusForbidden {
		t.Fatalf("another user's reauth token = %d; want 403", code)
	}
	accessAsProof, _ := h.auth.newAccessToken(alice.ID, alice.AuthEpoch)
	if code, _ := h.patchMe(caller, map[string]any{"password": "first-password-1", "reauth_token": accessAsProof}); code != http.StatusForbidden {
		t.Fatalf("an access token used as a reauth token = %d; want 403", code)
	}

	proof, err := h.auth.NewReauthToken(alice)
	if err != nil {
		t.Fatal(err)
	}
	code, resp = h.patchMe(caller, map[string]any{"password": "first-password-1", "reauth_token": proof})
	if code != http.StatusOK || resp["access_token"] == nil {
		t.Fatalf("passkey-confirmed password set = %d %v", code, resp)
	}

	// The proof is bound to the old epoch, so it cannot authorize a second change.
	next := map[string]string{"Authorization": "Bearer " + resp["access_token"].(string)}
	if code, _ := h.patchMe(next, map[string]any{"email": "alice@evil.example.com", "reauth_token": proof}); code != http.StatusForbidden {
		t.Fatalf("replayed reauth token = %d; want 403", code)
	}
}

func TestCredentialChangeConflictReturns409(t *testing.T) {
	alice := testUser(t, "alice", "alice@example.com", "old-password-1", "epoch-1")
	h := newSecurityHarness(t, alice)
	h.authDB.raceNextChange = true
	code, resp := h.patchMe(h.bearer(alice), map[string]any{"password": "new-password-1", "current_password": "old-password-1"})
	if code != http.StatusConflict {
		t.Fatalf("conflicting change = %d %v", code, resp)
	}
}
