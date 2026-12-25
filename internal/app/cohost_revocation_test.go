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

func TestRouterCohostRevocation_EndsShowsBlocksMutationsAndLetsOwnerManage_H4_Postgres(t *testing.T) {
	ctx, pgStore := openIsolatedContractPostgresStore(t)
	const secret = "test-signing-secret-with-at-least-32-bytes"

	owner := &models.User{ID: "usr_h4_owner", Email: "owner-h4@micup.live", DisplayName: "Owner", IsHost: true, EmailVerified: true, AuthEpoch: "ep_own"}
	cohost := &models.User{ID: "usr_h4_cohost", Email: "cohost-h4@micup.live", DisplayName: "Cohost", IsHost: true, EmailVerified: true, AuthEpoch: "ep_co"}
	for _, u := range []*models.User{owner, cohost} {
		if err := pgStore.CreateUser(ctx, u); err != nil {
			t.Fatalf("create user %s: %v", u.ID, err)
		}
	}
	ownerAuth := map[string]string{"Authorization": "Bearer " + makeHostSessionToken(owner.ID, owner.AuthEpoch, []byte(secret))}
	cohostAuth := map[string]string{"Authorization": "Bearer " + makeHostSessionToken(cohost.ID, cohost.AuthEpoch, []byte(secret))}

	sb := &models.Songbook{ID: "sb_h4", PublicID: "pub_sb_h4", OwnerID: owner.ID, Name: "Owner Book", IsPublic: false}
	if err := pgStore.CreateSongbook(ctx, sb); err != nil {
		t.Fatalf("create songbook: %v", err)
	}
	// Grant cohost hosting rights via invitation acceptance.
	now := time.Now().UTC()
	invTokenHash := "h4-invite-hash"
	if err := pgStore.CreateSongbookInvitation(ctx, &models.SongbookInvitation{
		ID:             "inv_h4",
		SongbookID:     sb.ID,
		RecipientEmail: cohost.Email,
		CanEditCatalog: false,
		CanHostShows:   true,
		TokenHash:      invTokenHash,
		Status:         models.InvitationStatusPending,
		OwnerID:        owner.ID,
		CreatedAt:      now,
		UpdatedAt:      now,
		ExpiresAt:      now.Add(24 * time.Hour),
	}, nil); err != nil {
		t.Fatalf("create invitation: %v", err)
	}
	if _, _, err := pgStore.AcceptSongbookInvitation(ctx, invTokenHash, cohost.ID, cohost.Email, now); err != nil {
		t.Fatalf("accept invitation: %v", err)
	}

	evActive := &models.Event{
		ID: "evt_h4_active", OwnerID: cohost.ID, SongbookID: sb.ID, Name: "Cohost Live", JoinCode: "H4ACT1",
		OpenKJKey: "evt_h4_active:secret1", KioskPIN: "4321", Status: models.EventStatusActive,
		RotationMode: models.RotationModeFCFS, AutoAccept: true, QueueVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	evPaused := &models.Event{
		ID: "evt_h4_paused", OwnerID: cohost.ID, SongbookID: sb.ID, Name: "Cohost Paused", JoinCode: "H4PAU1",
		OpenKJKey: "evt_h4_paused:secret2", KioskPIN: "5678", Status: models.EventStatusPaused,
		RotationMode: models.RotationModeFCFS, AutoAccept: true, QueueVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	for _, ev := range []*models.Event{evActive, evPaused} {
		if err := pgStore.CreateEvent(ctx, ev); err != nil {
			t.Fatalf("create event %s: %v", ev.ID, err)
		}
	}
	req1 := &models.SongRequest{
		ID: "req_h4_1", EventID: evActive.ID, SongbookID: sb.ID, SingerName: "Sam", SongTitle: "Song",
		Status: models.StatusAccepted, Rank: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := pgStore.CreateRequest(ctx, req1); err != nil {
		t.Fatalf("create request: %v", err)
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
		SongbookAccess: pgStore,
		Requests:       pgStore,
	})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}

	// 1. Songbook owner can list shows on their book with collaborator secrets redacted; cohost cannot.
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet, Path: "/api/v1/songbooks/" + sb.ID + "/events", Headers: cohostAuth,
	}); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Fatalf("cohost list songbook events = %d, want 403/404", rec.Code)
	}
	listRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet, Path: "/api/v1/songbooks/" + sb.ID + "/events", Headers: ownerAuth,
	})
	if listRec.Code != http.StatusOK {
		t.Fatalf("owner list songbook events = %d: %s", listRec.Code, listRec.Body.String())
	}
	var listResp struct {
		Events []models.Event `json:"events"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil || len(listResp.Events) != 2 {
		t.Fatalf("expected 2 events on owner book, got %+v err=%v", listResp, err)
	}
	for _, ev := range listResp.Events {
		if ev.OpenKJKey != "" || ev.KioskPIN != "" {
			t.Fatalf("collaborator secret leaked to songbook owner: %+v", ev)
		}
	}

	// 2. Owner can directly end a collaborator's show on their book.
	if endRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/songbooks/" + sb.ID + "/events/" + evPaused.ID + "/end", Headers: ownerAuth,
	}); endRec.Code != http.StatusOK {
		t.Fatalf("owner end collaborator show = %d: %s", endRec.Code, endRec.Body.String())
	}
	afterEnd, _ := pgStore.GetEvent(ctx, evPaused.ID)
	if afterEnd.Status != models.EventStatusEnded {
		t.Fatalf("expected evPaused ended by owner, got %s", afterEnd.Status)
	}

	// 3. Owner revokes cohost grant -> active show is ended in the same transaction.
	if delRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodDelete, Path: "/api/v1/songbooks/" + sb.ID + "/members/" + cohost.ID, Headers: ownerAuth,
	}); delRec.Code != http.StatusNoContent {
		t.Fatalf("remove member = %d: %s", delRec.Code, delRec.Body.String())
	}
	afterRevoke, _ := pgStore.GetEvent(ctx, evActive.ID)
	if afterRevoke.Status != models.EventStatusEnded || afterRevoke.TTL == 0 {
		t.Fatalf("expected cohost active show ended with expires_at set on revocation, got status=%s ttl=%d", afterRevoke.Status, afterRevoke.TTL)
	}

	// 4. Revoked cohost's resume, PATCH event active, PATCH request, reorder, defer, delete, and OpenKJ all fail.
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + evActive.ID + "/resume", Headers: cohostAuth,
	}); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Fatalf("revoked cohost resume = %d, want 403/404", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + evActive.ID, Headers: cohostAuth,
		Body: mustJSON(t, map[string]any{"status": "active"}),
	}); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Fatalf("revoked cohost PATCH active = %d, want 403/404", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/events/" + evActive.ID + "/requests/" + req1.ID, Headers: cohostAuth,
		Body: mustJSON(t, map[string]any{"status": "up_next"}),
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("revoked cohost PATCH request = %d, want 403", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + evActive.ID + "/requests/reorder", Headers: cohostAuth,
		Body: mustJSON(t, map[string]any{"order": []string{req1.ID}}),
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("revoked cohost reorder = %d, want 403", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/events/" + evActive.ID + "/requests/" + req1.ID + "/defer", Headers: cohostAuth,
		Body: mustJSON(t, map[string]any{}),
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("revoked cohost defer = %d, want 403", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodDelete, Path: "/api/v1/events/" + evActive.ID + "/requests/" + req1.ID, Headers: cohostAuth,
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("revoked cohost DELETE request = %d, want 403", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/openkj?action=getrequests&key=" + evActive.OpenKJKey,
	}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked cohost OpenKJ = %d, want 401", rec.Code)
	}
}
