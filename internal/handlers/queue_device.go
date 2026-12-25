package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"

	"micup.live/server/internal/queue"
)

const singerDeviceHeader = "X-Singer-Device"

// resolveSingerDevice validates the caller's X-Singer-Device token when present,
// or mints a fresh anonymous device ID and signed token for personal devices.
// Returns (deviceID, signedToken, verified). When secret is unavailable, all
// values are zero and admission falls back to normalized singer name.
func resolveSingerDevice(secret []byte, r *http.Request) (string, string, bool) {
	if raw := strings.TrimSpace(r.Header.Get(singerDeviceHeader)); raw != "" {
		if deviceID, ok := queue.ValidateSingerDeviceToken(secret, raw); ok {
			return deviceID, raw, true
		}
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", "", false
	}
	deviceID := hex.EncodeToString(buf)
	signed := queue.GenerateSingerDeviceToken(secret, deviceID)
	if signed == "" {
		return "", "", false
	}
	return deviceID, signed, false
}
