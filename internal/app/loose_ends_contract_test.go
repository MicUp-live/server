package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"micup.live/server/internal/config"
	"micup.live/server/internal/handlers"
	"micup.live/server/internal/models"
)

func TestRouterLooseEnds_CatalogRevisionM7AndDeviceMute_Postgres(t *testing.T) {
	ctx, pgStore := openIsolatedContractPostgresStore(t)
	const secret = "test-loose-ends-signing-secret-at-least-32-bytes"

	host := &models.User{ID: "usr_le_host", Email: "loose@micup.live", DisplayName: "Loose Host", IsHost: true, AuthEpoch: "ep_le"}
	if err := pgStore.CreateUser(ctx, host); err != nil {
		t.Fatalf("create user: %v", err)
	}
	hostAuth := map[string]string{"Authorization": "Bearer " + makeHostSessionToken(host.ID, host.AuthEpoch, []byte(secret))}

	sb := &models.Songbook{ID: "sb_le", PublicID: "pub_sb_le", OwnerID: host.ID, Name: "Live Book", IsPublic: true}
	if err := pgStore.CreateSongbook(ctx, sb); err != nil {
		t.Fatalf("create songbook: %v", err)
	}
	now := time.Now().UTC()
	ev := &models.Event{
		ID: "evt_le", OwnerID: host.ID, SongbookID: sb.ID, Name: "Loose Ends Show", JoinCode: "LOOSE",
		Status: models.EventStatusActive, RotationMode: models.RotationModeFairPriority,
		AutoAccept: true, AllowWriteIns: true, AllowSongReplacement: true,
		QueueVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := pgStore.CreateEvent(ctx, ev); err != nil {
		t.Fatalf("create event: %v", err)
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
		CatalogChanges: pgStore,
		Catalogs:       pgStore,
		Requests:       pgStore,
	})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}

	// 1. Live catalog_revision on public queue updates and invalidates ETag when a song is added mid-show.
	pub1 := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet,
		Path:   "/api/v1/events/" + ev.ID + "/queue",
	})
	if pub1.Code != http.StatusOK {
		t.Fatalf("public queue 1 = %d: %s", pub1.Code, pub1.Body.String())
	}
	etag1 := pub1.Header().Get("ETag")
	var q1 struct {
		CatalogRevision string `json:"catalog_revision"`
	}
	if err := json.Unmarshal(pub1.Body.Bytes(), &q1); err != nil || q1.CatalogRevision == "" {
		t.Fatalf("expected non-empty catalog_revision, got %+v err=%v", q1, err)
	}

	addSong := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/songbooks/" + sb.ID + "/songs",
		Headers: hostAuth,
		Body:    mustJSON(t, map[string]any{"title": "Valerie", "artist": "Amy Winehouse"}),
	})
	if addSong.Code != http.StatusCreated {
		t.Fatalf("add song mid-show = %d: %s", addSong.Code, addSong.Body.String())
	}

	pub2 := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodGet,
		Path:    "/api/v1/events/" + ev.ID + "/queue",
		Headers: map[string]string{"If-None-Match": etag1},
	})
	if pub2.Code != http.StatusOK {
		t.Fatalf("public queue after song add with old ETag = %d; want 200", pub2.Code)
	}
	var q2 struct {
		CatalogRevision string `json:"catalog_revision"`
	}
	if err := json.Unmarshal(pub2.Body.Bytes(), &q2); err != nil || q2.CatalogRevision == "" || q2.CatalogRevision == q1.CatalogRevision {
		t.Fatalf("expected catalog_revision to advance after mid-show song add: before=%q after=%q", q1.CatalogRevision, q2.CatalogRevision)
	}

	// 2. M7: PAT created without scopes defaults to least-privilege queue/event read scopes and is NOT granted catalogs:write or events:write.
	createKey := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/api-keys",
		Headers: hostAuth,
		Body:    mustJSON(t, map[string]any{"name": "Player Default"}),
	})
	if createKey.Code != http.StatusCreated {
		t.Fatalf("create PAT = %d: %s", createKey.Code, createKey.Body.String())
	}
	var createdKey struct {
		RawKey string   `json:"raw_key"`
		Scopes []string `json:"scopes"`
	}
	if err := json.Unmarshal(createKey.Body.Bytes(), &createdKey); err != nil {
		t.Fatalf("decode created PAT: %v", err)
	}
	for _, s := range createdKey.Scopes {
		if s == handlers.DeveloperScopeCatalogsWrite || s == handlers.DeveloperScopeEventsWrite {
			t.Fatalf("default PAT scopes must not include %q, got %v", s, createdKey.Scopes)
		}
	}
	patAuth := map[string]string{"Authorization": "Bearer " + createdKey.RawKey}
	deniedCatalog := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/songbooks/" + sb.ID + "/songs",
		Headers: patAuth,
		Body:    mustJSON(t, map[string]any{"title": "Blocked", "artist": "PAT"}),
	})
	if deniedCatalog.Code != http.StatusForbidden {
		t.Fatalf("default-scope PAT catalog write = %d; want 403", deniedCatalog.Code)
	}

	// 3. M7: Optional performed_at on completion is accepted within bounds and clamped for future / too-old timestamps.
	submit := func(name, title, deviceToken string) models.SongRequest {
		t.Helper()
		headers := map[string]string{}
		if deviceToken != "" {
			headers["X-Singer-Device"] = deviceToken
		}
		rec := executeContractRequest(t, router, contractRequestSpec{
			Method:  http.MethodPost,
			Path:    "/api/v1/events/" + ev.ID + "/requests",
			Headers: headers,
			Body:    mustJSON(t, map[string]any{"is_write_in": true, "singer_name": name, "song_title": title, "song_artist": "Artist"}),
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("submit %s = %d: %s", title, rec.Code, rec.Body.String())
		}
		var out models.SongRequest
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode submit: %v", err)
		}
		return out
	}

	reqFuture := submit("Dana", "Future Song", "")
	reqAncient := submit("Evan", "Ancient Song", "")
	reqInBounds := submit("Faye", "Offline Song", "")
	// Backdate CreatedAt slightly so an in-bounds offline performed_at lies strictly between created_at and now.
	if _, err := pgStore.Pool().Exec(ctx, `UPDATE event_requests SET created_at = $1 WHERE id = $2`,
		time.Now().UTC().Add(-10*time.Minute), reqInBounds.ID); err != nil {
		t.Fatalf("backdate reqInBounds: %v", err)
	}
	inBoundsTS := time.Now().UTC().Add(-4 * time.Minute).Truncate(time.Second)
	patchInBounds := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPatch,
		Path:    "/api/v1/events/" + ev.ID + "/requests/" + reqInBounds.ID,
		Headers: patAuth,
		Body:    mustJSON(t, map[string]any{"status": "completed", "performed_at": inBoundsTS.Format(time.RFC3339)}),
	})
	if patchInBounds.Code != http.StatusOK {
		t.Fatalf("complete with in-bounds performed_at = %d: %s", patchInBounds.Code, patchInBounds.Body.String())
	}
	var doneInBounds models.SongRequest
	if err := json.Unmarshal(patchInBounds.Body.Bytes(), &doneInBounds); err != nil || doneInBounds.CompletedAt == nil {
		t.Fatalf("decode doneInBounds: %+v err=%v", doneInBounds, err)
	}
	if !doneInBounds.CompletedAt.UTC().Equal(inBoundsTS) {
		t.Fatalf("in-bounds performed_at = %v; want %v", doneInBounds.CompletedAt.UTC(), inBoundsTS)
	}
	// Re-opening clears completed_at; re-completing applies a new in-bounds performed_at.
	reopenRec := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPatch,
		Path:    "/api/v1/events/" + ev.ID + "/requests/" + reqInBounds.ID,
		Headers: patAuth,
		Body:    mustJSON(t, map[string]any{"status": "accepted"}),
	})
	if reopenRec.Code != http.StatusOK {
		t.Fatalf("reopen = %d: %s", reopenRec.Code, reopenRec.Body.String())
	}
	var reopened models.SongRequest
	if err := json.Unmarshal(reopenRec.Body.Bytes(), &reopened); err != nil || reopened.CompletedAt != nil {
		t.Fatalf("expected nil completed_at on reopen, got %+v err=%v", reopened.CompletedAt, err)
	}
	secondTS := time.Now().UTC().Add(-2 * time.Minute).Truncate(time.Second)
	recompleteRec := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPatch,
		Path:    "/api/v1/events/" + ev.ID + "/requests/" + reqInBounds.ID,
		Headers: patAuth,
		Body:    mustJSON(t, map[string]any{"status": "completed", "performed_at": secondTS.Format(time.RFC3339)}),
	})
	if recompleteRec.Code != http.StatusOK {
		t.Fatalf("recomplete = %d: %s", recompleteRec.Code, recompleteRec.Body.String())
	}
	var recompleted models.SongRequest
	if err := json.Unmarshal(recompleteRec.Body.Bytes(), &recompleted); err != nil || recompleted.CompletedAt == nil || !recompleted.CompletedAt.UTC().Equal(secondTS) {
		t.Fatalf("recomplete performed_at = %v; want %v (err=%v)", recompleted.CompletedAt, secondTS, err)
	}

	// Future performed_at clamps to <= now (within a few seconds of current time, never +2h).
	futureTS := time.Now().UTC().Add(2 * time.Hour)
	patchFuture := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPatch,
		Path:    "/api/v1/events/" + ev.ID + "/requests/" + reqFuture.ID,
		Headers: patAuth,
		Body:    mustJSON(t, map[string]any{"status": "completed", "performed_at": futureTS.Format(time.RFC3339)}),
	})
	if patchFuture.Code != http.StatusOK {
		t.Fatalf("complete with future performed_at = %d: %s", patchFuture.Code, patchFuture.Body.String())
	}
	var doneFuture models.SongRequest
	if err := json.Unmarshal(patchFuture.Body.Bytes(), &doneFuture); err != nil || doneFuture.CompletedAt == nil {
		t.Fatalf("decode doneFuture: %+v err=%v", doneFuture, err)
	}
	if doneFuture.CompletedAt.After(time.Now().UTC().Add(2 * time.Second)) {
		t.Fatalf("future performed_at was not clamped: got %v", doneFuture.CompletedAt)
	}

	// Ancient performed_at (before created_at / >24h ago) clamps up to created_at.
	ancientTS := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	patchAncient := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPatch,
		Path:    "/api/v1/events/" + ev.ID + "/requests/" + reqAncient.ID,
		Headers: patAuth,
		Body:    mustJSON(t, map[string]any{"status": "completed", "performed_at": ancientTS.Format(time.RFC3339)}),
	})
	if patchAncient.Code != http.StatusOK {
		t.Fatalf("complete with ancient performed_at = %d: %s", patchAncient.Code, patchAncient.Body.String())
	}
	var doneAncient models.SongRequest
	if err := json.Unmarshal(patchAncient.Body.Bytes(), &doneAncient); err != nil || doneAncient.CompletedAt == nil {
		t.Fatalf("decode doneAncient: %+v err=%v", doneAncient, err)
	}
	if doneAncient.CompletedAt.Before(reqAncient.CreatedAt.Truncate(time.Microsecond)) {
		t.Fatalf("ancient performed_at was not clamped to created_at (%v): got %v", reqAncient.CreatedAt, doneAncient.CompletedAt)
	}

	// 4. Per-show singer device muting blocks new submissions and pre-call song replacement, never leaks publicly, and unmutes cleanly.
	rowdy := submit("Rowdy", "Loud Song", "")
	if rowdy.SingerDeviceID == "" || rowdy.SingerDeviceToken == "" {
		t.Fatalf("expected singer_device_id and singer_device_token on submission: %+v", rowdy)
	}

	muteRec := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPatch,
		Path:    "/api/v1/events/" + ev.ID,
		Headers: hostAuth,
		Body:    mustJSON(t, map[string]any{"blocked_singer_devices": []string{rowdy.SingerDeviceID}}),
	})
	if muteRec.Code != http.StatusOK {
		t.Fatalf("mute device = %d: %s", muteRec.Code, muteRec.Body.String())
	}

	// Public queue must never expose blocked_singer_devices or singer_device_id.
	pubAfterMute := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet,
		Path:   "/api/v1/events/" + ev.ID + "/queue",
	})
	if strings.Contains(pubAfterMute.Body.String(), "blocked_singer_devices") || strings.Contains(pubAfterMute.Body.String(), rowdy.SingerDeviceID) {
		t.Fatalf("public queue leaked private mute/device data: %s", pubAfterMute.Body.String())
	}

	// Muted device cannot submit (even under a new name) -> 403 singer_blocked.
	blockedSubmit := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/events/" + ev.ID + "/requests",
		Headers: map[string]string{"X-Singer-Device": rowdy.SingerDeviceToken},
		Body:    mustJSON(t, map[string]any{"is_write_in": true, "singer_name": "TotallyNotRowdy", "song_title": "Spam", "song_artist": "Spam"}),
	})
	if blockedSubmit.Code != http.StatusForbidden || !strings.Contains(blockedSubmit.Body.String(), "singer_blocked") {
		t.Fatalf("muted device submit = %d body=%s; want 403 singer_blocked", blockedSubmit.Code, blockedSubmit.Body.String())
	}

	// Muted device cannot replace its existing song even without X-Singer-Device header -> 403 singer_blocked.
	blockedReplace := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPatch,
		Path:    "/api/v1/events/" + ev.ID + "/requests/" + rowdy.ID + "/song",
		Headers: map[string]string{"X-Edit-Token": rowdy.EditToken},
		Body:    mustJSON(t, map[string]any{"is_write_in": true, "song_title": "Rude Swap", "song_artist": "Spam"}),
	})
	if blockedReplace.Code != http.StatusForbidden || !strings.Contains(blockedReplace.Body.String(), "singer_blocked") {
		t.Fatalf("muted device replace = %d body=%s; want 403 singer_blocked", blockedReplace.Code, blockedReplace.Body.String())
	}

	// Another device is unaffected.
	_ = submit("Polite", "Nice Song", "")

	// Host unmutes all devices -> device can submit again.
	unmuteRec := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPatch,
		Path:    "/api/v1/events/" + ev.ID,
		Headers: hostAuth,
		Body:    mustJSON(t, map[string]any{"blocked_singer_devices": []string{}}),
	})
	if unmuteRec.Code != http.StatusOK {
		t.Fatalf("unmute devices = %d: %s", unmuteRec.Code, unmuteRec.Body.String())
	}
	_ = submit("Rowdy Reformed", "Ballad", rowdy.SingerDeviceToken)

	// 5. Collaborator blocked_singer_devices are redacted from songbook owner event listing/ending.
	cohost := &models.User{ID: "usr_le_cohost", Email: "cohost@micup.live", DisplayName: "CoHost", IsHost: true, AuthEpoch: "ep_co"}
	if err := pgStore.CreateUser(ctx, cohost); err != nil {
		t.Fatalf("create cohost: %v", err)
	}
	coEvent := &models.Event{
		ID: "evt_le_co", OwnerID: cohost.ID, SongbookID: sb.ID, Name: "CoHost Show", JoinCode: "COH01",
		Status: models.EventStatusActive, RotationMode: models.RotationModeRoundRobin,
		BlockedSingerDevices: []string{"secret-muted-device-xyz"}, QueueVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := pgStore.CreateEvent(ctx, coEvent); err != nil {
		t.Fatalf("create cohost event: %v", err)
	}
	listOwnerEvents := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodGet,
		Path:    "/api/v1/songbooks/" + sb.ID + "/events",
		Headers: hostAuth,
	})
	if listOwnerEvents.Code != http.StatusOK {
		t.Fatalf("list songbook events = %d: %s", listOwnerEvents.Code, listOwnerEvents.Body.String())
	}
	if strings.Contains(listOwnerEvents.Body.String(), "secret-muted-device-xyz") {
		t.Fatalf("owner list songbook events leaked collaborator blocked_singer_devices: %s", listOwnerEvents.Body.String())
	}
	endOwnerEvent := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/songbooks/" + sb.ID + "/events/" + coEvent.ID + "/end",
		Headers: hostAuth,
	})
	if endOwnerEvent.Code != http.StatusOK {
		t.Fatalf("owner end collaborator event = %d: %s", endOwnerEvent.Code, endOwnerEvent.Body.String())
	}
	if strings.Contains(endOwnerEvent.Body.String(), "secret-muted-device-xyz") {
		t.Fatalf("owner end collaborator event leaked blocked_singer_devices: %s", endOwnerEvent.Body.String())
	}
}
