package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

func checkSongbookHostFence(ctx context.Context, tx pgx.Tx) error {
	fence, ok := store.SongbookHostFenceFromContext(ctx)
	if !ok {
		return nil
	}
	var ownerID string
	var deleting bool
	err := tx.QueryRow(ctx, `SELECT owner_id, deleting FROM songbooks WHERE id = $1 FOR UPDATE`, fence.SongbookID).Scan(&ownerID, &deleting)
	if err != nil {
		if isNotFound(err) {
			return os.ErrNotExist
		}
		return fmt.Errorf("check songbook host fence: %w", err)
	}
	if deleting {
		return store.ErrSongbookDeleting
	}
	if fence.IsOwner {
		if ownerID != fence.ActorID {
			return store.ErrPermissionDenied
		}
		return nil
	}
	var canHost bool
	err = tx.QueryRow(ctx, `SELECT can_host_shows FROM songbook_grants WHERE songbook_id = $1 AND user_id = $2 FOR UPDATE`, fence.SongbookID, fence.ActorID).Scan(&canHost)
	if err != nil {
		if isNotFound(err) {
			return store.ErrPermissionDenied
		}
		return fmt.Errorf("check songbook host grant: %w", err)
	}
	if !canHost {
		return store.ErrPermissionDenied
	}
	return nil
}

func classifyRestartWriteError(ctx context.Context, tx pgx.Tx, eventID string, expectedVersion int64) error {
	var deleting bool
	var queueVersion int64
	err := tx.QueryRow(ctx, `SELECT deleting, queue_version FROM events WHERE id = $1`, eventID).Scan(&deleting, &queueVersion)
	if err != nil {
		if isNotFound(err) {
			return fmt.Errorf("queue restart write: %w", os.ErrNotExist)
		}
		return fmt.Errorf("queue restart write: %w", err)
	}
	if deleting {
		return store.ErrEventDeleting
	}
	if queueVersion != expectedVersion {
		return &store.QueueVersionConflictError{Current: queueVersion, Expected: expectedVersion}
	}
	return fmt.Errorf("queue restart write: %w", store.ErrAdmissionConflict)
}

func bumpRestartVersionTx(ctx context.Context, tx pgx.Tx, eventID string, expectedVersion int64, now time.Time) error {
	tag, err := tx.Exec(ctx, `
		UPDATE events SET queue_version = queue_version + 1, updated_at = $1
		WHERE id = $2 AND restarting = TRUE AND deleting = FALSE AND queue_version = $3`,
		now, eventID, expectedVersion)
	if err != nil {
		return fmt.Errorf("queue restart write: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return classifyRestartWriteError(ctx, tx, eventID, expectedVersion)
	}
	return nil
}

// BeginQueueRestart closes admission before any old request is archived.
func (s *Store) BeginQueueRestart(ctx context.Context, event *models.Event) error {
	if event == nil || event.ID == "" {
		return fmt.Errorf("begin queue restart: %w", os.ErrInvalid)
	}
	return s.withTx(ctx, func(tx pgx.Tx) error {
		if err := checkSongbookHostFence(ctx, tx); err != nil {
			return err
		}
		now := s.currentTime()
		tag, err := tx.Exec(ctx, `
			UPDATE events
			SET status = $1, restarting = TRUE, updated_at = $2, expires_at = NULL, queue_version = queue_version + 1
			WHERE id = $3 AND restarting = FALSE AND deleting = FALSE AND queue_version = $4`,
			string(models.EventStatusEnded), now, event.ID, event.QueueVersion)
		if err != nil {
			return fmt.Errorf("queue restart write: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return classifyRestartWriteError(ctx, tx, event.ID, event.QueueVersion)
		}
		return nil
	})
}

// ArchiveRestartBatch marks the batch's waiting requests archived (never
// performed), clears retention on the session's history, and advances
// queue_version atomically while the restart barrier is held. Each status
// group is one set-based UPDATE fenced on the status the caller read, so a
// 500-row batch costs a handful of statements.
func (s *Store) ArchiveRestartBatch(ctx context.Context, eventID string, expectedVersion int64, requests []*models.SongRequest) error {
	if err := validateArchiveRestartRequests(eventID, requests); err != nil {
		return err
	}
	groups := groupRestartArchive(requests)

	return s.withTx(ctx, func(tx pgx.Tx) error {
		now := s.currentTime()
		if err := bumpRestartVersionTx(ctx, tx, eventID, expectedVersion, now); err != nil {
			return err
		}
		for _, group := range groups {
			if err := archiveRestartGroupTx(ctx, tx, eventID, group, now); err != nil {
				return err
			}
		}
		return nil
	})
}

type restartArchiveGroup struct {
	status models.RequestStatus
	ids    []string
}

func groupRestartArchive(requests []*models.SongRequest) []restartArchiveGroup {
	var groups []restartArchiveGroup
	index := make(map[models.RequestStatus]int)
	for _, req := range requests {
		i, ok := index[req.Status]
		if !ok {
			i = len(groups)
			index[req.Status] = i
			groups = append(groups, restartArchiveGroup{status: req.Status})
		}
		groups[i].ids = append(groups[i].ids, req.ID)
	}
	return groups
}

func restartArchiveTarget(status models.RequestStatus) models.RequestStatus {
	switch status {
	case models.StatusPending, models.StatusAccepted, models.StatusUpNext:
		return models.StatusArchived
	default:
		return status
	}
}

func validateArchiveRestartRequests(eventID string, requests []*models.SongRequest) error {
	if eventID == "" || len(requests) == 0 {
		return fmt.Errorf("archive restart batch: %w", os.ErrInvalid)
	}
	seen := make(map[string]bool, len(requests))
	for _, req := range requests {
		if req == nil || req.ID == "" || req.EventID != eventID || seen[req.ID] {
			return fmt.Errorf("archive restart request: %w", os.ErrInvalid)
		}
		seen[req.ID] = true
	}
	return nil
}

// archiveRestartGroupTx keeps performed history intact: a completed row only
// gains a missing completed_at (its last update, else creation), while
// waiting rows become archived without a completion time.
func archiveRestartGroupTx(ctx context.Context, tx pgx.Tx, eventID string, group restartArchiveGroup, now time.Time) error {
	tag, err := tx.Exec(ctx, `
		UPDATE event_requests
		SET status = $1, updated_at = $2, expires_at = NULL,
			completed_at = CASE WHEN status = $3 THEN COALESCE(completed_at, updated_at, created_at) ELSE completed_at END
		WHERE event_id = $4 AND id = ANY($5::text[]) AND status = $6`,
		string(restartArchiveTarget(group.status)), now, string(models.StatusCompleted), eventID, group.ids, string(group.status))
	if err != nil {
		return fmt.Errorf("queue restart write: %w", err)
	}
	if tag.RowsAffected() != int64(len(group.ids)) {
		return fmt.Errorf("queue restart write: %s request status conflict or missing: %w", group.status, store.ErrAdmissionConflict)
	}
	return nil
}

// ListRestartSlots returns nil because PostgreSQL stores no separate singer-slot items.
func (s *Store) ListRestartSlots(ctx context.Context, eventID string) ([]string, error) {
	if eventID == "" {
		return nil, fmt.Errorf("list restart slots: %w", os.ErrInvalid)
	}
	return nil, nil
}

// DeleteRestartSlots verifies event restart state and version and advances queue_version.
func (s *Store) DeleteRestartSlots(ctx context.Context, eventID string, expectedVersion int64, slotIDs []string) error {
	if eventID == "" || len(slotIDs) == 0 {
		return fmt.Errorf("delete restart slots: %w", os.ErrInvalid)
	}
	return s.withTx(ctx, func(tx pgx.Tx) error {
		return bumpRestartVersionTx(ctx, tx, eventID, expectedVersion, s.currentTime())
	})
}

// FinishQueueRestart reopens the event as a new show session at round 1 and
// clears the restart barrier atomically. Earlier sessions' requests stay
// stored but leave the live queue, placement, and turn counts.
func (s *Store) FinishQueueRestart(ctx context.Context, eventID string, expectedVersion int64) error {
	if eventID == "" {
		return fmt.Errorf("finish queue restart: %w", os.ErrInvalid)
	}
	return s.withTx(ctx, func(tx pgx.Tx) error {
		if err := checkSongbookHostFence(ctx, tx); err != nil {
			return err
		}
		now := s.currentTime()
		tag, err := tx.Exec(ctx, `
			UPDATE events
			SET status = $1, restarting = FALSE, ended_at = NULL, expires_at = NULL, updated_at = $2, queue_version = queue_version + 1,
				current_session_id = $5, current_round = 1
			WHERE id = $3 AND restarting = TRUE AND deleting = FALSE AND queue_version = $4`,
			string(models.EventStatusActive), now, eventID, expectedVersion, uuid.NewString())
		if err != nil {
			return fmt.Errorf("queue restart write: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return classifyRestartWriteError(ctx, tx, eventID, expectedVersion)
		}
		return nil
	})
}

// DetachEventFromSongbook ends and detaches a collaborator's event from a songbook being deleted,
// preserving event and queue history under the event host's retention policy.
func (s *Store) DetachEventFromSongbook(ctx context.Context, eventID, songbookID, songbookName string, retention time.Duration) (*models.Event, error) {
	if retention <= 0 {
		retention = 14 * 24 * time.Hour
	}
	trimmedName := strings.TrimSpace(songbookName)
	const maxAttempts = 5
	for attempt := 0; attempt < maxAttempts; attempt++ {
		result, conflict, err := s.detachEventOnce(ctx, eventID, songbookID, trimmedName, retention)
		if err != nil {
			return nil, err
		}
		if !conflict {
			return result, nil
		}
	}
	return nil, fmt.Errorf("detach event %s from songbook %s: exceeded conflict retries", eventID, songbookID)
}

func resolveDetachRetention(ev *models.Event, now time.Time, retention time.Duration) (time.Time, int64, time.Time) {
	endedAt := now
	if ev.EndedAt != nil {
		endedAt = *ev.EndedAt
	}
	ttl := ev.PendingDetachTTL
	if ttl == 0 {
		ttl = ev.TTL
	}
	if ttl == 0 {
		ttl = endedAt.Add(retention).Unix()
	}
	return endedAt, ttl, time.Unix(ttl, 0).UTC()
}

func (s *Store) detachEventOnce(ctx context.Context, eventID, songbookID, trimmedName string, retention time.Duration) (*models.Event, bool, error) {
	var result *models.Event
	var conflict bool

	err := s.withTx(ctx, func(tx pgx.Tx) error {
		conflict = false
		result = nil
		row := tx.QueryRow(ctx, `SELECT `+eventSelectColumns+` FROM events WHERE id = $1`, eventID)
		ev, err := scanEvent(row)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if ev.SongbookID != songbookID {
			result = ev
			return nil
		}

		now := s.currentTime()
		endedAt, ttl, expiresAt := resolveDetachRetention(ev, now, retention)

		tag, err := tx.Exec(ctx, `
			UPDATE events
			SET status = $1,
				songbook_id = NULL,
				detached_songbook_name = $2,
				ended_at = $3,
				restarting = FALSE,
				detaching = FALSE,
				pending_detach_expires_at = NULL,
				expires_at = $4,
				updated_at = $5,
				metadata_version = metadata_version + 1,
				queue_version = queue_version + 1
			WHERE id = $6
				AND songbook_id = $7
				AND queue_version = $8
				AND metadata_version = $9`,
			string(models.EventStatusEnded),
			trimmedName,
			endedAt,
			expiresAt,
			now,
			ev.ID,
			songbookID,
			ev.QueueVersion,
			ev.MetadataVersion,
		)
		if err != nil {
			return fmt.Errorf("detach event %s from songbook %s: %w", eventID, songbookID, err)
		}
		if tag.RowsAffected() == 0 {
			conflict = true
			return nil
		}

		if _, err := tx.Exec(ctx, `UPDATE event_requests SET expires_at = $1 WHERE event_id = $2`, expiresAt, ev.ID); err != nil {
			return fmt.Errorf("set retention on detached event %s: %w", ev.ID, err)
		}

		ev.Status = models.EventStatusEnded
		ev.SongbookID = ""
		ev.DetachedSongbookName = trimmedName
		ev.EndedAt = &endedAt
		ev.Restarting = false
		ev.Detaching = false
		ev.PendingDetachTTL = 0
		ev.TTL = ttl
		ev.UpdatedAt = now
		ev.MetadataVersion++
		ev.QueueVersion++
		result = ev
		return nil
	})
	return result, conflict, err
}
