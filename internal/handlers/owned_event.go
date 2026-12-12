package handlers

import (
	"context"
	"net/http"

	"micup.live/server/internal/models"
)

// ownedEventContextKey carries the event RequireOwnership already loaded, so
// the wrapped handler does not read the same row again.
type ownedEventContextKey struct{}

func withOwnedEvent(r *http.Request, ev *models.Event) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), ownedEventContextKey{}, ev))
}

// ownedEventFromContext returns the event loaded by RequireOwnership when it is
// the event with the given ID, and nil otherwise.
func ownedEventFromContext(ctx context.Context, id string) *models.Event {
	ev, _ := ctx.Value(ownedEventContextKey{}).(*models.Event)
	if ev == nil || ev.ID != id {
		return nil
	}
	return ev
}

// ownedEvent returns the event RequireOwnership loaded for this request, or
// reads it when the handler runs without that guard.
func (h *QueueHandler) ownedEvent(r *http.Request, id string) (*models.Event, error) {
	if ev := ownedEventFromContext(r.Context(), id); ev != nil {
		return ev, nil
	}
	return h.Events.GetEvent(r.Context(), id)
}
