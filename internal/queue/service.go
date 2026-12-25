package queue

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"micup.live/server/internal/models"
	"micup.live/server/internal/push"
	"micup.live/server/internal/store"
)

var (
	ErrShowPaused          = errors.New("requests are temporarily paused for this show")
	ErrShowEnded           = errors.New("this show has ended")
	ErrWriteInsDisabled    = errors.New("write-in requests are not enabled for this show")
	ErrSingerBlocked       = store.ErrSingerBlocked
	ErrRequestNotFound     = errors.New("request not found")
	ErrEventNotFound       = errors.New("event not found")
	ErrSingerLimitExceeded = store.ErrSingerLimitExceeded
	ErrUnauthorized        = errors.New("unauthorized")
	ErrInvalidOrder        = errors.New("invalid reorder list")
)

// ErrCooldownActive is returned when a singer submits faster than the event's SubmissionDelay.
type ErrCooldownActive struct {
	RemainingSeconds int
}

func (e *ErrCooldownActive) Error() string {
	return fmt.Sprintf("please wait %d second(s) before submitting another request", e.RemainingSeconds)
}

func truncateUTF8(s string, maxRunes int) string {
	if maxRunes <= 0 || len(s) <= maxRunes {
		return s
	}
	count := 0
	for i := range s {
		if count == maxRunes {
			return s[:i]
		}
		count++
	}
	return s
}

// Service provides the canonical application interface for queue intake, rotation, and lifecycle.
type Service struct {
	Requests   store.RequestStore
	Events     store.EventStore
	SongLookup SongLookup
	PushSubs   store.PushSubscriptionStore
	PushSender push.Sender
	Secret     []byte
}

// NewService constructs a new canonical Queue Service.
func NewService(requests store.RequestStore, events store.EventStore, secret []byte) *Service {
	return &Service{
		Requests: requests,
		Events:   events,
		Secret:   secret,
	}
}

// SubmitRequestCmd encapsulates inputs for a singer submitting a song request.
type SubmitRequestCmd struct {
	EventID              string
	SongID               string
	IsWriteIn            bool
	SongTitle            string
	SongArtist           string
	SingerName           string
	SingerDeviceID       string
	SingerDeviceVerified bool
	KeyChange            int
	Notes                string
}

// SubmitRequest processes request intake, validates limits and delays, plans placement,
// and commits the request atomically.
func (s *Service) SubmitRequest(ctx context.Context, cmd SubmitRequestCmd) (*models.SongRequest, error) {
	const maxAdmissionAttempts = 3
	for attempt := 0; attempt < maxAdmissionAttempts; attempt++ {
		req, err := s.submitRequestOnce(ctx, cmd)
		if err == nil {
			return req, nil
		}
		var versionConflict *store.QueueVersionConflictError
		if !errors.Is(err, store.ErrAdmissionConflict) && !errors.As(err, &versionConflict) {
			return nil, err
		}
	}
	return nil, store.ErrAdmissionConflict
}

func (s *Service) submitRequestOnce(ctx context.Context, cmd SubmitRequestCmd) (*models.SongRequest, error) {
	event, err := s.loadAdmissibleEvent(ctx, cmd.EventID)
	if err != nil {
		return nil, err
	}
	if event.IsDeviceBlocked(cmd.SingerDeviceID) {
		return nil, ErrSingerBlocked
	}

	input, err := validateSubmitInput(cmd, event)
	if err != nil {
		return nil, err
	}
	if !input.isWriteIn {
		if catalogSong, lookupErr := s.resolveCatalogSong(ctx, event.SongbookID, input.songID); lookupErr != nil {
			return nil, lookupErr
		} else if catalogSong != nil {
			input.songID = catalogSong.ID
			input.songTitle = truncateUTF8(strings.TrimSpace(catalogSong.Title), 150)
			input.songArtist = truncateUTF8(strings.TrimSpace(catalogSong.Artist), 150)
		}
	}

	existingReqs, err := s.Requests.ListRequestsByEvent(ctx, event.ID)
	if err != nil {
		return nil, fmt.Errorf("load queue for request admission: %w", err)
	}

	if err := checkSubmissionDelay(existingReqs, input, event.SubmissionDelay); err != nil {
		return nil, err
	}

	completedCount, activeAhead := countSingerRequests(existingReqs, input)
	if event.MaxActivePerSinger > 0 && activeAhead >= event.MaxActivePerSinger {
		return nil, ErrSingerLimitExceeded
	}

	songReq, reorderIDs := s.buildSubmittedRequest(event, input, existingReqs, completedCount, activeAhead)

	// Atomic commit against the event version used to plan this placement.
	if err := s.Requests.CreateRequestAtVersion(ctx, songReq, event.MaxActivePerSinger, reorderIDs, event.QueueVersion); err != nil {
		return nil, s.mapCreateRequestError(ctx, event.ID, err)
	}

	return songReq, nil
}

// UpdateEventRequestCmd encapsulates host queue updates.
type UpdateEventRequestCmd struct {
	EventID        string
	RequestID      string
	Update         models.RequestUpdate
	ExpectedVer    *int64
	IdempotencyKey string
	HostOwnerID    string
}

// UpdateEventRequest updates request status, round, notes, or key change with atomic versioning and idempotency.
func (s *Service) UpdateEventRequest(ctx context.Context, cmd UpdateEventRequestCmd) (*models.SongRequest, *store.QueueMutationResult, error) {
	meta := idempotencyMeta{
		route:   fmt.Sprintf("events/%s/requests", cmd.EventID),
		reqHash: mutationHash(cmd.Update),
	}

	if result, found, replayErr := s.checkUpdateIdempotency(ctx, cmd, meta); replayErr != nil {
		return nil, nil, replayErr
	} else if found {
		return nil, result, nil
	}

	req, err := s.Requests.GetRequest(ctx, cmd.RequestID)
	if err != nil || req == nil || req.EventID != cmd.EventID {
		return nil, nil, ErrRequestNotFound
	}

	reqCopy := *req
	req = &reqCopy

	oldStatus := req.Status
	if cmd.Update.Status != nil {
		req.Status = *cmd.Update.Status
	}

	enteringActive := isEnteringActiveQueueStatus(oldStatus, req.Status)
	reorderIDs, err := s.planRequestPlacement(ctx, cmd, req, enteringActive)
	if err != nil {
		return nil, nil, err
	}

	applyRequestFieldUpdates(req, cmd.Update, oldStatus)

	updated, result, err := s.persistUpdatedRequest(ctx, cmd, req, reorderIDs, enteringActive, meta)
	if err == nil {
		s.NotifyStageAlerts(ctx, cmd.EventID)
	}
	return updated, result, err
}

// ReorderEventRequestsCmd encapsulates host manual reorder inputs.
type ReorderEventRequestsCmd struct {
	EventID        string
	Order          []string
	ExpectedVer    *int64
	IdempotencyKey string
	HostOwnerID    string
}

// ReorderEventRequests validates and commits manual queue reordering.
func (s *Service) ReorderEventRequests(ctx context.Context, cmd ReorderEventRequestsCmd) (*store.QueueMutationResult, error) {
	if len(cmd.Order) > store.MaxAtomicQueueRows {
		return nil, fmt.Errorf("reorder list exceeds atomic limit of %d: %w", store.MaxAtomicQueueRows, os.ErrInvalid)
	}
	seen := make(map[string]struct{}, len(cmd.Order))
	for _, id := range cmd.Order {
		if _, exists := seen[id]; exists {
			return nil, fmt.Errorf("duplicate request ID %s in reorder: %w", id, os.ErrInvalid)
		}
		seen[id] = struct{}{}
	}

	route := fmt.Sprintf("events/%s/requests/reorder", cmd.EventID)
	reqHash := mutationHash(cmd.Order)

	if cmd.IdempotencyKey != "" {
		if cmd.HostOwnerID == "" {
			return nil, ErrUnauthorized
		}
		if result, found, replayErr := s.Requests.GetIdempotencyResult(ctx, cmd.IdempotencyKey, cmd.HostOwnerID, route, cmd.EventID, reqHash); replayErr != nil {
			return nil, replayErr
		} else if found {
			return result, nil
		}
		result, err := s.Requests.ReorderRequestsWithIdempotency(ctx, cmd.EventID, cmd.Order, cmd.ExpectedVer, cmd.IdempotencyKey, cmd.HostOwnerID, route, reqHash)
		if err == nil {
			s.NotifyStageAlerts(ctx, cmd.EventID)
		}
		return result, err
	}

	if cmd.ExpectedVer != nil {
		err := s.Requests.ReorderRequestsWithQueueVersion(ctx, cmd.EventID, cmd.Order, *cmd.ExpectedVer)
		if err == nil {
			s.NotifyStageAlerts(ctx, cmd.EventID)
		}
		return nil, err
	}

	err := s.Requests.ReorderRequests(ctx, cmd.EventID, cmd.Order)
	if err == nil {
		s.NotifyStageAlerts(ctx, cmd.EventID)
	}
	return nil, err
}

// DeleteRequestCmd encapsulates request deletion.
type DeleteRequestCmd struct {
	EventID   string
	RequestID string
	// SingerCancel marks a singer's own withdrawal: the request is kept as
	// cancelled (so the host sees it in History) instead of being removed.
	SingerCancel bool
}

// DeleteRequest removes an already-authorized request. Event-backed deletion
// requires a store operation that commits removal and queue version together.
func (s *Service) DeleteRequest(ctx context.Context, cmd DeleteRequestCmd) error {
	req, err := s.Requests.GetRequest(ctx, cmd.RequestID)
	if errors.Is(err, os.ErrNotExist) {
		return ErrRequestNotFound
	}
	if err != nil {
		return fmt.Errorf("load request for deletion: %w", err)
	}
	if req == nil || req.EventID != cmd.EventID {
		return ErrRequestNotFound
	}

	var delErr error
	if cmd.SingerCancel && req.EventID != "" {
		delErr = s.cancelRequest(ctx, req)
	} else if req.EventID != "" {
		delErr = s.Requests.DeleteEventRequestAtomic(ctx, req.EventID, req.ID)
	} else {
		delErr = s.Requests.DeleteRequest(ctx, req.ID)
	}
	if delErr == nil && req.EventID != "" {
		if s.PushSubs != nil {
			_ = s.PushSubs.DeletePushSubscription(ctx, req.ID)
		}
		s.NotifyStageAlerts(ctx, req.EventID)
	}
	return delErr
}

// cancelRequest records a singer withdrawal as a cancelled request. Once the
// host has called the singer (up_next) only the host can remove it. The store
// re-checks the status in the same write and advances queue_version, so a
// concurrent call to stage wins and polls refresh.
func (s *Service) cancelRequest(ctx context.Context, req *models.SongRequest) error {
	switch req.Status {
	case models.StatusPending, models.StatusAccepted:
	case models.StatusUpNext:
		return ErrRequestAlreadyCalled
	default:
		return ErrRequestNotFound
	}
	err := s.Requests.CancelRequestBySinger(ctx, req.EventID, req.ID)
	switch {
	case err == nil:
		req.Status = models.StatusCancelled
		return nil
	case errors.Is(err, os.ErrNotExist):
		return ErrRequestNotFound
	case errors.Is(err, store.ErrRequestAlreadyCalled):
		return ErrRequestAlreadyCalled
	}
	return fmt.Errorf("cancel request: %w", err)
}

// GetPublicQueue returns sanitized queue items for an event the caller has
// already loaded, so a queue poll reads the event row once.
func (s *Service) GetPublicQueue(ctx context.Context, event *models.Event) ([]models.PublicQueueItem, error) {
	if event == nil {
		return nil, ErrEventNotFound
	}
	requests, err := s.Requests.ListRequestsByEvent(ctx, event.ID)
	if err != nil {
		return nil, err
	}

	items := make([]models.PublicQueueItem, 0, len(requests))
	for _, req := range requests {
		if req.Status == models.StatusAccepted || req.Status == models.StatusUpNext {
			round := req.Round
			if round == 0 && event.RotationMode == models.RotationModeRoundRobin {
				round = models.ResolveRound(req.Round, req.Rank)
			}
			items = append(items, models.PublicQueueItem{
				ID:         req.ID,
				SingerName: req.SingerName,
				SongTitle:  req.SongTitle,
				SongArtist: req.SongArtist,
				IsWriteIn:  req.IsWriteIn,
				KeyChange:  req.KeyChange,
				Status:     req.Status,
				Rank:       req.Rank,
				Round:      round,
				SingerTurn: req.SingerTurn,
				CreatedAt:  req.CreatedAt,
			})
		}
	}

	return items, nil
}

// ListRequests returns all requests in the current show session of an event
// the caller has already loaded.
func (s *Service) ListRequests(ctx context.Context, event *models.Event) ([]*models.SongRequest, error) {
	if event == nil {
		return nil, ErrEventNotFound
	}
	requests, err := s.Requests.ListRequestsByEvent(ctx, event.ID)
	if err != nil {
		return nil, err
	}
	if requests == nil {
		requests = []*models.SongRequest{}
	}
	for _, req := range requests {
		req.Round = models.ResolveRound(req.Round, req.Rank)
	}
	return requests, nil
}

func mutationHash(payload interface{}) string {
	data, _ := json.Marshal(payload)
	hash := sha256.Sum256(data)
	return fmt.Sprintf("%x", hash[:])
}
