package handlers

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"micup.live/server/internal/models"
	"micup.live/server/internal/tokenkey"
)

const (
	verificationTokenLifetime = 24 * time.Hour
	reauthTokenLifetime       = 5 * time.Minute
	verifyEmailAction         = "verify-email"
	reauthAction              = "reauth"
)

// authKeys holds one HKDF subkey of AUTH_SECRET per token family (L1).
type authKeys struct {
	access       tokenkey.Key
	deletion     tokenkey.Key
	verification tokenkey.Key
	reauth       tokenkey.Key
}

// newAuthKeys derives every auth-token subkey. Access and re-auth tokens are
// short-lived and verify only under their subkey: a pre-rollout access token
// fails once and the client refreshes with its (opaque, unaffected) refresh
// cookie. Deletion-recovery and email-verification links outlive a deploy, so
// they also verify against the raw secret until tokenkey.LegacyAcceptedUntil.
func newAuthKeys(secret []byte) (authKeys, error) {
	var keys authKeys
	var err error
	if keys.access, err = tokenkey.New(secret, tokenkey.PurposeAccessToken); err != nil {
		return authKeys{}, err
	}
	if keys.reauth, err = tokenkey.New(secret, tokenkey.PurposeReauth); err != nil {
		return authKeys{}, err
	}
	if keys.deletion, err = tokenkey.NewWithLegacy(secret, tokenkey.PurposeDeletionRecovery); err != nil {
		return authKeys{}, err
	}
	if keys.verification, err = tokenkey.NewWithLegacy(secret, tokenkey.PurposeEmailVerification); err != nil {
		return authKeys{}, err
	}
	return keys, nil
}

type reauthClaims struct {
	UserID    string `json:"sub"`
	AuthEpoch string `json:"auth_epoch,omitempty"`
	Action    string `json:"act"`
	ExpiresAt int64  `json:"exp"`
}

func signClaims(key tokenkey.Key, claims any) (string, error) {
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	token := key.Sign(payload)
	if token == "" {
		return "", tokenkey.ErrMissingSecret
	}
	return token, nil
}

func openClaims(key tokenkey.Key, token string, claims any) error {
	payload, err := key.Open(token)
	if err != nil {
		return err
	}
	return json.Unmarshal(payload, claims)
}

func (h *AuthHandler) newAccessToken(userID, epoch string) (string, error) {
	return signClaims(h.keys.access, accessClaims{UserID: userID, AuthEpoch: epoch, ExpiresAt: time.Now().Add(accessTokenLifetime).Unix()})
}

func validAccessClaims(claims *accessClaims) bool {
	return claims.UserID != "" && claims.ExpiresAt > time.Now().Unix()
}

// parseAccessToken verifies a session access token. Deletion-recovery tokens
// are signed with another subkey and never verify here.
func (h *AuthHandler) parseAccessToken(token string) (*accessClaims, error) {
	var claims accessClaims
	if err := openClaims(h.keys.access, token, &claims); err != nil || !validAccessClaims(&claims) || claims.Action != "" {
		return nil, errors.New("expired or invalid token")
	}
	return &claims, nil
}

// parseDeletionCapableToken accepts either a deletion-recovery token or a
// session access token, each only under its own subkey.
func (h *AuthHandler) parseDeletionCapableToken(token string) (*accessClaims, error) {
	var claims accessClaims
	if err := openClaims(h.keys.deletion, token, &claims); err == nil && validAccessClaims(&claims) && claims.Action == deletionRecoveryAction {
		return &claims, nil
	}
	return h.parseAccessToken(token)
}

// NewDeletionRecoveryToken issues a single-purpose token scoped strictly to resuming
// DELETE /api/v1/auth/me for the given user and deletion epoch.
func (h *AuthHandler) NewDeletionRecoveryToken(userID, deletionEpoch string) (string, error) {
	if strings.TrimSpace(userID) == "" || strings.TrimSpace(deletionEpoch) == "" {
		return "", errors.New("user ID and deletion epoch are required")
	}
	return signClaims(h.keys.deletion, accessClaims{
		UserID:        userID,
		Action:        deletionRecoveryAction,
		DeletionEpoch: deletionEpoch,
		ExpiresAt:     time.Now().Add(deletionRecoveryTokenLifetime).Unix(),
	})
}

func (h *AuthHandler) newVerificationToken(userID, email string) (string, error) {
	return signClaims(h.keys.verification, verificationClaims{
		UserID:    userID,
		Email:     email,
		Action:    verifyEmailAction,
		ExpiresAt: time.Now().Add(verificationTokenLifetime).Unix(),
	})
}

func (h *AuthHandler) parseVerificationToken(token string) (*verificationClaims, error) {
	var claims verificationClaims
	if err := openClaims(h.keys.verification, token, &claims); err != nil ||
		claims.UserID == "" || claims.Action != verifyEmailAction || claims.ExpiresAt <= time.Now().Unix() {
		return nil, errors.New("expired or invalid verification link")
	}
	return &claims, nil
}

// NewReauthToken issues a five-minute proof that user just confirmed a passkey,
// bound to the user's current auth epoch. A credential change rotates the
// epoch, so a proof cannot authorize a second change.
func (h *AuthHandler) NewReauthToken(user *models.User) (string, error) {
	if user == nil || user.Deleting || user.ID == "" {
		return "", errors.New("user is required")
	}
	return signClaims(h.keys.reauth, reauthClaims{
		UserID:    user.ID,
		AuthEpoch: user.AuthEpoch,
		Action:    reauthAction,
		ExpiresAt: time.Now().Add(reauthTokenLifetime).Unix(),
	})
}

// validReauthToken reports whether token is a live re-auth proof for user at its current epoch.
func (h *AuthHandler) validReauthToken(token string, user *models.User) bool {
	var claims reauthClaims
	if err := openClaims(h.keys.reauth, token, &claims); err != nil {
		return false
	}
	return claims.Action == reauthAction && claims.ExpiresAt > time.Now().Unix() &&
		claims.UserID == user.ID && claims.AuthEpoch == user.AuthEpoch
}
