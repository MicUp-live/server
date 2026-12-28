package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

func (s *Store) CreateHostWalkup(ctx context.Context, req *models.SongRequest, reorderIDs []string, expected int64, maxActivePerSinger int, key, ownerID, route, requestHash string) (*store.QueueMutationResult, error) {
	if req == nil || req.ID == "" || req.Status != models.StatusAccepted || expected < 0 {
		return nil, fmt.Errorf("invalid versioned walk-up: %w", os.ErrInvalid)
	}
	if err := validateIdempotencyArgs(key, ownerID, route, req.EventID, requestHash); err != nil {
		return nil, err
	}
	if len(reorderIDs) > store.MaxAtomicQueueRows {
		return nil, fmt.Errorf("walk-up placement exceeds atomic limit: %w", os.ErrInvalid)
	}
	if err := validateReorderTarget(req.ID, reorderIDs); err != nil {
		return nil, err
	}
	commitReq := *req
	applyReorderRank(&commitReq, reorderIDs)
	idem := idempotencyRequest{key: key, ownerID: ownerID, route: route, entityID: req.EventID, requestHash: requestHash}
	var replay, committed *store.QueueMutationResult
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		now := s.currentTime()
		if result, found, err := loadIdempotencyTx(ctx, tx, key, ownerID, route, req.EventID, requestHash, now); found || err != nil {
			replay = result
			return err
		}

		var version int64
		err := tx.QueryRow(ctx, `
            UPDATE events SET queue_version = queue_version + 1, updated_at = $1
            WHERE id = $2 AND owner_id = $3 AND queue_version = $4
              AND status IN ('active', 'paused') AND restarting = FALSE AND deleting = FALSE
            RETURNING queue_version`, now, req.EventID, ownerID, expected).Scan(&version)
		if isNotFound(err) {
			return classifyEventMutationError(ctx, tx, req.EventID, &expected, false)
		}
		if err != nil {
			return err
		}

		if err := enforceSingerActiveLimitTx(ctx, tx, req.EventID, req, maxActivePerSinger); err != nil {
			return err
		}
		commitReq.UpdatedAt = now
		if err := insertRequestTx(ctx, tx, &commitReq, req.ID, req.Status, commitReq.Rank, req.CreatedAt, now); err != nil {
			if isUniqueViolation(err) {
				return &store.IdempotencyConflictError{}
			}
			return fmt.Errorf("insert host walk-up: %w", err)
		}
		if len(reorderIDs) > 0 {
			if err := applyReorderUpdatesTx(ctx, tx, req.EventID, reorderIDs, req.ID, now); err != nil {
				return err
			}
		}
		body, err := json.Marshal(&commitReq)
		if err != nil {
			return err
		}
		committed = &store.QueueMutationResult{StatusCode: 201, Body: body, QueueVersion: version}
		return insertIdempotencyTx(ctx, tx, key, ownerID, route, req.EventID, requestHash, committed, now.Add(idempotencyRetention))
	})
	var conflict *store.QueueVersionConflictError
	if errors.As(err, &conflict) {
		if result, found, replayErr := s.GetIdempotencyResult(ctx, key, ownerID, route, req.EventID, requestHash); found || replayErr != nil {
			return result, replayErr
		}
	}
	return s.resolveIdempotencyOutcome(ctx, idem, replay, committed, err, "add host walk-up")
}
