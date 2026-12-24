package queue

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"micup.live/server/internal/logging"
	"micup.live/server/internal/models"
	"micup.live/server/internal/push"
)

const (
	pushDispatchTimeout    = 3 * time.Second
	pushSubscriptionExpiry = 24 * time.Hour
)

// ErrRequestTerminal indicates a request can no longer receive stage alerts.
var ErrRequestTerminal = errors.New("request is already completed, cancelled, or rejected")

// RegisterPushSubscription binds a browser Web Push subscription to a singer's
// active/pending request, authorized by the request's cancel capability token.
func (s *Service) RegisterPushSubscription(ctx context.Context, eventID, requestID, cancelToken string, sub push.Subscription) error {
	if s.PushSubs == nil || s.Requests == nil {
		return nil
	}
	if !ValidateCancelToken(s.Secret, cancelToken, requestID, eventID) {
		return ErrUnauthorized
	}
	if err := push.ValidateSubscription(sub); err != nil {
		return err
	}
	sub.Endpoint = strings.TrimSpace(sub.Endpoint)
	sub.P256DH = strings.TrimSpace(sub.P256DH)
	sub.Auth = strings.TrimSpace(sub.Auth)
	req, err := s.Requests.GetRequest(ctx, requestID)
	if errors.Is(err, os.ErrNotExist) || req == nil || req.EventID != eventID {
		return ErrRequestNotFound
	}
	if err != nil {
		return fmt.Errorf("load request for push subscription: %w", err)
	}
	if !isPushEligibleStatus(req.Status) {
		return ErrRequestTerminal
	}

	now := time.Now().UTC()
	return s.PushSubs.UpsertPushSubscription(ctx, &models.PushSubscription{
		RequestID: requestID,
		EventID:   eventID,
		Endpoint:  sub.Endpoint,
		P256DH:    sub.P256DH,
		Auth:      sub.Auth,
		CreatedAt: now,
		UpdatedAt: now,
		ExpiresAt: now.Add(pushSubscriptionExpiry),
	})
}

// UnregisterPushSubscription removes a request's Web Push subscription when
// authorized by its cancel capability token.
func (s *Service) UnregisterPushSubscription(ctx context.Context, eventID, requestID, cancelToken string) error {
	if s.PushSubs == nil {
		return nil
	}
	if !ValidateCancelToken(s.Secret, cancelToken, requestID, eventID) {
		return ErrUnauthorized
	}
	return s.PushSubs.DeletePushSubscription(ctx, requestID)
}

func isPushEligibleStatus(status models.RequestStatus) bool {
	return status == models.StatusPending || status == models.StatusAccepted || status == models.StatusUpNext
}

// NotifyStageAlerts dispatches best-effort Web Push alerts to singers who have
// entered the top 2 live positions ("up_next" = on stage, first waiting
// "accepted" = on deck). Errors are logged and never fail the caller's queue
// mutation.
func (s *Service) NotifyStageAlerts(ctx context.Context, eventID string) {
	if s.PushSubs == nil || s.PushSender == nil || s.Events == nil || s.Requests == nil || eventID == "" {
		return
	}
	notifyCtx, cancel := context.WithTimeout(ctx, pushDispatchTimeout)
	defer cancel()

	event, err := s.Events.GetEvent(notifyCtx, eventID)
	if err != nil || event == nil || event.Status == models.EventStatusEnded {
		return
	}
	queueItems, err := s.GetPublicQueue(notifyCtx, event)
	if err != nil || len(queueItems) == 0 {
		return
	}

	var onDeck *models.PublicQueueItem
	for i := range queueItems {
		item := queueItems[i]
		if item.Status == models.StatusUpNext {
			s.dispatchStagePush(notifyCtx, eventID, item, models.PushStageUpNext)
		} else if onDeck == nil {
			onDeck = &queueItems[i]
		}
	}
	if onDeck != nil {
		s.dispatchStagePush(notifyCtx, eventID, *onDeck, models.PushStageOnDeck)
	}
}

func (s *Service) dispatchStagePush(ctx context.Context, eventID string, item models.PublicQueueItem, stage string) {
	logger := logging.FromContext(ctx)
	claimed, err := s.PushSubs.ClaimPushNotification(ctx, item.ID, stage)
	if err != nil {
		logger.Warn("claim push notification failed", "category", "push", "event_id", eventID, "request_id", item.ID, "stage", stage, "error", err)
		return
	}
	if claimed == nil {
		return
	}

	payload := buildStagePushPayload(eventID, item, stage)
	err = s.PushSender.Send(ctx, push.Subscription{
		Endpoint: claimed.Endpoint,
		P256DH:   claimed.P256DH,
		Auth:     claimed.Auth,
	}, payload)
	if errors.Is(err, push.ErrSubscriptionGone) {
		_ = s.PushSubs.DeletePushSubscription(ctx, item.ID)
		return
	}
	if err != nil {
		logger.Warn("web push delivery failed", "category", "push", "event_id", eventID, "request_id", item.ID, "stage", stage, "error", err)
	}
}

func buildStagePushPayload(eventID string, item models.PublicQueueItem, stage string) push.Payload {
	songTitle := item.SongTitle
	if songTitle == "" {
		songTitle = "your song"
	}
	url := fmt.Sprintf("/event/%s", eventID)
	if stage == models.PushStageUpNext {
		return push.Payload{
			Title:     "You're on stage",
			Body:      fmt.Sprintf("Head to the stage now for %q!", songTitle),
			Tag:       fmt.Sprintf("micup-upnext-%s", item.ID),
			URL:       url,
			EventID:   eventID,
			RequestID: item.ID,
		}
	}
	return push.Payload{
		Title:     "You're on deck",
		Body:      fmt.Sprintf("You are next after this song for %q. Head toward the stage!", songTitle),
		Tag:       fmt.Sprintf("micup-ondeck-%s", item.ID),
		URL:       url,
		EventID:   eventID,
		RequestID: item.ID,
	}
}
