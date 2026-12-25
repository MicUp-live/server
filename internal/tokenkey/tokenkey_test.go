package tokenkey

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"testing"
	"time"
)

const testSecret = "test-signing-secret-with-at-least-32-bytes"

var allPurposes = []string{
	PurposeAccessToken, PurposeDeletionRecovery, PurposeEmailVerification,
	PurposePasswordReset, PurposeReauth, PurposeQueueCancel, PurposeQueueEdit,
	PurposeSingerDevice,
}

func rawSign(key []byte, payload []byte) string {
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	h := hmac.New(sha256.New, key)
	h.Write([]byte(encoded))
	return encoded + "." + base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

func TestDeriveProducesDistinctSubkeysPerPurpose(t *testing.T) {
	seen := map[string]string{}
	for _, purpose := range allPurposes {
		key, err := Derive([]byte(testSecret), purpose)
		if err != nil {
			t.Fatalf("Derive(%q): %v", purpose, err)
		}
		if len(key) != sha256.Size || bytes.Equal(key, []byte(testSecret)) {
			t.Fatalf("Derive(%q) returned an unusable key", purpose)
		}
		if other, dup := seen[string(key)]; dup {
			t.Fatalf("purposes %q and %q share a subkey", purpose, other)
		}
		seen[string(key)] = purpose
		again, _ := Derive([]byte(testSecret), purpose)
		if !bytes.Equal(key, again) {
			t.Fatalf("Derive(%q) is not deterministic", purpose)
		}
	}
	otherRoot, _ := Derive([]byte(testSecret+"-rotated"), PurposeAccessToken)
	if _, dup := seen[string(otherRoot)]; dup {
		t.Fatal("a different root secret produced the same subkey")
	}
}

func TestDeriveFailsClosedWithoutSecret(t *testing.T) {
	for _, secret := range [][]byte{nil, {}, []byte("too-short")} {
		if _, err := Derive(secret, PurposeAccessToken); !errors.Is(err, ErrMissingSecret) {
			t.Fatalf("Derive(%q) err = %v; want ErrMissingSecret", secret, err)
		}
		if _, err := New(secret, PurposeQueueCancel); !errors.Is(err, ErrMissingSecret) {
			t.Fatalf("New(%q) err = %v; want ErrMissingSecret", secret, err)
		}
	}
	if _, err := Derive([]byte(testSecret), " "); err == nil {
		t.Fatal("Derive accepted an empty purpose")
	}
	var zero Key
	if zero.Valid() || zero.Sign([]byte("x")) != "" {
		t.Fatal("zero Key must not sign")
	}
	if _, err := zero.Open(rawSign([]byte(testSecret), []byte("x"))); err == nil {
		t.Fatal("zero Key must not verify")
	}
}

func TestCrossDomainTokensAreRejected(t *testing.T) {
	keys := map[string]Key{}
	for _, purpose := range allPurposes {
		k, err := New([]byte(testSecret), purpose)
		if err != nil {
			t.Fatal(err)
		}
		keys[purpose] = k
	}
	payload := []byte(`{"sub":"user-1"}`)
	for signer, signingKey := range keys {
		token := signingKey.Sign(payload)
		for verifier, verifyingKey := range keys {
			got, err := verifyingKey.Open(token)
			if signer == verifier {
				if err != nil || !bytes.Equal(got, payload) {
					t.Fatalf("%s token failed its own domain: %v", signer, err)
				}
				continue
			}
			if err == nil {
				t.Fatalf("%s token verified as %s", signer, verifier)
			}
		}
	}
}

func TestOpenRejectsMalformedAndTamperedTokens(t *testing.T) {
	k, _ := New([]byte(testSecret), PurposeAccessToken)
	token := k.Sign([]byte(`{"sub":"a"}`))
	for _, bad := range []string{"", "nodot", token + ".extra", "a.!!!", token[:len(token)-2] + "AA"} {
		if _, err := k.Open(bad); err == nil {
			t.Fatalf("Open(%q) succeeded", bad)
		}
	}
}

func TestLegacyRawSecretTokensOnlyVerifyDuringRolloutWindow(t *testing.T) {
	legacyToken := rawSign([]byte(testSecret), []byte(`{"r":"req-1"}`))

	strict, _ := New([]byte(testSecret), PurposeQueueCancel)
	if _, err := strict.Open(legacyToken); err == nil {
		t.Fatal("a key without legacy support accepted a raw-secret token")
	}

	k, _ := NewWithLegacy([]byte(testSecret), PurposeQueueCancel)
	k.now = func() time.Time { return LegacyAcceptedUntil.Add(-time.Minute) }
	if _, err := k.Open(legacyToken); err != nil {
		t.Fatalf("legacy token rejected inside the rollout window: %v", err)
	}
	if signed := k.Sign([]byte(`{"r":"req-1"}`)); signed == legacyToken {
		t.Fatal("NewWithLegacy signed with the raw root secret")
	}
	k.now = func() time.Time { return LegacyAcceptedUntil }
	if _, err := k.Open(legacyToken); err == nil {
		t.Fatal("legacy token accepted after the rollout window")
	}
}
