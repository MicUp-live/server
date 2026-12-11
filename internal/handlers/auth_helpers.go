package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"micup.live/server/internal/logging"
	"micup.live/server/internal/models"
)

func (h *AuthHandler) publicBaseURL(r *http.Request) string {
	if h.PublicBaseURL != "" {
		return strings.TrimRight(h.PublicBaseURL, "/")
	}
	// Local development has no configured public URL. Production must set one.
	proto := "https"
	if r.TLS == nil {
		if forwardedProto := r.Header.Get("X-Forwarded-Proto"); forwardedProto != "" {
			proto = forwardedProto
		} else if strings.HasPrefix(r.Host, "localhost") || strings.HasPrefix(r.Host, "127.0.0.1") {
			proto = "http"
		}
	}
	host := r.Host
	if host == "" {
		host = "micup.live"
	}
	return fmt.Sprintf("%s://%s", proto, host)
}

func (h *AuthHandler) setRefreshCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{Name: "micup_refresh", Value: token, Path: "/api/v1/auth",
		MaxAge: int(refreshTokenLifetime.Seconds()), HttpOnly: true, Secure: h.CookieSecure, SameSite: http.SameSiteLaxMode})
}

func (h *AuthHandler) clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: "micup_refresh", Value: "", Path: "/api/v1/auth",
		MaxAge: -1, HttpOnly: true, Secure: h.CookieSecure, SameSite: http.SameSiteLaxMode})
}

// SendVerificationEmailSafe generates a token and delivers the verification email with a short timeout.
// logCtx supplies the request-scoped logger. The send detaches from logCtx
// cancellation, so a client that disconnects early does not abort delivery,
// while the 5-second timeout still bounds it.
// Running synchronously ensures execution completes in serverless runtimes (AWS Lambda) before the container freezes.
func (h *AuthHandler) SendVerificationEmailSafe(logCtx context.Context, baseURL string, user *models.User) {
	if h == nil || h.EmailSender == nil || user == nil || user.Email == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(logCtx), 5*time.Second)
	defer cancel()
	logger := logging.FromContext(logCtx).With("category", "auth", "user_id", user.ID)
	token, err := h.newVerificationToken(user.ID, user.Email)
	if err != nil {
		logger.Error("failed to generate verification token", "error", err)
		return
	}
	verifyURL := fmt.Sprintf("%s/verify-email?token=%s", baseURL, token)
	if err := h.EmailSender.SendVerificationEmail(ctx, user.Email, user.DisplayName, verifyURL); err != nil {
		logger.Warn("failed to send verification email", "error", err)
	} else {
		logger.Info("verification email sent")
	}
}

func newRefreshToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

func hashToken(token string) []byte {
	digest := sha256.Sum256([]byte(token))
	return digest[:]
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func writeAuthJSON(w http.ResponseWriter, status int, value interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func writeAuthError(w http.ResponseWriter, status int, detail string) {
	if status >= 500 {
		slog.Error("auth request failed", "category", "auth", "status", status, "detail", detail)
	} else if status >= 400 {
		slog.Warn("auth request rejected", "category", "auth", "status", status, "detail", detail)
	}
	writeAuthJSON(w, status, map[string]string{"detail": detail})
}
