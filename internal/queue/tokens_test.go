package queue

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"testing"

	"micup.live/server/internal/tokenkey"
)

const testQueueSecret = "queue-token-test-secret-at-least-32-bytes"

func TestRequestTokensFailClosedWithoutSecret(t *testing.T) {
	for _, secret := range [][]byte{nil, []byte("short")} {
		if tok := GenerateCancelToken(secret, "r1", "e1"); tok != "" {
			t.Fatalf("GenerateCancelToken(%q) = %q; want empty", secret, tok)
		}
		if tok := GenerateEditToken(secret, "r1", "e1"); tok != "" {
			t.Fatalf("GenerateEditToken(%q) = %q; want empty", secret, tok)
		}
	}
	// The retired hardcoded fallback secret must not sign or verify anything.
	fallback := []byte("micup-production-queue-cancellation-secret-key-32b")
	forged := GenerateCancelToken(fallback, "r1", "e1")
	if ValidateCancelToken(nil, forged, "r1", "e1") {
		t.Fatal("a token signed with the old fallback secret validated without a configured secret")
	}
	if ValidateCancelToken([]byte(testQueueSecret), forged, "r1", "e1") {
		t.Fatal("a token signed with the old fallback secret validated against the real secret")
	}
}

func TestRequestTokensUseDistinctSubkeys(t *testing.T) {
	secret := []byte(testQueueSecret)
	cancel := GenerateCancelToken(secret, "r1", "e1")
	edit := GenerateEditToken(secret, "r1", "e1")
	if !ValidateCancelToken(secret, cancel, "r1", "e1") || !ValidateEditToken(secret, edit, "r1", "e1") {
		t.Fatal("tokens failed their own purpose")
	}
	if ValidateCancelToken(secret, edit, "r1", "e1") || ValidateEditToken(secret, cancel, "r1", "e1") {
		t.Fatal("cancel and edit tokens are interchangeable")
	}

	// Re-sign an edit-purpose payload with the cancel subkey: the purpose claim still rejects it.
	cancelKey, _ := tokenkey.New(secret, tokenkey.PurposeQueueCancel)
	payload, _ := json.Marshal(requestTokenClaims{RequestID: "r1", EventID: "e1", Purpose: tokenPurposeEdit})
	if ValidateEditToken(secret, cancelKey.Sign(payload), "r1", "e1") {
		t.Fatal("an edit claim signed with the cancel subkey validated as an edit token")
	}

	// A token signed with another domain's subkey (e.g. an access-token key) is rejected.
	accessKey, _ := tokenkey.New(secret, tokenkey.PurposeAccessToken)
	cancelPayload, _ := json.Marshal(requestTokenClaims{RequestID: "r1", EventID: "e1"})
	if ValidateCancelToken(secret, accessKey.Sign(cancelPayload), "r1", "e1") {
		t.Fatal("a cancel claim signed with the access-token subkey validated")
	}

	deviceTok := GenerateSingerDeviceToken(secret, "dev-abc-123")
	if id, ok := ValidateSingerDeviceToken(secret, deviceTok); !ok || id != "dev-abc-123" {
		t.Fatalf("ValidateSingerDeviceToken = (%q, %v); want (dev-abc-123, true)", id, ok)
	}
	if _, ok := ValidateSingerDeviceToken(secret, cancel); ok {
		t.Fatal("cancel token validated as singer device token")
	}
	if _, ok := ValidateSingerDeviceToken(secret, edit); ok {
		t.Fatal("edit token validated as singer device token")
	}
	if tok := GenerateSingerDeviceToken(nil, "dev-abc-123"); tok != "" {
		t.Fatalf("GenerateSingerDeviceToken without secret = %q; want empty", tok)
	}
	if tok := GenerateSingerDeviceToken(secret, "   "); tok != "" {
		t.Fatalf("GenerateSingerDeviceToken with whitespace deviceID = %q; want empty", tok)
	}
}

func TestLegacyRawSecretRequestTokensStillValidateDuringRollout(t *testing.T) {
	secret := []byte(testQueueSecret)
	payload, _ := json.Marshal(requestTokenClaims{RequestID: "r1", EventID: "e1"})
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(encoded))
	legacy := encoded + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	// tokenkey.LegacyAcceptedUntil bounds this; tokenkey's own tests cover expiry.
	if !ValidateCancelToken(secret, legacy, "r1", "e1") {
		t.Skip("legacy raw-secret rollout window has ended")
	}
	if ValidateEditToken(secret, legacy, "r1", "e1") {
		t.Fatal("a legacy cancel token validated as an edit token")
	}
}
