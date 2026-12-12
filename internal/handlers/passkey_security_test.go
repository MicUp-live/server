package handlers

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/go-webauthn/webauthn/webauthn"

	"micup.live/server/internal/models"
)

const (
	pathRegisterOptions = "/api/v1/auth/passkey/register-options"
	pathRegisterVerify  = "/api/v1/auth/passkey/register-verify"
)

// acceptAttestation stands in for a real authenticator's valid attestation.
func acceptAttestation(_ webauthn.User, _ webauthn.SessionData, _ *http.Request) (*webauthn.Credential, error) {
	return &webauthn.Credential{ID: []byte("credential-" + newID()), PublicKey: []byte{1, 2, 3}}, nil
}

func newPasskeyHarness(t *testing.T, users ...*models.User) *securityHarness {
	t.Helper()
	h := newSecurityHarness(t, users...)
	h.passkeys.finishReg = acceptAttestation
	return h
}

// startAttach begins an attach ceremony as u and returns its session ID.
func (h *securityHarness) startAttach(u *models.User) string {
	h.t.Helper()
	rec := serve(h.t, h.passkeys.RegisterOptions, http.MethodPost, pathRegisterOptions, map[string]any{}, h.bearer(u))
	if rec.Code != http.StatusOK {
		h.t.Fatalf("register-options as %s = %d: %s", u.ID, rec.Code, rec.Body.String())
	}
	id, _ := decodeBody(h.t, rec)["session_id"].(string)
	if id == "" {
		h.t.Fatal("register-options returned no session_id")
	}
	return id
}

// verifyRegistration finishes a ceremony and reports status, body, and whether a refresh cookie was set.
func (h *securityHarness) verifyRegistration(sessionID string, headers ...map[string]string) (code int, body string, cookie bool) {
	h.t.Helper()
	all := append([]map[string]string{{headerSessionID: sessionID}}, headers...)
	r := serve(h.t, h.passkeys.RegisterVerify, http.MethodPost, pathRegisterVerify+"?friendly_name=Laptop", map[string]any{}, all...)
	return r.Code, r.Body.String(), r.Header().Get("Set-Cookie") != ""
}

func TestRegisterVerifyAttachRequiresTheSameSignedInCaller(t *testing.T) {
	alice := testUser(t, "alice", "alice@example.com", "", "alice-epoch-1")
	mallory := testUser(t, "mallory", "mallory@example.com", "", "mallory-epoch-1")
	h := newPasskeyHarness(t, alice, mallory)

	cases := map[string]map[string]string{
		"no caller":        nil,
		"different caller": h.bearer(mallory),
		"garbage token":    {"Authorization": "Bearer not-a-token"},
	}
	for name, headers := range cases {
		t.Run(name, func(t *testing.T) {
			sessionID := h.startAttach(alice)
			code, body, cookie := h.verifyRegistration(sessionID, headers)
			if code != http.StatusUnauthorized || !strings.Contains(body, errPasskeyReauthNeeded) || cookie {
				t.Fatalf("attach as %s = %d (cookie=%v): %s", name, code, cookie, body)
			}
		})
	}
	if h.passDB.saved != 0 || h.passDB.created != 0 || h.authDB.authSessions != 0 {
		t.Fatalf("refused attaches stored state: saved=%d created=%d sessions=%d", h.passDB.saved, h.passDB.created, h.authDB.authSessions)
	}
}

func TestRegisterVerifyAttachRejectsAuthEpochChangedMidCeremony(t *testing.T) {
	alice := testUser(t, "alice", "alice@example.com", "", "epoch-1")
	h := newPasskeyHarness(t, alice)

	sessionID := h.startAttach(alice)
	oldToken := h.bearer(alice)
	// Logout-everywhere, a password reset, or a credential change lands mid-ceremony.
	h.authDB.setEpoch(alice.ID, "epoch-2")
	if code, body, _ := h.verifyRegistration(sessionID, oldToken); code != http.StatusUnauthorized {
		t.Fatalf("attach with pre-rotation token = %d: %s", code, body)
	}

	// A fresh token at the new epoch still cannot finish a ceremony begun at the old one.
	h.authDB.setEpoch(alice.ID, "epoch-1")
	sessionID = h.startAttach(alice)
	h.authDB.setEpoch(alice.ID, "epoch-2")
	fresh := h.bearer(&models.User{ID: alice.ID, AuthEpoch: "epoch-2"})
	if code, body, _ := h.verifyRegistration(sessionID, fresh); code != http.StatusUnauthorized {
		t.Fatalf("attach begun at epoch-1 finished at epoch-2 = %d: %s", code, body)
	}
	if h.passDB.saved != 0 {
		t.Fatal("a stale ceremony stored a passkey")
	}
}

func TestRegisterVerifyAttachKeepsCallerSessionWithoutMintingANewOne(t *testing.T) {
	alice := testUser(t, "alice", "alice@example.com", "", "epoch-1")
	h := newPasskeyHarness(t, alice)

	sessionID := h.startAttach(alice)
	code, body, cookie := h.verifyRegistration(sessionID, h.bearer(alice))
	if code != http.StatusOK {
		t.Fatalf("attach = %d: %s", code, body)
	}
	if cookie || strings.Contains(body, "access_token") || h.authDB.authSessions != 0 {
		t.Fatalf("attach minted a session (cookie=%v sessions=%d): %s", cookie, h.authDB.authSessions, body)
	}
	if !strings.Contains(body, `"registered":true`) || !strings.Contains(body, `"friendly_name":"Laptop"`) {
		t.Fatalf("attach body = %s", body)
	}
	if h.passDB.saved != 1 || len(h.passDB.creds[alice.ID]) != 1 {
		t.Fatalf("attach saved %d credentials", h.passDB.saved)
	}
}

func TestRegisterVerifyNewAccountStillIssuesSession(t *testing.T) {
	h := newPasskeyHarness(t)
	rec := serve(t, h.passkeys.RegisterOptions, http.MethodPost, pathRegisterOptions,
		map[string]any{"display_name": "Newbie", "email": "newbie@example.com"})
	if rec.Code != http.StatusOK {
		t.Fatalf("signup options = %d: %s", rec.Code, rec.Body.String())
	}
	sessionID, _ := decodeBody(t, rec)["session_id"].(string)
	code, body, cookie := h.verifyRegistration(sessionID)
	if code != http.StatusOK || !strings.Contains(body, "access_token") || !cookie || h.passDB.created != 1 {
		t.Fatalf("signup verify = %d cookie=%v created=%d: %s", code, cookie, h.passDB.created, body)
	}
}

func TestPasskeyCeremoniesReadSessionIDFromHeaderOnly(t *testing.T) {
	alice := testUser(t, "alice", "alice@example.com", "", "epoch-1")
	h := newPasskeyHarness(t, alice)
	sessionID := h.startAttach(alice)

	for name, handler := range map[string]http.HandlerFunc{
		"register-verify": h.passkeys.RegisterVerify,
		"login-verify":    h.passkeys.LoginVerify,
	} {
		rec := serve(t, handler, http.MethodPost, "/api/v1/auth/passkey/"+name+"?session_id="+sessionID, map[string]any{}, h.bearer(alice))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s with query session_id = %d; want 400", name, rec.Code)
		}
	}
	if _, ok := h.passDB.sessions[sessionID]; !ok {
		t.Fatal("a query-string session_id consumed the ceremony")
	}
	if code, body, _ := h.verifyRegistration(sessionID, h.bearer(alice)); code != http.StatusOK {
		t.Fatalf("X-Session-ID header verify = %d: %s", code, body)
	}
}

func TestRegisterVerifyReturnsGenericErrors(t *testing.T) {
	alice := testUser(t, "alice", "alice@example.com", "", "epoch-1")
	h := newPasskeyHarness(t, alice)

	h.passkeys.finishReg = func(_ webauthn.User, _ webauthn.SessionData, _ *http.Request) (*webauthn.Credential, error) {
		return nil, errors.New("attestation internals: secret-detail-123")
	}
	code, body, _ := h.verifyRegistration(h.startAttach(alice), h.bearer(alice))
	if code != http.StatusBadRequest || strings.Contains(body, "secret-detail-123") || !strings.Contains(body, errPasskeyRegisterFail) {
		t.Fatalf("attestation failure = %d: %s", code, body)
	}

	h.passkeys.finishReg = acceptAttestation
	h.passDB.saveError = errors.New("pg: duplicate key secret-detail-456")
	code, body, _ = h.verifyRegistration(h.startAttach(alice), h.bearer(alice))
	if code != http.StatusInternalServerError || strings.Contains(body, "secret-detail-456") || !strings.Contains(body, errPasskeyRegisterFail) {
		t.Fatalf("storage failure = %d: %s", code, body)
	}
}

func TestLoginOptionsUnknownEmailAndNoPasskeysAreIndistinguishable(t *testing.T) {
	noPasskeys := testUser(t, "bob", "bob@example.com", "password-123", "epoch-1")
	h := newPasskeyHarness(t, noPasskeys)

	unknown := serve(t, h.passkeys.LoginOptions, http.MethodPost, "/api/v1/auth/passkey/login-options", map[string]any{"email": "nobody@example.com"})
	exists := serve(t, h.passkeys.LoginOptions, http.MethodPost, "/api/v1/auth/passkey/login-options", map[string]any{"email": "bob@example.com"})
	if unknown.Code != http.StatusUnauthorized || exists.Code != unknown.Code || exists.Body.String() != unknown.Body.String() {
		t.Fatalf("unknown = %d %q; no passkeys = %d %q", unknown.Code, unknown.Body.String(), exists.Code, exists.Body.String())
	}

	h.passDB.creds[noPasskeys.ID] = []*models.PasskeyCredential{{ID: base64.RawURLEncoding.EncodeToString([]byte("cred-1")), UserID: noPasskeys.ID, PublicKey: []byte{1}}}
	if rec := serve(t, h.passkeys.LoginOptions, http.MethodPost, "/api/v1/auth/passkey/login-options", map[string]any{"email": "bob@example.com"}); rec.Code != http.StatusOK {
		t.Fatalf("login-options with a passkey = %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRegisterVerifyRejectsCeremonyWithoutRegisterPurpose(t *testing.T) {
	alice := testUser(t, "alice", "alice@example.com", "", "epoch-1")
	h := newPasskeyHarness(t, alice)

	for _, purpose := range []string{"", passkeyReauthPurpose, "login"} {
		sessionID := h.startAttach(alice)
		session := h.passDB.sessions[sessionID]
		var meta map[string]any
		if err := json.Unmarshal(session.SessionData, &meta); err != nil {
			t.Fatal(err)
		}
		if meta["purpose"] != passkeyRegisterPurpose {
			t.Fatalf("register-options stored purpose %v; want %q", meta["purpose"], passkeyRegisterPurpose)
		}
		if purpose == "" {
			delete(meta, "purpose")
		} else {
			meta["purpose"] = purpose
		}
		raw, err := json.Marshal(meta)
		if err != nil {
			t.Fatal(err)
		}
		session.SessionData = raw
		if code, body, cookie := h.verifyRegistration(sessionID, h.bearer(alice)); code != http.StatusBadRequest || cookie {
			t.Errorf("register-verify with purpose %q = %d (cookie=%v): %s; want 400", purpose, code, cookie, body)
		}
	}
	if h.passDB.saved != 0 {
		t.Fatal("a ceremony with the wrong purpose stored a passkey")
	}
	if code, body, _ := h.verifyRegistration(h.startAttach(alice), h.bearer(alice)); code != http.StatusOK {
		t.Fatalf("register-verify with the register purpose = %d: %s", code, body)
	}
}
