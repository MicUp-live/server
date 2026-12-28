package handlers

import (
	"errors"
	"net/http"
	"os"

	"micup.live/server/internal/queue"
	"micup.live/server/internal/store"
)

func (h *QueueHandler) CreateHostWalkup(w http.ResponseWriter, r *http.Request) {
	user := UserFromContext(r.Context())
	if user == nil || user.ID == "" {
		http.Error(w, "authenticated host required", http.StatusUnauthorized)
		return
	}
	key, err := parseIdempotencyKey(r)
	if err != nil || key == "" {
		http.Error(w, "valid Idempotency-Key is required", http.StatusBadRequest)
		return
	}
	var body struct {
		queue.HostWalkup
		ExpectedQueueVersion *int64 `json:"expected_queue_version"`
	}
	if err := decodeJSON(w, r, &body, standardBodyLimit); err != nil ||
		body.ExpectedQueueVersion == nil || *body.ExpectedQueueVersion < 0 {
		http.Error(w, "valid walk-up and expected_queue_version are required", http.StatusBadRequest)
		return
	}
	result, err := h.getQueueService().AddHostWalkup(
		r.Context(), r.PathValue("id"), user.ID, key, *body.ExpectedQueueVersion, body.HostWalkup,
	)
	if err == nil {
		writeQueueMutationResult(w, result)
		return
	}
	if writeIdempotencyConflict(w, err) || writeQueueVersionConflict(w, err, *body.ExpectedQueueVersion) ||
		writeAdmissionPolicyError(w, err) {
		return
	}
	switch {
	case errors.Is(err, queue.ErrEventNotFound), errors.Is(err, os.ErrNotExist):
		http.Error(w, "event not found", http.StatusNotFound)
	case errors.Is(err, store.ErrSingerLimitExceeded):
		http.Error(w, "singer active request limit reached", http.StatusConflict)
	case errors.Is(err, os.ErrInvalid):
		http.Error(w, err.Error(), http.StatusBadRequest)
	default:
		http.Error(w, "failed to add walk-up", http.StatusInternalServerError)
	}
}
