package postgres

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"

	"micup.live/server/internal/models"
)

// UpsertPushSubscription stores or updates the Web Push subscription for a
// single song request. If the subscription endpoint changes, notification flags
// reset so the new device can still receive upcoming stage alerts.
func (s *Store) UpsertPushSubscription(ctx context.Context, sub *models.PushSubscription) error {
	if sub == nil || sub.RequestID == "" || sub.EventID == "" {
		return fmt.Errorf("upsert push subscription: %w", os.ErrInvalid)
	}
	now := time.Now().UTC()
	createdAt := sub.CreatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	updatedAt := sub.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = now
	}
	expiresAt := sub.ExpiresAt
	if expiresAt.IsZero() {
		expiresAt = now.Add(24 * time.Hour)
	}
	return s.withTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO push_subscriptions (
				request_id, event_id, endpoint, p256dh, auth,
				notified_on_deck, notified_up_next, created_at, updated_at, expires_at
			) VALUES ($1, $2, $3, $4, $5, FALSE, FALSE, $6, $7, $8)
			ON CONFLICT (request_id) DO UPDATE SET
				event_id = EXCLUDED.event_id,
				endpoint = EXCLUDED.endpoint,
				p256dh = EXCLUDED.p256dh,
				auth = EXCLUDED.auth,
				notified_on_deck = CASE WHEN push_subscriptions.endpoint = EXCLUDED.endpoint THEN push_subscriptions.notified_on_deck ELSE FALSE END,
				notified_up_next = CASE WHEN push_subscriptions.endpoint = EXCLUDED.endpoint THEN push_subscriptions.notified_up_next ELSE FALSE END,
				updated_at = EXCLUDED.updated_at,
				expires_at = EXCLUDED.expires_at`,
			sub.RequestID, sub.EventID, sub.Endpoint, sub.P256DH, sub.Auth,
			createdAt, updatedAt, expiresAt,
		)
		return err
	})
}

// DeletePushSubscription removes any Web Push subscription bound to requestID.
func (s *Store) DeletePushSubscription(ctx context.Context, requestID string) error {
	if requestID == "" {
		return nil
	}
	return s.withTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM push_subscriptions WHERE request_id = $1`, requestID)
		return err
	})
}

// ClaimPushNotification atomically transitions notified_on_deck or
// notified_up_next from FALSE to TRUE and returns the subscription row.
// Returns (nil, nil) when no row exists or the stage was already claimed.
func (s *Store) ClaimPushNotification(ctx context.Context, requestID, stage string) (*models.PushSubscription, error) {
	if requestID == "" {
		return nil, nil
	}
	var query string
	switch stage {
	case models.PushStageOnDeck:
		query = `
			UPDATE push_subscriptions
			SET notified_on_deck = TRUE, updated_at = $2
			WHERE request_id = $1 AND notified_on_deck = FALSE AND expires_at > $2
			RETURNING request_id, event_id, endpoint, p256dh, auth,
				notified_on_deck, notified_up_next, created_at, updated_at, expires_at`
	case models.PushStageUpNext:
		query = `
			UPDATE push_subscriptions
			SET notified_up_next = TRUE, updated_at = $2
			WHERE request_id = $1 AND notified_up_next = FALSE AND expires_at > $2
			RETURNING request_id, event_id, endpoint, p256dh, auth,
				notified_on_deck, notified_up_next, created_at, updated_at, expires_at`
	default:
		return nil, fmt.Errorf("unknown push stage %q: %w", stage, os.ErrInvalid)
	}

	now := time.Now().UTC()
	var claimed *models.PushSubscription
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var sub models.PushSubscription
		err := tx.QueryRow(ctx, query, requestID, now).Scan(
			&sub.RequestID, &sub.EventID, &sub.Endpoint, &sub.P256DH, &sub.Auth,
			&sub.NotifiedOnDeck, &sub.NotifiedUpNext, &sub.CreatedAt, &sub.UpdatedAt, &sub.ExpiresAt,
		)
		if isNotFound(err) {
			claimed = nil
			return nil
		}
		if err != nil {
			return err
		}
		claimed = &sub
		return nil
	})
	if err != nil {
		return nil, err
	}
	return claimed, nil
}
