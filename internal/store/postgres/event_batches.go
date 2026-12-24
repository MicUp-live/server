package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

// dsqlBatchRows bounds every bulk write to one Aurora DSQL-safe transaction
// (DSQL caps rows modified per transaction at 3,000), as
// PurgeRetiredCatalogChanges does. A failure leaves earlier batches committed
// and the operation safe to retry.
const dsqlBatchRows = 500

// DeleteEvent deletes the event's requests in DSQL-sized transactions and
// removes the event row with the final partial batch. After a failure the
// event still exists with fewer requests, so retrying DeleteEvent resumes.
func (s *Store) DeleteEvent(ctx context.Context, id string) error {
	_, err := s.deleteEventInBatches(ctx, id)
	return err
}

func (s *Store) deleteEventInBatches(ctx context.Context, id string) (int, error) {
	for batches := 1; ; batches++ {
		var done bool
		err := s.withTx(ctx, func(tx pgx.Tx) error {
			var err error
			done, err = deleteEventBatchTx(ctx, tx, id)
			return err
		})
		if err != nil || done {
			return batches, err
		}
	}
}

func deleteEventBatchTx(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	pushTag, err := tx.Exec(ctx, `
		DELETE FROM push_subscriptions WHERE event_id = $1
		  AND request_id IN (SELECT request_id FROM push_subscriptions WHERE event_id = $1 ORDER BY request_id LIMIT $2)`,
		id, dsqlBatchRows)
	if err != nil {
		return false, fmt.Errorf("delete push subscriptions for event %s: %w", id, err)
	}
	if pushTag.RowsAffected() >= dsqlBatchRows {
		return false, nil
	}
	tag, err := tx.Exec(ctx, `
		DELETE FROM event_requests WHERE event_id = $1
		  AND id IN (SELECT id FROM event_requests WHERE event_id = $1 ORDER BY id LIMIT $2)`,
		id, dsqlBatchRows)
	if err != nil {
		return false, fmt.Errorf("delete requests for event %s: %w", id, err)
	}
	if tag.RowsAffected() >= dsqlBatchRows {
		return false, nil
	}
	if _, err := tx.Exec(ctx, `DELETE FROM events WHERE id = $1`, id); err != nil {
		return false, fmt.Errorf("delete event %s: %w", id, err)
	}
	return true, nil
}

// SetRequestsTTLByEvent sets or clears the retention expiration for an event's
// requests in DSQL-sized transactions. Every batch re-checks the event under
// FOR UPDATE, so a restart or resume between batches stops stale expiry.
func (s *Store) SetRequestsTTLByEvent(ctx context.Context, eventID string, expiresAt time.Time) error {
	_, err := s.setRequestsTTLInBatches(ctx, eventID, expiresAt)
	return err
}

func (s *Store) setRequestsTTLInBatches(ctx context.Context, eventID string, expiresAt time.Time) (int, error) {
	// Match the stored microsecond precision so IS DISTINCT FROM converges.
	target := nullTime(expiresAt.Truncate(time.Microsecond))
	for batches := 1; ; batches++ {
		var updated int64
		err := s.withTx(ctx, func(tx pgx.Tx) error {
			var err error
			updated, err = setRequestsTTLBatchTx(ctx, tx, eventID, expiresAt, target)
			return err
		})
		if err != nil || updated < dsqlBatchRows {
			return batches, err
		}
	}
}

func setRequestsTTLBatchTx(ctx context.Context, tx pgx.Tx, eventID string, expiresAt time.Time, target *time.Time) (int64, error) {
	skip, err := requestRetentionBlockedTx(ctx, tx, eventID, expiresAt)
	if err != nil || skip {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE event_requests SET expires_at = $1
		WHERE event_id = $2 AND id IN (
			SELECT id FROM event_requests
			WHERE event_id = $2 AND expires_at IS DISTINCT FROM $1
			ORDER BY id LIMIT $3)`,
		target, eventID, dsqlBatchRows)
	if err != nil {
		return 0, fmt.Errorf("set request retention for %s: %w", eventID, err)
	}
	return tag.RowsAffected(), nil
}

// requestRetentionBlockedTx reports whether expiry must not be applied: an
// active show keeps its requests, and a restart in progress is a conflict.
func requestRetentionBlockedTx(ctx context.Context, tx pgx.Tx, eventID string, expiresAt time.Time) (bool, error) {
	var status string
	var restarting bool
	err := tx.QueryRow(ctx, `SELECT status, restarting FROM events WHERE id = $1 FOR UPDATE`, eventID).Scan(&status, &restarting)
	if isNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("get event for retention: %w", err)
	}
	if restarting {
		return false, fmt.Errorf("set request retention for %s: restart in progress: %w", eventID, store.ErrAdmissionConflict)
	}
	return !expiresAt.IsZero() && status == string(models.EventStatusActive), nil
}
