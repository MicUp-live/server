package postgres

import (
	"context"
	"testing"
	"time"

	"micup.live/server/internal/models"
)

func TestPushSubscriptions_UpsertClaimDeleteAndSweep(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	now := time.Now().UTC()
	sub := &models.PushSubscription{
		RequestID: "req-push-1",
		EventID:   "evt-push-1",
		Endpoint:  "https://fcm.googleapis.com/fcm/send/token-1",
		P256DH:    "p256dh-val",
		Auth:      "auth-val",
		ExpiresAt: now.Add(2 * time.Hour),
	}
	if err := s.UpsertPushSubscription(ctx, sub); err != nil {
		t.Fatalf("UpsertPushSubscription: %v", err)
	}

	// Claim on_deck succeeds once; second claim returns nil.
	claimed, err := s.ClaimPushNotification(ctx, sub.RequestID, models.PushStageOnDeck)
	if err != nil {
		t.Fatalf("ClaimPushNotification(on_deck): %v", err)
	}
	if claimed == nil || !claimed.NotifiedOnDeck || claimed.NotifiedUpNext {
		t.Fatalf("unexpected claimed on_deck row: %+v", claimed)
	}
	again, err := s.ClaimPushNotification(ctx, sub.RequestID, models.PushStageOnDeck)
	if err != nil {
		t.Fatalf("second ClaimPushNotification(on_deck): %v", err)
	}
	if again != nil {
		t.Fatalf("expected nil on duplicate on_deck claim, got %+v", again)
	}

	// Same endpoint re-upsert preserves notified_on_deck flag.
	if err := s.UpsertPushSubscription(ctx, sub); err != nil {
		t.Fatalf("re-upsert same endpoint: %v", err)
	}
	stillNotified, err := s.ClaimPushNotification(ctx, sub.RequestID, models.PushStageOnDeck)
	if err != nil || stillNotified != nil {
		t.Fatalf("expected same-endpoint upsert to preserve notified_on_deck, got %+v err=%v", stillNotified, err)
	}

	// Claim up_next succeeds once.
	upNext, err := s.ClaimPushNotification(ctx, sub.RequestID, models.PushStageUpNext)
	if err != nil || upNext == nil || !upNext.NotifiedUpNext {
		t.Fatalf("ClaimPushNotification(up_next) = %+v, err=%v", upNext, err)
	}

	// Expired subscription is swept by SweepExpiredRows while live one survives.
	expired := &models.PushSubscription{
		RequestID: "req-push-expired",
		EventID:   "evt-push-1",
		Endpoint:  "https://fcm.googleapis.com/fcm/send/token-expired",
		P256DH:    "p256dh-exp",
		Auth:      "auth-exp",
		ExpiresAt: now.Add(-1 * time.Hour),
	}
	if err := s.UpsertPushSubscription(ctx, expired); err != nil {
		t.Fatalf("UpsertPushSubscription(expired): %v", err)
	}
	report, err := s.SweepExpiredRows(ctx, now)
	if err != nil {
		t.Fatalf("SweepExpiredRows: %v", err)
	}
	if report.Deleted["push_subscriptions"] != 1 {
		t.Fatalf("expected 1 swept push_subscription, got %d", report.Deleted["push_subscriptions"])
	}

	// DeletePushSubscription removes the live row.
	if err := s.DeletePushSubscription(ctx, sub.RequestID); err != nil {
		t.Fatalf("DeletePushSubscription: %v", err)
	}
	if err := s.UpsertPushSubscription(ctx, &models.PushSubscription{
		RequestID: "req-push-2",
		EventID:   "evt-push-del",
		Endpoint:  "https://fcm.googleapis.com/fcm/send/token-2",
		P256DH:    "p256dh-2",
		Auth:      "auth-2",
		ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatalf("UpsertPushSubscription(evt-push-del): %v", err)
	}
	if err := s.DeleteEvent(ctx, "evt-push-del"); err != nil {
		t.Fatalf("DeleteEvent: %v", err)
	}
	afterDel, err := s.ClaimPushNotification(ctx, "req-push-2", models.PushStageOnDeck)
	if err != nil || afterDel != nil {
		t.Fatalf("expected DeleteEvent to remove push subscriptions, got %+v err=%v", afterDel, err)
	}
}
