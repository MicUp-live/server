package app

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"

	"micup.live/server/internal/config"
	"micup.live/server/internal/handlers"
	"micup.live/server/internal/models"
	"micup.live/server/internal/push"
)

type recordingPushSender struct {
	mu      sync.Mutex
	pubKey  string
	sent    []recordedPush
	sendErr error
}

type recordedPush struct {
	Sub     push.Subscription
	Payload push.Payload
}

func (r *recordingPushSender) PublicKey() string { return r.pubKey }

func (r *recordingPushSender) Send(_ context.Context, sub push.Subscription, payload push.Payload) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sendErr != nil {
		return r.sendErr
	}
	r.sent = append(r.sent, recordedPush{Sub: sub, Payload: payload})
	return nil
}

func (r *recordingPushSender) snapshot() []recordedPush {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]recordedPush, len(r.sent))
	copy(out, r.sent)
	return out
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	return b
}

func sampleBrowserSub(t *testing.T, suffix string) map[string]any {
	t.Helper()
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate p256 key: %v", err)
	}
	auth := make([]byte, 16)
	_, _ = io.ReadFull(rand.Reader, auth)
	return map[string]any{
		"endpoint": "https://fcm.googleapis.com/fcm/send/" + suffix,
		"keys": map[string]string{
			"p256dh": base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()),
			"auth":   base64.RawURLEncoding.EncodeToString(auth),
		},
	}
}

func TestRouterPushAlerts_SubscriptionLifecycleAndStageTriggers_Postgres(t *testing.T) {
	ctx, pgStore := openIsolatedContractPostgresStore(t)
	const secret = "test-signing-secret-with-at-least-32-bytes"
	sender := &recordingPushSender{pubKey: "BTestVapidPublicKeyForContractSuite"}

	host := &models.User{ID: "usr_push_host", Email: "push-host@micup.live", DisplayName: "Push Host", IsHost: true, AuthEpoch: "ep_push"}
	if err := pgStore.CreateUser(ctx, host); err != nil {
		t.Fatalf("create user: %v", err)
	}
	hostAuth := map[string]string{"Authorization": "Bearer " + makeHostSessionToken(host.ID, host.AuthEpoch, []byte(secret))}

	sb := &models.Songbook{ID: "sb_push", PublicID: "pub_sb_push", OwnerID: host.ID, Name: "Push Book", IsPublic: true}
	if err := pgStore.CreateSongbook(ctx, sb); err != nil {
		t.Fatalf("create songbook: %v", err)
	}
	now := time.Now().UTC()
	ev := &models.Event{
		ID: "evt_push", OwnerID: host.ID, SongbookID: sb.ID, Name: "Friday Show", JoinCode: "PUSH01",
		Status: models.EventStatusActive, RotationMode: models.RotationModeFCFS,
		AutoAccept: true, QueueVersion: 1, CreatedAt: now, UpdatedAt: now,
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
		PushSubs:      pgStore,
		PushSender:    sender,
	})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}

	// 1. VAPID public key discovery
	rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet, Path: "/api/v1/push/vapid-public-key",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("GET vapid-public-key = %d, want 200", rec.Code)
	}
	var keyResp struct {
		Enabled   bool   `json:"enabled"`
		PublicKey string `json:"public_key"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &keyResp); err != nil {
		t.Fatalf("decode vapid response: %v", err)
	}
	if !keyResp.Enabled || keyResp.PublicKey != sender.pubKey {
		t.Fatalf("unexpected vapid response: %+v", keyResp)
	}

	// 2. Two singers submit requests
	submitReq := func(singer, title string) (string, string) {
		r := executeContractRequest(t, router, contractRequestSpec{
			Method: http.MethodPost, Path: "/api/v1/events/" + ev.ID + "/requests",
			Body: mustJSON(t, map[string]any{"singer_name": singer, "song_title": title, "song_artist": "Artist"}),
		})
		if r.Code != http.StatusCreated {
			t.Fatalf("submit %s = %d: %s", singer, r.Code, r.Body.String())
		}
		var body struct {
			ID          string `json:"id"`
			CancelToken string `json:"cancel_token"`
		}
		if err := json.Unmarshal(r.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode submit response: %v", err)
		}
		return body.ID, body.CancelToken
	}
	req1ID, req1Cancel := submitReq("Alice", "Dreams")
	req2ID, req2Cancel := submitReq("Bob", "Africa")

	// 3. Denied cases: missing token -> 401, cross-request token -> 401, SSRF endpoint -> 400
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPut, Path: "/api/v1/events/" + ev.ID + "/requests/" + req1ID + "/push-subscription",
		Body: mustJSON(t, sampleBrowserSub(t, "a")),
	}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing cancel token = %d, want 401", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPut, Path: "/api/v1/events/" + ev.ID + "/requests/" + req1ID + "/push-subscription",
		Headers: map[string]string{"X-Cancel-Token": req2Cancel},
		Body:    mustJSON(t, sampleBrowserSub(t, "a")),
	}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("cross-request cancel token = %d, want 401", rec.Code)
	}
	badSub := sampleBrowserSub(t, "bad")
	badSub["endpoint"] = "http://127.0.0.1/ssrf"
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPut, Path: "/api/v1/events/" + ev.ID + "/requests/" + req1ID + "/push-subscription",
		Headers: map[string]string{"X-Cancel-Token": req1Cancel},
		Body:    mustJSON(t, badSub),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("SSRF endpoint = %d, want 400", rec.Code)
	}

	// 4. Register valid push subscriptions for both singers
	for _, tc := range []struct{ id, token, suffix string }{
		{req1ID, req1Cancel, "alice"},
		{req2ID, req2Cancel, "bob"},
	} {
		rec := executeContractRequest(t, router, contractRequestSpec{
			Method: http.MethodPut, Path: "/api/v1/events/" + ev.ID + "/requests/" + tc.id + "/push-subscription",
			Headers: map[string]string{"X-Cancel-Token": tc.token},
			Body:    mustJSON(t, sampleBrowserSub(t, tc.suffix)),
		})
		if rec.Code != http.StatusNoContent {
			t.Fatalf("PUT push-subscription (%s) = %d: %s", tc.suffix, rec.Code, rec.Body.String())
		}
	}

	// 5. Host calls Alice to stage (up_next) -> Alice gets "You're on stage", Bob gets "You're on deck"
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + ev.ID + "/requests/" + req1ID,
		Headers: hostAuth,
		Body:    mustJSON(t, map[string]any{"status": "up_next"}),
	}); rec.Code != http.StatusOK {
		t.Fatalf("PATCH up_next = %d: %s", rec.Code, rec.Body.String())
	}
	sent := sender.snapshot()
	if len(sent) != 2 {
		t.Fatalf("expected 2 push notifications (up_next + on_deck), got %d: %+v", len(sent), sent)
	}
	if sent[0].Payload.RequestID != req1ID || sent[0].Payload.Tag != "micup-upnext-"+req1ID {
		t.Fatalf("unexpected first push: %+v", sent[0].Payload)
	}
	if sent[1].Payload.RequestID != req2ID || sent[1].Payload.Tag != "micup-ondeck-"+req2ID {
		t.Fatalf("unexpected second push: %+v", sent[1].Payload)
	}

	// 6. Re-patching Alice's notes does NOT send duplicate pushes
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + ev.ID + "/requests/" + req1ID,
		Headers: hostAuth,
		Body:    mustJSON(t, map[string]any{"notes": "mic 2"}),
	}); rec.Code != http.StatusOK {
		t.Fatalf("PATCH notes = %d", rec.Code)
	}
	if len(sender.snapshot()) != 2 {
		t.Fatalf("expected idempotent push count 2, got %d", len(sender.snapshot()))
	}

	// 7. Complete Alice -> subscribing to a terminal request returns 409
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + ev.ID + "/requests/" + req1ID,
		Headers: hostAuth,
		Body:    mustJSON(t, map[string]any{"status": "completed"}),
	}); rec.Code != http.StatusOK {
		t.Fatalf("PATCH completed = %d", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPut, Path: "/api/v1/events/" + ev.ID + "/requests/" + req1ID + "/push-subscription",
		Headers: map[string]string{"X-Cancel-Token": req1Cancel},
		Body:    mustJSON(t, sampleBrowserSub(t, "alice-late")),
	}); rec.Code != http.StatusConflict {
		t.Fatalf("PUT push-subscription on completed request = %d, want 409", rec.Code)
	}

	// 8. Bob unsubscribes -> calling Bob to up_next sends no further push
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodDelete, Path: "/api/v1/events/" + ev.ID + "/requests/" + req2ID + "/push-subscription",
		Headers: map[string]string{"X-Cancel-Token": req2Cancel},
	}); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE push-subscription = %d", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + ev.ID + "/requests/" + req2ID,
		Headers: hostAuth,
		Body:    mustJSON(t, map[string]any{"status": "up_next"}),
	}); rec.Code != http.StatusOK {
		t.Fatalf("PATCH Bob up_next = %d", rec.Code)
	}
	if len(sender.snapshot()) != 2 {
		t.Fatalf("expected no push after Bob unsubscribed, got %d", len(sender.snapshot()))
	}
}
