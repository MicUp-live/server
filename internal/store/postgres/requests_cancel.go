package postgres

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

// CancelRequestBySinger withdraws a request only while it is still pending or
// accepted. The status predicate lives in the UPDATE itself, so a host call to
// stage or completion that commits between the singer's read and this write
// cannot be overwritten.
func (s *Store) CancelRequestBySinger(ctx context.Context, eventID, requestID string) error {
	if eventID == "" || requestID == "" {
		return fmt.Errorf("event ID and request ID are required to cancel a request: %w", os.ErrInvalid)
	}
	now := s.currentTime()
	return s.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE event_requests SET status = $1, updated_at = $2
			WHERE id = $3 AND event_id = $4 AND status IN ($5, $6)`,
			string(models.StatusCancelled), now, requestID, eventID,
			string(models.StatusPending), string(models.StatusAccepted))
		if err != nil {
			return fmt.Errorf("cancel song request %s: %w", requestID, err)
		}
		if tag.RowsAffected() == 0 {
			return classifySingerCancelMissTx(ctx, tx, eventID, requestID)
		}
		_, err = bumpEventVersionForMutationTx(ctx, tx, eventID, nil, now)
		return err
	})
}

func classifySingerCancelMissTx(ctx context.Context, tx pgx.Tx, eventID, requestID string) error {
	var status string
	err := tx.QueryRow(ctx, `SELECT status FROM event_requests WHERE id = $1 AND event_id = $2`, requestID, eventID).Scan(&status)
	if isNotFound(err) {
		return os.ErrNotExist
	}
	if err != nil {
		return fmt.Errorf("load song request %s after cancel miss: %w", requestID, err)
	}
	// Match the queue service's non-racy classification: only a request the
	// host has called to stage is "already called"; terminal requests are gone.
	if models.RequestStatus(status) == models.StatusUpNext {
		return store.ErrRequestAlreadyCalled
	}
	return os.ErrNotExist
}
