package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"

	"micup.live/server/internal/config"
	"micup.live/server/internal/handlers"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
	pgstore "micup.live/server/internal/store/postgres"
)

func TestRouterOpenKJRotationPayloadsAndScoping_Postgres(t *testing.T) {
	h := setupCrossAdapterTestPostgres(t)

	// 1. Rotate OpenKJ key: old key immediately returns 401, new key succeeds.
	origKey := h.openkjKeyA
	rotRec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/events/" + h.eventA.ID + "/openkj-key/rotate",
		Headers: map[string]string{"Authorization": "Bearer " + h.sessionTokenA},
	})
	if rotRec.Code != http.StatusOK {
		t.Fatalf("rotate OpenKJ key = %d: %s", rotRec.Code, rotRec.Body.String())
	}
	var rotBody struct {
		OpenKJKey string `json:"openkj_key"`
	}
	if err := json.Unmarshal(rotRec.Body.Bytes(), &rotBody); err != nil || rotBody.OpenKJKey == "" || rotBody.OpenKJKey == origKey {
		t.Fatalf("unexpected rotated OpenKJ key: %+v err=%v", rotBody, err)
	}
	newKey := rotBody.OpenKJKey

	if rec := executeContractRequest(t, h.router, contractRequestSpec{
		Method: http.MethodGet,
		Path:   "/api/v1/openkj?action=getvenues&key=" + origKey,
	}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("old OpenKJ key status = %d; want 401", rec.Code)
	}
	venuesRec := executeContractRequest(t, h.router, contractRequestSpec{
		Method: http.MethodGet,
		Path:   "/api/v1/openkj?action=getvenues&key=" + newKey,
	})
	if venuesRec.Code != http.StatusOK {
		t.Fatalf("new OpenKJ key status = %d: %s", venuesRec.Code, venuesRec.Body.String())
	}
	var venuesResp struct {
		Command string `json:"command"`
		Error   bool   `json:"error"`
		Venues  []struct {
			Name      string `json:"name"`
			Accepting bool   `json:"accepting"`
		} `json:"venues"`
	}
	if err := json.Unmarshal(venuesRec.Body.Bytes(), &venuesResp); err != nil ||
		venuesResp.Command != "getVenues" || venuesResp.Error || len(venuesResp.Venues) != 1 ||
		venuesResp.Venues[0].Name != h.eventA.VenueName || !venuesResp.Venues[0].Accepting {
		t.Fatalf("unexpected getVenues envelope: %+v err=%v", venuesResp, err)
	}

	alertRec := executeContractRequest(t, h.router, contractRequestSpec{
		Method: http.MethodGet,
		Path:   "/api/v1/openkj/api.php?action=getAlert&key=" + newKey,
	})
	if alertRec.Code != http.StatusOK {
		t.Fatalf("getAlert status = %d: %s", alertRec.Code, alertRec.Body.String())
	}
	var alertResp struct {
		Command string `json:"command"`
		Error   bool   `json:"error"`
		Alert   bool   `json:"alert"`
	}
	if err := json.Unmarshal(alertRec.Body.Bytes(), &alertResp); err != nil ||
		alertResp.Command != "getAlert" || alertResp.Error || alertResp.Alert {
		t.Fatalf("unexpected getAlert envelope: %+v err=%v", alertResp, err)
	}

	entitledRec := executeContractRequest(t, h.router, contractRequestSpec{
		Method: http.MethodGet,
		Path:   "/api/v1/openkj/api.php?action=getEntitledSystemCount&key=" + newKey,
	})
	if entitledRec.Code != http.StatusOK {
		t.Fatalf("getEntitledSystemCount status = %d: %s", entitledRec.Code, entitledRec.Body.String())
	}
	var entitledResp struct {
		Command string `json:"command"`
		Error   bool   `json:"error"`
		Count   int    `json:"count"`
	}
	if err := json.Unmarshal(entitledRec.Body.Bytes(), &entitledResp); err != nil ||
		entitledResp.Command != "getEntitledSystemCount" || entitledResp.Error || entitledResp.Count != 1 {
		t.Fatalf("unexpected getEntitledSystemCount envelope: %+v err=%v", entitledResp, err)
	}

	// 2. Seed request in Event B and verify cross-event numeric deleteRequest returns 404 without mutating Event B.
	reqB := &models.SongRequest{
		ID:         "req_openkj_cross_b",
		EventID:    h.eventB.ID,
		SingerName: "Bob",
		SongTitle:  "Song B",
		Status:     models.StatusPending,
	}
	if err := h.pgStore.CreateRequest(h.ctx, reqB); err != nil {
		t.Fatalf("seed reqB: %v", err)
	}
	listB := executeContractRequest(t, h.router, contractRequestSpec{
		Method: http.MethodGet,
		Path:   "/api/v1/openkj/api.php?action=getRequests&key=" + h.openkjKeyB,
	})
	if listB.Code != http.StatusOK {
		t.Fatalf("getRequests B = %d: %s", listB.Code, listB.Body.String())
	}
	var listBResp struct {
		Requests []struct {
			RequestID int64 `json:"request_id"`
		} `json:"requests"`
	}
	if err := json.Unmarshal(listB.Body.Bytes(), &listBResp); err != nil || len(listBResp.Requests) != 1 {
		t.Fatalf("decode Event B requests: %+v err=%v", listBResp, err)
	}
	crossNumID := listBResp.Requests[0].RequestID

	crossDel := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/openkj/api.php",
		Headers: map[string]string{"Content-Type": "application/json"},
		Body:    json.RawMessage(fmt.Sprintf(`{"command":"deleteRequest","api_key":%q,"request_id":%d}`, newKey, crossNumID)),
	})
	if crossDel.Code != http.StatusNotFound {
		t.Fatalf("cross-event numeric deleteRequest = %d; want 404", crossDel.Code)
	}
	storedB, err := h.pgStore.GetRequest(h.ctx, reqB.ID)
	if err != nil || storedB.Status != models.StatusPending {
		t.Fatalf("Event B request mutated by Event A numeric delete: %+v err=%v", storedB, err)
	}

	// 3. Seed Event A request and verify OpenKJ v2 JSON POST commands + form-urlencoded + no-Content-Type POST.
	reqA := &models.SongRequest{
		ID:         "req_openkj_body_a",
		EventID:    h.eventA.ID,
		SingerName: "Alex",
		SongTitle:  "Dreams",
		Status:     models.StatusAccepted,
	}
	if err := h.pgStore.CreateRequest(h.ctx, reqA); err != nil {
		t.Fatalf("seed reqA: %v", err)
	}

	for _, tc := range []struct {
		name string
		body string
	}{
		{"getVenues", fmt.Sprintf(`{"command":"getVenues","api_key":%q}`, newKey)},
		{"get_requests_snake", fmt.Sprintf(`{"command":"get_requests","api_key":%q}`, newKey)},
		{"getSerial", fmt.Sprintf(`{"command":"getSerial","api_key":%q}`, newKey)},
		{"getRequests", fmt.Sprintf(`{"command":"getRequests","api_key":%q}`, newKey)},
		{"addSongs", fmt.Sprintf(`{"command":"addSongs","api_key":%q,"songs":[{"artist":"Old Band","title":"Old Track","disc":"OLD-1"}]}`, newKey)},
		{"setAccepting_bool", fmt.Sprintf(`{"command":"setAccepting","api_key":%q,"accepting":false}`, newKey)},
		{"setAccepting_num", fmt.Sprintf(`{"command":"setAccepting","api_key":%q,"accepting":1,"venue_id":42}`, newKey)},
		{"setAccepting_str", fmt.Sprintf(`{"command":"set_accepting","api_key":%q,"accepting":"0"}`, newKey)},
		{"deleteRequest", fmt.Sprintf(`{"command":"deleteRequest","api_key":%q,"request_id":%q}`, newKey, reqA.ID)},
		{"clearRequests", fmt.Sprintf(`{"command":"clearRequests","api_key":%q}`, newKey)},
		{"clearDatabase", fmt.Sprintf(`{"command":"clearDatabase","api_key":%q}`, newKey)},
	} {
		rec := executeContractRequest(t, h.router, contractRequestSpec{
			Method:  http.MethodPost,
			Path:    "/api/v1/openkj",
			Headers: map[string]string{"Content-Type": "application/json"},
			Body:    json.RawMessage(tc.body),
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("json %s status = %d: %s", tc.name, rec.Code, rec.Body.String())
		}
	}

	// clearDatabase followed by addSongs retains only the post-clear catalog.
	postAdd := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/openkj/api.php?action=addSongs&key=" + newKey,
		Headers: map[string]string{"Content-Type": "application/json"},
		Body:    json.RawMessage(`[{"artist":"New Band","title":"New Track","disc":"NEW-1"}]`),
	})
	if postAdd.Code != http.StatusOK {
		t.Fatalf("post-clear addSongs = %d: %s", postAdd.Code, postAdd.Body.String())
	}
	changes, err := h.pgStore.ListCatalogChanges(h.ctx, h.songbookA.ID)
	if err != nil {
		t.Fatalf("ListCatalogChanges: %v", err)
	}
	effective := models.ApplyCatalogChanges(nil, changes)
	if len(effective) != 1 {
		t.Fatalf("expected 1 post-clear song, got %d (%+v)", len(effective), effective)
	}
	for _, s := range effective {
		if s.Title != "New Track" {
			t.Fatalf("expected New Track after clearDatabase+addSongs, got %q", s.Title)
		}
	}

	// Form-urlencoded POST and POST without Content-Type header.
	formRec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/openkj",
		Headers: map[string]string{"Content-Type": "application/x-www-form-urlencoded"},
		Body:    json.RawMessage("action=setAccepting&key=" + newKey + "&accepting=1"),
	})
	if formRec.Code != http.StatusOK {
		t.Fatalf("form setAccepting = %d: %s", formRec.Code, formRec.Body.String())
	}
	ev, _ := h.pgStore.GetEvent(h.ctx, h.eventA.ID)
	if ev.Status != models.EventStatusActive {
		t.Fatalf("expected active after form setAccepting=1, got %s", ev.Status)
	}

	noCTRec := executeContractRequest(t, h.router, contractRequestSpec{
		Method: http.MethodPost,
		Path:   "/api/v1/openkj",
		Body:   json.RawMessage("action=setAccepting&key=" + newKey + "&accepting=0"),
	})
	if noCTRec.Code != http.StatusOK {
		t.Fatalf("no-CT form setAccepting = %d: %s", noCTRec.Code, noCTRec.Body.String())
	}
	ev, _ = h.pgStore.GetEvent(h.ctx, h.eventA.ID)
	if ev.Status != models.EventStatusPaused {
		t.Fatalf("expected paused after no-CT setAccepting=0, got %s", ev.Status)
	}
}

type openkjFaultStore struct {
	*pgstore.Store
	getReqErr     error
	listReqErr    error
	updateReqErr  error
	putCatalogErr error
}

func (f *openkjFaultStore) GetRequest(ctx context.Context, id string) (*models.SongRequest, error) {
	if f.getReqErr != nil {
		return nil, f.getReqErr
	}
	return f.Store.GetRequest(ctx, id)
}

func (f *openkjFaultStore) ListRequestsByEvent(ctx context.Context, eventID string) ([]*models.SongRequest, error) {
	if f.listReqErr != nil {
		return nil, f.listReqErr
	}
	return f.Store.ListRequestsByEvent(ctx, eventID)
}

func (f *openkjFaultStore) UpdateRequest(ctx context.Context, req *models.SongRequest) error {
	if f.updateReqErr != nil {
		return f.updateReqErr
	}
	return f.Store.UpdateRequest(ctx, req)
}

func (f *openkjFaultStore) ClearActiveRequests(ctx context.Context, eventID string) (int64, error) {
	if f.updateReqErr != nil {
		return 0, f.updateReqErr
	}
	return f.Store.ClearActiveRequests(ctx, eventID)
}

func (f *openkjFaultStore) PutCatalogChange(ctx context.Context, ch *models.CatalogChange) error {
	if f.putCatalogErr != nil {
		return f.putCatalogErr
	}
	return f.Store.PutCatalogChange(ctx, ch)
}

func TestRouterOpenKJErrorMapping_Postgres(t *testing.T) {
	h := setupCrossAdapterTestPostgres(t)

	req := &models.SongRequest{
		ID:         "req_openkj_fault_1",
		EventID:    h.eventA.ID,
		SingerName: "Alice",
		SongTitle:  "Song",
		Status:     models.StatusAccepted,
	}
	if err := h.pgStore.CreateRequest(h.ctx, req); err != nil {
		t.Fatalf("seed req: %v", err)
	}

	fault := &openkjFaultStore{Store: h.pgStore}
	router, err := NewRouter(config.Config{
		Environment:           config.Development,
		AuthSecret:            crossAdapterSigningSecret,
		DeveloperKeyScopeMode: handlers.DeveloperKeyScopeEnforce,
	}, Dependencies{
		Auth:           fault,
		DeveloperKeys:  fault,
		Events:         fault,
		Songbooks:      fault,
		CatalogChanges: fault,
		Requests:       fault,
	})
	if err != nil {
		t.Fatalf("create fault router: %v", err)
	}

	// 1. clearRequests write failure returns 500 and preserves request status & queue_version.
	beforeEv, _ := h.pgStore.GetEvent(h.ctx, h.eventA.ID)
	fault.updateReqErr = fmt.Errorf("injected write failure")
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost,
		Path:   "/api/v1/openkj/api.php?action=clearrequests&key=" + h.openkjKeyA,
	}); rec.Code != http.StatusInternalServerError {
		t.Fatalf("clearrequests write failure = %d; want 500", rec.Code)
	}
	fault.updateReqErr = nil
	storedReq, _ := h.pgStore.GetRequest(h.ctx, req.ID)
	afterEv, _ := h.pgStore.GetEvent(h.ctx, h.eventA.ID)
	if storedReq.Status != models.StatusAccepted || afterEv.QueueVersion != beforeEv.QueueVersion {
		t.Fatalf("clearrequests failure mutated state: req=%s ver=%d->%d", storedReq.Status, beforeEv.QueueVersion, afterEv.QueueVersion)
	}

	// 2. Storage errors in deleteRequest (GetRequest or ListRequestsByEvent fallback) return 500, never 404.
	fault.getReqErr = fmt.Errorf("postgres read error")
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost,
		Path:   "/api/v1/openkj/api.php?action=deleteRequest&key=" + h.openkjKeyA + "&id=12345",
	}); rec.Code != http.StatusInternalServerError {
		t.Fatalf("deleteRequest GetRequest error = %d; want 500", rec.Code)
	}

	fault.getReqErr = fmt.Errorf("missing: %w", os.ErrNotExist)
	fault.listReqErr = fmt.Errorf("postgres list error")
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost,
		Path:   "/api/v1/openkj/api.php?action=deleteRequest&key=" + h.openkjKeyA + "&id=12345",
	}); rec.Code != http.StatusInternalServerError {
		t.Fatalf("deleteRequest ListRequestsByEvent error = %d; want 500", rec.Code)
	}
	fault.getReqErr = nil
	fault.listReqErr = nil

	// 3. clearDatabase and addSongs map ErrSongbookDeleting -> 409 and ErrPermissionDenied -> 403.
	for _, tc := range []struct {
		name       string
		err        error
		wantStatus int
	}{
		{"deleting songbook", store.ErrSongbookDeleting, http.StatusConflict},
		{"permission denied", store.ErrPermissionDenied, http.StatusForbidden},
	} {
		fault.putCatalogErr = tc.err
		if rec := executeContractRequest(t, router, contractRequestSpec{
			Method: http.MethodPost,
			Path:   "/api/v1/openkj/api.php?action=clearDatabase&key=" + h.openkjKeyA,
		}); rec.Code != tc.wantStatus {
			t.Fatalf("clearDatabase %s = %d; want %d", tc.name, rec.Code, tc.wantStatus)
		}
		if rec := executeContractRequest(t, router, contractRequestSpec{
			Method: http.MethodPost,
			Path:   "/api/v1/openkj/api.php?action=addSongs&key=" + h.openkjKeyA,
			Body:   json.RawMessage(`[{"artist":"Queen","title":"Radio Ga Ga"}]`),
		}); rec.Code != tc.wantStatus {
			t.Fatalf("addSongs %s = %d; want %d", tc.name, rec.Code, tc.wantStatus)
		}
	}
}
