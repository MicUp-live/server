package postgres

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

// ClearActiveRequests atomically archives every pending, accepted, or up_next
// request in the event's current session (leaving completed_at untouched so
// unperformed requests never pollute performance history) and bumps
// queue_version in the same transaction when any rows are archived.
// Assumes a live active queue stays well below Aurora DSQL's 3,000-row tx cap.
func (s *Store) ClearActiveRequests(ctx context.Context, eventID string) (int64, error) {
	if eventID == "" {
		return 0, fmt.Errorf("clear active requests: %w", os.ErrInvalid)
	}
	now := s.currentTime()
	var archived int64
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var deleting, restarting bool
		err := tx.QueryRow(ctx, `SELECT deleting, restarting FROM events WHERE id = $1 FOR UPDATE`, eventID).Scan(&deleting, &restarting)
		if isNotFound(err) {
			return fmt.Errorf("clear active requests: %w", os.ErrNotExist)
		}
		if err != nil {
			return fmt.Errorf("lock event for clear active requests: %w", err)
		}
		if deleting {
			return fmt.Errorf("clear active requests: %w", store.ErrEventDeleting)
		}
		if restarting {
			return fmt.Errorf("clear active requests: %w", store.ErrAdmissionConflict)
		}

		// Clean up push subscriptions for requests about to be archived.
		if _, err := tx.Exec(ctx, `
			DELETE FROM push_subscriptions
			WHERE event_id = $1 AND request_id IN (
				SELECT id FROM event_requests
				WHERE event_id = $1 AND `+currentSessionFilter+`
				  AND status IN ($2, $3, $4)
			)`,
			eventID,
			string(models.StatusPending),
			string(models.StatusAccepted),
			string(models.StatusUpNext),
		); err != nil {
			return fmt.Errorf("delete push subscriptions on clear: %w", err)
		}

		tag, err := tx.Exec(ctx, `
			UPDATE event_requests
			SET status = $5, updated_at = $6
			WHERE event_id = $1 AND `+currentSessionFilter+`
			  AND status IN ($2, $3, $4)`,
			eventID,
			string(models.StatusPending),
			string(models.StatusAccepted),
			string(models.StatusUpNext),
			string(models.StatusArchived),
			now,
		)
		if err != nil {
			return fmt.Errorf("archive active requests for event %s: %w", eventID, err)
		}
		archived = tag.RowsAffected()
		if archived > 0 {
			if _, err := tx.Exec(ctx, `
				UPDATE events SET queue_version = queue_version + 1, updated_at = $2
				WHERE id = $1`, eventID, now); err != nil {
				return fmt.Errorf("bump queue version on clear: %w", err)
			}
		}
		return nil
	})
	return archived, err
}
