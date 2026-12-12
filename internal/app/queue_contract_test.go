package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"micup.live/server/internal/config"
	"micup.live/server/internal/handlers"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
	pgstore "micup.live/server/internal/store/postgres"
)

type queueFaultStore struct {
	*pgstore.Store
	getReqErr   error
	createAtErr error
}

func (s *queueFaultStore) GetRequest(ctx context.Context, id string) (*models.SongRequest, error) {
	if s.getReqErr != nil {
		return nil, s.getReqErr
	}
	return s.Store.GetRequest(ctx, id)
}

func (s *queueFaultStore) CreateRequestAtVersion(ctx context.Context, req *models.SongRequest, maxActive int, reorderIDs []string, expectedVersion int64) error {
	if s.createAtErr != nil {
		return s.createAtErr
	}
	return s.Store.CreateRequestAtVersion(ctx, req, maxActive, reorderIDs, expectedVersion)
}

func TestRouterQueueAdmissionPoliciesAndCancel_Postgres(t *testing.T) {
	ctx, pgStore := openIsolatedContractPostgresStore(t)
	const secret = "test-signing-secret-with-at-least-32-bytes"

	hostA := &models.User{ID: "usr_qa", Email: "qa@micup.live", DisplayName: "Host QA", IsHost: true, AuthEpoch: "ep_qa"}
	hostB := &models.User{ID: "usr_qb", Email: "qb@micup.live", DisplayName: "Host QB", IsHost: true, AuthEpoch: "ep_qb"}
	for _, u := range []*models.User{hostA, hostB} {
		if err := pgStore.CreateUser(ctx, u); err != nil {
			t.Fatalf("create user %s: %v", u.ID, err)
		}
	}
	tokenA := makeHostSessionToken(hostA.ID, hostA.AuthEpoch, []byte(secret))
	authA := map[string]string{"Authorization": "Bearer " + tokenA}

	sbA := &models.Songbook{ID: "sb_qa", PublicID: "pub_sb_qa", OwnerID: hostA.ID, Name: "QA Book", IsPublic: true}
	sbB := &models.Songbook{ID: "sb_qb", PublicID: "pub_sb_qb", OwnerID: hostB.ID, Name: "QB Book", IsPublic: true}
	for _, sb := range []*models.Songbook{sbA, sbB} {
		if err := pgStore.CreateSongbook(ctx, sb); err != nil {
			t.Fatalf("create songbook %s: %v", sb.ID, err)
		}
	}

	now := time.Now().UTC()
	evBurst := &models.Event{
		ID: "evt_q_burst", OwnerID: hostA.ID, SongbookID: sbA.ID, Name: "Burst", JoinCode: "BURST1",
		Status: models.EventStatusActive, RotationMode: models.RotationModeFCFS,
		SubmissionDelay: 60, AutoAccept: true, AllowWriteIns: false, MaxActivePerSinger: 1,
		QueueVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	evUnlim := &models.Event{
		ID: "evt_q_unlim", OwnerID: hostA.ID, SongbookID: sbA.ID, Name: "Unlimited", JoinCode: "JOIN42",
		Status: models.EventStatusActive, RotationMode: models.RotationModeFCFS,
		SubmissionDelay: 0, AutoAccept: false, AllowWriteIns: true, MaxActivePerSinger: 0,
		QueueVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	evB := &models.Event{
		ID: "evt_q_b", OwnerID: hostB.ID, SongbookID: sbB.ID, Name: "Other", JoinCode: "OTHERB",
		Status: models.EventStatusActive, QueueVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	evLimit2 := &models.Event{
		ID: "evt_q_lim2", OwnerID: hostA.ID, SongbookID: sbA.ID, Name: "Limit2", JoinCode: "LIMIT2",
		Status: models.EventStatusActive, RotationMode: models.RotationModeFCFS,
		SubmissionDelay: 0, AutoAccept: true, MaxActivePerSinger: 2,
		QueueVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	evManual := &models.Event{
		ID: "evt_q_manual", OwnerID: hostA.ID, SongbookID: sbA.ID, Name: "Manual", JoinCode: "MANU1",
		Status: models.EventStatusActive, RotationMode: models.RotationModeManual,
		SubmissionDelay: 0, AutoAccept: true,
		QueueVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	for _, ev := range []*models.Event{evBurst, evUnlim, evB, evLimit2, evManual} {
		if err := pgStore.CreateEvent(ctx, ev); err != nil {
			t.Fatalf("create event %s: %v", ev.ID, err)
		}
	}

	fault := &queueFaultStore{Store: pgStore}
	router, err := NewRouter(config.Config{
		Environment:           config.Development,
		AuthSecret:            secret,
		PublicRequestLimit:    100,
		DeveloperKeyScopeMode: handlers.DeveloperKeyScopeEnforce,
	}, Dependencies{
		Auth:          fault,
		DeveloperKeys: fault,
		Events:        fault,
		Songbooks:     fault,
		Requests:      fault,
	})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}

	// 1. Empty singer_name -> 400.
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + evBurst.ID + "/requests",
		Body: json.RawMessage(`{"singer_name":"   ","song_title":"Africa","song_artist":"Toto"}`),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty singer_name = %d; want 400", rec.Code)
	}

	// 2. Write-in rejected (403) when allow_write_ins=false.
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + evBurst.ID + "/requests",
		Body: json.RawMessage(`{"is_write_in":true,"song_id":"ignored","song_title":"Custom","song_artist":"Artist","singer_name":"Sam"}`),
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("write-in when disabled = %d; want 403", rec.Code)
	}

	// 3. Cooldown 429 on immediate second request from Alice; Bob succeeds (201).
	firstAlice := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + evBurst.ID + "/requests",
		Body: json.RawMessage(`{"singer_name":"Alice","song_title":"Don't Stop Believin'","song_artist":"Journey"}`),
	})
	if firstAlice.Code != http.StatusCreated {
		t.Fatalf("first Alice submit = %d: %s", firstAlice.Code, firstAlice.Body.String())
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + evBurst.ID + "/requests",
		Body: json.RawMessage(`{"singer_name":"Alice","song_title":"Another","song_artist":"Artist"}`),
	}); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("cooldown second Alice submit = %d; want 429", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + evBurst.ID + "/requests",
		Body: json.RawMessage(`{"singer_name":"Bob","song_title":"Livin' On A Prayer","song_artist":"Bon Jovi"}`),
	}); rec.Code != http.StatusCreated {
		t.Fatalf("Bob submit = %d: %s", rec.Code, rec.Body.String())
	}

	// 3b. max_active_per_singer=2 returns 409 max_active_limit on 3rd active request, allows another singer, and relieves after completion.
	submitLimit2 := func(singer, title string) (int, map[string]any) {
		rec := executeContractRequest(t, router, contractRequestSpec{
			Method: http.MethodPost, Path: "/api/v1/events/" + evLimit2.ID + "/requests",
			Body: json.RawMessage(fmt.Sprintf(`{"singer_name":%q,"song_title":%q,"song_artist":"Artist"}`, singer, title)),
		})
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body
	}
	c1, b1 := submitLimit2("Alice", "S1")
	c2, _ := submitLimit2("Alice", "S2")
	c3, b3 := submitLimit2("Alice", "S3")
	if c1 != http.StatusCreated || c2 != http.StatusCreated || c3 != http.StatusConflict || b3["error"] != "max_active_limit" {
		t.Fatalf("max_active_per_singer=2 unexpected: c1=%d c2=%d c3=%d err=%v", c1, c2, c3, b3)
	}
	if cBob, _ := submitLimit2("Bob", "SBob"); cBob != http.StatusCreated {
		t.Fatalf("different singer Bob under Alice limit = %d; want 201", cBob)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + evLimit2.ID + "/requests/" + b1["id"].(string),
		Headers: authA, Body: json.RawMessage(`{"status":"completed"}`),
	}); rec.Code != http.StatusOK {
		t.Fatalf("complete Alice S1 = %d: %s", rec.Code, rec.Body.String())
	}
	if c4, _ := submitLimit2("Alice", "S4"); c4 != http.StatusCreated {
		t.Fatalf("Alice after completion relief = %d; want 201", c4)
	}

	// 3c. Manual mode overrides AutoAccept=true and holds submissions as pending.
	manualSub := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + evManual.ID + "/requests",
		Body: json.RawMessage(`{"singer_name":"ManualSinger","song_title":"ManualSong","song_artist":"Artist"}`),
	})
	if manualSub.Code != http.StatusCreated {
		t.Fatalf("manual submit = %d: %s", manualSub.Code, manualSub.Body.String())
	}
	var manualReq models.SongRequest
	if err := json.Unmarshal(manualSub.Body.Bytes(), &manualReq); err != nil || manualReq.Status != models.StatusPending {
		t.Fatalf("expected manual mode to force pending status, got %+v err=%v", manualReq, err)
	}

	// 4. Write-in accepted on evUnlim (clears song_id, sets is_write_in=true) + max_active_per_singer=0 allows multiple active requests.
	submitUnlim := func(singer, title string, writeIn bool) models.SongRequest {
		t.Helper()
		payload := fmt.Sprintf(`{"singer_name":%q,"song_title":%q,"song_artist":"Artist","song_id":"should-clear","is_write_in":%v}`, singer, title, writeIn)
		rec := executeContractRequest(t, router, contractRequestSpec{
			Method: http.MethodPost, Path: "/api/v1/events/" + evUnlim.ID + "/requests", Body: json.RawMessage(payload),
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("unlim submit %q = %d: %s", title, rec.Code, rec.Body.String())
		}
		var out models.SongRequest
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		return out
	}
	freddieReq := submitUnlim("Freddie", "Don't Stop Me Now", false)
	wiReq := submitUnlim("Freddie", "Pink Pony Club", true)
	if !wiReq.IsWriteIn || wiReq.SongID != "" {
		t.Fatalf("expected is_write_in=true and cleared song_id, got %+v", wiReq)
	}

	// Accept write-in so it appears in public queue with is_write_in=true.
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + evUnlim.ID + "/requests/" + wiReq.ID,
		Headers: authA, Body: json.RawMessage(`{"status":"accepted"}`),
	}); rec.Code != http.StatusOK {
		t.Fatalf("accept write-in = %d: %s", rec.Code, rec.Body.String())
	}
	pubQ := executeContractRequest(t, router, contractRequestSpec{Method: http.MethodGet, Path: "/api/v1/events/" + evUnlim.ID + "/queue"})
	var pubBody struct {
		Queue []models.PublicQueueItem `json:"queue"`
	}
	if err := json.Unmarshal(pubQ.Body.Bytes(), &pubBody); err != nil {
		t.Fatalf("decode public queue: %v", err)
	}
	if len(pubBody.Queue) != 1 || !pubBody.Queue[0].IsWriteIn {
		t.Fatalf("expected public queue item with is_write_in=true, got %+v", pubBody.Queue)
	}

	// 5. GetRequest security & decline_reason (via event ID and join code, query & header cancel_token).
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet, Path: "/api/v1/events/" + evUnlim.ID + "/requests/" + freddieReq.ID,
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("unauthenticated GetRequest = %d; want 403", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet, Path: "/api/v1/events/" + evUnlim.JoinCode + "/requests/" + freddieReq.ID + "?cancel_token=" + freddieReq.CancelToken,
	}); rec.Code != http.StatusOK {
		t.Fatalf("GetRequest via join code + cancel_token = %d: %s", rec.Code, rec.Body.String())
	}

	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + evUnlim.ID + "/requests/" + freddieReq.ID,
		Headers: authA, Body: json.RawMessage(`{"status":"rejected","decline_reason":"Track is missing"}`),
	}); rec.Code != http.StatusOK {
		t.Fatalf("decline request = %d: %s", rec.Code, rec.Body.String())
	}
	declinedGet := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodGet,
		Path:    "/api/v1/events/" + evUnlim.ID + "/requests/" + freddieReq.ID,
		Headers: map[string]string{"X-Cancel-Token": freddieReq.CancelToken},
	})
	if declinedGet.Code != http.StatusOK {
		t.Fatalf("GetRequest with X-Cancel-Token = %d: %s", declinedGet.Code, declinedGet.Body.String())
	}
	var declinedMap map[string]any
	if err := json.Unmarshal(declinedGet.Body.Bytes(), &declinedMap); err != nil {
		t.Fatalf("decode declinedGet: %v", err)
	}
	if declinedMap["status"] != string(models.StatusRejected) || declinedMap["decline_reason"] != "Track is missing" {
		t.Fatalf("expected rejected + decline_reason, got %+v", declinedMap)
	}

	// 6. Singer cancel via join code retains request as cancelled in host history; no-auth/wrong token 403; repeat 404; cross-event 404.
	cancelTarget := submitUnlim("Toto", "Africa", false)
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodDelete, Path: "/api/v1/events/" + evUnlim.JoinCode + "/requests/" + cancelTarget.ID,
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("unauthenticated cancel without token = %d; want 403", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodDelete, Path: "/api/v1/events/" + evUnlim.JoinCode + "/requests/" + cancelTarget.ID + "?cancel_token=wrong-token",
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("cancel with wrong token = %d; want 403", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodDelete, Path: "/api/v1/events/" + evUnlim.JoinCode + "/requests/" + cancelTarget.ID + "?cancel_token=" + cancelTarget.CancelToken,
	}); rec.Code != http.StatusNoContent {
		t.Fatalf("singer cancel via join code = %d; want 204", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodDelete, Path: "/api/v1/events/" + evUnlim.ID + "/requests/" + cancelTarget.ID + "?cancel_token=" + cancelTarget.CancelToken,
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("repeat singer cancel = %d; want 404", rec.Code)
	}

	hostList := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet, Path: "/api/v1/events/" + evUnlim.ID + "/requests", Headers: authA,
	})
	var hostListBody struct {
		Requests []models.SongRequest `json:"requests"`
	}
	if err := json.Unmarshal(hostList.Body.Bytes(), &hostListBody); err != nil {
		t.Fatalf("decode hostList: %v", err)
	}
	foundCancelled := false
	for _, r := range hostListBody.Requests {
		if r.ID == cancelTarget.ID && r.Status == models.StatusCancelled {
			foundCancelled = true
		}
	}
	if !foundCancelled {
		t.Fatalf("expected singer-cancelled request retained for host history, got %+v", hostListBody.Requests)
	}

	// Singer cancel after the host called the request to stage is 409; the host can still remove it.
	calledTarget := submitUnlim("Journey", "Separate Ways", false)
	called, err := pgStore.GetRequest(ctx, calledTarget.ID)
	if err != nil {
		t.Fatalf("load called request: %v", err)
	}
	called.Status = models.StatusUpNext
	if err := pgStore.UpdateRequest(ctx, called); err != nil {
		t.Fatalf("call request to stage: %v", err)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodDelete, Path: "/api/v1/events/" + evUnlim.JoinCode + "/requests/" + calledTarget.ID + "?cancel_token=" + calledTarget.CancelToken,
	}); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "request_already_called") {
		t.Fatalf("singer cancel of up_next = %d %s; want 409 request_already_called", rec.Code, rec.Body.String())
	}
	if stored, err := pgStore.GetRequest(ctx, calledTarget.ID); err != nil || stored.Status != models.StatusUpNext {
		t.Fatalf("refused singer cancel changed the request: %+v err=%v", stored, err)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodDelete, Path: "/api/v1/events/" + evUnlim.ID + "/requests/" + calledTarget.ID, Headers: authA,
	}); rec.Code != http.StatusNoContent {
		t.Fatalf("host delete of up_next = %d; want 204", rec.Code)
	}

	// Cross-event delete & reorder scoping + missing ID reorder 400.
	reqB := &models.SongRequest{ID: "req_qb_cross", EventID: evB.ID, SingerName: "Other", SongTitle: "Other", Status: models.StatusAccepted}
	if err := pgStore.CreateRequest(ctx, reqB); err != nil {
		t.Fatalf("seed reqB: %v", err)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodDelete, Path: "/api/v1/events/" + evUnlim.ID + "/requests/" + reqB.ID, Headers: authA,
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-event delete = %d; want 404", rec.Code)
	}
	if storedB, err := pgStore.GetRequest(ctx, reqB.ID); err != nil || storedB == nil {
		t.Fatalf("cross-event request was deleted: err=%v", err)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + evUnlim.ID + "/requests/reorder",
		Headers: authA, Body: json.RawMessage(`{"order":["` + wiReq.ID + `","` + reqB.ID + `"]}`),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("cross-event reorder = %d; want 400", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + evUnlim.ID + "/requests/reorder",
		Headers: authA, Body: json.RawMessage(`{"order":["` + wiReq.ID + `","req-nonexistent"]}`),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("nonexistent request reorder = %d; want 400", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodDelete, Path: "/api/v1/events/" + evUnlim.ID + "/requests/" + wiReq.ID, Headers: authA,
	}); rec.Code != http.StatusNoContent {
		t.Fatalf("host delete = %d; want 204", rec.Code)
	}

	// 7. Fault injection: GetRequest error -> 500 on DELETE; CreateRequestAtVersion conflict -> 409.
	fault.getReqErr = fmt.Errorf("injected postgres read error")
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodDelete, Path: "/api/v1/events/" + evUnlim.ID + "/requests/" + freddieReq.ID, Headers: authA,
	}); rec.Code != http.StatusInternalServerError {
		t.Fatalf("GetRequest error on DELETE = %d; want 500", rec.Code)
	}
	fault.getReqErr = nil

	fault.createAtErr = &store.QueueVersionConflictError{Current: 99, Expected: 1}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + evUnlim.ID + "/requests",
		Body: json.RawMessage(`{"singer_name":"RetryFail","song_title":"Song","song_artist":"Artist"}`),
	}); rec.Code != http.StatusConflict {
		t.Fatalf("exhausted CreateRequestAtVersion conflict = %d; want 409", rec.Code)
	}
	fault.createAtErr = nil
}

func TestRouterQueuePendingAcceptanceEditAndConditionalMutations_Postgres(t *testing.T) {
	ctx, pgStore := openIsolatedContractPostgresStore(t)
	const secret = "test-signing-secret-with-at-least-32-bytes"

	host := &models.User{ID: "usr_qcond", Email: "qcond@micup.live", DisplayName: "Cond Host", IsHost: true, AuthEpoch: "ep_qcond"}
	if err := pgStore.CreateUser(ctx, host); err != nil {
		t.Fatalf("create host: %v", err)
	}
	token := makeHostSessionToken(host.ID, host.AuthEpoch, []byte(secret))
	authHeader := map[string]string{"Authorization": "Bearer " + token}

	sb := &models.Songbook{ID: "sb_qcond", PublicID: "pub_sb_qcond", OwnerID: host.ID, Name: "Cond Book", IsPublic: true}
	if err := pgStore.CreateSongbook(ctx, sb); err != nil {
		t.Fatalf("create songbook: %v", err)
	}
	now := time.Now().UTC()
	ev := &models.Event{
		ID: "evt_qcond", OwnerID: host.ID, SongbookID: sb.ID, Name: "Cond Show", JoinCode: "COND1",
		Status: models.EventStatusActive, RotationMode: models.RotationModeFairPriority,
		AutoAccept: false, CurrentRound: 1, QueueVersion: 1, CreatedAt: now, UpdatedAt: now,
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
		Auth:          pgStore,
		DeveloperKeys: pgStore,
		Events:        pgStore,
		Songbooks:     pgStore,
		Requests:      pgStore,
	})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}

	// Seed 3 live requests (up_next, accepted, accepted).
	live := []*models.SongRequest{
		{ID: "rc_1", EventID: ev.ID, SingerName: "S1", SongTitle: "T1", Status: models.StatusUpNext, Rank: 1, Round: 1, CreatedAt: now.Add(-3 * time.Minute)},
		{ID: "rc_2", EventID: ev.ID, SingerName: "S2", SongTitle: "T2", Status: models.StatusAccepted, Rank: 2, Round: 1, CreatedAt: now.Add(-2 * time.Minute)},
		{ID: "rc_3", EventID: ev.ID, SingerName: "S3", SongTitle: "T3", Status: models.StatusAccepted, Rank: 3, Round: 1, CreatedAt: now.Add(-1 * time.Minute)},
	}
	for _, r := range live {
		if err := pgStore.CreateRequest(ctx, r); err != nil {
			t.Fatalf("seed live %s: %v", r.ID, err)
		}
	}

	// 1. Submit two pending requests via HTTP (auto_accept=false).
	submitPending := func(singer, title string) models.SongRequest {
		rec := executeContractRequest(t, router, contractRequestSpec{
			Method: http.MethodPost, Path: "/api/v1/events/" + ev.ID + "/requests",
			Body: json.RawMessage(fmt.Sprintf(`{"singer_name":%q,"song_title":%q,"song_artist":"Artist"}`, singer, title)),
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("submit pending = %d: %s", rec.Code, rec.Body.String())
		}
		var out models.SongRequest
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode pending submit: %v", err)
		}
		if out.Status != models.StatusPending {
			t.Fatalf("expected pending status, got %s", out.Status)
		}
		return out
	}
	pend1 := submitPending("Newcomer1", "Song P1")
	pend2 := submitPending("Newcomer2", "Song P2")

	// 2. Host accepts pend1 conditionally with Idempotency-Key -> preserves top-3 stage positions & replays idempotently.
	curEv, err := pgStore.GetEvent(ctx, ev.ID)
	if err != nil {
		t.Fatalf("get event before accept: %v", err)
	}
	acceptHeaders := map[string]string{"Authorization": "Bearer " + token, "Idempotency-Key": "11111111-1111-4111-8111-111111111111"}
	acceptBody := json.RawMessage(fmt.Sprintf(`{"status":"accepted","expected_queue_version":%d}`, curEv.QueueVersion))
	acceptRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + ev.ID + "/requests/" + pend1.ID,
		Headers: acceptHeaders, Body: acceptBody,
	})
	if acceptRec.Code != http.StatusOK {
		t.Fatalf("conditional accept = %d: %s", acceptRec.Code, acceptRec.Body.String())
	}
	afterAcceptEv, err := pgStore.GetEvent(ctx, ev.ID)
	if err != nil {
		t.Fatalf("get event after accept: %v", err)
	}
	if afterAcceptEv.QueueVersion != curEv.QueueVersion+1 {
		t.Fatalf("expected queue_version %d, got %d", curEv.QueueVersion+1, afterAcceptEv.QueueVersion)
	}
	replayRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + ev.ID + "/requests/" + pend1.ID,
		Headers: acceptHeaders, Body: acceptBody,
	})
	if replayRec.Code != http.StatusOK {
		t.Fatalf("idempotent accept replay = %d: %s", replayRec.Code, replayRec.Body.String())
	}
	afterReplayEv, err := pgStore.GetEvent(ctx, ev.ID)
	if err != nil {
		t.Fatalf("get event after replay: %v", err)
	}
	if afterReplayEv.QueueVersion != afterAcceptEv.QueueVersion {
		t.Fatalf("replay bumped queue_version from %d to %d", afterAcceptEv.QueueVersion, afterReplayEv.QueueVersion)
	}
	for i, id := range []string{"rc_1", "rc_2", "rc_3"} {
		r, err := pgStore.GetRequest(ctx, id)
		if err != nil {
			t.Fatalf("get protected request %s: %v", id, err)
		}
		if r.Rank != int64(i+1) {
			t.Fatalf("protected slot %s rank moved to %d", id, r.Rank)
		}
	}

	// 3. Pending -> up_next transitions atomically without reordering live queue.
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + ev.ID + "/requests/" + pend2.ID,
		Headers: authHeader, Body: json.RawMessage(`{"status":"up_next"}`),
	}); rec.Code != http.StatusOK {
		t.Fatalf("pending -> up_next = %d: %s", rec.Code, rec.Body.String())
	}
	p2Stored, err := pgStore.GetRequest(ctx, pend2.ID)
	if err != nil {
		t.Fatalf("get pend2: %v", err)
	}
	if p2Stored.Status != models.StatusUpNext {
		t.Fatalf("expected pend2 status up_next, got %s", p2Stored.Status)
	}

	// 4. Host edits request details preserving status & rank; blank song_title -> 400.
	editRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + ev.ID + "/requests/" + pend1.ID,
		Headers: authHeader,
		Body:    json.RawMessage(`{"singer_name":"Sara","song_title":"Somebody to Love","song_artist":"Queen","song_id":"song-new-456","key_change":1,"notes":"Happy Birthday!"}`),
	})
	if editRec.Code != http.StatusOK {
		t.Fatalf("edit request details = %d: %s", editRec.Code, editRec.Body.String())
	}
	edited, err := pgStore.GetRequest(ctx, pend1.ID)
	if err != nil {
		t.Fatalf("get edited pend1: %v", err)
	}
	if edited.SingerName != "Sara" || edited.SongTitle != "Somebody to Love" || edited.SongArtist != "Queen" ||
		edited.SongID != "song-new-456" || edited.KeyChange != 1 || edited.Notes != "Happy Birthday!" ||
		edited.Status != models.StatusAccepted {
		t.Fatalf("unexpected edited request: %+v", edited)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + ev.ID + "/requests/" + pend1.ID,
		Headers: authHeader, Body: json.RawMessage(`{"song_title":"   "}`),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("blank song_title edit = %d; want 400", rec.Code)
	}

	// 5. Negative/stale expected_queue_version -> 400/409 + X-Queue-Version; empty noop reorder does not bump; idempotent reorder replays.
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + ev.ID + "/requests/" + pend1.ID,
		Headers: authHeader, Body: json.RawMessage(`{"notes":"neg","expected_queue_version":-1}`),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("negative expected_queue_version PATCH = %d; want 400", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + ev.ID + "/requests/reorder",
		Headers: authHeader, Body: json.RawMessage(`{"order":["rc_1"],"expected_queue_version":-1}`),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("negative expected_queue_version reorder = %d; want 400", rec.Code)
	}

	latestEv, err := pgStore.GetEvent(ctx, ev.ID)
	if err != nil {
		t.Fatalf("get latest event: %v", err)
	}
	staleBody := json.RawMessage(`{"notes":"stale","expected_queue_version":1}`)
	stalePatch := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + ev.ID + "/requests/" + pend1.ID,
		Headers: authHeader, Body: staleBody,
	})
	if stalePatch.Code != http.StatusConflict || stalePatch.Header().Get("X-Queue-Version") != fmt.Sprintf("%d", latestEv.QueueVersion) {
		t.Fatalf("stale PATCH = %d header=%q; want 409 version=%d", stalePatch.Code, stalePatch.Header().Get("X-Queue-Version"), latestEv.QueueVersion)
	}

	staleReorder := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + ev.ID + "/requests/reorder",
		Headers: authHeader, Body: json.RawMessage(`{"order":["rc_1","rc_3","rc_2","` + pend1.ID + `"],"expected_queue_version":1}`),
	})
	if staleReorder.Code != http.StatusConflict || staleReorder.Header().Get("X-Queue-Version") != fmt.Sprintf("%d", latestEv.QueueVersion) {
		t.Fatalf("stale reorder = %d header=%q; want 409 version=%d", staleReorder.Code, staleReorder.Header().Get("X-Queue-Version"), latestEv.QueueVersion)
	}

	// Empty no-op reorder does not bump queue_version; duplicate IDs in order return 400 without bumping.
	noopReorder := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + ev.ID + "/requests/reorder",
		Headers: authHeader,
		Body:    json.RawMessage(fmt.Sprintf(`{"order":[],"expected_queue_version":%d}`, latestEv.QueueVersion)),
	})
	if noopReorder.Code != http.StatusOK {
		t.Fatalf("empty noop reorder = %d: %s", noopReorder.Code, noopReorder.Body.String())
	}
	afterNoopEv, err := pgStore.GetEvent(ctx, ev.ID)
	if err != nil {
		t.Fatalf("get event after noop: %v", err)
	}
	if afterNoopEv.QueueVersion != latestEv.QueueVersion {
		t.Fatalf("empty noop reorder bumped queue_version from %d to %d", latestEv.QueueVersion, afterNoopEv.QueueVersion)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + ev.ID + "/requests/reorder",
		Headers: authHeader,
		Body:    json.RawMessage(fmt.Sprintf(`{"order":["rc_1","rc_1"],"expected_queue_version":%d}`, afterNoopEv.QueueVersion)),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("duplicate order reorder = %d; want 400", rec.Code)
	}

	// Reorder with Idempotency-Key mutates once and replays without another version bump.
	hostListRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet, Path: "/api/v1/events/" + ev.ID + "/requests", Headers: authHeader,
	})
	var hostListResp struct {
		Requests []models.SongRequest `json:"requests"`
	}
	if err := json.Unmarshal(hostListRec.Body.Bytes(), &hostListResp); err != nil {
		t.Fatalf("decode host requests: %v", err)
	}
	var swappedOrder []string
	for _, r := range hostListResp.Requests {
		if r.Status == models.StatusUpNext || r.Status == models.StatusAccepted {
			swappedOrder = append(swappedOrder, r.ID)
		}
	}
	if len(swappedOrder) < 4 {
		t.Fatalf("expected at least 4 active requests, got %v", swappedOrder)
	}
	swappedOrder[len(swappedOrder)-2], swappedOrder[len(swappedOrder)-1] = swappedOrder[len(swappedOrder)-1], swappedOrder[len(swappedOrder)-2]
	swappedOrderJSON, _ := json.Marshal(swappedOrder)
	idemReorderHeaders := map[string]string{"Authorization": "Bearer " + token, "Idempotency-Key": "22222222-2222-4222-8222-222222222222"}
	idemReorderBody := json.RawMessage(fmt.Sprintf(`{"order":%s,"expected_queue_version":%d}`, string(swappedOrderJSON), afterNoopEv.QueueVersion))
	r1 := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + ev.ID + "/requests/reorder",
		Headers: idemReorderHeaders, Body: idemReorderBody,
	})
	if r1.Code != http.StatusOK {
		t.Fatalf("idempotent reorder 1 = %d: %s", r1.Code, r1.Body.String())
	}
	afterR1, err := pgStore.GetEvent(ctx, ev.ID)
	if err != nil {
		t.Fatalf("get event after reorder 1: %v", err)
	}
	if afterR1.QueueVersion != afterNoopEv.QueueVersion+1 {
		t.Fatalf("reorder did not bump queue_version: %d -> %d", afterNoopEv.QueueVersion, afterR1.QueueVersion)
	}
	r2 := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + ev.ID + "/requests/reorder",
		Headers: idemReorderHeaders, Body: idemReorderBody,
	})
	if r2.Code != http.StatusOK {
		t.Fatalf("idempotent reorder replay = %d: %s", r2.Code, r2.Body.String())
	}
	afterR2, err := pgStore.GetEvent(ctx, ev.ID)
	if err != nil {
		t.Fatalf("get event after reorder replay: %v", err)
	}
	if afterR2.QueueVersion != afterR1.QueueVersion {
		t.Fatalf("idempotent reorder replay bumped queue_version: %d -> %d", afterR1.QueueVersion, afterR2.QueueVersion)
	}
}
