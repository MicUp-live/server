package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"micup.live/server/internal/push"
	"micup.live/server/internal/queue"
)

// PushHandler exposes Web Push VAPID discovery and request-scoped subscription
// registration for singer stage alerts.
type PushHandler struct {
	QueueSvc   *queue.Service
	PushSender push.Sender
}

// NewPushHandler constructs a PushHandler.
func NewPushHandler(queueSvc *queue.Service, sender push.Sender) *PushHandler {
	return &PushHandler{
		QueueSvc:   queueSvc,
		PushSender: sender,
	}
}

type pushSubscriptionRequest struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256DH string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// GetVAPIDPublicKey returns the applicationServerKey for browser PushManager
// subscriptions, or {enabled: false} when push is not configured.
func (h *PushHandler) GetVAPIDPublicKey(w http.ResponseWriter, _ *http.Request) {
	pubKey := ""
	if h.PushSender != nil {
		pubKey = h.PushSender.PublicKey()
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"enabled":    pubKey != "",
		"public_key": pubKey,
	})
}

// UpsertPushSubscription binds a browser PushSubscription to a song request,
// authorized by the request's cancel capability token.
func (h *PushHandler) UpsertPushSubscription(w http.ResponseWriter, r *http.Request) {
	eventID := r.PathValue("id")
	requestID := r.PathValue("requestID")
	token := strings.TrimSpace(r.Header.Get("X-Cancel-Token"))
	if token == "" {
		token = strings.TrimSpace(r.URL.Query().Get("cancel_token"))
	}
	if eventID == "" || requestID == "" {
		http.Error(w, `{"error":"event id and request id required"}`, http.StatusBadRequest)
		return
	}
	if token == "" {
		http.Error(w, `{"error":"cancel token required"}`, http.StatusUnauthorized)
		return
	}
	if h.QueueSvc == nil {
		http.Error(w, `{"error":"push service unavailable"}`, http.StatusServiceUnavailable)
		return
	}

	var body pushSubscriptionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil {
		http.Error(w, `{"error":"invalid JSON payload"}`, http.StatusBadRequest)
		return
	}

	err := h.QueueSvc.RegisterPushSubscription(r.Context(), eventID, requestID, token, push.Subscription{
		Endpoint: body.Endpoint,
		P256DH:   body.Keys.P256DH,
		Auth:     body.Keys.Auth,
	})
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, queue.ErrUnauthorized):
		http.Error(w, `{"error":"invalid cancel token"}`, http.StatusUnauthorized)
	case errors.Is(err, push.ErrInvalidSubscription):
		http.Error(w, `{"error":"invalid push subscription"}`, http.StatusBadRequest)
	case errors.Is(err, queue.ErrRequestNotFound):
		http.Error(w, `{"error":"request not found"}`, http.StatusNotFound)
	case errors.Is(err, queue.ErrRequestTerminal):
		http.Error(w, `{"error":"request is no longer active"}`, http.StatusConflict)
	default:
		http.Error(w, `{"error":"failed to save push subscription"}`, http.StatusInternalServerError)
	}
}

// DeletePushSubscription removes a browser PushSubscription from a song request.
func (h *PushHandler) DeletePushSubscription(w http.ResponseWriter, r *http.Request) {
	eventID := r.PathValue("id")
	requestID := r.PathValue("requestID")
	token := strings.TrimSpace(r.Header.Get("X-Cancel-Token"))
	if token == "" {
		token = strings.TrimSpace(r.URL.Query().Get("cancel_token"))
	}
	if eventID == "" || requestID == "" {
		http.Error(w, `{"error":"event id and request id required"}`, http.StatusBadRequest)
		return
	}
	if token == "" {
		http.Error(w, `{"error":"cancel token required"}`, http.StatusUnauthorized)
		return
	}
	if h.QueueSvc == nil {
		http.Error(w, `{"error":"push service unavailable"}`, http.StatusServiceUnavailable)
		return
	}

	err := h.QueueSvc.UnregisterPushSubscription(r.Context(), eventID, requestID, token)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, queue.ErrUnauthorized):
		http.Error(w, `{"error":"invalid cancel token"}`, http.StatusUnauthorized)
	default:
		http.Error(w, `{"error":"failed to remove push subscription"}`, http.StatusInternalServerError)
	}
}
