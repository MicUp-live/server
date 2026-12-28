package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"micup.live/server/internal/config"
	"micup.live/server/internal/handlers"
	"micup.live/server/internal/models"
)

func TestHostWalkupAuthorityFencingAndReplay_Postgres(t *testing.T) {
	ctx, pg := openIsolatedContractPostgresStore(t)
	var fixture struct {
		Request  contractRequestSpec  `json:"request"`
		Response contractResponseSpec `json:"response"`
	}
	loadContractFixture(t, "host_walkup.json", &fixture)

	host := &models.User{ID: "user_walkup", Email: "walkup@example.test", IsHost: true}
	if err := pg.CreateUser(ctx, host); err != nil {
		t.Fatal(err)
	}
	book := &models.Songbook{ID: "book_walkup", PublicID: "walkup_public", Name: "Walk-up book", OwnerID: host.ID}
	if err := pg.CreateSongbook(ctx, book); err != nil {
		t.Fatal(err)
	}
	event := &models.Event{ID: "evt_walkup", SongbookID: book.ID, OwnerID: host.ID,
		Name: "Walk-up event", JoinCode: "WALKUP", Status: models.EventStatusActive,
		RotationMode: models.RotationModeRoundRobin, CurrentRound: 1, QueueVersion: 7}
	if err := pg.CreateEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	for idx := 1; idx <= 3; idx++ {
		item := &models.SongRequest{ID: fmt.Sprintf("protected_%d", idx), EventID: event.ID,
			SongbookID: book.ID, SongTitle: "Protected", SingerName: fmt.Sprintf("Singer %d", idx),
			Status: models.StatusAccepted, Round: 2, Rank: 2*models.RoundRankMultiplier + int64(idx)}
		if err := pg.CreateRequest(ctx, item); err != nil {
			t.Fatal(err)
		}
	}
	const readPAT = "mk_live_walkup_fixture_read"
	const writePAT = "mk_live_walkup_fixture_write"
	for key, scope := range map[string]string{readPAT: handlers.DeveloperScopeRequestsRead, writePAT: handlers.DeveloperScopeRequestsWrite} {
		if err := pg.CreateDeveloperKey(ctx, key, &models.DeveloperKey{
			ID: key, OwnerID: host.ID, Name: "Walk-up test", Scopes: []string{scope},
		}); err != nil {
			t.Fatal(err)
		}
	}
	router, err := NewRouter(config.Config{
		Environment:           config.Development,
		AuthSecret:            "walkup-test-signing-string-with-more-than-32-characters",
		DeveloperKeyScopeMode: handlers.DeveloperKeyScopeEnforce,
	}, Dependencies{Auth: pg, DeveloperKeys: pg, Events: pg, Songbooks: pg, Requests: pg})
	if err != nil {
		t.Fatal(err)
	}

	spec := fixture.Request
	if rec := executeContractRequest(t, router, spec); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated walk-up returned %d", rec.Code)
	}
	spec.Headers["Authorization"] = "Bearer " + readPAT
	if rec := executeContractRequest(t, router, spec); rec.Code != http.StatusForbidden {
		t.Fatalf("read-only PAT returned %d", rec.Code)
	}

	spec.Headers["Authorization"] = "Bearer " + writePAT
	created := executeContractRequest(t, router, spec)
	if created.Code != fixture.Response.Status {
		t.Fatalf("create returned %d: %s", created.Code, created.Body.String())
	}
	assertResponseHeaders(t, "walk-up", created.Header(), fixture.Response.Headers)
	var item map[string]interface{}
	if err := json.Unmarshal(created.Body.Bytes(), &item); err != nil {
		t.Fatal(err)
	}
	for field, want := range fixture.Response.ExpectedFields {
		if got := item[field]; got != want {
			t.Errorf("%s = %v; want %v", field, got, want)
		}
	}
	replay := executeContractRequest(t, router, spec)
	if replay.Code != created.Code || !bytes.Equal(replay.Body.Bytes(), created.Body.Bytes()) {
		t.Fatalf("replay returned %d: %s", replay.Code, replay.Body.String())
	}
	assertResponseHeaders(t, "walk-up replay", replay.Header(), fixture.Response.Headers)
	spec.Body = bytes.Replace(spec.Body, []byte("Local Selection"), []byte("Different Selection"), 1)
	if rec := executeContractRequest(t, router, spec); rec.Code != http.StatusConflict || !bytes.Contains(rec.Body.Bytes(), []byte("idempotency_key_conflict")) {
		t.Fatalf("changed replay returned %d: %s", rec.Code, rec.Body.String())
	}
	spec.Headers["Idempotency-Key"] = "92e4dcab-5fec-4d2c-b435-d91b2cc55692"
	if rec := executeContractRequest(t, router, spec); rec.Code != http.StatusConflict || !bytes.Contains(rec.Body.Bytes(), []byte("queue_version_conflict")) {
		t.Fatalf("stale create returned %d: %s", rec.Code, rec.Body.String())
	}
	requests, err := pg.ListRequestsByEvent(ctx, event.ID)
	if err != nil || len(requests) != 4 {
		t.Fatalf("expected the protected buffer plus one walk-up, got %d, err=%v", len(requests), err)
	}
	for i := 0; i < 3; i++ {
		if want := fmt.Sprintf("protected_%d", i+1); requests[i].ID != want {
			t.Fatalf("stage position %d: got %s, want %s", i+1, requests[i].ID, want)
		}
	}
}
