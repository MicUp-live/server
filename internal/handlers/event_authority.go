package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"

	"micup.live/server/internal/event"
	"micup.live/server/internal/models"
	"micup.live/server/internal/songbook"
	"micup.live/server/internal/store"
)

func writeHostAuthorityError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, songbook.ErrSongbookNotFound), errors.Is(err, store.ErrPermissionDenied):
		http.Error(w, "insufficient hosting permissions for this songbook", http.StatusForbidden)
	case errors.Is(err, store.ErrSongbookDeleting):
		http.Error(w, "songbook is being deleted", http.StatusConflict)
	default:
		http.Error(w, "failed to verify hosting permissions", http.StatusInternalServerError)
	}
}

// RequireHostCanRunEvent ensures the event's host still holds hosting authority
// (ownership or CanHostShows grant) on the event's songbook before mutating its queue.
func (h *EventHandler) RequireHostCanRunEvent(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.Songbooks == nil {
			next.ServeHTTP(w, r)
			return
		}
		ev := ownedEventFromContext(r.Context(), r.PathValue("id"))
		if ev == nil {
			http.Error(w, "event not found", http.StatusNotFound)
			return
		}
		if strings.TrimSpace(ev.SongbookID) == "" {
			http.Error(w, "insufficient hosting permissions for this songbook", http.StatusForbidden)
			return
		}
		svc := songbook.NewService(h.Songbooks, h.Events)
		svc.Access = h.Access
		if _, _, err := svc.Authorize(r.Context(), ev.OwnerID, ev.SongbookID, songbook.ActionHostShows); err != nil {
			writeHostAuthorityError(w, err)
			return
		}
		next.ServeHTTP(w, r)
	}
}

// ListSongbookEvents lets a songbook owner inspect shows running on their book,
// redacting private host credentials (OpenKJKey, KioskPIN, SingerWeights) on
// collaborator-owned shows.
func (h *EventHandler) ListSongbookEvents(w http.ResponseWriter, r *http.Request) {
	user := UserFromContext(r.Context())
	songbookID := r.PathValue("id")
	if user == nil || strings.TrimSpace(songbookID) == "" {
		http.Error(w, "songbook not found", http.StatusNotFound)
		return
	}
	events, err := h.Events.ListEventsBySongbook(r.Context(), songbookID)
	if err != nil {
		http.Error(w, "failed to list songbook events", http.StatusInternalServerError)
		return
	}
	sanitized := make([]*models.Event, 0, len(events))
	for _, ev := range events {
		if ev == nil {
			continue
		}
		copyEv := *ev
		if copyEv.OwnerID != user.ID {
			copyEv.OpenKJKey = ""
			copyEv.KioskPIN = ""
			copyEv.SingerWeights = nil
			copyEv.BlockedSingerDevices = nil
		}
		sanitized = append(sanitized, &copyEv)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"events": sanitized,
	})
}

// EndSongbookEvent lets a songbook owner end any show (including a collaborator's)
// currently linked to their songbook without gaining access to its queue.
func (h *EventHandler) EndSongbookEvent(w http.ResponseWriter, r *http.Request) {
	songbookID := r.PathValue("id")
	eventID := r.PathValue("eventID")
	if strings.TrimSpace(songbookID) == "" || strings.TrimSpace(eventID) == "" {
		http.Error(w, "event not found", http.StatusNotFound)
		return
	}
	ev, err := h.getEventService().GetEvent(r.Context(), eventID)
	if err != nil || ev == nil || ev.SongbookID != songbookID {
		http.Error(w, "event not found", http.StatusNotFound)
		return
	}
	ended := models.EventStatusEnded
	updated, err := h.getEventService().UpdateEvent(r.Context(), eventID, models.EventUpdate{Status: &ended})
	if err != nil {
		if writeQueueVersionConflict(w, err, 0) {
			return
		}
		if errors.Is(err, event.ErrEventNotFound) || errors.Is(err, os.ErrNotExist) {
			http.Error(w, "event not found", http.StatusNotFound)
			return
		}
		if errors.Is(err, store.ErrEventDeleting) {
			http.Error(w, "event is being deleted", http.StatusConflict)
			return
		}
		http.Error(w, "failed to end event", http.StatusInternalServerError)
		return
	}
	copyEv := *updated
	if user := UserFromContext(r.Context()); user != nil && copyEv.OwnerID != user.ID {
		copyEv.OpenKJKey = ""
		copyEv.KioskPIN = ""
		copyEv.SingerWeights = nil
		copyEv.BlockedSingerDevices = nil
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(&copyEv)
}
