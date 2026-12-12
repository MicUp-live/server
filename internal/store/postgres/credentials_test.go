package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

func TestChangeUserCredentialsRotatesEpochAndRevokesSessions(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	u := createTestUser(t, s, "creds-owner@example.com", true, true)
	other := createTestUser(t, s, "creds-other@example.com", true, true)

	oldSession := []byte("refresh-token-hash-before-change")
	if err := s.CreateAuthSession(ctx, &models.AuthSession{TokenHash: oldSession, UserID: u.ID, AuthEpoch: u.AuthEpoch, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatalf("CreateAuthSession: %v", err)
	}

	// A second account already holds the target email: unique violation, nothing changes.
	taken := *u
	taken.Email, taken.AuthEpoch = other.Email, "epoch-taken"
	err := s.ChangeUserCredentials(ctx, store.CredentialChange{UserID: u.ID, ExpectedEmail: u.Email, ExpectedAuthEpoch: u.AuthEpoch, User: &taken})
	if !errors.Is(err, store.ErrEmailExists) {
		t.Fatalf("changing to another account's email err = %v; want ErrEmailExists", err)
	}

	// The epoch must actually rotate.
	same := *u
	same.PasswordHash = "hash-v2"
	if err := s.ChangeUserCredentials(ctx, store.CredentialChange{UserID: u.ID, ExpectedEmail: u.Email, ExpectedAuthEpoch: u.AuthEpoch, User: &same}); err == nil {
		t.Fatal("a credential change without a new epoch succeeded")
	}

	changed := *u
	changed.Email, changed.PasswordHash, changed.AuthEpoch, changed.EmailVerified = "Creds-New@Example.com", "hash-v2", "epoch-2", false
	if err := s.ChangeUserCredentials(ctx, store.CredentialChange{UserID: u.ID, ExpectedEmail: u.Email, ExpectedAuthEpoch: u.AuthEpoch, User: &changed}); err != nil {
		t.Fatalf("ChangeUserCredentials: %v", err)
	}
	got, err := s.GetUser(ctx, u.ID)
	if err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	if got.Email != "creds-new@example.com" || got.PasswordHash != "hash-v2" || got.AuthEpoch != "epoch-2" || got.EmailVerified {
		t.Fatalf("stored user = %+v", got)
	}
	if _, err := s.ConsumeAuthSession(ctx, oldSession); err == nil {
		t.Fatal("a refresh session from the previous epoch survived the credential change")
	}

	// A writer holding the pre-change snapshot is fenced out.
	stale := *u
	stale.PasswordHash, stale.AuthEpoch = "hash-attacker", "epoch-attacker"
	err = s.ChangeUserCredentials(ctx, store.CredentialChange{UserID: u.ID, ExpectedEmail: u.Email, ExpectedAuthEpoch: u.AuthEpoch, User: &stale})
	if !errors.Is(err, store.ErrCredentialChangeConflict) {
		t.Fatalf("stale credential change err = %v; want ErrCredentialChangeConflict", err)
	}
	if got, _ := s.GetUser(ctx, u.ID); got.PasswordHash != "hash-v2" {
		t.Fatal("a stale credential change overwrote the password")
	}

	if _, err := s.BeginAccountDeletion(ctx, other.ID, nil); err != nil {
		t.Fatalf("BeginAccountDeletion: %v", err)
	}
	deleting, _ := s.GetUser(ctx, other.ID)
	next := *deleting
	next.Deleting, next.AuthEpoch = false, "epoch-after-delete"
	err = s.ChangeUserCredentials(ctx, store.CredentialChange{UserID: other.ID, ExpectedEmail: other.Email, ExpectedAuthEpoch: deleting.AuthEpoch, User: &next})
	if !errors.Is(err, store.ErrAccountDeleting) {
		t.Fatalf("credential change on a deleting account err = %v; want ErrAccountDeleting", err)
	}
}
