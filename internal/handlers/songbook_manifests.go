package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"micup.live/server/internal/catalog"
	"micup.live/server/internal/store"
)

const (
	contentTypeHeader      = "Content-Type"
	contentTypeJSON        = "application/json"
	errMsgSongbookNotFound = "songbook not found"
)

// GetPublicManifest resolves the immutable public catalog manifest when ready.
func (h *SongbookHandler) GetPublicManifest(w http.ResponseWriter, r *http.Request) {
	eventRef := r.URL.Query().Get("code")
	if eventRef == "" {
		eventRef = r.URL.Query().Get("event")
	}
	if eventRef == "" {
		eventRef = r.URL.Query().Get("event_id")
	}
	svc := h.getCatalogService()
	if r.URL.Query().Get("include_overrides") == "true" {
		page, ok := readCatalogSnapshotPage(w, r)
		if !ok {
			return
		}
		manifest, err := svc.GetPublicCatalogSnapshot(r.Context(), r.PathValue("id"), eventRef, page)
		w.Header().Set("Cache-Control", "no-store")
		writeSongbookManifest(w, manifest, err)
		return
	}
	manifest, err := svc.GetPublicManifest(r.Context(), r.PathValue("id"), eventRef)
	writeSongbookManifest(w, manifest, err)
}

// GetPublicOverrides returns safe pending additions/edits for immediate public views.
func (h *SongbookHandler) GetPublicOverrides(w http.ResponseWriter, r *http.Request) {
	eventRef := r.URL.Query().Get("code")
	if eventRef == "" {
		eventRef = r.URL.Query().Get("event")
	}
	if eventRef == "" {
		eventRef = r.URL.Query().Get("event_id")
	}
	changes, err := h.getCatalogService().GetPublicOverrides(r.Context(), r.PathValue("id"), eventRef)
	if err != nil {
		if errors.Is(err, catalog.ErrSongbookNotFound) {
			http.Error(w, errMsgSongbookNotFound, http.StatusNotFound)
			return
		}
		http.Error(w, "list catalog overrides", http.StatusInternalServerError)
		return
	}
	w.Header().Set(contentTypeHeader, contentTypeJSON)
	_ = json.NewEncoder(w).Encode(changes)
}

// GetManagedManifest resolves a private host's active immutable catalog.
func (h *SongbookHandler) GetManagedManifest(w http.ResponseWriter, r *http.Request) {
	user := UserFromContext(r.Context())
	if user == nil {
		http.Error(w, errMsgSongbookNotFound, http.StatusNotFound)
		return
	}
	svc := h.getCatalogService()
	if r.URL.Query().Get("include_overrides") == "true" {
		page, ok := readCatalogSnapshotPage(w, r)
		if !ok {
			return
		}
		manifest, err := svc.GetManagedCatalogSnapshot(r.Context(), r.PathValue("id"), user.ID, page)
		w.Header().Set("Cache-Control", "no-store")
		writeSongbookManifest(w, manifest, err)
		return
	}
	manifest, err := svc.GetManagedManifest(r.Context(), r.PathValue("id"), user.ID)
	writeSongbookManifest(w, manifest, err)
}

func readCatalogSnapshotPage(w http.ResponseWriter, r *http.Request) (catalog.SnapshotPage, bool) {
	query := r.URL.Query()
	page := catalog.SnapshotPage{Revision: query.Get("snapshot_revision")}
	if raw := query.Get("override_offset"); raw != "" {
		offset, err := strconv.Atoi(raw)
		if err != nil || offset < 0 || (offset > 0 && page.Revision == "") {
			http.Error(w, "invalid catalog snapshot continuation", http.StatusBadRequest)
			return page, false
		}
		page.Offset = offset
	}
	return page, true
}

func writeSongbookManifest(w http.ResponseWriter, manifest map[string]any, err error) {
	if err != nil {
		if errors.Is(err, catalog.ErrSongbookNotFound) {
			http.Error(w, errMsgSongbookNotFound, http.StatusNotFound)
			return
		}
		if errors.Is(err, catalog.ErrServiceUnavailable) {
			http.Error(w, "catalog is temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		if errors.Is(err, store.ErrCatalogChangesConflict) {
			http.Error(w, "Catalog changed. Reload the song list and try again.", http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set(contentTypeHeader, contentTypeJSON)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(manifest)
}

// GetCatalogOverrides returns authenticated songbook-specific pending changes.
func (h *SongbookHandler) GetCatalogOverrides(w http.ResponseWriter, r *http.Request) {
	changes, err := h.getCatalogService().GetCatalogOverrides(r.Context(), r.PathValue("id"))
	if err != nil {
		if errors.Is(err, catalog.ErrServiceUnavailable) {
			http.Error(w, "catalog overrides unavailable", http.StatusServiceUnavailable)
			return
		}
		http.Error(w, "list catalog overrides", http.StatusInternalServerError)
		return
	}
	w.Header().Set(contentTypeHeader, contentTypeJSON)
	_ = json.NewEncoder(w).Encode(changes)
}
