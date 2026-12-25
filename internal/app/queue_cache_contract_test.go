package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"micup.live/server/internal/config"
	"micup.live/server/internal/handlers"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

type failingRequestStore struct {
	store.RequestStore
}

func (f failingRequestStore) ListRequestsByEvent(context.Context, string) ([]*models.SongRequest, error) {
	return nil, errors.New("simulated database failure")
}

func TestRouterPublicQueueEdgeCachingAndConditionalPolling_Postgres(t *testing.T) {
	ctx, pgStore := openIsolatedContractPostgresStore(t)
	const secret = "test-signing-secret-with-at-least-32-bytes"

	host := &models.User{ID: "usr_qcache_host", Email: "qcache@micup.live", DisplayName: "Cache Host", IsHost: true, AuthEpoch: "ep_qcache"}
	if err := pgStore.CreateUser(ctx, host); err != nil {
		t.Fatalf("create user: %v", err)
	}
	hostAuth := map[string]string{"Authorization": "Bearer " + makeHostSessionToken(host.ID, host.AuthEpoch, []byte(secret))}
	sb := &models.Songbook{ID: "sb_qcache", PublicID: "pub_sb_qcache", OwnerID: host.ID, Name: "Cache Book", IsPublic: true}
	if err := pgStore.CreateSongbook(ctx, sb); err != nil {
		t.Fatalf("create songbook: %v", err)
	}
	now := time.Now().UTC()
	ev := &models.Event{
		ID: "evt_qcache", OwnerID: host.ID, SongbookID: sb.ID, Name: "Cache Show", JoinCode: "CACH1",
		Status: models.EventStatusActive, RotationMode: models.RotationModeFCFS,
		AutoAccept: true, QueueVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := pgStore.CreateEvent(ctx, ev); err != nil {
		t.Fatalf("create event: %v", err)
	}

	router, err := NewRouter(config.Config{
		Environment:           config.Development,
		AuthSecret:            secret,
		AllowedOrigins:        []string{"https://micup.live", "https://player.micup.live"},
		PublicRequestLimit:    100,
		DeveloperKeyScopeMode: handlers.DeveloperKeyScopeEnforce,
	}, Dependencies{
		Auth:          pgStore,
		DeveloperKeys: pgStore,
		Events:        pgStore,
		Songbooks:     pgStore,
		Requests:      pgStore,
	})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}

	// 1. Bare public queue GET emits edge cache headers, strong ETag, and Vary: Origin even without Origin header.
	first := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet,
		Path:   "/api/v1/events/" + ev.ID + "/queue",
	})
	if first.Code != http.StatusOK {
		t.Fatalf("first public queue = %d: %s", first.Code, first.Body.String())
	}
	if got := first.Header().Get("Cache-Control"); got != "public, max-age=2, s-maxage=3" {
		t.Fatalf("Cache-Control = %q; want %q", got, "public, max-age=2, s-maxage=3")
	}
	if got := first.Header().Get("Vary"); !strings.Contains(got, "Origin") {
		t.Fatalf("bare GET Vary = %q; want Origin", got)
	}
	etag1 := first.Header().Get("ETag")
	if etag1 == "" || !strings.HasPrefix(etag1, `"`) {
		t.Fatalf("expected quoted ETag, got %q", etag1)
	}
	if got := first.Header().Get("X-Queue-Version"); got != "1" {
		t.Fatalf("X-Queue-Version = %q; want 1", got)
	}

	// 2. If-None-Match (exact, weak, multi-tag, and wildcard *) returns 304 with empty body and cache headers.
	for _, inm := range []string{etag1, "W/" + etag1, `"other", ` + etag1, "*"} {
		reval := executeContractRequest(t, router, contractRequestSpec{
			Method:  http.MethodGet,
			Path:    "/api/v1/events/" + ev.ID + "/queue",
			Headers: map[string]string{"If-None-Match": inm},
		})
		if reval.Code != http.StatusNotModified {
			t.Fatalf("If-None-Match=%s status = %d; want 304", inm, reval.Code)
		}
		if reval.Body.Len() != 0 {
			t.Fatalf("If-None-Match=%s body len = %d; want 0", inm, reval.Body.Len())
		}
		if got := reval.Header().Get("ETag"); got != etag1 {
			t.Fatalf("304 ETag = %q; want %q", got, etag1)
		}
		if got := reval.Header().Get("Cache-Control"); got != "public, max-age=2, s-maxage=3" {
			t.Fatalf("304 Cache-Control = %q", got)
		}
	}

	// 3. Queue mutation advances version and invalidates the prior ETag.
	sub := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost,
		Path:   "/api/v1/events/" + ev.ID + "/requests",
		Body:   mustJSON(t, map[string]any{"singer_name": "Alex", "song_title": "Africa", "song_artist": "Toto"}),
	})
	if sub.Code != http.StatusCreated {
		t.Fatalf("submit = %d: %s", sub.Code, sub.Body.String())
	}

	afterMutation := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodGet,
		Path:    "/api/v1/events/" + ev.ID + "/queue",
		Headers: map[string]string{"If-None-Match": etag1, "Origin": "https://player.micup.live"},
	})
	if afterMutation.Code != http.StatusOK {
		t.Fatalf("stale If-None-Match after mutation = %d; want 200", afterMutation.Code)
	}
	if got := afterMutation.Header().Get("Vary"); !strings.Contains(got, "Origin") {
		t.Fatalf("cross-origin GET Vary = %q; want Origin", got)
	}
	etag2 := afterMutation.Header().Get("ETag")
	if etag2 == "" || etag2 == etag1 {
		t.Fatalf("expected updated ETag after mutation, got %q (prev %q)", etag2, etag1)
	}
	var payload struct {
		QueueVersion int64                    `json:"queue_version"`
		Queue        []models.PublicQueueItem `json:"queue"`
	}
	if err := json.Unmarshal(afterMutation.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode queue: %v", err)
	}
	if payload.QueueVersion != 2 || len(payload.Queue) != 1 {
		t.Fatalf("unexpected payload after mutation: %+v", payload)
	}

	// 3b. Event metadata update (announcement) also invalidates ETag.
	metaPatch := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPatch,
		Path:    "/api/v1/events/" + ev.ID,
		Headers: hostAuth,
		Body:    mustJSON(t, map[string]any{"announcement": "Last call for singers!"}),
	})
	if metaPatch.Code != http.StatusOK {
		t.Fatalf("patch announcement = %d: %s", metaPatch.Code, metaPatch.Body.String())
	}
	afterMeta := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodGet,
		Path:    "/api/v1/events/" + ev.ID + "/queue",
		Headers: map[string]string{"If-None-Match": etag2},
	})
	if afterMeta.Code != http.StatusOK {
		t.Fatalf("stale If-None-Match after announcement = %d; want 200", afterMeta.Code)
	}
	etag3 := afterMeta.Header().Get("ETag")
	if etag3 == "" || etag3 == etag2 {
		t.Fatalf("expected updated ETag after announcement, got %q (prev %q)", etag3, etag2)
	}

	// 4. Legacy ?since= conditional polling stays uncached (no-store) and preserves 204/200 semantics.
	sinceUnchanged := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet,
		Path:   "/api/v1/events/" + ev.ID + "/queue?since=3",
	})
	if sinceUnchanged.Code != http.StatusNoContent {
		t.Fatalf("?since=3 status = %d; want 204", sinceUnchanged.Code)
	}
	if got := sinceUnchanged.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("?since=3 Cache-Control = %q; want no-store", got)
	}
	if got := sinceUnchanged.Header().Get("ETag"); got != "" {
		t.Fatalf("?since=3 should not emit ETag, got %q", got)
	}

	sinceBypass := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet,
		Path:   "/api/v1/events/" + ev.ID + "/queue?since=-1",
	})
	if sinceBypass.Code != http.StatusOK {
		t.Fatalf("?since=-1 status = %d; want 200", sinceBypass.Code)
	}
	if got := sinceBypass.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("?since=-1 Cache-Control = %q; want no-store", got)
	}

	// 5. Missing event and storage 500 errors are never edge-cached and omit ETag/X-Queue-Version.
	missing := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet,
		Path:   "/api/v1/events/does-not-exist/queue",
	})
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing event status = %d; want 404", missing.Code)
	}
	if got := missing.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("404 Cache-Control = %q; want no-store", got)
	}

	failingRouter, err := NewRouter(config.Config{
		Environment:           config.Development,
		AuthSecret:            secret,
		AllowedOrigins:        []string{"https://micup.live"},
		PublicRequestLimit:    100,
		DeveloperKeyScopeMode: handlers.DeveloperKeyScopeEnforce,
	}, Dependencies{
		Auth:          pgStore,
		DeveloperKeys: pgStore,
		Events:        pgStore,
		Songbooks:     pgStore,
		Requests:      failingRequestStore{RequestStore: pgStore},
	})
	if err != nil {
		t.Fatalf("create failing router: %v", err)
	}
	errResp := executeContractRequest(t, failingRouter, contractRequestSpec{
		Method: http.MethodGet,
		Path:   "/api/v1/events/" + ev.ID + "/queue",
	})
	if errResp.Code != http.StatusInternalServerError {
		t.Fatalf("storage failure status = %d; want 500", errResp.Code)
	}
	if got := errResp.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("500 Cache-Control = %q; want no-store", got)
	}
	if got := errResp.Header().Get("ETag"); got != "" {
		t.Fatalf("500 must not emit ETag, got %q", got)
	}
	if got := errResp.Header().Get("X-Queue-Version"); got != "" {
		t.Fatalf("500 must not emit X-Queue-Version, got %q", got)
	}

	// 6. Cross-origin CORS allows If-None-Match and exposes ETag.
	preflight := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodOptions,
		Path:   "/api/v1/events/" + ev.ID + "/queue",
		Headers: map[string]string{
			"Origin":                         "https://player.micup.live",
			"Access-Control-Request-Method":  "GET",
			"Access-Control-Request-Headers": "If-None-Match",
		},
	})
	if preflight.Code != http.StatusNoContent {
		t.Fatalf("CORS preflight = %d; want 204", preflight.Code)
	}
	if !strings.Contains(preflight.Header().Get("Access-Control-Allow-Headers"), "If-None-Match") {
		t.Fatalf("CORS Allow-Headers missing If-None-Match: %q", preflight.Header().Get("Access-Control-Allow-Headers"))
	}
	if !strings.Contains(preflight.Header().Get("Access-Control-Expose-Headers"), "ETag") {
		t.Fatalf("CORS Expose-Headers missing ETag: %q", preflight.Header().Get("Access-Control-Expose-Headers"))
	}
}
