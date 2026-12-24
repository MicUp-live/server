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

func TestRouterPlaybackStamping_PersistsDiscAndBrandOnCompletion_Postgres(t *testing.T) {
	ctx, pgStore := openIsolatedContractPostgresStore(t)
	const secret = "test-signing-secret-with-at-least-32-bytes"

	host := &models.User{ID: "usr_stamp_host", Email: "stamp@micup.live", DisplayName: "Stamp Host", IsHost: true, AuthEpoch: "ep_stamp"}
	if err := pgStore.CreateUser(ctx, host); err != nil {
		t.Fatalf("create user: %v", err)
	}
	hostAuth := map[string]string{"Authorization": "Bearer " + makeHostSessionToken(host.ID, host.AuthEpoch, []byte(secret))}

	sb := &models.Songbook{ID: "sb_stamp", PublicID: "pub_sb_stamp", OwnerID: host.ID, Name: "Stamp Book", IsPublic: true}
	if err := pgStore.CreateSongbook(ctx, sb); err != nil {
		t.Fatalf("create songbook: %v", err)
	}
	now := time.Now().UTC()
	ev := &models.Event{
		ID: "evt_stamp", OwnerID: host.ID, SongbookID: sb.ID, Name: "Stamp Show", JoinCode: "STMP01",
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
	})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}

	subRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost,
		Path:   "/api/v1/events/" + ev.ID + "/requests",
		Body:   mustJSON(t, map[string]any{"singer_name": "Dana", "song_title": "Don't Stop Believin'", "song_artist": "Journey", "song_id": "trk_sc8101"}),
	})
	if subRec.Code != http.StatusCreated {
		t.Fatalf("submit = %d: %s", subRec.Code, subRec.Body.String())
	}
	var created models.SongRequest
	if err := json.Unmarshal(subRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created: %v", err)
	}

	// Host stamps disc/brand while up_next -> public queue must NOT expose played_disc or played_brand.
	upNextRec := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPatch,
		Path:    "/api/v1/events/" + ev.ID + "/requests/" + created.ID,
		Headers: hostAuth,
		Body: mustJSON(t, map[string]any{
			"status":       "up_next",
			"played_disc":  "SC8101-02",
			"played_brand": "Sound Choice",
		}),
	})
	if upNextRec.Code != http.StatusOK {
		t.Fatalf("patch up_next = %d: %s", upNextRec.Code, upNextRec.Body.String())
	}
	pubRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet,
		Path:   "/api/v1/events/" + ev.ID + "/queue",
	})
	if pubRec.Code != http.StatusOK {
		t.Fatalf("public queue = %d", pubRec.Code)
	}
	pubBody := pubRec.Body.String()
	if strings.Contains(pubBody, "played_disc") || strings.Contains(pubBody, "played_brand") || strings.Contains(pubBody, "SC8101-02") {
		t.Fatalf("public queue leaked host playback stamp: %s", pubBody)
	}

	// Host completes request with stamped played_disc and played_brand.
	patchRec := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPatch,
		Path:    "/api/v1/events/" + ev.ID + "/requests/" + created.ID,
		Headers: hostAuth,
		Body: mustJSON(t, map[string]any{
			"status":       "completed",
			"song_id":      "trk_sf042",
			"played_disc":  "  SF042-05  ",
			"played_brand": "  Sunfly  ",
		}),
	})
	if patchRec.Code != http.StatusOK {
		t.Fatalf("patch completed = %d: %s", patchRec.Code, patchRec.Body.String())
	}
	var updated models.SongRequest
	if err := json.Unmarshal(patchRec.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode updated: %v", err)
	}
	if updated.PlayedDisc != "SF042-05" || updated.PlayedBrand != "Sunfly" || updated.SongID != "trk_sf042" {
		t.Fatalf("unexpected stamped fields: %+v", updated)
	}

	// Verify stamped fields survive reload via host GET /requests.
	listRec := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodGet,
		Path:    "/api/v1/events/" + ev.ID + "/requests",
		Headers: hostAuth,
	})
	if listRec.Code != http.StatusOK {
		t.Fatalf("list requests = %d", listRec.Code)
	}
	var listResp struct {
		Requests []models.SongRequest `json:"requests"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listResp.Requests) != 1 || listResp.Requests[0].PlayedDisc != "SF042-05" || listResp.Requests[0].PlayedBrand != "Sunfly" {
		t.Fatalf("persisted stamped fields missing on reload: %+v", listResp.Requests)
	}
}
