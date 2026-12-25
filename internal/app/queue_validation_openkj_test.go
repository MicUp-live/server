package app

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"micup.live/server/internal/config"
	"micup.live/server/internal/handlers"
	"micup.live/server/internal/models"
)

func TestRouterCatalogRequestValidation_H5_Postgres(t *testing.T) {
	ctx, pgStore := openIsolatedContractPostgresStore(t)
	const secret = "test-signing-secret-with-at-least-32-bytes"

	host := &models.User{ID: "usr_h5", Email: "h5@micup.live", DisplayName: "Host H5", IsHost: true, AuthEpoch: "ep_h5"}
	if err := pgStore.CreateUser(ctx, host); err != nil {
		t.Fatalf("create user: %v", err)
	}
	sb := &models.Songbook{ID: "sb_h5", PublicID: "pub_sb_h5", OwnerID: host.ID, Name: "H5 Book", IsPublic: true}
	if err := pgStore.CreateSongbook(ctx, sb); err != nil {
		t.Fatalf("create songbook: %v", err)
	}
	// Seed one real track via catalog_changes overlay.
	now := time.Now().UTC()
	if err := pgStore.PutCatalogChange(ctx, &models.CatalogChange{
		SongbookID: sb.ID,
		SongID:     "trk_real_1",
		UpdatedAt:  now,
		Song: &models.Song{
			ID:         "trk_real_1",
			SongbookID: sb.ID,
			Artist:     "Fleetwood Mac",
			Title:      "Dreams",
		},
	}); err != nil {
		t.Fatalf("seed catalog song: %v", err)
	}

	evStrict := &models.Event{
		ID: "evt_h5_strict", OwnerID: host.ID, SongbookID: sb.ID, Name: "Strict", JoinCode: "H5STR1",
		Status: models.EventStatusActive, RotationMode: models.RotationModeFCFS,
		AutoAccept: true, AllowWriteIns: false, AllowSongReplacement: true,
		QueueVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	evWriteIn := &models.Event{
		ID: "evt_h5_wi", OwnerID: host.ID, SongbookID: sb.ID, Name: "WriteIn", JoinCode: "H5WI01",
		Status: models.EventStatusActive, RotationMode: models.RotationModeFCFS,
		AutoAccept: true, AllowWriteIns: true, QueueVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	for _, ev := range []*models.Event{evStrict, evWriteIn} {
		if err := pgStore.CreateEvent(ctx, ev); err != nil {
			t.Fatalf("create event %s: %v", ev.ID, err)
		}
	}

	router, err := NewRouter(config.Config{
		Environment:           config.Development,
		AuthSecret:            secret,
		PublicRequestLimit:    100,
		DeveloperKeyScopeMode: handlers.DeveloperKeyScopeEnforce,
	}, Dependencies{
		Auth:           pgStore,
		DeveloperKeys:  pgStore,
		Events:         pgStore,
		Songbooks:      pgStore,
		Requests:       pgStore,
		CatalogChanges: pgStore,
		Catalogs:       pgStore,
	})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}

	// 1. Missing song_id with is_write_in=false -> 400
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + evStrict.ID + "/requests",
		Body: mustJSON(t, map[string]any{"singer_name": "Troll", "song_title": "SPAM TV", "song_artist": "Nobody", "is_write_in": false}),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing song_id status = %d, want 400", rec.Code)
	}

	// 2. Fake song_id with is_write_in=false -> 400
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + evStrict.ID + "/requests",
		Body: mustJSON(t, map[string]any{"singer_name": "Troll", "song_id": "fake_id", "song_title": "SPAM TV", "song_artist": "Nobody", "is_write_in": false}),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("fake song_id status = %d, want 400", rec.Code)
	}

	// 3. Valid song_id with spoofed title/artist -> 201, stores canonical catalog title/artist
	rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + evStrict.ID + "/requests",
		Body: mustJSON(t, map[string]any{"singer_name": "Alice", "song_id": "trk_real_1", "song_title": "SPOOFED", "song_artist": "SPOOFED"}),
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("valid song_id status = %d: %s", rec.Code, rec.Body.String())
	}
	var created models.SongRequest
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created: %v", err)
	}
	if created.SongTitle != "Dreams" || created.SongArtist != "Fleetwood Mac" {
		t.Fatalf("expected canonical catalog title/artist, got %q / %q", created.SongTitle, created.SongArtist)
	}

	// 4. Pre-call song replacement with fake song_id -> 400
	if rep := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPatch,
		Path:    "/api/v1/events/" + evStrict.ID + "/requests/" + created.ID + "/song",
		Headers: map[string]string{"X-Edit-Token": created.EditToken},
		Body:    mustJSON(t, map[string]any{"song_id": "does_not_exist", "song_title": "SPAM", "song_artist": "SPAM"}),
	}); rep.Code != http.StatusBadRequest {
		t.Fatalf("fake song_id replacement status = %d, want 400", rep.Code)
	}

	// 5. Genuine write-in when allow_write_ins=true -> 201 with no song_id
	if wi := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + evWriteIn.ID + "/requests",
		Body: mustJSON(t, map[string]any{"singer_name": "Bob", "is_write_in": true, "song_title": "Rare B-Side", "song_artist": "Indie Band"}),
	}); wi.Code != http.StatusCreated {
		t.Fatalf("genuine write-in status = %d: %s", wi.Code, wi.Body.String())
	}
}

func TestOpenKJClearRequests_ArchivesAtomicallyWithoutCompleted_M5_Postgres(t *testing.T) {
	h := setupCrossAdapterTestPostgres(t)
	now := time.Now().UTC()
	doneAt := now.Add(-5 * time.Minute)
	seedReqs := []*models.SongRequest{
		{ID: "r_pend", EventID: h.eventA.ID, SongbookID: h.songbookA.ID, SingerName: "S1", SongTitle: "T1", Status: models.StatusPending, Rank: 1, CreatedAt: now, UpdatedAt: now},
		{ID: "r_acc", EventID: h.eventA.ID, SongbookID: h.songbookA.ID, SingerName: "S2", SongTitle: "T2", Status: models.StatusAccepted, Rank: 2, CreatedAt: now, UpdatedAt: now},
		{ID: "r_up", EventID: h.eventA.ID, SongbookID: h.songbookA.ID, SingerName: "S3", SongTitle: "T3", Status: models.StatusUpNext, Rank: 3, CreatedAt: now, UpdatedAt: now},
		{ID: "r_done", EventID: h.eventA.ID, SongbookID: h.songbookA.ID, SingerName: "S4", SongTitle: "T4", Status: models.StatusCompleted, Rank: 4, CompletedAt: &doneAt, CreatedAt: now, UpdatedAt: now},
	}
	for _, r := range seedReqs {
		if err := h.pgStore.CreateRequest(h.ctx, r); err != nil {
			t.Fatalf("seed request %s: %v", r.ID, err)
		}
	}
	beforeEv, err := h.pgStore.GetEvent(h.ctx, h.eventA.ID)
	if err != nil {
		t.Fatalf("get event before clear: %v", err)
	}

	rec := executeContractRequest(t, h.router, contractRequestSpec{
		Method: http.MethodPost,
		Path:   "/api/v1/openkj?action=clearrequests&key=" + h.openkjKeyA,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("openkj clearRequests = %d: %s", rec.Code, rec.Body.String())
	}

	all, err := h.pgStore.ListRequestsByEvent(h.ctx, h.eventA.ID)
	if err != nil {
		t.Fatalf("list requests: %v", err)
	}
	statusByID := make(map[string]models.RequestStatus, len(all))
	completedCount := 0
	for _, r := range all {
		statusByID[r.ID] = r.Status
		if r.Status == models.StatusCompleted {
			completedCount++
		}
		if r.ID != "r_done" && r.CompletedAt != nil {
			t.Fatalf("archived request %s must not have completed_at set", r.ID)
		}
	}
	if completedCount != 1 {
		t.Fatalf("completed count = %d, want 1 (only r_done)", completedCount)
	}
	for _, id := range []string{"r_pend", "r_acc", "r_up"} {
		if statusByID[id] != models.StatusArchived {
			t.Fatalf("request %s status = %q, want archived", id, statusByID[id])
		}
	}
	updatedEv, err := h.pgStore.GetEvent(h.ctx, h.eventA.ID)
	if err != nil || updatedEv.QueueVersion != beforeEv.QueueVersion+1 {
		t.Fatalf("expected queue_version bumped from %d to %d, got %+v err=%v", beforeEv.QueueVersion, beforeEv.QueueVersion+1, updatedEv, err)
	}
}
