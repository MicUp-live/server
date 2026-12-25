package handlers

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"micup.live/server/internal/auth"
	"micup.live/server/internal/logging"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

const (
	reauthRequiredCode      = "reauth_required"
	errReauthRequired       = "Confirm it's you with your current password or a passkey to change your email or password."
	errReauthPasskeyOnly    = "This account has no password. Confirm it's you with a passkey to change your email or password."
	errCurrentPasswordWrong = "Current password is incorrect."
	errInvalidAccessToken   = "invalid access token"
	errUpdateProfile        = "failed to update profile"
)

type updateProfileRequest struct {
	DisplayName     *string `json:"display_name"`
	Email           *string `json:"email"`
	AvatarURL       *string `json:"avatar_url"`
	IsHost          *bool   `json:"is_host"`
	Password        *string `json:"password"`
	CurrentPassword string  `json:"current_password"`
	ReauthToken     string  `json:"reauth_token"`
}

// UpdateMe updates profile settings for the authenticated user. Display name,
// avatar, and host mode change in place and return the User. Email and
// password changes (M3) require re-authentication (current_password, or a
// reauth_token from a passkey confirmation), rotate auth_epoch so every other
// session and refresh token is revoked, and return a fresh session for the caller.
func (h *AuthHandler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	user := UserFromContext(r.Context())
	if user == nil || user.Deleting {
		writeAuthError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req updateProfileRequest
	if err := decodeJSON(w, r, &req, authBodyLimit); err != nil {
		writeAuthError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Email != nil && !validProfileEmail(normalizeEmail(*req.Email)) {
		writeAuthError(w, http.StatusBadRequest, "Please enter a valid email address.")
		return
	}
	if req.AvatarURL != nil && !validOptionalHTTPSURL(*req.AvatarURL) {
		writeAuthError(w, http.StatusBadRequest, "Avatar URL must be a valid https URL.")
		return
	}

	updatedUser := *user
	emailChanged := applyProfileUpdates(&updatedUser, user.Email, req)
	passwordChanged := req.Password != nil && strings.TrimSpace(*req.Password) != ""
	if emailChanged || passwordChanged {
		h.changeCredentials(w, r, user, &updatedUser, req, emailChanged)
		return
	}

	if err := h.Store.UpdateUser(r.Context(), &updatedUser); err != nil {
		logging.FromContext(r.Context()).Error("failed updating profile", "category", "auth", "user_id", user.ID, "error", err)
		if errors.Is(err, store.ErrAccountDeleting) {
			writeAuthError(w, http.StatusUnauthorized, errInvalidAccessToken)
			return
		}
		writeAuthError(w, http.StatusInternalServerError, errUpdateProfile)
		return
	}
	logging.FromContext(r.Context()).Info("profile updated", "category", "auth", "user_id", updatedUser.ID, "is_host", updatedUser.IsHost)
	writeAuthJSON(w, http.StatusOK, &updatedUser)
}

// validProfileEmail accepts a normalized address with a non-empty local part and domain.
func validProfileEmail(email string) bool {
	at := strings.Index(email, "@")
	return at > 0 && at < len(email)-1 && !strings.ContainsAny(email, " \t\r\n")
}

// validOptionalHTTPSURL accepts an empty string (clears the field) or an https URL with a hostname.
func validOptionalHTTPSURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return true
	}
	if len(trimmed) > 2048 {
		return false
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] < 0x20 || trimmed[i] == 0x7f {
			return false
		}
	}
	parsed, err := url.Parse(trimmed)
	return err == nil && strings.EqualFold(parsed.Scheme, "https") && parsed.Hostname() != "" && parsed.User == nil
}

func applyProfileUpdates(updated *models.User, currentEmail string, req updateProfileRequest) bool {
	if req.DisplayName != nil {
		if name := strings.TrimSpace(*req.DisplayName); name != "" {
			updated.DisplayName = name
		}
	}
	emailChanged := false
	if req.Email != nil {
		if newEmail := normalizeEmail(*req.Email); newEmail != currentEmail {
			emailChanged = true
			updated.Email = newEmail
			updated.EmailVerified = false
		}
	}
	if req.AvatarURL != nil {
		updated.AvatarURL = strings.TrimSpace(*req.AvatarURL)
	}
	if req.IsHost != nil {
		updated.IsHost = *req.IsHost
	}
	return emailChanged
}

func applyPasswordUpdate(updated *models.User, password *string) (int, string) {
	if password == nil || strings.TrimSpace(*password) == "" {
		return 0, ""
	}
	if err := auth.ValidatePassword(*password); err != nil {
		return http.StatusBadRequest, err.Error()
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(*password), bcrypt.DefaultCost)
	if err != nil {
		return http.StatusInternalServerError, "failed to hash password"
	}
	updated.PasswordHash = string(passwordHash)
	return 0, ""
}

// changeCredentials re-authenticates the caller, commits the email/password
// change with a new auth epoch, and re-issues the caller's session.
func (h *AuthHandler) changeCredentials(w http.ResponseWriter, r *http.Request, current, updated *models.User, req updateProfileRequest, emailChanged bool) {
	ctx := r.Context()
	if msg := h.reauthFailure(current, req); msg != "" {
		logging.FromContext(ctx).Warn("credential change refused: re-authentication required", "category", "auth", "user_id", current.ID)
		writeAuthJSON(w, http.StatusForbidden, map[string]string{"detail": msg, "code": reauthRequiredCode})
		return
	}
	if status, msg := applyPasswordUpdate(updated, req.Password); status != 0 {
		writeAuthError(w, status, msg)
		return
	}
	epoch, err := newAuthEpoch()
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, errUpdateProfile)
		return
	}
	updated.AuthEpoch = epoch
	if err := h.Store.ChangeUserCredentials(ctx, store.CredentialChange{
		UserID:            current.ID,
		ExpectedEmail:     current.Email,
		ExpectedAuthEpoch: current.AuthEpoch,
		User:              updated,
	}); err != nil {
		logging.FromContext(ctx).Error("failed changing credentials", "category", "auth", "user_id", current.ID, "error", err)
		writeCredentialChangeError(w, err)
		return
	}
	logging.FromContext(ctx).Info("credentials changed; other sessions revoked", "category", "auth", "user_id", current.ID,
		"email_changed", emailChanged, "password_changed", updated.PasswordHash != current.PasswordHash)
	if emailChanged {
		h.SendVerificationEmailSafe(ctx, h.publicBaseURL(r), updated)
	}
	h.WriteSession(w, r, updated, http.StatusOK)
}

// reauthFailure returns "" when req proves the caller is the account holder.
func (h *AuthHandler) reauthFailure(user *models.User, req updateProfileRequest) string {
	if req.CurrentPassword != "" {
		if user.PasswordHash == "" {
			return errReauthPasskeyOnly
		}
		if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.CurrentPassword)) != nil {
			return errCurrentPasswordWrong
		}
		return ""
	}
	if req.ReauthToken != "" && h.validReauthToken(req.ReauthToken, user) {
		return ""
	}
	if user.PasswordHash == "" {
		return errReauthPasskeyOnly
	}
	return errReauthRequired
}

func writeCredentialChangeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrAccountDeleting):
		writeAuthError(w, http.StatusUnauthorized, errInvalidAccessToken)
	case errors.Is(err, store.ErrCredentialChangeConflict):
		writeAuthError(w, http.StatusConflict, "Your account changed while saving. Sign in again and retry.")
	case errors.Is(err, store.ErrEmailExists):
		writeAuthError(w, http.StatusConflict, "an account with this email already exists")
	default:
		writeAuthError(w, http.StatusInternalServerError, errUpdateProfile)
	}
}

func newAuthEpoch() (string, error) {
	epoch := make([]byte, 32)
	if _, err := rand.Read(epoch); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(epoch), nil
}
