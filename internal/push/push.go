// Package push implements RFC 8291 (aes128gcm) payload encryption and
// RFC 8292 (VAPID ES256) Web Push delivery using Go standard-library crypto.
package push

import (
	"bytes"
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
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"golang.org/x/crypto/hkdf"
)

const (
	maxEndpointLength = 2048
	aes128GCMRecordSz = 4096
	defaultTTLSeconds = "300"
	defaultTimeout    = 4 * time.Second
)

var (
	// ErrSubscriptionGone indicates the browser push service rejected the
	// subscription with 404 or 410 and the stored row should be removed.
	ErrSubscriptionGone = errors.New("push subscription gone")
	// ErrInvalidSubscription indicates malformed endpoint or key material.
	ErrInvalidSubscription = errors.New("invalid push subscription")
)

// Subscription holds the browser PushSubscription fields required for delivery.
type Subscription struct {
	Endpoint string `json:"endpoint"`
	P256DH   string `json:"p256dh"`
	Auth     string `json:"auth"`
}

// Payload is the JSON body delivered to the browser service worker's push event.
type Payload struct {
	Title     string `json:"title"`
	Body      string `json:"body"`
	Tag       string `json:"tag"`
	URL       string `json:"url"`
	EventID   string `json:"event_id,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

// Sender delivers Web Push notifications and exposes its VAPID public key.
type Sender interface {
	PublicKey() string
	Send(ctx context.Context, sub Subscription, payload Payload) error
}

// GenerateVAPIDPrivateKey generates a random P-256 private key scalar encoded
// as unpadded base64url (32 raw bytes).
func GenerateVAPIDPrivateKey() (string, error) {
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return "", fmt.Errorf("generate vapid key: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(priv.Bytes()), nil
}

// ValidateEndpoint enforces https-only, bounded length, and rejects loopback,
// private, and link-local hosts to prevent SSRF via push endpoints.
func ValidateEndpoint(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxEndpointLength {
		return fmt.Errorf("%w: endpoint required and must be <= %d bytes", ErrInvalidSubscription, maxEndpointLength)
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" || u.User != nil {
		return fmt.Errorf("%w: endpoint must be a valid https URL", ErrInvalidSubscription)
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return fmt.Errorf("%w: endpoint host not allowed", ErrInvalidSubscription)
	}
	if addr, err := netip.ParseAddr(host); err == nil && isDisallowedAddr(addr) {
		return fmt.Errorf("%w: endpoint address not allowed", ErrInvalidSubscription)
	}
	return nil
}

var disallowedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
}

func isDisallowedAddr(addr netip.Addr) bool {
	addr = addr.Unmap()
	if addr.IsLoopback() ||
		addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsUnspecified() ||
		addr.IsMulticast() {
		return true
	}
	for _, p := range disallowedPrefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// ValidateSubscription checks the endpoint and key material of a PushSubscription.
func ValidateSubscription(sub Subscription) error {
	if err := ValidateEndpoint(sub.Endpoint); err != nil {
		return err
	}
	if _, err := decodeP256PublicKey(sub.P256DH); err != nil {
		return fmt.Errorf("%w: invalid p256dh key", ErrInvalidSubscription)
	}
	auth, err := decodeBase64URL(sub.Auth)
	if err != nil || len(auth) != 16 {
		return fmt.Errorf("%w: invalid auth secret", ErrInvalidSubscription)
	}
	return nil
}

// WebPushSender sends RFC 8291/8292 encrypted Web Push messages over HTTPS.
type WebPushSender struct {
	ecdsaKey      *ecdsa.PrivateKey
	publicKeyB64  string
	subject       string
	httpClient    *http.Client
	now           func() time.Time
	skipSSRFDial  bool
	skipURLScheme bool
}

// NewWebPushSender builds a WebPushSender from a base64url-encoded 32-byte
// P-256 private key and a VAPID subject (mailto:... or https://...).
func NewWebPushSender(privateKeyB64, subject string) (*WebPushSender, error) {
	rawPriv, err := decodeBase64URL(strings.TrimSpace(privateKeyB64))
	if err != nil || len(rawPriv) != 32 {
		return nil, errors.New("vapid private key must be 32 base64url-encoded bytes")
	}
	ecdhPriv, err := ecdh.P256().NewPrivateKey(rawPriv)
	if err != nil {
		return nil, fmt.Errorf("invalid vapid private key: %w", err)
	}
	subject = strings.TrimSpace(subject)
	if !strings.HasPrefix(subject, "mailto:") && !strings.HasPrefix(subject, "https://") {
		return nil, errors.New("vapid subject must start with mailto: or https://")
	}

	pubBytes := ecdhPriv.PublicKey().Bytes() // 65-byte uncompressed 0x04 || X || Y
	if len(pubBytes) != 65 || pubBytes[0] != 0x04 {
		return nil, errors.New("unexpected vapid public key format")
	}
	ecdsaKey := &ecdsa.PrivateKey{
		PublicKey: ecdsa.PublicKey{
			Curve: elliptic.P256(),
			X:     new(big.Int).SetBytes(pubBytes[1:33]),
			Y:     new(big.Int).SetBytes(pubBytes[33:65]),
		},
		D: new(big.Int).SetBytes(rawPriv),
	}

	s := &WebPushSender{
		ecdsaKey:     ecdsaKey,
		publicKeyB64: base64.RawURLEncoding.EncodeToString(pubBytes),
		subject:      subject,
		now:          time.Now,
	}
	s.httpClient = &http.Client{
		Timeout: defaultTimeout,
		Transport: &http.Transport{
			DialContext: s.safeDialContext,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return s, nil
}

// PublicKey returns the base64url-encoded uncompressed P-256 VAPID applicationServerKey.
func (s *WebPushSender) PublicKey() string {
	if s == nil {
		return ""
	}
	return s.publicKeyB64
}

// Send encrypts payload for sub and POSTs it to the browser's push endpoint.
func (s *WebPushSender) Send(ctx context.Context, sub Subscription, payload Payload) error {
	if !s.skipURLScheme {
		if err := ValidateSubscription(sub); err != nil {
			return err
		}
	}
	plaintext, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal push payload: %w", err)
	}
	body, err := encryptPayload(plaintext, sub)
	if err != nil {
		return fmt.Errorf("encrypt push payload: %w", err)
	}
	authHeader, err := s.buildVAPIDHeader(sub.Endpoint, s.now())
	if err != nil {
		return fmt.Errorf("sign vapid header: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build push request: %w", err)
	}
	req.Header.Set("Authorization", authHeader)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", defaultTTLSeconds)
	req.Header.Set("Urgency", "high")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("send push request: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		return ErrSubscriptionGone
	}
	return fmt.Errorf("push endpoint returned status %d", resp.StatusCode)
}

func (s *WebPushSender) safeDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: defaultTimeout}
	if s.skipSSRFDial {
		return dialer.DialContext(ctx, network, addr)
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	for _, ip := range ips {
		if isDisallowedAddr(ip) {
			return nil, fmt.Errorf("%w: resolved disallowed IP", ErrInvalidSubscription)
		}
	}
	if len(ips) == 0 {
		return nil, errors.New("no IP addresses resolved for push endpoint")
	}
	// Prefer IPv4 first so IPv4-only AWS Lambda environments do not fail on
	// an unreachable AAAA record before trying A records.
	ordered := make([]netip.Addr, 0, len(ips))
	for _, ip := range ips {
		if ip.Unmap().Is4() {
			ordered = append(ordered, ip.Unmap())
		}
	}
	for _, ip := range ips {
		if !ip.Unmap().Is4() {
			ordered = append(ordered, ip)
		}
	}
	var lastErr error
	for _, ip := range ordered {
		conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if dialErr == nil {
			return conn, nil
		}
		lastErr = dialErr
	}
	return nil, lastErr
}

func (s *WebPushSender) buildVAPIDHeader(endpoint string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", errors.New("invalid push endpoint URL")
	}
	aud := strings.ToLower(u.Scheme) + "://" + u.Host

	headerJSON := `{"typ":"JWT","alg":"ES256"}`
	claimsJSON, err := json.Marshal(struct {
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
		Sub string `json:"sub"`
	}{
		Aud: aud,
		Exp: now.Add(12 * time.Hour).Unix(),
		Sub: s.subject,
	})
	if err != nil {
		return "", err
	}

	signingInput := base64.RawURLEncoding.EncodeToString([]byte(headerJSON)) + "." +
		base64.RawURLEncoding.EncodeToString(claimsJSON)
	digest := sha256.Sum256([]byte(signingInput))

	r, sVal, err := ecdsa.Sign(rand.Reader, s.ecdsaKey, digest[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	sVal.FillBytes(sig[32:])

	jwt := signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
	return fmt.Sprintf("vapid t=%s, k=%s", jwt, s.publicKeyB64), nil
}

// encryptPayload implements RFC 8291 + RFC 8188 (aes128gcm) content encoding.
func encryptPayload(plaintext []byte, sub Subscription) ([]byte, error) {
	uaPub, err := decodeP256PublicKey(sub.P256DH)
	if err != nil {
		return nil, err
	}
	authSecret, err := decodeBase64URL(sub.Auth)
	if err != nil || len(authSecret) != 16 {
		return nil, errors.New("invalid auth secret")
	}

	asPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	asPubBytes := asPriv.PublicKey().Bytes()
	uaPubBytes := uaPub.Bytes()

	ecdhSecret, err := asPriv.ECDH(uaPub)
	if err != nil {
		return nil, err
	}

	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, err
	}

	// RFC 8291 §3.3: IKM = HKDF-Expand(HKDF-Extract(auth, ecdh_secret), "WebPush: info\x00" || ua_pub || as_pub, 32)
	keyInfo := make([]byte, 0, len("WebPush: info\x00")+len(uaPubBytes)+len(asPubBytes))
	keyInfo = append(keyInfo, "WebPush: info\x00"...)
	keyInfo = append(keyInfo, uaPubBytes...)
	keyInfo = append(keyInfo, asPubBytes...)
	ikm, err := hkdfDerive(ecdhSecret, authSecret, keyInfo, 32)
	if err != nil {
		return nil, err
	}

	// RFC 8291 §3.4: CEK (16 bytes) and Nonce (12 bytes)
	cek, err := hkdfDerive(ikm, salt, []byte("Content-Encoding: aes128gcm\x00"), 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdfDerive(ikm, salt, []byte("Content-Encoding: nonce\x00"), 12)
	if err != nil {
		return nil, err
	}

	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	if len(plaintext)+1+gcm.Overhead() > aes128GCMRecordSz {
		return nil, fmt.Errorf("push payload exceeds single-record limit (%d bytes)", aes128GCMRecordSz)
	}
	// RFC 8188 §2: final record delimiter is 0x02.
	padded := make([]byte, len(plaintext)+1)
	copy(padded, plaintext)
	padded[len(plaintext)] = 0x02

	ciphertext := gcm.Seal(nil, nonce, padded, nil)

	// RFC 8188 §2.1 header: salt(16) || rs(4) || idlen(1) || keyid(65) || ciphertext
	out := make([]byte, 0, 16+4+1+len(asPubBytes)+len(ciphertext))
	out = append(out, salt...)
	out = binary.BigEndian.AppendUint32(out, aes128GCMRecordSz)
	out = append(out, byte(len(asPubBytes)))
	out = append(out, asPubBytes...)
	out = append(out, ciphertext...)
	return out, nil
}

func hkdfDerive(secret, salt, info []byte, length int) ([]byte, error) {
	r := hkdf.New(sha256.New, secret, salt, info)
	out := make([]byte, length)
	if _, err := io.ReadFull(r, out); err != nil {
		return nil, err
	}
	return out, nil
}

func decodeP256PublicKey(encoded string) (*ecdh.PublicKey, error) {
	raw, err := decodeBase64URL(encoded)
	if err != nil {
		return nil, err
	}
	return ecdh.P256().NewPublicKey(raw)
}

func decodeBase64URL(s string) ([]byte, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "=")
	return base64.RawURLEncoding.DecodeString(s)
}
