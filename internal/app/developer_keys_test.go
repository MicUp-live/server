package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"micup.live/server/internal/config"
	"micup.live/server/internal/handlers"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

type keyRouteAuthStore struct {
	store.AuthStore
	users map[string]*models.User
}

func (s *keyRouteAuthStore) GetUser(_ context.Context, id string) (*models.User, error) {
	return s.users[id], nil
}

func (s *keyRouteAuthStore) CreateAuthSession(_ context.Context, _ *models.AuthSession) error {
	return nil
}

type keyRouteStore struct {
	store.DeveloperKeyStore
	keys  map[string]*models.DeveloperKey
	calls int
}

func (s *keyRouteStore) CreateDeveloperKey(_ context.Context, raw string, key *models.DeveloperKey) error {
	s.calls++
	key.ID = "created-key"
	s.keys[raw] = key
	return nil
}

func (s *keyRouteStore) GetDeveloperKey(_ context.Context, raw string) (*models.DeveloperKey, error) {
	return s.keys[raw], nil
}

func (s *keyRouteStore) ListDeveloperKeys(_ context.Context, owner string) ([]*models.DeveloperKey, error) {
	s.calls++
	var keys []*models.DeveloperKey
	for _, key := range s.keys {
		if key.OwnerID == owner {
			keys = append(keys, key)
		}
	}
	return keys, nil
}

func (s *keyRouteStore) RevokeDeveloperKey(_ context.Context, id, owner string) error {
	s.calls++
	for raw, key := range s.keys {
		if key.ID == id && key.OwnerID == owner {
			delete(s.keys, raw)
		}
	}
	return nil
}

func (s *keyRouteStore) TouchDeveloperKeyLastUsed(_ context.Context, _ string) error {
	return nil
}

func keyRouteRequest(router http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)
	return resp
}

func TestRouterDeveloperKeyManagementRequiresHostSession(t *testing.T) {
	const secret = "test-signing-secret-with-at-least-32-bytes"
	authStore := &keyRouteAuthStore{users: map[string]*models.User{
		"host":   {ID: "host", IsHost: true},
		"singer": {ID: "singer"},
	}}
	keys := &keyRouteStore{keys: map[string]*models.DeveloperKey{
		"mk_live_readonly": {ID: "read-key", OwnerID: "host", ScopeVersion: 1, Scopes: []string{handlers.DeveloperScopeRequestsRead}},
		"mk_live_full":     {ID: "full-key", OwnerID: "host", ScopeVersion: 1, Scopes: []string{handlers.DeveloperScopeRequestsRead, handlers.DeveloperScopeRequestsWrite}},
	}}
	router, err := NewRouter(config.Config{Environment: config.Development, AuthSecret: secret,
		DeveloperKeyScopeMode: handlers.DeveloperKeyScopeEnforce}, Dependencies{Auth: authStore, DeveloperKeys: keys})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}
	for _, token := range []string{"mk_live_readonly", "mk_live_full"} {
		for _, tc := range []struct{ method, path, body string }{
			{http.MethodPost, "/api/v1/api-keys", `{"name":"escalated","scopes":["events:write"]}`},
			{http.MethodGet, "/api/v1/api-keys", ""},
			{http.MethodDelete, "/api/v1/api-keys/read-key", ""},
		} {
			t.Run(token+"/"+tc.method+" "+tc.path, func(t *testing.T) {
				before := keys.calls
				resp := keyRouteRequest(router, tc.method, tc.path, tc.body, token)
				if resp.Code != http.StatusUnauthorized {
					t.Fatalf("status = %d, body = %s; want 401", resp.Code, resp.Body.String())
				}
				if keys.calls != before {
					t.Fatalf("key store calls = %d; want %d", keys.calls, before)
				}
			})
		}
	}
	auth, err := handlers.NewAuthHandler(authStore, secret)
	if err != nil {
		t.Fatalf("create auth handler: %v", err)
	}
	issueToken := func(user *models.User) string {
		t.Helper()
		resp := httptest.NewRecorder()
		auth.WriteSession(resp, httptest.NewRequest(http.MethodGet, "/", nil), user, http.StatusOK)
		if resp.Code != http.StatusOK {
			t.Fatalf("issue session: status = %d, body = %s", resp.Code, resp.Body.String())
		}
		var session struct {
			AccessToken string `json:"access_token"`
		}
		if err := json.Unmarshal(resp.Body.Bytes(), &session); err != nil {
			t.Fatalf("decode session: %v", err)
		}
		return session.AccessToken
	}
	singerToken := issueToken(authStore.users["singer"])
	if resp := keyRouteRequest(router, http.MethodGet, "/api/v1/api-keys", "", singerToken); resp.Code != http.StatusForbidden {
		t.Fatalf("singer status = %d; want 403", resp.Code)
	}
	hostToken := issueToken(authStore.users["host"])
	created := keyRouteRequest(router, http.MethodPost, "/api/v1/api-keys", `{"name":"integration","scopes":["requests:read"]}`, hostToken)
	if created.Code != http.StatusCreated {
		t.Fatalf("host create status = %d, body = %s; want 201", created.Code, created.Body.String())
	}
	if resp := keyRouteRequest(router, http.MethodGet, "/api/v1/api-keys", "", hostToken); resp.Code != http.StatusOK {
		t.Fatalf("host list status = %d; want 200", resp.Code)
	}
	if resp := keyRouteRequest(router, http.MethodDelete, "/api/v1/api-keys/created-key", "", hostToken); resp.Code != http.StatusNoContent {
		t.Fatalf("host revoke status = %d; want 204", resp.Code)
	}
}

func TestRouterDeveloperKeyLifecycleAndScopeModes_Postgres(t *testing.T) {
	ctx, pgStore := openIsolatedContractPostgresStore(t)
	const secret = "test-signing-secret-with-at-least-32-bytes"

	host := &models.User{
		ID:          "usr_devkey_host_01",
		Email:       "devkey-host@micup.live",
		DisplayName: "DevKey Host",
		IsHost:      true,
		AuthEpoch:   "epoch_devkey_01",
	}
	if err := pgStore.CreateUser(ctx, host); err != nil {
		t.Fatalf("create host: %v", err)
	}
	hostToken := makeHostSessionToken(host.ID, host.AuthEpoch, []byte(secret))

	deps := Dependencies{
		Auth:          pgStore,
		DeveloperKeys: pgStore,
		Events:        pgStore,
		Songbooks:     pgStore,
		Requests:      pgStore,
	}
	enforcedRouter, err := NewRouter(config.Config{
		Environment:           config.Development,
		AuthSecret:            secret,
		DeveloperKeyScopeMode: handlers.DeveloperKeyScopeEnforce,
	}, deps)
	if err != nil {
		t.Fatalf("create enforced router: %v", err)
	}
	reportRouter, err := NewRouter(config.Config{
		Environment:           config.Development,
		AuthSecret:            secret,
		DeveloperKeyScopeMode: handlers.DeveloperKeyScopeReport,
	}, deps)
	if err != nil {
		t.Fatalf("create report router: %v", err)
	}

	// 1. Create developer key via HTTP; raw_key is returned once and omitted on list.
	createRec := keyRouteRequest(enforcedRouter, http.MethodPost, "/api/v1/api-keys", `{"name":"OBS Dock"}`, hostToken)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create key status = %d: %s", createRec.Code, createRec.Body.String())
	}
	var created models.KeyResponse
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created key: %v", err)
	}
	if !strings.HasPrefix(created.RawKey, "mk_live_") {
		t.Fatalf("expected mk_live_ prefix, got %q", created.RawKey)
	}
	wantDefaults := map[string]bool{
		handlers.DeveloperScopeEventsRead:    true,
		handlers.DeveloperScopeEventsWrite:   true,
		handlers.DeveloperScopeRequestsRead:  true,
		handlers.DeveloperScopeRequestsWrite: true,
		handlers.DeveloperScopeCatalogsWrite: true,
	}
	if len(created.Scopes) != len(wantDefaults) {
		t.Fatalf("omitted scopes defaulted to %v; want 5 scopes", created.Scopes)
	}
	for _, s := range created.Scopes {
		if !wantDefaults[s] {
			t.Fatalf("unexpected default scope %q in %v", s, created.Scopes)
		}
	}

	listRec := keyRouteRequest(enforcedRouter, http.MethodGet, "/api/v1/api-keys", "", hostToken)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list keys status = %d: %s", listRec.Code, listRec.Body.String())
	}
	if strings.Contains(listRec.Body.String(), created.RawKey) {
		t.Fatalf("list response leaked raw_key")
	}

	// 2. Authenticating with raw key succeeds on host route and touches last_used_at in Postgres.
	evRec := keyRouteRequest(enforcedRouter, http.MethodGet, "/api/v1/events", "", created.RawKey)
	if evRec.Code != http.StatusOK {
		t.Fatalf("GET /events with raw key = %d: %s", evRec.Code, evRec.Body.String())
	}
	storedKeys, err := pgStore.ListDeveloperKeys(ctx, host.ID)
	if err != nil || len(storedKeys) != 1 || storedKeys[0].LastUsedAt.IsZero() {
		t.Fatalf("expected last_used_at persisted in Postgres, got keys=%+v err=%v", storedKeys, err)
	}

	// 3. Expired key is rejected with 403 before route handling.
	expiredRaw := "mk_live_expired000000000000000000000000000000000000000000000000"
	expiredAt := time.Now().UTC().Add(-time.Minute)
	if err := pgStore.CreateDeveloperKey(ctx, expiredRaw, &models.DeveloperKey{
		OwnerID:   host.ID,
		Name:      "expired",
		KeyPrefix: expiredRaw[:12],
		Scopes:    []string{handlers.DeveloperScopeEventsRead},
		ExpiresAt: expiredAt,
	}); err != nil {
		t.Fatalf("seed expired key: %v", err)
	}
	if rec := keyRouteRequest(enforcedRouter, http.MethodGet, "/api/v1/events", "", expiredRaw); rec.Code != http.StatusForbidden {
		t.Fatalf("expired key status = %d; want 403", rec.Code)
	}

	// 4. Revoking the key returns 204 and subsequent usage returns 401; unknown keys also return 401.
	if rec := keyRouteRequest(enforcedRouter, http.MethodDelete, "/api/v1/api-keys/"+created.ID, "", hostToken); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke status = %d; want 204", rec.Code)
	}
	if rec := keyRouteRequest(enforcedRouter, http.MethodGet, "/api/v1/events", "", created.RawKey); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked key status = %d; want 401", rec.Code)
	}
	if rec := keyRouteRequest(enforcedRouter, http.MethodGet, "/api/v1/events", "", "mk_live_unknown000000000000000000000000000000000000000000000000"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unknown key status = %d; want 401", rec.Code)
	}

	// 5. Scope modes: enforce denies insufficient scope with 403, report allows it, and legacy empty scopes remain grandfathered.
	narrowRec := keyRouteRequest(enforcedRouter, http.MethodPost, "/api/v1/api-keys", `{"name":"Read Requests Only","scopes":["requests:read"]}`, hostToken)
	if narrowRec.Code != http.StatusCreated {
		t.Fatalf("create narrow key = %d: %s", narrowRec.Code, narrowRec.Body.String())
	}
	var narrowKey models.KeyResponse
	if err := json.Unmarshal(narrowRec.Body.Bytes(), &narrowKey); err != nil {
		t.Fatalf("decode narrow key: %v", err)
	}
	deniedRec := keyRouteRequest(enforcedRouter, http.MethodGet, "/api/v1/events", "", narrowKey.RawKey)
	if deniedRec.Code != http.StatusForbidden {
		t.Fatalf("enforce insufficient scope = %d; want 403", deniedRec.Code)
	}
	var deniedBody map[string]string
	if err := json.Unmarshal(deniedRec.Body.Bytes(), &deniedBody); err != nil {
		t.Fatalf("decode denied body: %v", err)
	}
	if deniedBody["error"] != "insufficient_scope" || deniedBody["required_scope"] != handlers.DeveloperScopeEventsRead {
		t.Fatalf("unexpected scope denial body: %+v", deniedBody)
	}

	if rec := keyRouteRequest(reportRouter, http.MethodGet, "/api/v1/events", "", narrowKey.RawKey); rec.Code != http.StatusOK {
		t.Fatalf("report mode status = %d; want 200", rec.Code)
	}

	legacyRaw := "mk_live_legacy0000000000000000000000000000000000000000000000000"
	if err := pgStore.CreateDeveloperKey(ctx, legacyRaw, &models.DeveloperKey{
		OwnerID:   host.ID,
		Name:      "legacy",
		KeyPrefix: legacyRaw[:12],
	}); err != nil {
		t.Fatalf("seed legacy key: %v", err)
	}
	if rec := keyRouteRequest(enforcedRouter, http.MethodGet, "/api/v1/events", "", legacyRaw); rec.Code != http.StatusOK {
		t.Fatalf("legacy empty-scope key in enforce mode = %d; want 200", rec.Code)
	}
}
