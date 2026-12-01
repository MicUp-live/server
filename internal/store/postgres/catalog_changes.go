package postgres

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

// This reserved row carries the publication cutoff in the same table as the
// overrides. It is never a song or an override exposed to a caller.
const (
	catalogCompactionCutoff = "__compacted__"
	catalogWriteClock       = "__catalog_write_clock__"
)

// PutCatalogChange stores or replaces one pending songbook delta.
func (s *Store) PutCatalogChange(ctx context.Context, change *models.CatalogChange) error {
	if change == nil || strings.TrimSpace(change.SongbookID) == "" || strings.TrimSpace(change.SongID) == "" ||
		change.SongID == catalogCompactionCutoff || change.SongID == catalogWriteClock {
		return fmt.Errorf("put catalog change: songbook and song are required")
	}
	requestedAt := change.UpdatedAt.UTC().Truncate(time.Microsecond)
	if requestedAt.IsZero() {
		requestedAt = s.currentTime().Truncate(time.Microsecond)
	}

	var songJSON []byte
	if change.Song != nil {
		var err error
		songJSON, err = marshalJSON(change.Song)
		if err != nil {
			return fmt.Errorf("put catalog change marshal song: %w", err)
		}
	}

	var writtenAt time.Time
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if err := checkSongbookWriteFence(ctx, tx, change.SongbookID); err != nil {
			return fmt.Errorf("put catalog change: %w", err)
		}
		if err := checkCatalogRevision(ctx, tx, change.SongbookID, change.SongID); err != nil {
			return err
		}
		var previous *time.Time
		if err := tx.QueryRow(ctx, `SELECT COALESCE(
			(SELECT updated_at FROM catalog_changes WHERE songbook_id = $1 AND song_id = $2),
			(SELECT MAX(updated_at) FROM catalog_changes WHERE songbook_id = $1)
		)`, change.SongbookID, catalogWriteClock).Scan(&previous); err != nil {
			return fmt.Errorf("read catalog override revision: %w", err)
		}
		writtenAt = requestedAt
		if previous != nil && !writtenAt.After(*previous) {
			writtenAt = previous.UTC().Add(time.Microsecond)
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO catalog_changes (songbook_id, song_id, song, deleted, clear, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (songbook_id, song_id) DO UPDATE
			SET song = EXCLUDED.song,
			    deleted = EXCLUDED.deleted,
			    clear = EXCLUDED.clear,
			    updated_at = EXCLUDED.updated_at`,
			change.SongbookID,
			change.SongID,
			songJSON,
			change.Deleted,
			change.Clear,
			writtenAt,
		)
		if err != nil {
			return fmt.Errorf("put catalog change: %w", err)
		}
		return writeCatalogMarker(ctx, tx, change.SongbookID, catalogWriteClock, writtenAt)
	})
	if err == nil {
		change.UpdatedAt = writtenAt
	}
	return err
}

// ListCatalogChanges lists pending deltas for one songbook.
func (s *Store) ListCatalogChanges(ctx context.Context, songbookID string) ([]*models.CatalogChange, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT ch.songbook_id, ch.song_id, ch.song, ch.deleted, ch.clear, ch.updated_at
		FROM catalog_changes ch
		LEFT JOIN catalog_changes cutoff ON cutoff.songbook_id = ch.songbook_id AND cutoff.song_id = $2
		WHERE ch.songbook_id = $1 AND ch.song_id NOT IN ($2, $3)
		  AND (cutoff.updated_at IS NULL OR ch.updated_at > cutoff.updated_at)
		ORDER BY ch.updated_at ASC, ch.song_id ASC`,
		songbookID, catalogCompactionCutoff, catalogWriteClock,
	)
	if err != nil {
		return nil, fmt.Errorf("list catalog changes: %w", err)
	}
	defer rows.Close()

	var changes []*models.CatalogChange
	for rows.Next() {
		var (
			ch       models.CatalogChange
			songJSON []byte
		)
		if err := rows.Scan(&ch.SongbookID, &ch.SongID, &songJSON, &ch.Deleted, &ch.Clear, &ch.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan catalog change: %w", err)
		}
		ch.UpdatedAt = ch.UpdatedAt.UTC()
		if len(songJSON) > 0 {
			var song models.Song
			if err := unmarshalJSON(songJSON, &song); err != nil {
				return nil, fmt.Errorf("unmarshal catalog change song: %w", err)
			}
			ch.Song = &song
		}
		changes = append(changes, &ch)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate catalog changes: %w", err)
	}
	return changes, nil
}

// ReadCatalogSnapshot reads a published pointer and its unabsorbed overrides in
// one statement, including the case where either set is empty.
func (s *Store) ReadCatalogSnapshot(ctx context.Context, songbookID string) (store.CatalogSnapshot, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT COALESCE(sb.catalog_version_id, ''), cutoff.updated_at, ch.song_id, ch.song, ch.deleted, ch.clear, ch.updated_at
		FROM songbooks sb
		LEFT JOIN catalog_changes cutoff ON cutoff.songbook_id = sb.id AND cutoff.song_id = $2
		LEFT JOIN catalog_changes ch ON ch.songbook_id = sb.id AND ch.song_id NOT IN ($2, $3)
		  AND (cutoff.updated_at IS NULL OR ch.updated_at > cutoff.updated_at)
		WHERE sb.id = $1 AND sb.deleting = FALSE
		ORDER BY ch.updated_at ASC, ch.song_id ASC`, songbookID, catalogCompactionCutoff, catalogWriteClock)
	if err != nil {
		return store.CatalogSnapshot{}, fmt.Errorf("read catalog snapshot: %w", err)
	}
	defer rows.Close()

	snapshot := store.CatalogSnapshot{Changes: []*models.CatalogChange{}}
	found := false
	for rows.Next() {
		found = true
		var (
			id             *string
			songJSON       []byte
			deleted, clear *bool
			cutoff         *time.Time
			updatedAt      *time.Time
		)
		if err := rows.Scan(&snapshot.VersionID, &cutoff, &id, &songJSON, &deleted, &clear, &updatedAt); err != nil {
			return store.CatalogSnapshot{}, fmt.Errorf("scan catalog snapshot: %w", err)
		}
		if cutoff != nil {
			snapshot.Cutoff = cutoff.UTC()
		}
		if id == nil {
			continue
		}
		change := &models.CatalogChange{SongbookID: songbookID, SongID: *id, Deleted: *deleted, Clear: *clear, UpdatedAt: updatedAt.UTC()}
		if len(songJSON) > 0 {
			var song models.Song
			if err := unmarshalJSON(songJSON, &song); err != nil {
				return store.CatalogSnapshot{}, fmt.Errorf("unmarshal catalog snapshot song: %w", err)
			}
			change.Song = &song
		}
		snapshot.Changes = append(snapshot.Changes, change)
	}
	if err := rows.Err(); err != nil {
		return store.CatalogSnapshot{}, fmt.Errorf("iterate catalog snapshot: %w", err)
	}
	if !found {
		return store.CatalogSnapshot{}, os.ErrNotExist
	}
	return snapshot, nil
}

func checkCatalogRevision(ctx context.Context, tx pgx.Tx, songbookID, songID string) error {
	revision, ok := store.CatalogRevisionFromContext(ctx)
	if !ok {
		return nil
	}
	var version string
	var cutoff, clear, target *time.Time
	err := tx.QueryRow(ctx, `SELECT COALESCE(sb.catalog_version_id, ''), cutoff.updated_at, cleared.updated_at, target.updated_at
		FROM songbooks sb LEFT JOIN catalog_changes cutoff ON cutoff.songbook_id = sb.id AND cutoff.song_id = $2
		LEFT JOIN catalog_changes cleared ON cleared.songbook_id = sb.id AND cleared.song_id = $3
		  AND (cutoff.updated_at IS NULL OR cleared.updated_at > cutoff.updated_at)
		LEFT JOIN catalog_changes target ON target.songbook_id = sb.id AND target.song_id = $4
		  AND (cutoff.updated_at IS NULL OR target.updated_at > cutoff.updated_at)
		WHERE sb.id = $1`, songbookID, catalogCompactionCutoff, models.CatalogClearSongID, songID).
		Scan(&version, &cutoff, &clear, &target)
	if err != nil {
		return fmt.Errorf("check catalog override base version: %w", err)
	}
	if version != revision.VersionID || !derefTime(cutoff).Equal(revision.Cutoff) ||
		!derefTime(clear).Equal(revision.Overrides[models.CatalogClearSongID]) ||
		!derefTime(target).Equal(revision.Overrides[songID]) {
		return store.ErrCatalogChangesConflict
	}
	return nil
}

// DeleteCatalogChange removes a pending delta after compaction or deletion cleanup.
// If updatedAt is non-zero, it preserves newer changes written during compaction.
func (s *Store) DeleteCatalogChange(ctx context.Context, songbookID, songID string, updatedAt time.Time) error {
	if songID == catalogCompactionCutoff || songID == catalogWriteClock {
		return fmt.Errorf("delete catalog change: reserved song id: %w", os.ErrInvalid)
	}
	deleteFn := func(execFn func(context.Context, string, ...any) error) error {
		if !updatedAt.IsZero() {
			ts := updatedAt.UTC().Truncate(time.Microsecond)
			return execFn(ctx, `
				DELETE FROM catalog_changes
				WHERE songbook_id = $1 AND song_id = $2 AND updated_at = $3`,
				songbookID, songID, ts,
			)
		}
		return execFn(ctx, `
			DELETE FROM catalog_changes
			WHERE songbook_id = $1 AND song_id = $2`,
			songbookID, songID,
		)
	}

	return s.withTx(ctx, func(tx pgx.Tx) error {
		if store.SongbookEditActorFromContext(ctx) != "" {
			if err := checkSongbookWriteFence(ctx, tx, songbookID); err != nil {
				return fmt.Errorf("delete catalog change: %w", err)
			}
		} else {
			var id string
			err := tx.QueryRow(ctx, `SELECT id FROM songbooks WHERE id = $1 FOR UPDATE`, songbookID).Scan(&id)
			if isNotFound(err) {
				return nil
			}
			if err != nil {
				return fmt.Errorf("lock catalog for override deletion: %w", err)
			}
		}
		if err := deleteFn(func(c context.Context, sql string, args ...any) error {
			_, err := tx.Exec(c, sql, args...)
			return err
		}); err != nil {
			return fmt.Errorf("delete catalog change: %w", err)
		}
		return nil
	})
}
