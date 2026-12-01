package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"micup.live/server/internal/models"
)

type catalogSnapshotContractCase struct {
	name, path, token string
	code              int
	private           bool
}

func assertCatalogSnapshotRouteCase(t *testing.T, h *crossAdapterTestHarness, songID, privatePath string, tc catalogSnapshotContractCase) {
	t.Helper()
	headers := map[string]string{}
	if tc.token != "" {
		headers["Authorization"] = "Bearer " + tc.token
	}
	rec := executeContractRequest(t, h.router, contractRequestSpec{Method: http.MethodGet, Path: tc.path, Headers: headers})
	if rec.Code != tc.code {
		t.Fatalf("status = %d, want %d: %s", rec.Code, tc.code, rec.Body)
	}
	if tc.code != http.StatusOK {
		return
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("catalog snapshot must not be cached, headers = %v", rec.Header())
	}
	var response struct {
		StaticReady  bool                   `json:"static_ready"`
		OverlayReady bool                   `json:"overlay_ready"`
		Overrides    []models.CatalogChange `json:"overrides"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.StaticReady || !response.OverlayReady || len(response.Overrides) != 1 || response.Overrides[0].SongID != songID {
		t.Fatalf("unexpected overlay-only snapshot: %+v", response)
	}
	if strings.Contains(rec.Body.String(), privatePath) != tc.private {
		t.Fatalf("unexpected access to private song data: %s", rec.Body)
	}
}

func assertCatalogSnapshotContinuationConflict(t *testing.T, h *crossAdapterTestHarness, managed, songID string) {
	t.Helper()
	ownerHeaders := map[string]string{"Authorization": "Bearer " + h.sessionTokenA}
	first := executeContractRequest(t, h.router, contractRequestSpec{Method: http.MethodGet, Path: managed, Headers: ownerHeaders})
	var page struct {
		Revision string `json:"snapshot_revision"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &page); err != nil || page.Revision == "" {
		t.Fatalf("initial page must include a snapshot revision: %v", err)
	}
	if err := h.pgStore.PutCatalogChange(h.ctx, &models.CatalogChange{SongbookID: h.songbookA.ID, SongID: songID, Deleted: true}); err != nil {
		t.Fatal(err)
	}
	second := executeContractRequest(t, h.router, contractRequestSpec{
		Method: http.MethodGet, Path: managed + "&override_offset=1&snapshot_revision=" + page.Revision, Headers: ownerHeaders,
	})
	if second.Code != http.StatusConflict {
		t.Fatalf("changed continuation status = %d, want 409", second.Code)
	}
}

func TestContract_CatalogSnapshotRoutesProtectManagedOverrides(t *testing.T) {
	h := setupCrossAdapterTestPostgres(t)
	const privatePath = "/local/micup/private-file.kfn"
	song := &models.Song{ID: "snapshot-only", SongbookID: h.songbookA.ID, Title: "Snapshot song", Location: privatePath, IsAvailable: true}
	if err := h.pgStore.PutCatalogChange(h.ctx, &models.CatalogChange{SongbookID: h.songbookA.ID, SongID: song.ID, Song: song}); err != nil {
		t.Fatal(err)
	}
	managed := "/api/v1/songbooks/" + h.songbookA.ID + "/managed-manifest?include_overrides=true"
	public := "/api/v1/songbooks/" + h.songbookA.PublicID + "/public-manifest?include_overrides=true&event=" + h.eventA.ID

	for _, tc := range []catalogSnapshotContractCase{
		{name: "owner", path: managed, token: h.sessionTokenA, code: http.StatusOK, private: true},
		{name: "scoped developer key", path: managed, token: "mk_live_cross_full", code: http.StatusOK, private: true},
		{name: "unscoped developer key", path: managed, token: "mk_live_cross_read", code: http.StatusForbidden},
		{name: "other host", path: managed, token: h.sessionTokenB, code: http.StatusNotFound},
		{name: "singer at the show", path: public, code: http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertCatalogSnapshotRouteCase(t, h, song.ID, privatePath, tc)
		})
	}

	assertCatalogSnapshotContinuationConflict(t, h, managed, song.ID)
}
