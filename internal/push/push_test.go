package push

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidateEndpointBlocksSSRF(t *testing.T) {
	bad := []string{
		"",
		"http://fcm.googleapis.com/fcm/send/abc",
		"https://localhost/push",
		"https://foo.localhost/push",
		"https://printer.local/push",
		"https://127.0.0.1/push",
		"https://169.254.169.254/latest/meta-data/",
		"https://10.0.0.1/push",
		"https://100.64.0.1/push",
		"https://0.0.0.1/push",
		"https://192.168.1.5/push",
		"https://[::1]/push",
		"https://[64:ff9b::1]/push",
		"https://user:pass@fcm.googleapis.com/push",
	}
	for _, ep := range bad {
		if err := ValidateEndpoint(ep); !errors.Is(err, ErrInvalidSubscription) {
			t.Errorf("ValidateEndpoint(%q) = %v, want ErrInvalidSubscription", ep, err)
		}
	}

	good := []string{
		"https://fcm.googleapis.com/fcm/send/example-token",
		"https://web.push.apple.com/QExampleEndpoint",
		"https://updates.push.services.mozilla.com/wpush/v2/example",
	}
	for _, ep := range good {
		if err := ValidateEndpoint(ep); err != nil {
			t.Errorf("ValidateEndpoint(%q) unexpected error: %v", ep, err)
		}
	}
}

func TestWebPushSender_EncryptsAndSignsRFC8291And8292(t *testing.T) {
	vapidPriv, err := GenerateVAPIDPrivateKey()
	if err != nil {
		t.Fatalf("GenerateVAPIDPrivateKey: %v", err)
	}
	sender, err := NewWebPushSender(vapidPriv, "mailto:contact@micup.live")
	if err != nil {
		t.Fatalf("NewWebPushSender: %v", err)
	}
	sender.skipSSRFDial = true
	sender.skipURLScheme = true

	// Simulated browser User Agent keypair + auth secret.
	uaPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate UA key: %v", err)
	}
	authSecret := make([]byte, 16)
	_, _ = io.ReadFull(rand.Reader, authSecret)

	var gotBody []byte
	var gotAuth, gotEncoding, gotTTL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotEncoding = r.Header.Get("Content-Encoding")
		gotTTL = r.Header.Get("TTL")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	sub := Subscription{
		Endpoint: srv.URL + "/wpush/v2/test",
		P256DH:   base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(authSecret),
	}
	want := Payload{
		Title:     "You're on stage",
		Body:      `Head to the stage now for "Bohemian Rhapsody"!`,
		Tag:       "micup-upnext-req-1",
		URL:       "/event/evt-1",
		EventID:   "evt-1",
		RequestID: "req-1",
	}

	if err := sender.Send(context.Background(), sub, want); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if gotEncoding != "aes128gcm" || gotTTL != "300" {
		t.Fatalf("unexpected headers: encoding=%q ttl=%q", gotEncoding, gotTTL)
	}

	// Verify VAPID ES256 JWT signature with the derived public key.
	if !strings.HasPrefix(gotAuth, "vapid t=") {
		t.Fatalf("unexpected Authorization header: %q", gotAuth)
	}
	parts := strings.Split(strings.TrimPrefix(gotAuth, "vapid "), ", ")
	jwtStr := strings.TrimPrefix(parts[0], "t=")
	pubKeyStr := strings.TrimPrefix(parts[1], "k=")
	if pubKeyStr != sender.PublicKey() {
		t.Fatalf("vapid k mismatch")
	}
	jwtParts := strings.Split(jwtStr, ".")
	if len(jwtParts) != 3 {
		t.Fatalf("malformed JWT: %q", jwtStr)
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(jwtParts[2])
	if err != nil || len(sigBytes) != 64 {
		t.Fatalf("invalid JWT signature bytes")
	}
	pubBytes, _ := base64.RawURLEncoding.DecodeString(pubKeyStr)
	ecdsaPub := &ecdsa.PublicKey{
		Curve: elliptic.P256(),
		X:     new(big.Int).SetBytes(pubBytes[1:33]),
		Y:     new(big.Int).SetBytes(pubBytes[33:65]),
	}
	digest := sha256.Sum256([]byte(jwtParts[0] + "." + jwtParts[1]))
	rInt := new(big.Int).SetBytes(sigBytes[:32])
	sInt := new(big.Int).SetBytes(sigBytes[32:])
	if !ecdsa.Verify(ecdsaPub, digest[:], rInt, sInt) {
		t.Fatalf("VAPID ES256 signature verification failed")
	}

	// Decrypt RFC 8291 aes128gcm body using UA private key and verify JSON payload.
	salt := gotBody[:16]
	rs := binary.BigEndian.Uint32(gotBody[16:20])
	if rs != aes128GCMRecordSz {
		t.Fatalf("unexpected record size %d", rs)
	}
	idLen := int(gotBody[20])
	asPubBytes := gotBody[21 : 21+idLen]
	ciphertext := gotBody[21+idLen:]

	asPub, err := ecdh.P256().NewPublicKey(asPubBytes)
	if err != nil {
		t.Fatalf("parse AS public key: %v", err)
	}
	ecdhSecret, err := uaPriv.ECDH(asPub)
	if err != nil {
		t.Fatalf("UA ECDH: %v", err)
	}
	keyInfo := append([]byte("WebPush: info\x00"), uaPriv.PublicKey().Bytes()...)
	keyInfo = append(keyInfo, asPubBytes...)
	ikm, err := hkdfDerive(ecdhSecret, authSecret, keyInfo, 32)
	if err != nil {
		t.Fatalf("ikm: %v", err)
	}
	cek, _ := hkdfDerive(ikm, salt, []byte("Content-Encoding: aes128gcm\x00"), 16)
	nonce, _ := hkdfDerive(ikm, salt, []byte("Content-Encoding: nonce\x00"), 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	decrypted, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		t.Fatalf("GCM decrypt failed: %v", err)
	}
	if len(decrypted) == 0 || decrypted[len(decrypted)-1] != 0x02 {
		t.Fatalf("missing RFC 8188 final record delimiter")
	}
	var got Payload
	if err := json.Unmarshal(decrypted[:len(decrypted)-1], &got); err != nil {
		t.Fatalf("unmarshal decrypted payload: %v", err)
	}
	if got != want {
		t.Fatalf("decrypted payload = %+v, want %+v", got, want)
	}
}

func TestWebPushSender_ReturnsGoneOn404And410(t *testing.T) {
	vapidPriv, _ := GenerateVAPIDPrivateKey()
	sender, _ := NewWebPushSender(vapidPriv, "mailto:contact@micup.live")
	sender.skipSSRFDial = true
	sender.skipURLScheme = true

	uaPriv, _ := ecdh.P256().GenerateKey(rand.Reader)
	authSecret := make([]byte, 16)
	_, _ = io.ReadFull(rand.Reader, authSecret)

	for _, code := range []int{http.StatusNotFound, http.StatusGone} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
		}))
		sub := Subscription{
			Endpoint: srv.URL + "/gone",
			P256DH:   base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes()),
			Auth:     base64.RawURLEncoding.EncodeToString(authSecret),
		}
		err := sender.Send(context.Background(), sub, Payload{Title: "test"})
		srv.Close()
		if !errors.Is(err, ErrSubscriptionGone) {
			t.Errorf("status %d: got err %v, want ErrSubscriptionGone", code, err)
		}
	}
}
