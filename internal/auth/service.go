// Package auth owns password-reset decisions and orchestration.
package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"micup.live/server/internal/email"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
	"micup.live/server/internal/tokenkey"
)

const maxPasswordBytes = 72

var (
	ErrShortPassword = errors.New("password must be at least 8 characters")
	ErrLongPassword  = errors.New("password must be at most 72 bytes")
)

// ValidatePassword enforces minimum character and bcrypt maximum byte bounds.
func ValidatePassword(password string) error {
	if len(password) < 8 {
		return ErrShortPassword
	}
	if len(password) > maxPasswordBytes {
		return ErrLongPassword
	}
	return nil
}

type ResetStore interface {
	GetUserByEmail(context.Context, string) (*models.User, error)
	ResetPassword(context.Context, store.PasswordResetCommit) error
}

type Service struct {
	store ResetStore
	key   tokenkey.Key
	now   func() time.Time
}

// NewService signs reset links with the password-reset HKDF subkey of secret.
// A missing or short secret leaves the zero key, so no link can be issued or
// accepted (fail closed). Links signed with the raw secret before the HKDF
// rollout verify until tokenkey.LegacyAcceptedUntil (they expire in an hour).
func NewService(repository ResetStore, secret string) *Service {
	key, err := tokenkey.NewWithLegacy([]byte(secret), tokenkey.PurposePasswordReset)
	if err != nil {
		key = tokenkey.Key{}
	}
	return &Service{store: repository, key: key, now: time.Now}
}

type resetClaims struct {
	UserID    string `json:"sub"`
	Email     string `json:"email"`
	Action    string `json:"act"`
	ExpiresAt int64  `json:"exp"`
	AuthEpoch string `json:"auth_epoch,omitempty"`
}

// IssueResetToken binds a one-hour link to the user's current authentication epoch.
// Links issued before an epoch was introduced remain valid only until the first reset.
func (s *Service) IssueResetToken(user *models.User) (string, error) {
	if user == nil || user.Deleting {
		return "", store.ErrInvalidPasswordReset
	}
	payload, err := json.Marshal(resetClaims{UserID: user.ID, Email: user.Email,
		Action: "reset-password", ExpiresAt: s.now().Add(time.Hour).Unix(), AuthEpoch: user.AuthEpoch})
	if err != nil {
		return "", err
	}
	token := s.key.Sign(payload)
	if token == "" {
		return "", tokenkey.ErrMissingSecret
	}
	return token, nil
}

// RequestPasswordReset reports delivery/storage failures to its caller. The HTTP
// adapter still returns a neutral response so account existence remains private.
func (s *Service) RequestPasswordReset(ctx context.Context, address, baseURL string, sender email.Sender) error {
	user, err := s.store.GetUserByEmail(ctx, strings.ToLower(strings.TrimSpace(address)))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find reset account: %w", err)
	}
	if user == nil || user.Deleting || sender == nil {
		return nil
	}
	token, err := s.IssueResetToken(user)
	if err != nil {
		return err
	}
	// Complete delivery synchronously, even if the request disconnects in Lambda.
	deliveryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return sender.SendPasswordResetEmail(deliveryCtx, user.Email, user.DisplayName,
		fmt.Sprintf("%s/reset-password?token=%s", baseURL, token))
}

// PasswordResetOptions controls optional revocation of separate account
// credentials on a verified account during password reset. Unverified accounts
// always revoke passkeys and developer keys on reset.
type PasswordResetOptions struct {
	RevokePasskeys      bool
	RevokeDeveloperKeys bool
}

// ConfirmPasswordReset consumes all links for the prior epoch and revokes prior
// bearer sessions in the same conditional user update as password replacement.
// A conflict is terminal: retrying an obsolete authorization cannot be safe.
func (s *Service) ConfirmPasswordReset(ctx context.Context, token, password string) error {
	return s.ConfirmPasswordResetWithOptions(ctx, token, password, PasswordResetOptions{})
}

// ConfirmPasswordResetWithOptions performs ConfirmPasswordReset with optional
// passkey and developer-key revocation for verified accounts.
func (s *Service) ConfirmPasswordResetWithOptions(ctx context.Context, token, password string, opts PasswordResetOptions) error {
	if err := ValidatePassword(password); err != nil {
		return err
	}
	claims, err := s.parseResetToken(token)
	if err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash reset password: %w", err)
	}
	epoch := make([]byte, 32)
	if _, err := rand.Read(epoch); err != nil {
		return err
	}
	if claims.ExpiresAt <= s.now().Unix() {
		return store.ErrInvalidPasswordReset
	}
	return s.store.ResetPassword(ctx, store.PasswordResetCommit{
		UserID:              claims.UserID,
		Email:               claims.Email,
		ExpectedAuthEpoch:   claims.AuthEpoch,
		AuthEpoch:           base64.RawURLEncoding.EncodeToString(epoch),
		PasswordHash:        string(hash),
		ExpiresAt:           time.Unix(claims.ExpiresAt, 0),
		RevokePasskeys:      opts.RevokePasskeys,
		RevokeDeveloperKeys: opts.RevokeDeveloperKeys,
	})
}

func (s *Service) parseResetToken(token string) (*resetClaims, error) {
	payload, err := s.key.Open(token)
	if err != nil {
		return nil, store.ErrInvalidPasswordReset
	}
	var claims resetClaims
	if err := json.Unmarshal(payload, &claims); err != nil || claims.UserID == "" || claims.Email == "" ||
		claims.Action != "reset-password" || claims.ExpiresAt <= s.now().Unix() {
		return nil, store.ErrInvalidPasswordReset
	}
	return &claims, nil
}
