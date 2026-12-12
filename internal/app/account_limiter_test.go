package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"micup.live/server/internal/config"
	"micup.live/server/internal/handlers"
	"micup.live/server/internal/models"
)

func TestAccountLimiterKeysOnTheSignedInUser(t *testing.T) {
	const secret = "account-limiter-test-secret-at-least-32-bytes"
	authHandler, err := handlers.NewAuthHandler(&keyRouteAuthStore{users: map[string]*models.User{
		"alice": {ID: "alice", AuthEpoch: "a1"},
		"bob":   {ID: "bob", AuthEpoch: "b1"},
	}}, secret)
	if err != nil {
		t.Fatal(err)
	}
	limits := newRouteLimiters(config.Config{AuthRateLimit: 2}, nil)
	h := authHandler.RequireAuth(limits.account(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	call := func(userID, epoch, ip string) int {
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/auth/me", nil)
		req.RemoteAddr = ip + ":1234"
		req.Header.Set("Authorization", "Bearer "+makeHostSessionToken(userID, epoch, []byte(secret)))
		rec := httptest.NewRecorder()
		h(rec, req)
		return rec.Code
	}
	// One user rotating addresses still shares a bucket.
	if call("alice", "a1", "198.51.100.1") != http.StatusNoContent || call("alice", "a1", "198.51.100.2") != http.StatusNoContent {
		t.Fatal("first two attempts should pass")
	}
	if code := call("alice", "a1", "198.51.100.3"); code != http.StatusTooManyRequests {
		t.Fatalf("third attempt for the same user from a new address = %d; want 429", code)
	}
	// Another user on the same address has their own bucket.
	if code := call("bob", "b1", "198.51.100.1"); code != http.StatusNoContent {
		t.Fatalf("other user on a shared address = %d; want 204", code)
	}
}
