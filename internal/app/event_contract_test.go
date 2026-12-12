package app

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"micup.live/server/internal/config"
	"micup.live/server/internal/handlers"
	"micup.live/server/internal/models"
	pgstore "micup.live/server/internal/store/postgres"
)

type eventTransitionConflictStore struct {
	*pgstore.Store
	bumpBeforeTransition bool
}

func (s *eventTransitionConflictStore) TransitionQueueRotation(ctx context.Context, event *models.Event, requests []*models.SongRequest) error {
	if s.bumpBeforeTransition {
		s.bumpBeforeTransition = false
		if _, err := s.Store.BumpQueueVersion(ctx, event.ID); err != nil {
			return err
		}
	}
	return s.Store.TransitionQueueRotation(ctx, event, requests)
}

func TestRouterEventLifecycleKioskAndSlugFallback_Postgres(t *testing.T) {
	ctx, pgStore := openIsolatedContractPostgresStore(t)
	const secret = "test-signing-secret-with-at-least-32-bytes"

	hostA := &models.User{ID: "usr_evt_a", Email: "evt-a@micup.live", DisplayName: "Host A", IsHost: true, AuthEpoch: "ep_a"}
	hostB := &models.User{ID: "usr_evt_b", Email: "evt-b@micup.live", DisplayName: "Host B", IsHost: true, AuthEpoch: "ep_b"}
	for _, u := range []*models.User{hostA, hostB} {
		if err := pgStore.CreateUser(ctx, u); err != nil {
			t.Fatalf("create user %s: %v", u.ID, err)
		}
	}
	tokenA := makeHostSessionToken(hostA.ID, hostA.AuthEpoch, []byte(secret))
	tokenB := makeHostSessionToken(hostB.ID, hostB.AuthEpoch, []byte(secret))
	authA := map[string]string{"Authorization": "Bearer " + tokenA}
	authB := map[string]string{"Authorization": "Bearer " + tokenB}

	sbSlug := &models.Songbook{
		ID: "sb_evt_slug", PublicID: "pub_evt_slug", OwnerID: hostA.ID,
		Name: "Dave's Songbook", Slug: "davemic", IsPublic: true, SongCount: 42,
	}
	sbA2 := &models.Songbook{
		ID: "sb_evt_a2", PublicID: "pub_evt_a2", OwnerID: hostA.ID,
		Name: "Host A Second Book", IsPublic: true, SongCount: 12,
	}
	sbB := &models.Songbook{
		ID: "sb_evt_b", PublicID: "pub_evt_b", OwnerID: hostB.ID,
		Name: "Host B Book", IsPublic: true, SongCount: 8,
	}
	for _, sb := range []*models.Songbook{sbSlug, sbA2, sbB} {
		if err := pgStore.CreateSongbook(ctx, sb); err != nil {
			t.Fatalf("create songbook %s: %v", sb.ID, err)
		}
	}

	router, err := NewRouter(config.Config{
		Environment:           config.Development,
		AuthSecret:            secret,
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

	// 1. Rotation mode creation and explicit max_active_per_singer=0 -> 3 -> 0 updates.
	for _, mode := range []string{"fair_priority", "round_robin", "fcfs", "manual"} {
		rec := executeContractRequest(t, router, contractRequestSpec{
			Method:  http.MethodPost,
			Path:    "/api/v1/events",
			Headers: authA,
			Body:    json.RawMessage(`{"songbook_id":"` + sbSlug.ID + `","name":"Mode ` + mode + `","rotation_mode":"` + mode + `"}`),
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("create event mode %s = %d: %s", mode, rec.Code, rec.Body.String())
		}
		var ev models.Event
		if err := json.Unmarshal(rec.Body.Bytes(), &ev); err != nil || string(ev.RotationMode) != mode {
			t.Fatalf("expected rotation_mode %s, got %+v err=%v", mode, ev, err)
		}
	}

	createZero := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/events",
		Headers: authA,
		Body:    json.RawMessage(`{"songbook_id":"` + sbSlug.ID + `","name":"Unlimited Show","venue_name":"O'Malley's","join_code":"OMALLEY","kiosk_pin":"5678","max_active_per_singer":0}`),
	})
	if createZero.Code != http.StatusCreated {
		t.Fatalf("create event with max_active_per_singer=0: %d %s", createZero.Code, createZero.Body.String())
	}
	var rawEv map[string]any
	if err := json.Unmarshal(createZero.Body.Bytes(), &rawEv); err != nil {
		t.Fatalf("decode createZero: %v", err)
	}
	if val, ok := rawEv["max_active_per_singer"]; !ok || val != float64(0) {
		t.Fatalf("expected explicit max_active_per_singer:0, got %v (%s)", val, createZero.Body.String())
	}
	eventID := rawEv["id"].(string)

	// Duplicate join_code on POST /events returns 409 Conflict.
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/events",
		Headers: authA,
		Body:    json.RawMessage(`{"songbook_id":"` + sbSlug.ID + `","name":"Dup Code Show","join_code":"OMALLEY"}`),
	}); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate join_code on create = %d; want 409", rec.Code)
	}

	for _, limit := range []string{"3", "0"} {
		rec := executeContractRequest(t, router, contractRequestSpec{
			Method:  http.MethodPatch,
			Path:    "/api/v1/events/" + eventID,
			Headers: authA,
			Body:    json.RawMessage(`{"max_active_per_singer":` + limit + `}`),
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("patch max_active_per_singer=%s: %d %s", limit, rec.Code, rec.Body.String())
		}
		var patched map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &patched); err != nil {
			t.Fatalf("decode patched max_active_per_singer: %v", err)
		}
		if patched["max_active_per_singer"] != float64(map[string]int{"3": 3, "0": 0}[limit]) {
			t.Fatalf("expected max_active_per_singer=%s, got %v", limit, patched["max_active_per_singer"])
		}
	}

	// 2. Host GET returns private keys; missing ID and other tenant return 404.
	getHost := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodGet,
		Path:    "/api/v1/events/" + eventID,
		Headers: authA,
	})
	if getHost.Code != http.StatusOK {
		t.Fatalf("host GET event = %d: %s", getHost.Code, getHost.Body.String())
	}
	var loaded models.Event
	if err := json.Unmarshal(getHost.Body.Bytes(), &loaded); err != nil {
		t.Fatalf("decode host event: %v", err)
	}
	if loaded.OpenKJKey == "" || loaded.KioskPIN != "5678" {
		t.Fatalf("expected private openkj_key and kiosk_pin on host GET, got %+v", loaded)
	}
	for _, tc := range []struct {
		path    string
		headers map[string]string
	}{
		{"/api/v1/events/evt-missing", authA},
		{"/api/v1/events/" + eventID, authB},
	} {
		if rec := executeContractRequest(t, router, contractRequestSpec{
			Method: http.MethodGet, Path: tc.path, Headers: tc.headers,
		}); rec.Code != http.StatusNotFound {
			t.Fatalf("GET %s expected 404, got %d", tc.path, rec.Code)
		}
	}

	// 3. Join code lookup (case-insensitive) + songbook slug fallback + unknown 404.
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet, Path: "/api/v1/join/omalley",
	}); rec.Code != http.StatusOK {
		t.Fatalf("GET /join/omalley = %d: %s", rec.Code, rec.Body.String())
	}
	for _, code := range []string{"davemic", "DAVEMIC"} {
		rec := executeContractRequest(t, router, contractRequestSpec{
			Method: http.MethodGet, Path: "/api/v1/join/" + code,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /join/%s = %d: %s", code, rec.Code, rec.Body.String())
		}
		var slugResp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &slugResp); err != nil {
			t.Fatalf("decode slugResp: %v", err)
		}
		if slugResp["type"] != "songbook" || slugResp["slug"] != "davemic" || slugResp["public_songbook_id"] != sbSlug.PublicID {
			t.Fatalf("unexpected songbook slug fallback for %s: %+v", code, slugResp)
		}
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet, Path: "/api/v1/join/nonexistent",
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("GET /join/nonexistent = %d; want 404", rec.Code)
	}

	// 4. Kiosk PIN verification: correct 204, wrong (same & different length) 401, unset 403, missing event 404.
	unsetEv := &models.Event{ID: "evt_pin_unset", OwnerID: hostA.ID, SongbookID: sbSlug.ID, Name: "No PIN", JoinCode: "OTHERPIN", Status: models.EventStatusActive, QueueVersion: 1, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if err := pgStore.CreateEvent(ctx, unsetEv); err != nil {
		t.Fatalf("create unset PIN event: %v", err)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + eventID + "/kiosk/verify-pin", Body: json.RawMessage(`{"pin":"5678"}`),
	}); rec.Code != http.StatusNoContent {
		t.Fatalf("valid kiosk PIN = %d; want 204", rec.Code)
	}
	for _, wrongPIN := range []string{"1234", "987654321"} {
		rec := executeContractRequest(t, router, contractRequestSpec{
			Method: http.MethodPost, Path: "/api/v1/events/" + eventID + "/kiosk/verify-pin", Body: json.RawMessage(`{"pin":"` + wrongPIN + `"}`),
		})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("wrong kiosk PIN %q = %d; want 401", wrongPIN, rec.Code)
		}
		var errBody map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
			t.Fatalf("decode wrong PIN err: %v", err)
		}
		if errBody["error"] != "invalid_pin" {
			t.Fatalf("expected invalid_pin error, got %+v", errBody)
		}
	}
	unsetRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + unsetEv.ID + "/kiosk/verify-pin", Body: json.RawMessage(`{"pin":"1234"}`),
	})
	if unsetRec.Code != http.StatusForbidden {
		t.Fatalf("unset PIN = %d; want 403", unsetRec.Code)
	}
	var unsetBody map[string]any
	if err := json.Unmarshal(unsetRec.Body.Bytes(), &unsetBody); err != nil {
		t.Fatalf("decode unset PIN err: %v", err)
	}
	if unsetBody["error"] != "pin_not_configured" {
		t.Fatalf("expected pin_not_configured, got %+v", unsetBody)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/nonexistent/kiosk/verify-pin", Body: json.RawMessage(`{"pin":"1234"}`),
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("missing event PIN = %d; want 404", rec.Code)
	}

	// 5. Pause (409 on submit), resume, edit show details/songbook/validation/public projections, ended (410 on submit), restart (keep vs clear), and delete cascade.
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + eventID + "/pause", Headers: authA,
	}); rec.Code != http.StatusOK {
		t.Fatalf("pause = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + eventID + "/requests",
		Body: json.RawMessage(`{"singer_name":"Sam","song_title":"Africa","song_artist":"Toto"}`),
	}); rec.Code != http.StatusConflict {
		t.Fatalf("submit while paused = %d; want 409", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + eventID + "/resume", Headers: authA,
	}); rec.Code != http.StatusOK {
		t.Fatalf("resume = %d: %s", rec.Code, rec.Body.String())
	}

	// Validation & tenant checks on PATCH /events/{id}.
	for _, tc := range []struct {
		name string
		body string
		want int
	}{
		{"blank name", `{"name":"   "}`, http.StatusBadRequest},
		{"invalid join_code", `{"join_code":"bad!"}`, http.StatusBadRequest},
		{"duplicate join_code", `{"join_code":"` + unsetEv.JoinCode + `"}`, http.StatusConflict},
		{"cross-tenant songbook_id", `{"songbook_id":"` + sbB.ID + `"}`, http.StatusNotFound},
		{"missing songbook_id", `{"songbook_id":"sb-missing"}`, http.StatusNotFound},
	} {
		rec := executeContractRequest(t, router, contractRequestSpec{
			Method: http.MethodPatch, Path: "/api/v1/events/" + eventID, Headers: authA, Body: json.RawMessage(tc.body),
		})
		if rec.Code != tc.want {
			t.Fatalf("PATCH %s = %d; want %d: %s", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}

	// Clear venue_name then set updated show details + switch songbook_id -> reflected in public projections.
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + eventID, Headers: authA, Body: json.RawMessage(`{"venue_name":""}`),
	}); rec.Code != http.StatusOK {
		t.Fatalf("clear venue_name = %d: %s", rec.Code, rec.Body.String())
	} else {
		var clearedVenue models.Event
		if err := json.Unmarshal(rec.Body.Bytes(), &clearedVenue); err != nil || clearedVenue.VenueName != "" {
			t.Fatalf("expected cleared venue_name, got %+v err=%v", clearedVenue, err)
		}
	}

	editRec := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPatch,
		Path:    "/api/v1/events/" + eventID,
		Headers: authA,
		Body:    json.RawMessage(`{"name":"Friday Night Live","venue_name":"Main Stage","join_code":"NEWCODE9","songbook_id":"` + sbA2.ID + `","tip_url":"https://tips.example.test/kj","announcement":"Last call!"}`),
	})
	if editRec.Code != http.StatusOK {
		t.Fatalf("edit show details = %d: %s", editRec.Code, editRec.Body.String())
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet, Path: "/api/v1/join/OMALLEY",
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("old join code still resolved: %d", rec.Code)
	}
	for _, pubPath := range []string{
		"/api/v1/join/newcode9",
		"/api/v1/events/" + eventID + "/public",
	} {
		rec := executeContractRequest(t, router, contractRequestSpec{Method: http.MethodGet, Path: pubPath})
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d: %s", pubPath, rec.Code, rec.Body.String())
		}
		var pub models.PublicEvent
		if err := json.Unmarshal(rec.Body.Bytes(), &pub); err != nil {
			t.Fatalf("decode public event %s: %v", pubPath, err)
		}
		if pub.Name != "Friday Night Live" || pub.VenueName != "Main Stage" || pub.JoinCode != "NEWCODE9" ||
			pub.PublicSongbookID != sbA2.PublicID || pub.TipURL != "https://tips.example.test/kj" || pub.Announcement != "Last call!" {
			t.Fatalf("unexpected public projection on %s: %+v", pubPath, pub)
		}
	}
	queuePub := executeContractRequest(t, router, contractRequestSpec{Method: http.MethodGet, Path: "/api/v1/events/" + eventID + "/queue"})
	if queuePub.Code != http.StatusOK || !strings.Contains(queuePub.Body.String(), `"Last call!"`) {
		t.Fatalf("expected updated announcement in public queue: %d %s", queuePub.Code, queuePub.Body.String())
	}

	// Seed a request, end show (sets EndedAt and returns 410 Gone on submit), restart keeping queue (clears EndedAt & restores 201), restart clearing queue, then delete cascade.
	subRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost,
		Path:   "/api/v1/events/" + eventID + "/requests",
		Body:   json.RawMessage(`{"singer_name":"Sam","song_title":"Africa","song_artist":"Toto"}`),
	})
	if subRec.Code != http.StatusCreated {
		t.Fatalf("submit request = %d: %s", subRec.Code, subRec.Body.String())
	}

	endRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + eventID, Headers: authA, Body: json.RawMessage(`{"status":"ended"}`),
	})
	if endRec.Code != http.StatusOK {
		t.Fatalf("end show = %d: %s", endRec.Code, endRec.Body.String())
	}
	var endedEv models.Event
	if err := json.Unmarshal(endRec.Body.Bytes(), &endedEv); err != nil || endedEv.EndedAt == nil {
		t.Fatalf("expected ended_at set on ended show, got %+v err=%v", endedEv, err)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost,
		Path:   "/api/v1/events/" + eventID + "/requests",
		Body:   json.RawMessage(`{"singer_name":"Sam2","song_title":"Hold the Line","song_artist":"Toto"}`),
	}); rec.Code != http.StatusGone {
		t.Fatalf("submit while ended = %d; want 410 Gone", rec.Code)
	}

	restartKeep := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + eventID + "/restart", Headers: authA, Body: json.RawMessage(`{"clear_queue":false}`),
	})
	if restartKeep.Code != http.StatusOK {
		t.Fatalf("restart clear_queue=false = %d: %s", restartKeep.Code, restartKeep.Body.String())
	}
	var restartedEv models.Event
	if err := json.Unmarshal(restartKeep.Body.Bytes(), &restartedEv); err != nil || restartedEv.Status != models.EventStatusActive || restartedEv.EndedAt != nil {
		t.Fatalf("expected active event with cleared ended_at after restart, got %+v err=%v", restartedEv, err)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost,
		Path:   "/api/v1/events/" + eventID + "/requests",
		Body:   json.RawMessage(`{"singer_name":"Sam2","song_title":"Hold the Line","song_artist":"Toto"}`),
	}); rec.Code != http.StatusCreated {
		t.Fatalf("submit after restart = %d; want 201", rec.Code)
	}
	reqs, err := pgStore.ListRequestsByEvent(ctx, eventID)
	if err != nil {
		t.Fatalf("list requests after restart keep: %v", err)
	}
	if len(reqs) != 2 {
		t.Fatalf("expected 2 active requests preserved on clear_queue=false + new submit, got %d", len(reqs))
	}

	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + eventID + "/restart", Headers: authA, Body: json.RawMessage(`{"clear_queue":true}`),
	}); rec.Code != http.StatusOK {
		t.Fatalf("restart clear_queue=true = %d: %s", rec.Code, rec.Body.String())
	}
	// H2: a clearing restart opens a new show session at round 1. Waiting
	// requests are archived (never performed) and leave the session's queue.
	priorSession := reqs
	reqs, err = pgStore.ListRequestsByEvent(ctx, eventID)
	if err != nil {
		t.Fatalf("list requests after restart clear: %v", err)
	}
	if len(reqs) != 0 {
		t.Fatalf("expected an empty new session on clear_queue=true, got %+v", reqs)
	}
	for _, prior := range priorSession {
		stored, err := pgStore.GetRequest(ctx, prior.ID)
		if err != nil || stored.Status != models.StatusArchived || stored.CompletedAt != nil {
			t.Fatalf("expected archived prior-session request without completed_at, got %+v err=%v", stored, err)
		}
	}
	if fresh, err := pgStore.GetEvent(ctx, eventID); err != nil || fresh.CurrentRound != 1 || fresh.SessionID == "" {
		t.Fatalf("expected round 1 in a new session after clear restart, got %+v err=%v", fresh, err)
	}

	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodDelete, Path: "/api/v1/events/" + eventID, Headers: authA,
	}); rec.Code != http.StatusNoContent {
		t.Fatalf("delete event = %d: %s", rec.Code, rec.Body.String())
	}
	reqsAfterDelete, err := pgStore.ListRequestsByEvent(ctx, eventID)
	if err != nil {
		t.Fatalf("list requests after delete: %v", err)
	}
	if len(reqsAfterDelete) != 0 {
		t.Fatalf("expected 0 requests after event delete cascade, got %d", len(reqsAfterDelete))
	}
}

func TestRouterEventSingerWeightsAndRotationTransition_Postgres(t *testing.T) {
	ctx, pgStore := openIsolatedContractPostgresStore(t)
	const secret = "test-signing-secret-with-at-least-32-bytes"

	host := &models.User{ID: "usr_wt_host", Email: "wt@micup.live", DisplayName: "Weight Host", IsHost: true, AuthEpoch: "ep_wt"}
	if err := pgStore.CreateUser(ctx, host); err != nil {
		t.Fatalf("create host: %v", err)
	}
	token := makeHostSessionToken(host.ID, host.AuthEpoch, []byte(secret))
	authHeader := map[string]string{"Authorization": "Bearer " + token}

	sb := &models.Songbook{ID: "sb_wt", PublicID: "pub_sb_wt", OwnerID: host.ID, Name: "Weights Book", IsPublic: true}
	if err := pgStore.CreateSongbook(ctx, sb); err != nil {
		t.Fatalf("create songbook: %v", err)
	}

	now := time.Now().UTC()
	ev := &models.Event{
		ID: "evt_wt", OwnerID: host.ID, SongbookID: sb.ID, Name: "VIP Night", JoinCode: "VIPW",
		Status: models.EventStatusActive, RotationMode: models.RotationModeRoundRobin,
		CurrentRound: 1, QueueVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := pgStore.CreateEvent(ctx, ev); err != nil {
		t.Fatalf("create event: %v", err)
	}

	// Seed 5 live requests (top 3 protected + 2 tail) and 1 pending request.
	seed := []*models.SongRequest{
		{ID: "rw_1", EventID: ev.ID, SingerName: "Alice", SongTitle: "S1", Status: models.StatusUpNext, Rank: 1, Round: 1, CreatedAt: now.Add(-6 * time.Minute)},
		{ID: "rw_2", EventID: ev.ID, SingerName: "Bob", SongTitle: "S2", Status: models.StatusAccepted, Rank: 2, Round: 1, CreatedAt: now.Add(-5 * time.Minute)},
		{ID: "rw_3", EventID: ev.ID, SingerName: "Charlie", SongTitle: "S3", Status: models.StatusAccepted, Rank: 3, Round: 1, CreatedAt: now.Add(-4 * time.Minute)},
		{ID: "rw_4", EventID: ev.ID, SingerName: "Dave", SongTitle: "S4", Status: models.StatusAccepted, Rank: 4, Round: 2, CreatedAt: now.Add(-3 * time.Minute)},
		{ID: "rw_5", EventID: ev.ID, SingerName: "Eve", SongTitle: "S5", Status: models.StatusAccepted, Rank: 5, Round: 1, CreatedAt: now.Add(-2 * time.Minute)},
		{ID: "rw_p", EventID: ev.ID, SingerName: "Frank", SongTitle: "SP", Status: models.StatusPending, Rank: 0, Round: 0, CreatedAt: now.Add(-1 * time.Minute)},
	}
	for _, r := range seed {
		if err := pgStore.CreateRequest(ctx, r); err != nil {
			t.Fatalf("seed request %s: %v", r.ID, err)
		}
	}

	faultStore := &eventTransitionConflictStore{Store: pgStore}
	router, err := NewRouter(config.Config{
		Environment:           config.Development,
		AuthSecret:            secret,
		PublicRequestLimit:    100,
		DeveloperKeyScopeMode: handlers.DeveloperKeyScopeEnforce,
	}, Dependencies{
		Auth:          faultStore,
		DeveloperKeys: faultStore,
		Events:        faultStore,
		Songbooks:     faultStore,
		Requests:      faultStore,
	})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}

	// 1. Singer weights: normalization, clamping, preservation on unrelated PATCH, public redaction, alias conflict/collapse, and clear.
	patchWeights := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + ev.ID, Headers: authHeader,
		Body: json.RawMessage(`{"singer_weights":{"  Alice  ":15,"BOB":-20,"Zero":0,"   ":5}}`),
	})
	if patchWeights.Code != http.StatusOK {
		t.Fatalf("patch singer_weights = %d: %s", patchWeights.Code, patchWeights.Body.String())
	}
	var updated models.Event
	if err := json.Unmarshal(patchWeights.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode updated weights: %v", err)
	}
	if len(updated.SingerWeights) != 2 || updated.SingerWeights["alice"] != 10 || updated.SingerWeights["bob"] != -10 {
		t.Fatalf("expected {alice:10, bob:-10}, got %+v", updated.SingerWeights)
	}

	patchAnn := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + ev.ID, Headers: authHeader,
		Body: json.RawMessage(`{"announcement":"Last call!"}`),
	})
	if patchAnn.Code != http.StatusOK {
		t.Fatalf("patch announcement = %d: %s", patchAnn.Code, patchAnn.Body.String())
	}
	var afterAnn models.Event
	if err := json.Unmarshal(patchAnn.Body.Bytes(), &afterAnn); err != nil {
		t.Fatalf("decode afterAnn: %v", err)
	}
	if len(afterAnn.SingerWeights) != 2 || afterAnn.SingerWeights["alice"] != 10 || afterAnn.SingerWeights["bob"] != -10 {
		t.Fatalf("unrelated patch lost singer_weights: %+v", afterAnn.SingerWeights)
	}

	for _, pubPath := range []string{
		"/api/v1/events/" + ev.ID + "/public",
		"/api/v1/join/VIPW",
		"/api/v1/events/" + ev.ID + "/queue",
	} {
		rec := executeContractRequest(t, router, contractRequestSpec{Method: http.MethodGet, Path: pubPath})
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "singer_weights") {
			t.Fatalf("GET %s code=%d leaked/failed: %s", pubPath, rec.Code, rec.Body.String())
		}
	}

	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + ev.ID, Headers: authHeader,
		Body: json.RawMessage(`{"singer_weights":{"Alice":3," alice ":-4}}`),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("conflicting weight aliases = %d; want 400", rec.Code)
	}

	sameRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + ev.ID, Headers: authHeader,
		Body: json.RawMessage(`{"singer_weights":{"Alice":3," alice ":3}}`),
	})
	if sameRec.Code != http.StatusOK {
		t.Fatalf("agreeing aliases = %d: %s", sameRec.Code, sameRec.Body.String())
	}
	var collapsed models.Event
	if err := json.Unmarshal(sameRec.Body.Bytes(), &collapsed); err != nil {
		t.Fatalf("decode collapsed: %v", err)
	}
	if len(collapsed.SingerWeights) != 1 || collapsed.SingerWeights["alice"] != 3 {
		t.Fatalf("expected collapsed {alice:3}, got %+v", collapsed.SingerWeights)
	}

	clearRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + ev.ID, Headers: authHeader,
		Body: json.RawMessage(`{"singer_weights":{}}`),
	})
	if clearRec.Code != http.StatusOK {
		t.Fatalf("clear singer_weights = %d: %s", clearRec.Code, clearRec.Body.String())
	}
	var cleared models.Event
	if err := json.Unmarshal(clearRec.Body.Bytes(), &cleared); err != nil {
		t.Fatalf("decode cleared: %v", err)
	}
	if len(cleared.SingerWeights) != 0 {
		t.Fatalf("expected empty singer_weights, got %+v", cleared.SingerWeights)
	}

	// 2. Rotation mode transition preserves stage top 3 & pending status, supports combined current_round update, and returns 409 + X-Queue-Version on concurrent conflict.
	transRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + ev.ID, Headers: authHeader,
		Body: json.RawMessage(`{"rotation_mode":"fair_priority"}`),
	})
	if transRec.Code != http.StatusOK {
		t.Fatalf("transition to fair_priority = %d: %s", transRec.Code, transRec.Body.String())
	}
	storedReqs, err := pgStore.ListRequestsByEvent(ctx, ev.ID)
	if err != nil {
		t.Fatalf("list requests after transition: %v", err)
	}
	ranks := map[string]int64{}
	for _, r := range storedReqs {
		ranks[r.ID] = r.Rank
		if r.ID == "rw_p" && r.Status != models.StatusPending {
			t.Fatalf("pending request changed status to %s", r.Status)
		}
	}
	if ranks["rw_1"] != 1 || ranks["rw_2"] != 2 || ranks["rw_3"] != 3 {
		t.Fatalf("stage top 3 moved during rotation transition: %+v", ranks)
	}

	combRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + ev.ID, Headers: authHeader,
		Body: json.RawMessage(`{"rotation_mode":"round_robin","current_round":2}`),
	})
	if combRec.Code != http.StatusOK {
		t.Fatalf("combined transition + round = %d: %s", combRec.Code, combRec.Body.String())
	}
	var combEv models.Event
	if err := json.Unmarshal(combRec.Body.Bytes(), &combEv); err != nil {
		t.Fatalf("decode combEv: %v", err)
	}
	if combEv.RotationMode != models.RotationModeRoundRobin || combEv.CurrentRound != 2 {
		t.Fatalf("unexpected combined event update: %+v", combEv)
	}

	// Concurrent version bump before TransitionQueueRotation commits -> 409 + X-Queue-Version and rotation_mode stays round_robin.
	faultStore.bumpBeforeTransition = true
	conflictRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + ev.ID, Headers: authHeader,
		Body: json.RawMessage(`{"rotation_mode":"fcfs"}`),
	})
	if conflictRec.Code != http.StatusConflict {
		t.Fatalf("concurrent rotation transition = %d; want 409: %s", conflictRec.Code, conflictRec.Body.String())
	}
	if conflictRec.Header().Get("X-Queue-Version") == "" {
		t.Fatalf("expected X-Queue-Version header on 409 conflict")
	}
	afterConflict, err := pgStore.GetEvent(ctx, ev.ID)
	if err != nil {
		t.Fatalf("get event after conflict: %v", err)
	}
	if afterConflict.RotationMode != models.RotationModeRoundRobin {
		t.Fatalf("rotation_mode mutated on conflict: got %s", afterConflict.RotationMode)
	}
}
