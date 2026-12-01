package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"micup.live/server/internal/store"
)

// retireCompactedChanges runs while publication holds the songbook write fence.
// Validate the entire overlay so a concurrent write cannot be stranded under a
// retired track ID or treated as already applied to the new catalog.
func retireCompactedChanges(ctx context.Context, tx pgx.Tx, songbookID string, expected []store.CatalogChangeRevision) error {
	expectedByID := make(map[string]time.Time, len(expected))
	var cutoff time.Time
	for _, revision := range expected {
		expectedByID[revision.SongID] = revision.UpdatedAt
		if revision.UpdatedAt.After(cutoff) {
			cutoff = revision.UpdatedAt
		}
	}

	if err := verifyCatalogChangeRevisions(ctx, tx, songbookID, expectedByID); err != nil {
		return err
	}

	// A single marker retires even an overlay larger than the DSQL transaction
	// row limit. The active pointer and cutoff become visible together.
	return writeCatalogMarker(ctx, tx, songbookID, catalogCompactionCutoff, cutoff)
}

func writeCatalogMarker(ctx context.Context, tx pgx.Tx, songbookID, marker string, at time.Time) error {
	_, err := tx.Exec(ctx, `INSERT INTO catalog_changes (songbook_id, song_id, updated_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (songbook_id, song_id) DO UPDATE SET updated_at = EXCLUDED.updated_at`,
		songbookID, marker, at)
	if err != nil {
		return fmt.Errorf("write catalog marker %s: %w", marker, err)
	}
	return nil
}

func writePrivateLocationsMarker(ctx context.Context, tx pgx.Tx, songbookID, key string, at time.Time) error {
	raw, err := encodePrivateLocationsMarker(key)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO catalog_changes (songbook_id, song_id, song, deleted, clear, updated_at)
		VALUES ($1, $2, $3, $4, FALSE, $5)
		ON CONFLICT (songbook_id, song_id) DO UPDATE
		SET song = EXCLUDED.song,
		    deleted = EXCLUDED.deleted,
		    clear = FALSE,
		    updated_at = EXCLUDED.updated_at`,
		songbookID, catalogPrivateLocations, raw, key == "", at)
	if err != nil {
		return fmt.Errorf("write private locations marker: %w", err)
	}
	return nil
}

func readPrivateLocationsMarkerTx(ctx context.Context, tx pgx.Tx, songbookID string) (store.PrivateLocationsRef, error) {
	var songJSON []byte
	err := tx.QueryRow(ctx,
		`SELECT song FROM catalog_changes WHERE songbook_id = $1 AND song_id = $2`,
		songbookID, catalogPrivateLocations,
	).Scan(&songJSON)
	if isNotFound(err) {
		return store.PrivateLocationsRef{}, nil
	}
	if err != nil {
		return store.PrivateLocationsRef{}, fmt.Errorf("read private locations marker: %w", err)
	}
	key, err := decodePrivateLocationsMarker(songJSON)
	if err != nil {
		return store.PrivateLocationsRef{}, err
	}
	return store.PrivateLocationsRef{Committed: true, Key: key}, nil
}

func verifyCatalogChangeRevisions(ctx context.Context, tx pgx.Tx, songbookID string, expected map[string]time.Time) error {
	rows, err := tx.Query(ctx, `SELECT ch.song_id, ch.updated_at FROM catalog_changes ch
		LEFT JOIN catalog_changes cutoff ON cutoff.songbook_id = ch.songbook_id AND cutoff.song_id = $2
		WHERE ch.songbook_id = $1 AND ch.song_id NOT IN ($2, $3, $4)
		  AND (cutoff.updated_at IS NULL OR ch.updated_at > cutoff.updated_at)`,
		songbookID, catalogCompactionCutoff, catalogWriteClock, catalogPrivateLocations)
	if err != nil {
		return fmt.Errorf("read compaction revisions: %w", err)
	}
	defer rows.Close()

	var matched int
	for rows.Next() {
		var songID string
		var updatedAt time.Time
		if err := rows.Scan(&songID, &updatedAt); err != nil {
			return fmt.Errorf("scan compaction revision: %w", err)
		}
		if want, ok := expected[songID]; !ok || !want.Equal(updatedAt) {
			return store.ErrCatalogChangesConflict
		}
		matched++
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate compaction revisions: %w", err)
	}
	if matched != len(expected) {
		return store.ErrCatalogChangesConflict
	}
	return nil
}

// HasCatalogWork includes retired rows so scheduled compaction also retries
// interrupted physical cleanup.
func (s *Store) HasCatalogWork(ctx context.Context, songbookID string) (bool, error) {
	var hasWork bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM catalog_changes WHERE songbook_id = $1 AND song_id NOT IN ($2, $3, $4)
	)`, songbookID, catalogCompactionCutoff, catalogWriteClock, catalogPrivateLocations).Scan(&hasWork)
	return hasWork, err
}

// PurgeRetiredCatalogChanges deletes only revisions already made invisible by
// a committed cutoff. A replacement at the same key has a newer timestamp.
func (s *Store) PurgeRetiredCatalogChanges(ctx context.Context, songbookID string) error {
	const batchSize = 500
	var cutoff time.Time
	err := s.pool.QueryRow(ctx, `SELECT updated_at FROM catalog_changes WHERE songbook_id = $1 AND song_id = $2`,
		songbookID, catalogCompactionCutoff).Scan(&cutoff)
	if isNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load catalog cleanup cutoff: %w", err)
	}

	for {
		var deleted int64
		err := s.withTx(ctx, func(tx pgx.Tx) error {
			result, err := tx.Exec(ctx, `DELETE FROM catalog_changes
				WHERE songbook_id = $1 AND song_id NOT IN ($2, $3, $4) AND updated_at <= $5
				  AND song_id IN (SELECT song_id FROM catalog_changes
					WHERE songbook_id = $1 AND song_id NOT IN ($2, $3, $4) AND updated_at <= $5
					ORDER BY song_id LIMIT $6)`,
				songbookID, catalogCompactionCutoff, catalogWriteClock, catalogPrivateLocations, cutoff, batchSize)
			if err != nil {
				return fmt.Errorf("delete retired catalog changes: %w", err)
			}
			deleted = result.RowsAffected()
			return nil
		})
		if err != nil {
			return err
		}
		if deleted == 0 {
			return nil
		}
	}
}
