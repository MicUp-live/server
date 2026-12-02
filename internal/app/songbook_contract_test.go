package app

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"micup.live/server/internal/config"
	"micup.live/server/internal/handlers"
	"micup.live/server/internal/importjob"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

type stubImportQueue struct {
	jobs []importjob.Job
}

func (q *stubImportQueue) Enqueue(_ context.Context, job importjob.Job) error {
	q.jobs = append(q.jobs, job)
	return nil
}

type stubManifestWriter struct {
	putKeys map[string][]byte
}

func (w *stubManifestWriter) Put(_ context.Context, key string, data []byte) error {
	if w.putKeys == nil {
		w.putKeys = make(map[string][]byte)
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	w.putKeys[key] = cp
	return nil
}

func (w *stubManifestWriter) Presign(_ context.Context, key string, _ int64) (string, error) {
	return "https://uploads.example.test/" + key, nil
}

func (w *stubManifestWriter) DeleteKey(_ context.Context, _ string) error    { return nil }
func (w *stubManifestWriter) DeletePrefix(_ context.Context, _ string) error { return nil }

func TestRouterSongbookAndSongCRUD_Postgres(t *testing.T) {
	h := setupCrossAdapterTestPostgres(t)
	authA := map[string]string{"Authorization": "Bearer " + h.sessionTokenA}
	authB := map[string]string{"Authorization": "Bearer " + h.sessionTokenB}

	// 1. Slug validation & normalization, invalid JSON, list, and get songbook isolation.
	if rec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/songbooks",
		Headers: authA,
		Body:    json.RawMessage(`{invalid-json`),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid JSON songbook create = %d; want 400", rec.Code)
	}

	createdRec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/songbooks",
		Headers: authA,
		Body:    json.RawMessage(`{"name":"Dave's Karaoke","slug":"DAVEMIC"}`),
	})
	if createdRec.Code != http.StatusCreated {
		t.Fatalf("create songbook status = %d: %s", createdRec.Code, createdRec.Body.String())
	}
	var sb models.Songbook
	if err := json.Unmarshal(createdRec.Body.Bytes(), &sb); err != nil {
		t.Fatalf("decode songbook: %v", err)
	}
	if sb.Slug != "davemic" {
		t.Fatalf("expected normalized slug 'davemic', got %q", sb.Slug)
	}

	listRec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodGet,
		Path:    "/api/v1/songbooks",
		Headers: authA,
	})
	if listRec.Code != http.StatusOK {
		t.Fatalf("list songbooks = %d: %s", listRec.Code, listRec.Body.String())
	}
	var listResp struct {
		Songbooks []models.Songbook `json:"songbooks"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode songbooks list: %v", err)
	}
	var listedIDs []string
	for _, item := range listResp.Songbooks {
		listedIDs = append(listedIDs, item.ID)
	}
	if !slices.Contains(listedIDs, h.songbookA.ID) || !slices.Contains(listedIDs, sb.ID) || slices.Contains(listedIDs, h.songbookB.ID) {
		t.Fatalf("unexpected songbook list IDs: %v", listedIDs)
	}

	getRec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodGet,
		Path:    "/api/v1/songbooks/" + sb.ID,
		Headers: authA,
	})
	if getRec.Code != http.StatusOK {
		t.Fatalf("get own songbook = %d: %s", getRec.Code, getRec.Body.String())
	}
	if rec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodGet,
		Path:    "/api/v1/songbooks/sb-nonexistent",
		Headers: authA,
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("get missing songbook = %d; want 404", rec.Code)
	}
	if rec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodGet,
		Path:    "/api/v1/songbooks/" + h.songbookB.ID,
		Headers: authA,
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("get other tenant songbook = %d; want 404", rec.Code)
	}

	dupSlugRec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/songbooks",
		Headers: authB,
		Body:    json.RawMessage(`{"name":"Another Book","slug":"davemic"}`),
	})
	if dupSlugRec.Code != http.StatusConflict {
		t.Fatalf("duplicate slug status = %d; want 409", dupSlugRec.Code)
	}

	for _, badSlug := range []string{"admin", "hi!"} {
		rec := executeContractRequest(t, h.router, contractRequestSpec{
			Method:  http.MethodPost,
			Path:    "/api/v1/songbooks",
			Headers: authA,
			Body:    json.RawMessage(`{"name":"Invalid Book","slug":"` + badSlug + `"}`),
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("bad slug %q status = %d; want 400", badSlug, rec.Code)
		}
	}

	// 2. Patch slug + publication-only patch, and lookup public songbook by slug.
	patchSlugRec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodPatch,
		Path:    "/api/v1/songbooks/" + sb.ID,
		Headers: authA,
		Body:    json.RawMessage(`{"slug":"new-slug","is_public":true}`),
	})
	if patchSlugRec.Code != http.StatusOK {
		t.Fatalf("patch slug status = %d: %s", patchSlugRec.Code, patchSlugRec.Body.String())
	}
	pubSB, err := h.pgStore.GetPublicSongbook(h.ctx, "NEW-SLUG")
	if err != nil || pubSB.ID != sb.ID {
		t.Fatalf("GetPublicSongbook by updated slug failed: sb=%+v err=%v", pubSB, err)
	}

	// Publication-only patch preserves name and slug.
	pubOnlyRec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodPatch,
		Path:    "/api/v1/songbooks/" + sb.ID,
		Headers: authA,
		Body:    json.RawMessage(`{"is_public":false}`),
	})
	if pubOnlyRec.Code != http.StatusOK {
		t.Fatalf("pub-only patch status = %d: %s", pubOnlyRec.Code, pubOnlyRec.Body.String())
	}
	var patchedSB models.Songbook
	if err := json.Unmarshal(pubOnlyRec.Body.Bytes(), &patchedSB); err != nil {
		t.Fatalf("decode patched songbook: %v", err)
	}
	if patchedSB.IsPublic || patchedSB.Name != "Dave's Karaoke" || patchedSB.Slug != "new-slug" {
		t.Fatalf("unexpected patched songbook: %+v", patchedSB)
	}

	// 3. Delete songbook is blocked (409) while linked to an event, and succeeds (204) on that same songbook once its event is deleted.
	linkedEvRec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/events",
		Headers: authA,
		Body:    json.RawMessage(`{"songbook_id":"` + sb.ID + `","name":"Linked Show","venue_name":"Main Room"}`),
	})
	if linkedEvRec.Code != http.StatusCreated {
		t.Fatalf("create linked event = %d: %s", linkedEvRec.Code, linkedEvRec.Body.String())
	}
	var linkedEv models.Event
	if err := json.Unmarshal(linkedEvRec.Body.Bytes(), &linkedEv); err != nil {
		t.Fatalf("decode linked event: %v", err)
	}
	if rec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodDelete,
		Path:    "/api/v1/songbooks/" + sb.ID,
		Headers: authA,
	}); rec.Code != http.StatusConflict {
		t.Fatalf("delete songbook with active event = %d; want 409", rec.Code)
	}
	if rec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodDelete,
		Path:    "/api/v1/events/" + linkedEv.ID,
		Headers: authA,
	}); rec.Code != http.StatusNoContent {
		t.Fatalf("delete linked event = %d; want 204: %s", rec.Code, rec.Body.String())
	}
	if rec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodDelete,
		Path:    "/api/v1/songbooks/" + sb.ID,
		Headers: authA,
	}); rec.Code != http.StatusNoContent {
		t.Fatalf("delete unlinked songbook after event deletion = %d; want 204: %s", rec.Code, rec.Body.String())
	}

	// 4. Song CRUD (invalid JSON, optional fields & generated defaults, search, patch preservation, overrides, batch-delete, clear).
	if rec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/songbooks/" + h.songbookA.ID + "/songs",
		Headers: authA,
		Body:    json.RawMessage(`{invalid-json`),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid JSON song create = %d; want 400", rec.Code)
	}

	createSong := func(payload string) models.Song {
		t.Helper()
		rec := executeContractRequest(t, h.router, contractRequestSpec{
			Method:  http.MethodPost,
			Path:    "/api/v1/songbooks/" + h.songbookA.ID + "/songs",
			Headers: authA,
			Body:    json.RawMessage(payload),
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("create song %s status = %d: %s", payload, rec.Code, rec.Body.String())
		}
		var song models.Song
		if err := json.Unmarshal(rec.Body.Bytes(), &song); err != nil {
			t.Fatalf("decode created song: %v", err)
		}
		return song
	}
	song1 := createSong(`{"artist":"Queen","title":"Bohemian Rhapsody","disc":"SC8100","genre":"Rock","location":"/tracks/queen.cdg","video_url":"https://video.example.test/br.mp4"}`)
	if song1.Genre != "Rock" || song1.Location != "/tracks/queen.cdg" || song1.VideoURL != "https://video.example.test/br.mp4" ||
		!song1.IsAvailable || song1.Label != "Queen — Bohemian Rhapsody" || !strings.Contains(song1.SearchText, "bohemian") {
		t.Fatalf("unexpected song1 optional/derived fields: %+v", song1)
	}
	song2 := createSong(`{"artist":"Journey","title":"Don't Stop Believin'","disc":"CB100"}`)
	song3 := createSong(`{"artist":"ABBA","title":"Dancing Queen","disc":"DK01"}`)

	searchRec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodGet,
		Path:    "/api/v1/songbooks/" + h.songbookA.ID + "/songs?q=rhapsody",
		Headers: authA,
	})
	if searchRec.Code != http.StatusOK {
		t.Fatalf("search songs status = %d: %s", searchRec.Code, searchRec.Body.String())
	}
	var found []models.Song
	if err := json.Unmarshal(searchRec.Body.Bytes(), &found); err != nil || len(found) != 1 || found[0].ID != song1.ID {
		t.Fatalf("unexpected search results: %+v err=%v", found, err)
	}

	patchSongRec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodPatch,
		Path:    "/api/v1/songbooks/" + h.songbookA.ID + "/songs/" + song1.ID,
		Headers: authA,
		Body:    json.RawMessage(`{"title":"Bohemian Rhapsody (Live)"}`),
	})
	if patchSongRec.Code != http.StatusOK {
		t.Fatalf("patch song status = %d: %s", patchSongRec.Code, patchSongRec.Body.String())
	}
	var updatedSong models.Song
	if err := json.Unmarshal(patchSongRec.Body.Bytes(), &updatedSong); err != nil {
		t.Fatalf("decode updated song: %v", err)
	}
	if updatedSong.Artist != "Queen" || updatedSong.Disc != "SC8100" || updatedSong.Title != "Bohemian Rhapsody (Live)" {
		t.Fatalf("patch did not preserve omitted fields: %+v", updatedSong)
	}

	overridesRec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodGet,
		Path:    "/api/v1/songbooks/" + h.songbookA.ID + "/catalog-overrides",
		Headers: authA,
	})
	if overridesRec.Code != http.StatusOK {
		t.Fatalf("catalog overrides status = %d: %s", overridesRec.Code, overridesRec.Body.String())
	}
	var overrides []models.CatalogChange
	if err := json.Unmarshal(overridesRec.Body.Bytes(), &overrides); err != nil || len(overrides) < 3 {
		t.Fatalf("unexpected overrides: %+v err=%v", overrides, err)
	}

	if rec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodDelete,
		Path:    "/api/v1/songbooks/" + h.songbookA.ID + "/songs/" + song1.ID,
		Headers: authA,
	}); rec.Code != http.StatusNoContent {
		t.Fatalf("delete song status = %d; want 204", rec.Code)
	}
	if rec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodDelete,
		Path:    "/api/v1/songbooks/" + h.songbookA.ID + "/songs/" + song1.ID,
		Headers: authA,
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("delete missing song status = %d; want 404", rec.Code)
	}

	batchRec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/songbooks/" + h.songbookA.ID + "/songs/batch-delete",
		Headers: authA,
		Body:    json.RawMessage(`{"song_ids":["` + song2.ID + `"]}`),
	})
	if batchRec.Code != http.StatusOK {
		t.Fatalf("batch-delete status = %d: %s", batchRec.Code, batchRec.Body.String())
	}

	clearRec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/songbooks/" + h.songbookA.ID + "/songs/clear",
		Headers: authA,
	})
	if clearRec.Code != http.StatusOK {
		t.Fatalf("clear songs status = %d: %s", clearRec.Code, clearRec.Body.String())
	}

	afterClearRec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodGet,
		Path:    "/api/v1/songbooks/" + h.songbookA.ID + "/songs",
		Headers: authA,
	})
	var afterClear []models.Song
	if err := json.Unmarshal(afterClearRec.Body.Bytes(), &afterClear); err != nil || len(afterClear) != 0 {
		t.Fatalf("expected 0 songs after clear (including %s), got %+v err=%v", song3.ID, afterClear, err)
	}

	// 5. ParseFiles HTTP route contract (patterns, underscore preference, confidence, fingerprint, location fallback, empty, invalid JSON).
	if rec := executeContractRequest(t, h.router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/songbooks/" + h.songbookA.ID + "/parse-files",
		Headers: authA,
		Body:    json.RawMessage(`{invalid-json`),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("parse-files invalid JSON = %d; want 400", rec.Code)
	}

	parseCases := []struct {
		name           string
		body           string
		wantLen        int
		wantArtist     string
		wantTitle      string
		wantDisc       string
		wantConfidence string
		wantLocation   string
		wantFP         string
	}{
		{
			name:           "artist-title with underscore fallback and location fallback",
			body:           `{"pattern":"artist-title","files":[{"name":"Queen_Bohemian_Rhapsody.mp3","size":1024,"path":""}]}`,
			wantLen:        1,
			wantArtist:     "Queen",
			wantTitle:      "Bohemian - Rhapsody",
			wantConfidence: "high",
			wantLocation:   "Queen_Bohemian_Rhapsody.mp3",
			wantFP:         "Queen_Bohemian_Rhapsody.mp3-1024",
		},
		{
			name:           "prefers spaced delimiter over underscores",
			body:           `{"pattern":"artist-title","files":[{"name":"Artist_One - Song_Two.mp3","size":256,"path":"/tmp/a.mp3"}]}`,
			wantLen:        1,
			wantArtist:     "Artist One",
			wantTitle:      "Song Two",
			wantConfidence: "high",
			wantLocation:   "/tmp/a.mp3",
			wantFP:         "Artist_One - Song_Two.mp3-256",
		},
		{
			name:           "title-artist",
			body:           `{"pattern":"title-artist","files":[{"name":"Hey Jude - The Beatles.cdg","size":512,"path":"/music/hey.cdg"}]}`,
			wantLen:        1,
			wantArtist:     "The Beatles",
			wantTitle:      "Hey Jude",
			wantConfidence: "high",
			wantLocation:   "/music/hey.cdg",
			wantFP:         "Hey Jude - The Beatles.cdg-512",
		},
		{
			name:           "disc-artist-title",
			body:           `{"pattern":"disc-artist-title","files":[{"name":"SC8100-01 - Queen - Bohemian Rhapsody [Karaoke].zip","size":2048,"path":"/zips/q.zip"}]}`,
			wantLen:        1,
			wantArtist:     "Queen",
			wantTitle:      "Bohemian Rhapsody",
			wantDisc:       "SC8100-01",
			wantConfidence: "high",
			wantLocation:   "/zips/q.zip",
			wantFP:         "SC8100-01 - Queen - Bohemian Rhapsody [Karaoke].zip-2048",
		},
		{
			name:           "low confidence single token",
			body:           `{"pattern":"artist-title","files":[{"name":"UnstructuredTrack.mp3","size":100}]}`,
			wantLen:        1,
			wantArtist:     "UnstructuredTrack",
			wantTitle:      "",
			wantConfidence: "low",
			wantLocation:   "UnstructuredTrack.mp3",
			wantFP:         "UnstructuredTrack.mp3-100",
		},
		{
			name:    "empty files array",
			body:    `{"pattern":"artist-title","files":[]}`,
			wantLen: 0,
		},
	}
	for _, tc := range parseCases {
		rec := executeContractRequest(t, h.router, contractRequestSpec{
			Method:  http.MethodPost,
			Path:    "/api/v1/songbooks/" + h.songbookA.ID + "/parse-files",
			Headers: authA,
			Body:    json.RawMessage(tc.body),
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("parse-files %s status = %d: %s", tc.name, rec.Code, rec.Body.String())
		}
		var resp struct {
			Results []handlers.ParseFilesResItem `json:"results"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode parse-files %s: %v", tc.name, err)
		}
		if len(resp.Results) != tc.wantLen {
			t.Fatalf("parse-files %s len = %d; want %d", tc.name, len(resp.Results), tc.wantLen)
		}
		if tc.wantLen > 0 {
			got := resp.Results[0]
			if got.Artist != tc.wantArtist || got.Title != tc.wantTitle || got.Disc != tc.wantDisc ||
				got.Confidence != tc.wantConfidence || got.Location != tc.wantLocation || got.Fingerprint != tc.wantFP {
				t.Fatalf("parse-files %s got %+v; want artist=%q title=%q disc=%q conf=%q loc=%q fp=%q",
					tc.name, got, tc.wantArtist, tc.wantTitle, tc.wantDisc, tc.wantConfidence, tc.wantLocation, tc.wantFP)
			}
		}
	}
}

func TestRouterSongbookManifestsAndImports_Postgres(t *testing.T) {
	ctx, pgStore := openIsolatedContractPostgresStore(t)
	const secret = "test-signing-secret-with-at-least-32-bytes"

	host := &models.User{
		ID:          "usr_sb_imp_01",
		Email:       "sb-imp@micup.live",
		DisplayName: "Catalog Host",
		IsHost:      true,
		AuthEpoch:   "epoch_sb_imp_01",
	}
	if err := pgStore.CreateUser(ctx, host); err != nil {
		t.Fatalf("create host: %v", err)
	}
	hostToken := makeHostSessionToken(host.ID, host.AuthEpoch, []byte(secret))

	privateSB := &models.Songbook{
		ID:       "sb_priv_manifest_01",
		PublicID: "pub_priv_manifest_01",
		OwnerID:  host.ID,
		Name:     "Secret Club",
		IsPublic: false,
	}
	if err := pgStore.CreateSongbook(ctx, privateSB); err != nil {
		t.Fatalf("create songbook: %v", err)
	}

	importQueue := &stubImportQueue{}
	manifestWriter := &stubManifestWriter{}
	router, err := NewRouter(config.Config{
		Environment:           config.Development,
		AuthSecret:            secret,
		DeveloperKeyScopeMode: handlers.DeveloperKeyScopeEnforce,
	}, Dependencies{
		Auth:           pgStore,
		DeveloperKeys:  pgStore,
		Events:         pgStore,
		Songbooks:      pgStore,
		Catalogs:       pgStore,
		CatalogChanges: pgStore,
		ImportJobs:     pgStore,
		ImportQueue:    importQueue,
		ManifestWriter: manifestWriter,
		Requests:       pgStore,
	})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}
	authHeader := map[string]string{"Authorization": "Bearer " + hostToken}

	// 1. Managed manifest before catalog publication reports static_ready=false.
	notReadyRec := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodGet,
		Path:    "/api/v1/songbooks/" + privateSB.ID + "/managed-manifest",
		Headers: authHeader,
	})
	if notReadyRec.Code != http.StatusOK {
		t.Fatalf("managed-manifest (not ready) = %d: %s", notReadyRec.Code, notReadyRec.Body.String())
	}
	var notReady map[string]any
	_ = json.Unmarshal(notReadyRec.Body.Bytes(), &notReady)
	if notReady["static_ready"] != false {
		t.Fatalf("expected static_ready=false, got %+v", notReady)
	}

	// 2. Publish a ready CatalogVersion in Postgres and verify managed-manifest reports static_ready=true.
	ver := &models.CatalogVersion{
		ID:             "cv_manifest_01",
		SchemaVersion:  1,
		Status:         models.CatalogVersionBuilding,
		LeaseToken:     "lease_manifest_01",
		LeaseExpiresAt: time.Now().UTC().Add(time.Minute),
	}
	if err := pgStore.CreateCatalogVersion(ctx, ver); err != nil {
		t.Fatalf("CreateCatalogVersion: %v", err)
	}
	if _, err := pgStore.MarkCatalogVersionReady(ctx, ver.ID, "catalogs/cv_manifest_01", 1500, ver.LeaseToken); err != nil {
		t.Fatalf("MarkCatalogVersionReady: %v", err)
	}
	emptyBase := ""
	if err := pgStore.PublishCatalogVersion(ctx, privateSB.ID, ver.ID, store.PublicationOptions{ExpectedBaseVersion: &emptyBase}); err != nil {
		t.Fatalf("PublishCatalogVersion: %v", err)
	}

	readyRec := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodGet,
		Path:    "/api/v1/songbooks/" + privateSB.ID + "/managed-manifest",
		Headers: authHeader,
	})
	if readyRec.Code != http.StatusOK {
		t.Fatalf("managed-manifest (ready) = %d: %s", readyRec.Code, readyRec.Body.String())
	}
	var ready map[string]any
	_ = json.Unmarshal(readyRec.Body.Bytes(), &ready)
	if ready["static_ready"] != true || ready["total"] != float64(1500) {
		t.Fatalf("unexpected ready managed-manifest: %+v", ready)
	}

	// 3. Public manifest grants temporary access only via active event code/ID, never ended event or bare lookup.
	now := time.Now().UTC()
	activeEv := &models.Event{
		ID: "evt_priv_active", OwnerID: host.ID, SongbookID: privateSB.ID,
		Name: "Live Night", JoinCode: "SECRET1", Status: models.EventStatusActive,
		QueueVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	endedEv := &models.Event{
		ID: "evt_priv_ended", OwnerID: host.ID, SongbookID: privateSB.ID,
		Name: "Old Night", JoinCode: "OLDSHOW", Status: models.EventStatusEnded,
		QueueVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := pgStore.CreateEvent(ctx, activeEv); err != nil {
		t.Fatalf("create active event: %v", err)
	}
	if err := pgStore.CreateEvent(ctx, endedEv); err != nil {
		t.Fatalf("create ended event: %v", err)
	}

	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet,
		Path:   "/api/v1/songbooks/" + privateSB.PublicID + "/public-manifest",
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("private book without event = %d; want 404", rec.Code)
	}
	for _, query := range []string{"?code=SECRET1", "?event=" + activeEv.ID} {
		rec := executeContractRequest(t, router, contractRequestSpec{
			Method: http.MethodGet,
			Path:   "/api/v1/songbooks/" + privateSB.PublicID + "/public-manifest" + query,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("public-manifest %s = %d: %s", query, rec.Code, rec.Body.String())
		}
		var pub map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &pub)
		if pub["static_ready"] != true || pub["name"] != "Secret Club" {
			t.Fatalf("unexpected public-manifest for %s: %+v", query, pub)
		}
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet,
		Path:   "/api/v1/songbooks/" + privateSB.PublicID + "/public-manifest?code=OLDSHOW",
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("private book with ended event = %d; want 404", rec.Code)
	}

	// 4. Direct import jobs (prune_missing false/true), lookup, latest, and presigned upload completion.
	for _, tc := range []struct {
		prune bool
		want  string
	}{
		{false, `"prune_missing":false`},
		{true, `"prune_missing":true`},
	} {
		body := `{"songs":[{"artist":"Queen","title":"Bohemian Rhapsody","fingerprint":"fp-queen"}],"prune_missing":` +
			map[bool]string{true: "true", false: "false"}[tc.prune] + `}`
		rec := executeContractRequest(t, router, contractRequestSpec{
			Method:  http.MethodPost,
			Path:    "/api/v1/songbooks/" + privateSB.ID + "/import-jobs",
			Headers: authHeader,
			Body:    json.RawMessage(body),
		})
		if rec.Code != http.StatusAccepted {
			t.Fatalf("create import job (prune=%v) = %d: %s", tc.prune, rec.Code, rec.Body.String())
		}
		var job models.ImportJob
		if err := json.Unmarshal(rec.Body.Bytes(), &job); err != nil {
			t.Fatalf("decode import job: %v", err)
		}
		if job.PruneMissing != tc.prune {
			t.Fatalf("job.PruneMissing = %v; want %v", job.PruneMissing, tc.prune)
		}
		storedJob, err := pgStore.GetImportJob(ctx, job.ID)
		if err != nil {
			t.Fatalf("GetImportJob from Postgres: %v", err)
		}
		if storedJob.PruneMissing != tc.prune {
			t.Fatalf("storedJob.PruneMissing = %v; want %v", storedJob.PruneMissing, tc.prune)
		}
		if len(importQueue.jobs) == 0 || importQueue.jobs[len(importQueue.jobs)-1].PruneMissing != tc.prune {
			t.Fatalf("enqueued import job mismatch: %+v", importQueue.jobs)
		}
		if raw := string(manifestWriter.putKeys[storedJob.ManifestKey]); !strings.Contains(raw, tc.want) {
			t.Fatalf("manifest %q missing %s: %s", storedJob.ManifestKey, tc.want, raw)
		}

		getRec := executeContractRequest(t, router, contractRequestSpec{
			Method:  http.MethodGet,
			Path:    "/api/v1/songbooks/" + privateSB.ID + "/import-jobs/" + job.ID,
			Headers: authHeader,
		})
		if getRec.Code != http.StatusOK {
			t.Fatalf("get import job = %d: %s", getRec.Code, getRec.Body.String())
		}
		latestRec := executeContractRequest(t, router, contractRequestSpec{
			Method:  http.MethodGet,
			Path:    "/api/v1/songbooks/" + privateSB.ID + "/import-jobs/latest",
			Headers: authHeader,
		})
		if latestRec.Code != http.StatusOK {
			t.Fatalf("get latest import job = %d: %s", latestRec.Code, latestRec.Body.String())
		}
		var latest models.ImportJob
		_ = json.Unmarshal(latestRec.Body.Bytes(), &latest)
		if latest.ID != job.ID {
			t.Fatalf("latest job = %s; want %s", latest.ID, job.ID)
		}
	}

	// Presigned import upload + CompleteImportUpload preserves prune_missing for both false and true.
	for _, prune := range []bool{false, true} {
		uploadBody := `{"total_songs":10,"size":1024,"prune_missing":` + map[bool]string{true: "true", false: "false"}[prune] + `}`
		upRec := executeContractRequest(t, router, contractRequestSpec{
			Method:  http.MethodPost,
			Path:    "/api/v1/songbooks/" + privateSB.ID + "/import-uploads",
			Headers: authHeader,
			Body:    json.RawMessage(uploadBody),
		})
		if upRec.Code != http.StatusOK {
			t.Fatalf("create import upload (prune=%v) = %d: %s", prune, upRec.Code, upRec.Body.String())
		}
		var upResp struct {
			Job       models.ImportJob `json:"job"`
			UploadURL string           `json:"upload_url"`
		}
		if err := json.Unmarshal(upRec.Body.Bytes(), &upResp); err != nil || upResp.UploadURL == "" {
			t.Fatalf("decode import upload response: %+v err=%v", upResp, err)
		}

		beforeQueueLen := len(importQueue.jobs)
		compRec := executeContractRequest(t, router, contractRequestSpec{
			Method:  http.MethodPost,
			Path:    "/api/v1/songbooks/" + privateSB.ID + "/import-jobs/" + upResp.Job.ID + "/complete",
			Headers: authHeader,
		})
		if compRec.Code != http.StatusOK {
			t.Fatalf("complete import upload (prune=%v) = %d: %s", prune, compRec.Code, compRec.Body.String())
		}
		if len(importQueue.jobs) != beforeQueueLen+1 {
			t.Fatalf("expected enqueued import job count %d, got %d", beforeQueueLen+1, len(importQueue.jobs))
		}
		if importQueue.jobs[len(importQueue.jobs)-1].PruneMissing != prune {
			t.Fatalf("enqueued job PruneMissing = %v; want %v", importQueue.jobs[len(importQueue.jobs)-1].PruneMissing, prune)
		}
	}
}
