package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"micup.live/server/internal/store"
)

func TestEmailChangeDuplicateEmailReturns409AndOtherDBErrorsReturn500(t *testing.T) {
	alice := testUser(t, "alice", "alice@example.com", "old-password-1", "epoch-1")
	h := newSecurityHarness(t, alice)
	caller := h.bearer(alice)

	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{"duplicate email", fmt.Errorf("change user credentials: %w", store.ErrEmailExists), http.StatusConflict},
		{"transient DB error", errors.New("change user credentials: connection reset by peer"), http.StatusInternalServerError},
	} {
		h.authDB.nextChangeErr = tc.err
		code, resp := h.patchMe(caller, map[string]any{"email": "carol@example.com", "current_password": "old-password-1"})
		if code != tc.want {
			t.Errorf("%s during email change = %d %v; want %d", tc.name, code, resp, tc.want)
		}
	}
	if h.authDB.credentialChanges != 0 {
		t.Fatal("a failed credential change was recorded")
	}
}

func TestProfileEmailMustBeValid(t *testing.T) {
	alice := testUser(t, "alice", "alice@example.com", "old-password-1", "epoch-1")
	h := newSecurityHarness(t, alice)
	caller := h.bearer(alice)

	for _, email := range []string{"", "   ", "not-an-email", "@example.com", "alice@", "a b@example.com"} {
		code, resp := h.patchMe(caller, map[string]any{"email": email, "current_password": "old-password-1"})
		if code != http.StatusBadRequest {
			t.Errorf("email %q = %d %v; want 400", email, code, resp)
		}
	}
	if stored, _ := h.authDB.GetUser(t.Context(), alice.ID); stored.Email != "alice@example.com" || h.authDB.credentialChanges != 0 {
		t.Fatalf("an invalid email was written: stored=%q changes=%d", stored.Email, h.authDB.credentialChanges)
	}
}
