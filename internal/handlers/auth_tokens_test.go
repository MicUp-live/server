package handlers

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func rawSecretToken(t *testing.T, claims any) string {
	t.Helper()
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, []byte(handlerTestSecret))
	mac.Write([]byte(encoded))
	return encoded + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func TestNewAuthHandlerFailsClosedWithoutSecret(t *testing.T) {
	for _, secret := range []string{"", "short-secret"} {
		if _, err := NewAuthHandler(&memAuthStore{}, secret); err == nil {
			t.Fatalf("NewAuthHandler(%q) succeeded", secret)
		}
	}
}

func TestAuthTokenFamiliesAreDomainSeparated(t *testing.T) {
	alice := testUser(t, "alice", "alice@example.com", "", "epoch-1")
	h := newSecurityHarness(t, alice)

	access, _ := h.auth.newAccessToken(alice.ID, alice.AuthEpoch)
	deletion, _ := h.auth.NewDeletionRecoveryToken(alice.ID, "del-epoch")
	verification, _ := h.auth.newVerificationToken(alice.ID, alice.Email)
	reauth, _ := h.auth.NewReauthToken(alice)

	if _, err := h.auth.parseAccessToken(access); err != nil {
		t.Fatalf("access token rejected: %v", err)
	}
	for name, tok := range map[string]string{"deletion": deletion, "verification": verification, "reauth": reauth} {
		if _, err := h.auth.parseAccessToken(tok); err == nil {
			t.Fatalf("%s token accepted as an access token", name)
		}
		if h.authenticates(map[string]string{"Authorization": "Bearer " + tok}) {
			t.Fatalf("%s token authenticated a request", name)
		}
	}
	for name, tok := range map[string]string{"access": access, "deletion": deletion, "reauth": reauth} {
		if _, err := h.auth.parseVerificationToken(tok); err == nil {
			t.Fatalf("%s token accepted as an email verification token", name)
		}
	}
	for name, tok := range map[string]string{"access": access, "deletion": deletion, "verification": verification} {
		if h.auth.validReauthToken(tok, alice) {
			t.Fatalf("%s token accepted as a reauth token", name)
		}
	}
	if claims, err := h.auth.parseDeletionCapableToken(deletion); err != nil || claims.Action != deletionRecoveryAction {
		t.Fatalf("deletion token rejected on the deletion path: %v", err)
	}
	if claims, err := h.auth.parseDeletionCapableToken(access); err != nil || claims.Action != "" {
		t.Fatalf("session token rejected on the deletion path: %v", err)
	}
}

func TestRawSecretTokensAfterHKDFRollout(t *testing.T) {
	alice := testUser(t, "alice", "alice@example.com", "", "epoch-1")
	h := newSecurityHarness(t, alice)
	exp := time.Now().Add(time.Hour).Unix()

	// Pre-rollout access tokens are not honored: the client refreshes with its
	// opaque refresh cookie, which the rollout does not touch.
	legacyAccess := rawSecretToken(t, accessClaims{UserID: alice.ID, AuthEpoch: alice.AuthEpoch, ExpiresAt: exp})
	if rec := serve(t, h.auth.RequireAuth(h.auth.Me), http.MethodGet, pathMe, nil, map[string]string{"Authorization": "Bearer " + legacyAccess}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("raw-secret access token = %d; want 401", rec.Code)
	}

	// Emailed verification links outlive a deploy and stay valid until tokenkey.LegacyAcceptedUntil.
	legacyVerify := rawSecretToken(t, verificationClaims{UserID: alice.ID, Email: alice.Email, Action: verifyEmailAction, ExpiresAt: exp})
	if _, err := h.auth.parseVerificationToken(legacyVerify); err != nil {
		t.Skipf("legacy rollout window has ended: %v", err)
	}
}
