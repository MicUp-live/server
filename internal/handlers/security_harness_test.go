package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

const (
	handlerTestSecret = "handler-test-secret-with-at-least-32-bytes"
	pathMe            = "/api/v1/auth/me"
)

type memAuthStore struct {
	store.AuthStore
	mu                sync.Mutex
	users             map[string]*models.User
	authSessions      int
	credentialChanges int
	raceNextChange    bool  // simulate another device rotating the epoch between auth and commit
	nextChangeErr     error // returned by the next ChangeUserCredentials call
}

func (s *memAuthStore) GetUser(_ context.Context, id string) (*models.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[id]
	if !ok {
		return nil, os.ErrNotExist
	}
	c := *u
	return &c, nil
}

func (s *memAuthStore) GetUserByEmail(_ context.Context, email string) (*models.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.users {
		if u.Email == email {
			c := *u
			return &c, nil
		}
	}
	return nil, os.ErrNotExist
}

func (s *memAuthStore) CreateAuthSession(_ context.Context, _ *models.AuthSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.authSessions++
	return nil
}

func (s *memAuthStore) UpdateUser(_ context.Context, u *models.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := *u
	s.users[u.ID] = &c
	return nil
}

func (s *memAuthStore) ChangeUserCredentials(_ context.Context, change store.CredentialChange) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.users[change.UserID]
	if s.nextChangeErr != nil {
		err := s.nextChangeErr
		s.nextChangeErr = nil
		return err
	}
	if s.raceNextChange {
		s.raceNextChange = false
		return store.ErrCredentialChangeConflict
	}
	if cur == nil || cur.AuthEpoch != change.ExpectedAuthEpoch || cur.Email != change.ExpectedEmail {
		return store.ErrCredentialChangeConflict
	}
	c := *change.User
	s.users[change.UserID] = &c
	s.credentialChanges++
	return nil
}

func (s *memAuthStore) setEpoch(id, epoch string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[id].AuthEpoch = epoch
}

type memPasskeyStore struct {
	store.PasskeyStore
	mu        sync.Mutex
	sessions  map[string]*models.WebAuthnSession
	creds     map[string][]*models.PasskeyCredential
	saved     int
	created   int
	saveError error
}

func (s *memPasskeyStore) SaveWebAuthnSession(_ context.Context, session *models.WebAuthnSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[session.SessionID] = session
	return nil
}

func (s *memPasskeyStore) ConsumeWebAuthnSession(_ context.Context, id string) (*models.WebAuthnSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[id]
	if !ok {
		return nil, os.ErrNotExist
	}
	delete(s.sessions, id)
	return session, nil
}

func (s *memPasskeyStore) ListPasskeyCredentialsForUser(_ context.Context, userID string) ([]*models.PasskeyCredential, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*models.PasskeyCredential(nil), s.creds[userID]...), nil
}

func (s *memPasskeyStore) SavePasskeyCredential(_ context.Context, cred *models.PasskeyCredential) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.saveError != nil {
		return s.saveError
	}
	s.creds[cred.UserID] = append(s.creds[cred.UserID], cred)
	s.saved++
	return nil
}

func (s *memPasskeyStore) CreateUserWithPasskey(_ context.Context, _ *models.User, cred *models.PasskeyCredential) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.creds[cred.UserID] = append(s.creds[cred.UserID], cred)
	s.created++
	return nil
}

type securityHarness struct {
	t        *testing.T
	authDB   *memAuthStore
	passDB   *memPasskeyStore
	auth     *AuthHandler
	passkeys *PasskeyHandler
}

func newSecurityHarness(t *testing.T, users ...*models.User) *securityHarness {
	t.Helper()
	authDB := &memAuthStore{users: map[string]*models.User{}}
	for _, u := range users {
		c := *u
		authDB.users[u.ID] = &c
	}
	passDB := &memPasskeyStore{sessions: map[string]*models.WebAuthnSession{}, creds: map[string][]*models.PasskeyCredential{}}
	authHandler, err := NewAuthHandler(authDB, handlerTestSecret)
	if err != nil {
		t.Fatal(err)
	}
	authHandler.EmailSender = nil
	passkeyHandler, err := NewPasskeyHandler(authDB, passDB, authHandler)
	if err != nil {
		t.Fatal(err)
	}
	return &securityHarness{t: t, authDB: authDB, passDB: passDB, auth: authHandler, passkeys: passkeyHandler}
}

func (h *securityHarness) bearer(u *models.User) map[string]string {
	h.t.Helper()
	tok, err := h.auth.newAccessToken(u.ID, u.AuthEpoch)
	if err != nil {
		h.t.Fatal(err)
	}
	return map[string]string{"Authorization": "Bearer " + tok}
}

// authenticates reports whether caller's headers pass RequireAuth.
func (h *securityHarness) authenticates(caller map[string]string) bool {
	h.t.Helper()
	rec := serve(h.t, h.auth.RequireAuth(h.auth.Me), http.MethodGet, pathMe, nil, caller)
	return rec.Code == http.StatusOK
}

func serve(t *testing.T, handler http.HandlerFunc, method, path string, body any, headers ...map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for _, set := range headers {
		for k, v := range set {
			req.Header.Set(k, v)
		}
	}
	rec := httptest.NewRecorder()
	handler(rec, req)
	return rec
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return out
}

func mergeHeaders(sets ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, set := range sets {
		for k, v := range set {
			out[k] = v
		}
	}
	return out
}

func testUser(t *testing.T, id, email, password, epoch string) *models.User {
	t.Helper()
	u := &models.User{ID: id, Email: email, DisplayName: id, AuthEpoch: epoch, IsHost: true}
	if password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
		if err != nil {
			t.Fatal(err)
		}
		u.PasswordHash = string(hash)
	}
	return u
}
