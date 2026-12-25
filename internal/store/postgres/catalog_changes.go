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

// Reserved marker rows stored in catalog_changes alongside pending overrides.
// They are never exposed as songs or user overrides.
const (
	catalogCompactionCutoff = "__compacted__"
	catalogWriteClock       = "__catalog_write_clock__"
	catalogPrivateLocations = "__private_locations__"
)

type privateLocationsMarker struct {
	Key string `json:"key,omitempty"`
}

func isReservedCatalogMarker(songID string) bool {
	return songID == catalogCompactionCutoff || songID == catalogWriteClock || songID == catalogPrivateLocations
}

func decodePrivateLocationsMarker(raw []byte) (string, error) {
	if len(raw) == 0 {
		return "", nil
	}
	var marker privateLocationsMarker
	if err := unmarshalJSON(raw, &marker); err != nil {
		return "", fmt.Errorf("unmarshal private locations marker: %w", err)
	}
	return marker.Key, nil
}

func encodePrivateLocationsMarker(key string) ([]byte, error) {
	raw, err := marshalJSON(privateLocationsMarker{Key: key})
	if err != nil {
		return nil, fmt.Errorf("marshal private locations marker: %w", err)
	}
	return raw, nil
}

// PutCatalogChange stores or replaces one pending songbook delta.
func (s *Store) PutCatalogChange(ctx context.Context, change *models.CatalogChange) error {
	if change == nil || strings.TrimSpace(change.SongbookID) == "" || strings.TrimSpace(change.SongID) == "" ||
		isReservedCatalogMarker(change.SongID) {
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
		if err := tx.QueryRow(ctx, `SELECT GREATEST(
			(SELECT updated_at FROM catalog_changes WHERE songbook_id = $1 AND song_id = $2),
			(SELECT MAX(updated_at) FROM catalog_changes WHERE songbook_id = $1),
			(SELECT updated_at FROM songbooks WHERE id = $1)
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
		if err := writeCatalogMarker(ctx, tx, change.SongbookID, catalogWriteClock, writtenAt); err != nil {
			return err
		}
		// Advance songbooks.updated_at so live show catalog_revision reflects mid-show song edits.
		if _, err := tx.Exec(ctx, `UPDATE songbooks SET updated_at = $1 WHERE id = $2`, writtenAt, change.SongbookID); err != nil {
			return fmt.Errorf("touch songbook updated_at: %w", err)
		}
		return nil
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
		WHERE ch.songbook_id = $1 AND ch.song_id NOT IN ($2, $3, $4)
		  AND (cutoff.updated_at IS NULL OR ch.updated_at > cutoff.updated_at)
		ORDER BY ch.updated_at ASC, ch.song_id ASC`,
		songbookID, catalogCompactionCutoff, catalogWriteClock, catalogPrivateLocations,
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

// ReadCatalogSnapshot reads a published pointer, private locations pointer, and
// its unabsorbed overrides in one statement, including the case where either set is empty.
func (s *Store) ReadCatalogSnapshot(ctx context.Context, songbookID string) (store.CatalogSnapshot, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT COALESCE(sb.catalog_version_id, ''), cutoff.updated_at,
		       priv.song_id IS NOT NULL, priv.song,
		       ch.song_id, ch.song, ch.deleted, ch.clear, ch.updated_at
		FROM songbooks sb
		LEFT JOIN catalog_changes cutoff ON cutoff.songbook_id = sb.id AND cutoff.song_id = $2
		LEFT JOIN catalog_changes priv ON priv.songbook_id = sb.id AND priv.song_id = $4
		LEFT JOIN catalog_changes ch ON ch.songbook_id = sb.id AND ch.song_id NOT IN ($2, $3, $4)
		  AND (cutoff.updated_at IS NULL OR ch.updated_at > cutoff.updated_at)
		WHERE sb.id = $1 AND sb.deleting = FALSE
		ORDER BY ch.updated_at ASC, ch.song_id ASC`,
		songbookID, catalogCompactionCutoff, catalogWriteClock, catalogPrivateLocations)
	if err != nil {
		return store.CatalogSnapshot{}, fmt.Errorf("read catalog snapshot: %w", err)
	}
	defer rows.Close()

	snapshot := store.CatalogSnapshot{Changes: []*models.CatalogChange{}}
	found := false
	for rows.Next() {
		var (
			id             *string
			privCommitted  bool
			privSong       []byte
			songJSON       []byte
			deleted, clear *bool
			cutoff         *time.Time
			updatedAt      *time.Time
		)
		if err := rows.Scan(&snapshot.VersionID, &cutoff, &privCommitted, &privSong, &id, &songJSON, &deleted, &clear, &updatedAt); err != nil {
			return store.CatalogSnapshot{}, fmt.Errorf("scan catalog snapshot: %w", err)
		}
		if !found {
			if err := initCatalogSnapshotHeader(&snapshot, cutoff, privCommitted, privSong); err != nil {
				return store.CatalogSnapshot{}, err
			}
			found = true
		}
		if id == nil {
			continue
		}
		change, err := decodeCatalogSnapshotChange(songbookID, *id, songJSON, *deleted, *clear, updatedAt.UTC())
		if err != nil {
			return store.CatalogSnapshot{}, err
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

func initCatalogSnapshotHeader(snapshot *store.CatalogSnapshot, cutoff *time.Time, privCommitted bool, privSong []byte) error {
	if cutoff != nil {
		snapshot.Cutoff = cutoff.UTC()
	}
	if privCommitted {
		privKey, err := decodePrivateLocationsMarker(privSong)
		if err != nil {
			return err
		}
		snapshot.PrivateLocations = store.PrivateLocationsRef{Committed: true, Key: privKey}
	}
	return nil
}

func decodeCatalogSnapshotChange(songbookID, songID string, songJSON []byte, deleted, clear bool, updatedAt time.Time) (*models.CatalogChange, error) {
	change := &models.CatalogChange{SongbookID: songbookID, SongID: songID, Deleted: deleted, Clear: clear, UpdatedAt: updatedAt}
	if len(songJSON) > 0 {
		var song models.Song
		if err := unmarshalJSON(songJSON, &song); err != nil {
			return nil, fmt.Errorf("unmarshal catalog snapshot song: %w", err)
		}
		change.Song = &song
	}
	return change, nil
}

func checkCatalogRevision(ctx context.Context, tx pgx.Tx, songbookID, songID string) error {
	revision, ok := store.CatalogRevisionFromContext(ctx)
	if !ok {
		return nil
	}
	var version string
	var cutoff, clear, target *time.Time
	var privCommitted bool
	var privSong []byte
	err := tx.QueryRow(ctx, `SELECT COALESCE(sb.catalog_version_id, ''), cutoff.updated_at, cleared.updated_at, target.updated_at,
		       priv.song_id IS NOT NULL, priv.song
		FROM songbooks sb LEFT JOIN catalog_changes cutoff ON cutoff.songbook_id = sb.id AND cutoff.song_id = $2
		LEFT JOIN catalog_changes cleared ON cleared.songbook_id = sb.id AND cleared.song_id = $3
		  AND (cutoff.updated_at IS NULL OR cleared.updated_at > cutoff.updated_at)
		LEFT JOIN catalog_changes target ON target.songbook_id = sb.id AND target.song_id = $4
		  AND (cutoff.updated_at IS NULL OR target.updated_at > cutoff.updated_at)
		LEFT JOIN catalog_changes priv ON priv.songbook_id = sb.id AND priv.song_id = $5
		WHERE sb.id = $1`, songbookID, catalogCompactionCutoff, models.CatalogClearSongID, songID, catalogPrivateLocations).
		Scan(&version, &cutoff, &clear, &target, &privCommitted, &privSong)
	if err != nil {
		return fmt.Errorf("check catalog override base version: %w", err)
	}
	var privKey string
	if privCommitted {
		privKey, err = decodePrivateLocationsMarker(privSong)
		if err != nil {
			return err
		}
	}
	if version != revision.VersionID || !derefTime(cutoff).Equal(revision.Cutoff) ||
		privCommitted != revision.PrivateLocations.Committed || privKey != revision.PrivateLocations.Key ||
		!derefTime(clear).Equal(revision.Overrides[models.CatalogClearSongID]) ||
		!derefTime(target).Equal(revision.Overrides[songID]) {
		return store.ErrCatalogChangesConflict
	}
	return nil
}

// GetPrivateLocations returns the committed private locations pointer for one songbook.
func (s *Store) GetPrivateLocations(ctx context.Context, songbookID string) (store.PrivateLocationsRef, error) {
	var songJSON []byte
	err := s.pool.QueryRow(ctx,
		`SELECT song FROM catalog_changes WHERE songbook_id = $1 AND song_id = $2`,
		songbookID, catalogPrivateLocations,
	).Scan(&songJSON)
	if isNotFound(err) {
		return store.PrivateLocationsRef{}, nil
	}
	if err != nil {
		return store.PrivateLocationsRef{}, fmt.Errorf("get private locations: %w", err)
	}
	key, err := decodePrivateLocationsMarker(songJSON)
	if err != nil {
		return store.PrivateLocationsRef{}, err
	}
	return store.PrivateLocationsRef{Committed: true, Key: key}, nil
}

// ListActivePrivateLocations returns every songbook's committed private locations pointer.
func (s *Store) ListActivePrivateLocations(ctx context.Context) (map[string]store.PrivateLocationsRef, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT songbook_id, song FROM catalog_changes WHERE song_id = $1`,
		catalogPrivateLocations,
	)
	if err != nil {
		return nil, fmt.Errorf("list active private locations: %w", err)
	}
	defer rows.Close()

	refs := make(map[string]store.PrivateLocationsRef)
	for rows.Next() {
		var songbookID string
		var songJSON []byte
		if err := rows.Scan(&songbookID, &songJSON); err != nil {
			return nil, fmt.Errorf("scan active private locations: %w", err)
		}
		key, err := decodePrivateLocationsMarker(songJSON)
		if err != nil {
			return nil, err
		}
		refs[songbookID] = store.PrivateLocationsRef{Committed: true, Key: key}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate active private locations: %w", err)
	}
	return refs, nil
}

// DeleteCatalogChange removes a pending delta after compaction or deletion cleanup.
// If updatedAt is non-zero, it preserves newer changes written during compaction.
func (s *Store) DeleteCatalogChange(ctx context.Context, songbookID, songID string, updatedAt time.Time) error {
	if isReservedCatalogMarker(songID) {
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

// ListSongbooksWithCatalogChanges returns distinct songbook IDs that currently
// have uncompacted overlay rows or retired rows awaiting physical cleanup.
func (s *Store) ListSongbooksWithCatalogChanges(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT songbook_id FROM catalog_changes WHERE song_id NOT IN ($1, $2, $3) ORDER BY songbook_id`,
		catalogCompactionCutoff, catalogWriteClock, catalogPrivateLocations,
	)
	if err != nil {
		return nil, fmt.Errorf("list songbooks with catalog changes: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list songbooks with catalog changes: %w", err)
	}
	return ids, nil
}
