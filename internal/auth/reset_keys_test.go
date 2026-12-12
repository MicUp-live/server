package auth

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
	"micup.live/server/internal/tokenkey"
)

const resetKeyTestSecret = "test-signing-secret-with-at-least-32-bytes"

func TestResetTokensFailClosedWithoutSecret(t *testing.T) {
	user := &models.User{ID: "u1", Email: "u1@example.com", AuthEpoch: "e1"}
	for _, secret := range []string{"", "short"} {
		svc := NewService(&resetTestStore{user: user}, secret)
		if tok, err := svc.IssueResetToken(user); err == nil || tok != "" {
			t.Fatalf("IssueResetToken with secret %q = %q, %v", secret, tok, err)
		}
	}
}

func TestResetTokensUseThePasswordResetSubkey(t *testing.T) {
	user := &models.User{ID: "u1", Email: "u1@example.com", AuthEpoch: "e1"}
	repo := &resetTestStore{user: user}
	svc := NewService(repo, resetKeyTestSecret)
	if _, err := svc.IssueResetToken(user); err != nil {
		t.Fatal(err)
	}

	// Identical reset claims signed with another purpose's subkey are rejected.
	payload, _ := json.Marshal(resetClaims{UserID: user.ID, Email: user.Email, Action: "reset-password",
		ExpiresAt: time.Now().Add(time.Hour).Unix(), AuthEpoch: user.AuthEpoch})
	for _, purpose := range []string{tokenkey.PurposeAccessToken, tokenkey.PurposeEmailVerification, tokenkey.PurposeReauth} {
		other, _ := tokenkey.New([]byte(resetKeyTestSecret), purpose)
		err := svc.ConfirmPasswordReset(context.Background(), other.Sign(payload), "new-password-1")
		if !errors.Is(err, store.ErrInvalidPasswordReset) || repo.commit != nil {
			t.Fatalf("reset claims signed for %s: err=%v commit=%v", purpose, err, repo.commit)
		}
	}
	resetKey, _ := tokenkey.New([]byte(resetKeyTestSecret), tokenkey.PurposePasswordReset)
	if err := svc.ConfirmPasswordReset(context.Background(), resetKey.Sign(payload), "new-password-1"); err != nil || repo.commit == nil {
		t.Fatalf("reset-subkey token rejected: %v", err)
	}
	if repo.commit.AuthEpoch == "" || repo.commit.AuthEpoch == user.AuthEpoch {
		t.Fatal("password reset did not rotate auth_epoch")
	}
}
