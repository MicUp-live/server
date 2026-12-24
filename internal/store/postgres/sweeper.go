package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

const sweepEventsTable = "events"

// expiredRowTargets are swept after events. Each statement deletes at most
// dsqlBatchRows rows whose expires_at is at or before $1.
var expiredRowTargets = []struct {
	table string
	query string
	// endedStatus passes models.EventStatusEnded as $3.
	endedStatus bool
}{
	{
		// Requests past retention of ended shows that survive (or are gone).
		// Live, restarting, and detaching shows keep theirs even if a stale
		// expires_at remains.
		table: "event_requests",
		query: `DELETE FROM event_requests WHERE id IN (
			SELECT r.id FROM event_requests r
			WHERE r.expires_at <= $1
			  AND NOT EXISTS (SELECT 1 FROM events e WHERE e.id = r.event_id AND (e.status <> $3 OR e.restarting OR e.detaching))
			LIMIT $2)`,
		endedStatus: true,
	},
	{table: "auth_sessions", query: `DELETE FROM auth_sessions WHERE token_hash IN (
		SELECT token_hash FROM auth_sessions WHERE expires_at <= $1 LIMIT $2)`},
	{table: "webauthn_sessions", query: `DELETE FROM webauthn_sessions WHERE session_id IN (
		SELECT session_id FROM webauthn_sessions WHERE expires_at <= $1 LIMIT $2)`},
	{table: "idempotency_records", query: `DELETE FROM idempotency_records WHERE idempotency_key IN (
		SELECT idempotency_key FROM idempotency_records WHERE expires_at <= $1 LIMIT $2)`},
	{table: "rate_limits", query: `DELETE FROM rate_limits WHERE bucket_key IN (
		SELECT bucket_key FROM rate_limits WHERE expires_at <= $1 LIMIT $2)`},
	{table: "push_subscriptions", query: `DELETE FROM push_subscriptions WHERE request_id IN (
		SELECT request_id FROM push_subscriptions WHERE expires_at <= $1 LIMIT $2)`},
}

// SweepExpiredRows deletes rows past expires_at in DSQL-sized transactions:
// ended events past retention (with their requests, through the same batched
// path as DeleteEvent), then expired requests, sessions, idempotency records,
// and rate-limit buckets. When ctx ends first it reports Complete=false and no
// error; every step is idempotent, so the next run resumes.
func (s *Store) SweepExpiredRows(ctx context.Context, now time.Time) (store.ExpiredRowSweepReport, error) {
	report := store.ExpiredRowSweepReport{Deleted: make(map[string]int64, len(expiredRowTargets)+1)}
	err := s.sweepExpiredEvents(ctx, now, report.Deleted)
	for _, target := range expiredRowTargets {
		if err != nil {
			break
		}
		var deleted int64
		args := []any{now, dsqlBatchRows}
		if target.endedStatus {
			args = append(args, string(models.EventStatusEnded))
		}
		deleted, err = s.deleteExpiredInBatches(ctx, target.query, args)
		report.Deleted[target.table] = deleted
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return report, nil
	}
	if err != nil {
		return report, err
	}
	report.Complete = true
	return report, nil
}

func (s *Store) deleteExpiredInBatches(ctx context.Context, query string, args []any) (int64, error) {
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		var affected int64
		err := s.withTx(ctx, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, query, args...)
			affected = tag.RowsAffected()
			return err
		})
		if err != nil {
			return total, fmt.Errorf("sweep expired rows: %w", err)
		}
		total += affected
		if affected < dsqlBatchRows {
			return total, nil
		}
	}
}

func (s *Store) sweepExpiredEvents(ctx context.Context, now time.Time, deleted map[string]int64) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		ids, err := s.listExpiredEventIDs(ctx, now)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := s.sweepExpiredEvent(ctx, id, now, deleted); err != nil {
				return err
			}
		}
		if len(ids) < dsqlBatchRows {
			return nil
		}
	}
}

// expiredEventPredicate selects ended shows past retention that no restart or
// songbook detach is currently changing. Deleting shows match too, so an
// interrupted sweep resumes.
const expiredEventPredicate = `expires_at <= $1 AND status = $2 AND restarting = FALSE AND detaching = FALSE`

func (s *Store) listExpiredEventIDs(ctx context.Context, now time.Time) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT id FROM events WHERE `+expiredEventPredicate+` LIMIT $3`,
		now, string(models.EventStatusEnded), dsqlBatchRows)
	if err != nil {
		return nil, fmt.Errorf("list expired events: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list expired events: %w", err)
	}
	return ids, nil
}

// sweepExpiredEvent first claims the show with the deletion barrier, re-checking
// expiry under the row lock, so a host restart that commits first keeps it and
// one that comes later is refused by the barrier.
func (s *Store) sweepExpiredEvent(ctx context.Context, id string, now time.Time, deleted map[string]int64) error {
	var claimed bool
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE events SET deleting = TRUE WHERE id = $3 AND `+expiredEventPredicate,
			now, string(models.EventStatusEnded), id)
		claimed = tag.RowsAffected() == 1
		return err
	})
	if err != nil {
		return fmt.Errorf("claim expired event %s: %w", id, err)
	}
	if !claimed {
		return nil
	}
	if _, err := s.deleteEventInBatches(ctx, id); err != nil {
		return err
	}
	deleted[sweepEventsTable]++
	return nil
}
