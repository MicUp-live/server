package queue

import (
	"encoding/json"
	"strings"

	"micup.live/server/internal/tokenkey"
)

const (
	tokenPurposeCancel       = "cancel"
	tokenPurposeEdit         = "edit"
	tokenPurposeSingerDevice = "singer-device"
)

type singerDeviceTokenClaims struct {
	DeviceID string `json:"d"`
	Purpose  string `json:"p"`
}

type requestTokenClaims struct {
	RequestID string `json:"r"`
	EventID   string `json:"e"`
	Purpose   string `json:"p,omitempty"`
}

// requestTokenKey derives the per-purpose signing key from the root secret.
// A missing or short secret yields the zero key, which signs and verifies
// nothing (fail closed). Tokens signed with the raw secret before the HKDF
// rollout verify until tokenkey.LegacyAcceptedUntil.
func requestTokenKey(secret []byte, purpose string) tokenkey.Key {
	label := tokenkey.PurposeQueueCancel
	if purpose == tokenPurposeEdit {
		label = tokenkey.PurposeQueueEdit
	}
	key, err := tokenkey.NewWithLegacy(secret, label)
	if err != nil {
		return tokenkey.Key{}
	}
	return key
}

func signRequestToken(secret []byte, claims requestTokenClaims) string {
	payload, err := json.Marshal(claims)
	if err != nil {
		return ""
	}
	return requestTokenKey(secret, claims.Purpose).Sign(payload)
}

func parseRequestToken(secret []byte, purpose, token string) (*requestTokenClaims, bool) {
	payload, err := requestTokenKey(secret, purpose).Open(token)
	if err != nil {
		return nil, false
	}
	var claims requestTokenClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, false
	}
	return &claims, true
}

// GenerateCancelToken issues an HMAC-SHA256 cancellation token for a request,
// signed with the queue-cancel subkey. It returns "" when no secret is configured.
func GenerateCancelToken(secret []byte, requestID, eventID string) string {
	return signRequestToken(secret, requestTokenClaims{
		RequestID: requestID,
		EventID:   eventID,
	})
}

// ValidateCancelToken validates an HMAC-SHA256 cancellation token against a request and event.
// Edit tokens are signed with a different subkey (and carry purpose "edit"), so they never validate here.
func ValidateCancelToken(secret []byte, token, requestID, eventID string) bool {
	claims, ok := parseRequestToken(secret, tokenPurposeCancel, token)
	if !ok {
		return false
	}
	if claims.Purpose != "" && claims.Purpose != tokenPurposeCancel {
		return false
	}
	if claims.RequestID != requestID {
		return false
	}
	if eventID != "" && claims.EventID != "" && claims.EventID != eventID {
		return false
	}
	return true
}

// GenerateEditToken issues a domain-separated HMAC-SHA256 capability token for
// replacing a request's song before the singer is called to stage.
func GenerateEditToken(secret []byte, requestID, eventID string) string {
	return signRequestToken(secret, requestTokenClaims{
		RequestID: requestID,
		EventID:   eventID,
		Purpose:   tokenPurposeEdit,
	})
}

// ValidateEditToken validates a domain-separated edit capability token against a request and event.
// Cancellation tokens cannot satisfy this check.
func ValidateEditToken(secret []byte, token, requestID, eventID string) bool {
	if requestID == "" || eventID == "" {
		return false
	}
	claims, ok := parseRequestToken(secret, tokenPurposeEdit, token)
	if !ok {
		return false
	}
	if claims.Purpose != tokenPurposeEdit {
		return false
	}
	return claims.RequestID == requestID && claims.EventID == eventID
}

// GenerateSingerDeviceToken signs an anonymous per-device singer ID using the
// domain-separated PurposeSingerDevice subkey. Returns "" if secret or deviceID is invalid.
func GenerateSingerDeviceToken(secret []byte, deviceID string) string {
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return ""
	}
	key, err := tokenkey.New(secret, tokenkey.PurposeSingerDevice)
	if err != nil {
		return ""
	}
	payload, err := json.Marshal(singerDeviceTokenClaims{
		DeviceID: deviceID,
		Purpose:  tokenPurposeSingerDevice,
	})
	if err != nil {
		return ""
	}
	return key.Sign(payload)
}

// ValidateSingerDeviceToken verifies a signed per-device singer token and returns
// its opaque device ID. Tokens from other purposes cannot verify here.
func ValidateSingerDeviceToken(secret []byte, token string) (string, bool) {
	if token == "" {
		return "", false
	}
	key, err := tokenkey.New(secret, tokenkey.PurposeSingerDevice)
	if err != nil {
		return "", false
	}
	payload, err := key.Open(token)
	if err != nil {
		return "", false
	}
	var claims singerDeviceTokenClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return "", false
	}
	if claims.Purpose != tokenPurposeSingerDevice || strings.TrimSpace(claims.DeviceID) == "" {
		return "", false
	}
	return strings.TrimSpace(claims.DeviceID), true
}
