package catalog

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

const catalogOverrideResponseBudget = 2 << 20

// SnapshotPage pins continuation pages to the version and override revisions
// returned by the initial manifest call.
type SnapshotPage struct {
	Offset   int
	Revision string
}

func (s *Service) snapshotStore() store.CatalogSnapshotStore {
	snapshots, _ := s.CatalogChanges.(store.CatalogSnapshotStore)
	return snapshots
}

// GetManagedCatalogSnapshot returns the manifest metadata and the corresponding
// pending overrides. Assets for the selected version are immutable.
func (s *Service) GetManagedCatalogSnapshot(ctx context.Context, songbookID, actorID string, page SnapshotPage) (map[string]any, error) {
	book, err := s.editableSongbook(ctx, songbookID, actorID)
	if err != nil {
		return nil, err
	}
	return s.catalogSnapshotManifest(ctx, book, false, page)
}

// GetPublicCatalogSnapshot returns only public song fields and honors the same
// discovery rules as the individual manifest and override endpoints.
func (s *Service) GetPublicCatalogSnapshot(ctx context.Context, identifier, eventRef string, page SnapshotPage) (map[string]any, error) {
	book, err := s.resolvePublicSongbook(ctx, identifier, eventRef)
	if err != nil {
		return nil, err
	}
	return s.catalogSnapshotManifest(ctx, book, true, page)
}

func (s *Service) catalogSnapshotManifest(ctx context.Context, book *models.Songbook, public bool, page SnapshotPage) (map[string]any, error) {
	snapshots := s.snapshotStore()
	if snapshots == nil {
		return nil, ErrServiceUnavailable
	}
	snapshot, err := snapshots.ReadCatalogSnapshot(ctx, book.ID)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrSongbookNotFound
	}
	if err != nil {
		return nil, err
	}
	revision := snapshotRevision(book.ID, snapshot)
	if page.Revision != "" && page.Revision != revision {
		return nil, store.ErrCatalogChangesConflict
	}

	manifest := map[string]any{"static_ready": false, "overlay_ready": false}
	if snapshot.VersionID == "" {
		applied := models.ApplyCatalogChanges(nil, snapshot.Changes)
		count := len(applied)
		if public {
			count = 0
			for _, song := range applied {
				if song != nil && song.IsAvailable {
					count++
				}
			}
		}
		manifest["overlay_ready"] = count > 0
		manifest["song_count"] = count
	} else {
		version, err := s.snapshotVersion(ctx, snapshot.VersionID)
		if err != nil {
			return nil, err
		}
		manifest = managedManifest(version)
		manifest["catalog_id"] = version.ID
		if !public && snapshot.PrivateLocations.Key != "" {
			if hiddenReader, ok := s.CatalogReader.(interface {
				ListHiddenSongs(context.Context, string, string) ([]*models.Song, error)
			}); ok {
				if hidden, err := hiddenReader.ListHiddenSongs(
					store.WithPrivateLocations(ctx, snapshot.PrivateLocations),
					book.ID,
					catalogIDFromAssetPrefix(version.AssetPrefix),
				); err == nil && len(hidden) > 0 {
					sanitized := make([]*models.Song, 0, len(hidden))
					for _, song := range hidden {
						sanitized = append(sanitized, snapshotSong(song))
					}
					manifest["hidden_songs"] = sanitized
				}
			}
		}
	}
	if public {
		manifest["name"] = book.Name
		changes := publicCatalogChanges(snapshot.Changes)
		for i := range changes {
			changes[i].Song = snapshotSong(changes[i].Song)
		}
		return withOverridePage(manifest, changes, page.Offset, revision)
	}
	changes := make([]models.CatalogChange, 0, len(snapshot.Changes))
	for _, change := range snapshot.Changes {
		copy := *change
		copy.Song = snapshotSong(change.Song)
		changes = append(changes, copy)
	}
	return withOverridePage(manifest, changes, page.Offset, revision)
}

func snapshotSong(song *models.Song) *models.Song {
	if song == nil {
		return nil
	}
	copy := *song
	copy.Data = nil
	copy.SearchText = ""
	copy.Fingerprint = ""
	if copy.Title != "" {
		copy.Label = ""
	}
	return &copy
}

func snapshotRevision(songbookID string, snapshot store.CatalogSnapshot) string {
	hash := sha256.New()
	fmt.Fprintf(hash, "%q %q %d %t %q\n", songbookID, snapshot.VersionID, snapshot.Cutoff.UnixMicro(),
		snapshot.PrivateLocations.Committed, snapshot.PrivateLocations.Key)
	for _, change := range snapshot.Changes {
		fmt.Fprintf(hash, "%q %d\n", change.SongID, change.UpdatedAt.UnixMicro())
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func withOverridePage[T any](manifest map[string]any, overrides []T, offset int, revision string) (map[string]any, error) {
	manifest["snapshot_revision"] = revision
	encoded := make([]json.RawMessage, 0)
	budget := catalogOverrideResponseBudget
	for i := offset; i < len(overrides); i++ {
		var buffer bytes.Buffer
		encoder := json.NewEncoder(&buffer)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(overrides[i]); err != nil {
			return nil, fmt.Errorf("encode catalog override: %w", err)
		}
		entry := bytes.TrimSpace(buffer.Bytes())
		if len(entry)+1 > budget {
			if i == offset {
				return nil, fmt.Errorf("catalog override exceeds response budget: %w", ErrServiceUnavailable)
			}
			manifest["next_override_offset"] = i
			break
		}
		encoded = append(encoded, entry)
		budget -= len(entry) + 1
	}
	manifest["overrides"] = encoded
	return manifest, nil
}

func (s *Service) snapshotVersion(ctx context.Context, versionID string) (*models.CatalogVersion, error) {
	if s.Catalogs == nil {
		return nil, ErrServiceUnavailable
	}
	version, err := s.Catalogs.GetCatalogVersion(ctx, versionID)
	if err != nil {
		return nil, fmt.Errorf("load published catalog version: %w", err)
	}
	if version == nil || version.Status != models.CatalogVersionReady {
		return nil, fmt.Errorf("published catalog version is unavailable: %w", ErrServiceUnavailable)
	}
	return version, nil
}

func (s *Service) readSnapshotSongs(ctx context.Context, songbookID string, snapshot store.CatalogSnapshot) ([]*models.Song, error) {
	if snapshot.VersionID == "" {
		return nil, nil
	}
	if s.CatalogReader == nil {
		return nil, ErrServiceUnavailable
	}
	version, err := s.snapshotVersion(ctx, snapshot.VersionID)
	if err != nil {
		return nil, err
	}
	return s.CatalogReader.ListSongs(store.WithPrivateLocations(ctx, snapshot.PrivateLocations), version.AssetPrefix, songbookID)
}
