package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"micup.live/server/internal/config"
	"micup.live/server/internal/handlers"
	"micup.live/server/internal/models"
	"micup.live/server/internal/queue"
)

func TestRouterSingerDeviceIdentity_M4_Postgres(t *testing.T) {
	ctx, pgStore := openIsolatedContractPostgresStore(t)
	const secret = "test-m4-singer-device-secret-at-least-32-bytes"

	host := &models.User{
		ID:          "usr_m4_host",
		Email:       "m4-host@micup.live",
		DisplayName: "M4 Host",
		IsHost:      true,
		AuthEpoch:   "epoch_m4_1",
	}
	if err := pgStore.CreateUser(ctx, host); err != nil {
		t.Fatalf("create host: %v", err)
	}
	sb := &models.Songbook{
		ID:      "sb_m4_1",
		OwnerID: host.ID,
		Name:    "M4 Book",
	}
	if err := pgStore.CreateSongbook(ctx, sb); err != nil {
		t.Fatalf("create songbook: %v", err)
	}

	ev := &models.Event{
		ID:                 "ev_m4_1",
		OwnerID:            host.ID,
		SongbookID:         sb.ID,
		Name:               "Fair Show",
		JoinCode:           "M4OK",
		Status:             models.EventStatusActive,
		RotationMode:       models.RotationModeFairPriority,
		AutoAccept:         true,
		AllowWriteIns:      true,
		MaxActivePerSinger: 1,
		SubmissionDelay:    0,
		CurrentRound:       1,
		QueueVersion:       1,
		CreatedAt:          time.Now().UTC(),
	}
	if err := pgStore.CreateEvent(ctx, ev); err != nil {
		t.Fatalf("create event: %v", err)
	}

	router, err := NewRouter(config.Config{
		Environment:           config.Development,
		AuthSecret:            secret,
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
	hostToken := makeHostSessionToken(host.ID, host.AuthEpoch, []byte(secret))

	submitReq := func(singerName, songTitle, deviceToken string) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(map[string]any{
			"is_write_in": true,
			"singer_name": singerName,
			"song_title":  songTitle,
			"song_artist": "Artist",
		})
		if err != nil {
			t.Fatalf("marshal submit: %v", err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/events/"+ev.ID+"/requests", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if deviceToken != "" {
			req.Header.Set("X-Singer-Device", deviceToken)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// 1. Device A submits as "Bob" and receives a signed singer_device_token.
	r1 := submitReq("Bob", "Song One", "")
	if r1.Code != http.StatusCreated {
		t.Fatalf("device A first submit = %d, body = %s; want 201", r1.Code, r1.Body.String())
	}
	var req1 models.SongRequest
	if err := json.Unmarshal(r1.Body.Bytes(), &req1); err != nil {
		t.Fatalf("decode req1: %v", err)
	}
	if req1.SingerDeviceToken == "" {
		t.Fatalf("expected singer_device_token returned on 201")
	}
	// Cancel/edit tokens cannot verify as singer device tokens (domain separation).
	if _, ok := queue.ValidateSingerDeviceToken([]byte(secret), req1.CancelToken); ok {
		t.Fatalf("cancel token must not validate as singer device token")
	}

	// 2. Same device tries name variation "Bob." -> still hits max_active_per_singer=1 (409).
	r2 := submitReq("Bob.", "Song Two", req1.SingerDeviceToken)
	if r2.Code != http.StatusConflict {
		t.Fatalf("same device name variation 'Bob.' = %d, body = %s; want 409", r2.Code, r2.Body.String())
	}

	// 3. A different device with its own signed token submitting as "Bob" is NOT blocked by Device A.
	otherDeviceToken := queue.GenerateSingerDeviceToken([]byte(secret), "other-device-id-999")
	rOther := submitReq("Bob", "Other Bob Song", otherDeviceToken)
	if rOther.Code != http.StatusCreated {
		t.Fatalf("second device named 'Bob' = %d, body = %s; want 201", rOther.Code, rOther.Body.String())
	}

	// 4. Host completes Device A's first request ("Bob").
	completeBody, _ := json.Marshal(map[string]any{"status": "completed"})
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/v1/events/"+ev.ID+"/requests/"+req1.ID, bytes.NewReader(completeBody))
	patchReq.Header.Set("Content-Type", "application/json")
	patchReq.Header.Set("Authorization", "Bearer "+hostToken)
	patchRec := httptest.NewRecorder()
	router.ServeHTTP(patchRec, patchReq)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("complete req1 = %d, body = %s; want 200", patchRec.Code, patchRec.Body.String())
	}

	// 5. Singer cannot DELETE their completed request with cancel_token (returns 404).
	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/events/"+ev.ID+"/requests/"+req1.ID, nil)
	delReq.Header.Set("X-Cancel-Token", req1.CancelToken)
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusNotFound {
		t.Fatalf("singer DELETE completed request = %d; want 404", delRec.Code)
	}

	// 6. Device A submits again as "Bob." after completing "Bob" -> SingerTurn is 2 (no newcomer reset).
	r3 := submitReq("Bob.", "Song Three", req1.SingerDeviceToken)
	if r3.Code != http.StatusCreated {
		t.Fatalf("device A second submit after completion = %d, body = %s; want 201", r3.Code, r3.Body.String())
	}
	var req3 models.SongRequest
	if err := json.Unmarshal(r3.Body.Bytes(), &req3); err != nil {
		t.Fatalf("decode req3: %v", err)
	}
	if req3.SingerTurn != 2 {
		t.Fatalf("expected SingerTurn=2 for same device with altered name 'Bob.', got %d", req3.SingerTurn)
	}

	// 7. Unverified/kiosk fallback: omitting X-Singer-Device while keeping the same name
	// still sees prior completed history (cannot farm newcomer credit or reset SingerTurn).
	rKiosk1 := submitReq("KioskAlice", "Kiosk Song 1", "")
	if rKiosk1.Code != http.StatusCreated {
		t.Fatalf("kiosk submit 1 = %d, body = %s; want 201", rKiosk1.Code, rKiosk1.Body.String())
	}
	var kReq1 models.SongRequest
	if err := json.Unmarshal(rKiosk1.Body.Bytes(), &kReq1); err != nil {
		t.Fatalf("decode kReq1: %v", err)
	}
	kPatch := httptest.NewRequest(http.MethodPatch, "/api/v1/events/"+ev.ID+"/requests/"+kReq1.ID, bytes.NewReader(completeBody))
	kPatch.Header.Set("Content-Type", "application/json")
	kPatch.Header.Set("Authorization", "Bearer "+hostToken)
	kPatchRec := httptest.NewRecorder()
	router.ServeHTTP(kPatchRec, kPatch)
	if kPatchRec.Code != http.StatusOK {
		t.Fatalf("complete kReq1 = %d; want 200", kPatchRec.Code)
	}
	rKiosk2 := submitReq("KioskAlice", "Kiosk Song 2", "")
	if rKiosk2.Code != http.StatusCreated {
		t.Fatalf("kiosk submit 2 = %d, body = %s; want 201", rKiosk2.Code, rKiosk2.Body.String())
	}
	var kReq2 models.SongRequest
	if err := json.Unmarshal(rKiosk2.Body.Bytes(), &kReq2); err != nil {
		t.Fatalf("decode kReq2: %v", err)
	}
	if kReq2.SingerTurn != 2 {
		t.Fatalf("expected unverified/kiosk same-name SingerTurn=2, got %d", kReq2.SingerTurn)
	}
}
