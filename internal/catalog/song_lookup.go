package catalog

import (
	"context"
	"errors"
	"os"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

// ResolveCatalogSong resolves a song by ID from pending catalog overrides or the active
// static catalog version (with private host-only locations).
func (s *Service) ResolveCatalogSong(ctx context.Context, songbookID, songID string) (*models.Song, error) {
	if snapshots := s.snapshotStore(); snapshots != nil {
		snapshot, err := snapshots.ReadCatalogSnapshot(ctx, songbookID)
		if err != nil {
			return nil, err
		}
		return s.resolveSnapshotSong(ctx, songbookID, songID, snapshot)
	}
	song, resolved, err := s.resolvePendingCatalogSong(ctx, songbookID, songID)
	if err != nil {
		return nil, err
	}
	if resolved {
		if song == nil {
			return nil, os.ErrNotExist
		}
		return song, nil
	}

	songs, err := s.listStaticCatalogSongs(ctx, songbookID)
	if err != nil {
		return nil, err
	}
	for _, song := range songs {
		if song.ID == songID {
			return song, nil
		}
	}
	return nil, os.ErrNotExist
}

func (s *Service) resolvePendingCatalogSong(ctx context.Context, songbookID, songID string) (*models.Song, bool, error) {
	if s.CatalogChanges == nil {
		return nil, false, nil
	}
	changes, err := s.CatalogChanges.ListCatalogChanges(ctx, songbookID)
	if err != nil {
		return nil, false, err
	}
	song, resolved := models.ResolveCatalogChange(changes, songID)
	return song, resolved, nil
}

func (s *Service) listStaticCatalogSongs(ctx context.Context, songbookID string) ([]*models.Song, error) {
	if s.CatalogReader == nil || s.Catalogs == nil || s.Songbooks == nil {
		return nil, nil
	}
	book, err := s.Songbooks.GetSongbook(ctx, songbookID)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if book.CatalogVersionID == "" {
		return nil, nil
	}
	version, err := s.Catalogs.GetCatalogVersion(ctx, book.CatalogVersionID)
	if err != nil {
		return nil, err
	}
	if locs, ok := s.CatalogChanges.(store.PrivateLocationsStore); ok {
		ref, locErr := locs.GetPrivateLocations(ctx, songbookID)
		if locErr != nil {
			return nil, locErr
		}
		ctx = store.WithPrivateLocations(ctx, ref)
	} else if locs, ok := s.Catalogs.(store.PrivateLocationsStore); ok {
		ref, locErr := locs.GetPrivateLocations(ctx, songbookID)
		if locErr != nil {
			return nil, locErr
		}
		ctx = store.WithPrivateLocations(ctx, ref)
	}
	return s.CatalogReader.ListSongs(ctx, version.AssetPrefix, songbookID)
}

// GetSong returns a single song within a songbook, including host-only fields such as location.
func (s *Service) GetSong(ctx context.Context, songbookID, songID string) (*models.Song, error) {
	song, err := s.ResolveCatalogSong(ctx, songbookID, songID)
	return catalogSongForBook(song, songbookID, err)
}

func catalogSongForBook(song *models.Song, songbookID string, err error) (*models.Song, error) {
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, ErrSongNotFound) {
			return nil, ErrSongNotFound
		}
		return nil, err
	}
	if song == nil || song.SongbookID != songbookID {
		return nil, ErrSongNotFound
	}
	return song, nil
}

func (s *Service) resolveSnapshotSong(ctx context.Context, songbookID, songID string, snapshot store.CatalogSnapshot) (*models.Song, error) {
	if song, resolved := models.ResolveCatalogChange(snapshot.Changes, songID); resolved {
		if song == nil {
			return nil, os.ErrNotExist
		}
		return song, nil
	}
	songs, err := s.readSnapshotSongs(ctx, songbookID, snapshot)
	if err != nil {
		return nil, err
	}
	for _, song := range songs {
		if song.ID == songID {
			return song, nil
		}
	}
	return nil, os.ErrNotExist
}

func (s *Service) getSongForWrite(ctx context.Context, songbookID, songID string) (*models.Song, context.Context, error) {
	snapshots := s.snapshotStore()
	if snapshots == nil {
		song, err := s.GetSong(ctx, songbookID, songID)
		return song, ctx, err
	}
	snapshot, err := snapshots.ReadCatalogSnapshot(ctx, songbookID)
	if err != nil {
		return nil, ctx, err
	}
	song, err := s.resolveSnapshotSong(ctx, songbookID, songID, snapshot)
	song, err = catalogSongForBook(song, songbookID, err)
	return song, store.WithCatalogRevision(ctx, snapshot), err
}

func (s *Service) getSongsForBatchDelete(ctx context.Context, songbookID string, songIDs []string) ([]*models.Song, context.Context, error) {
	snapshots := s.snapshotStore()
	if snapshots == nil {
		songs, err := s.resolveBatchCatalogSongs(ctx, songbookID, songIDs)
		return songs, ctx, err
	}
	ids := deduplicateSongIDs(songIDs)
	if len(ids) == 0 {
		return nil, ctx, nil
	}
	snapshot, err := snapshots.ReadCatalogSnapshot(ctx, songbookID)
	if err != nil {
		return nil, ctx, err
	}
	resolved, unresolved := resolvePendingChangesForIDs(songbookID, ids, snapshot.Changes)
	if len(unresolved) > 0 {
		base, err := s.readSnapshotSongs(ctx, songbookID, snapshot)
		if err != nil {
			return nil, ctx, err
		}
		resolveStaticSongsForIDs(songbookID, unresolved, resolved, base)
	}
	return collectResolvedSongs(ids, resolved), store.WithCatalogRevision(ctx, snapshot), nil
}

// resolveBatchCatalogSongs resolves a set of song IDs within a songbook in
// deduplicated input order while loading pending overrides and the active
// static catalog at most once.
func (s *Service) resolveBatchCatalogSongs(ctx context.Context, songbookID string, songIDs []string) ([]*models.Song, error) {
	uniqueIDs := deduplicateSongIDs(songIDs)
	if len(uniqueIDs) == 0 {
		return nil, nil
	}

	resolved, unresolved, err := s.resolvePendingBatch(ctx, songbookID, uniqueIDs)
	if err != nil {
		return nil, err
	}

	if err := s.resolveStaticBatch(ctx, songbookID, unresolved, resolved); err != nil {
		return nil, err
	}

	return collectResolvedSongs(uniqueIDs, resolved), nil
}

func deduplicateSongIDs(songIDs []string) []string {
	uniqueIDs := make([]string, 0, len(songIDs))
	seen := make(map[string]struct{}, len(songIDs))
	for _, id := range songIDs {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		uniqueIDs = append(uniqueIDs, id)
	}
	return uniqueIDs
}

func (s *Service) resolvePendingBatch(ctx context.Context, songbookID string, songIDs []string) (map[string]*models.Song, []string, error) {
	if s.CatalogChanges == nil {
		return make(map[string]*models.Song, len(songIDs)), songIDs, nil
	}
	changes, err := s.CatalogChanges.ListCatalogChanges(ctx, songbookID)
	if err != nil {
		return nil, nil, err
	}
	resolved, unresolved := resolvePendingChangesForIDs(songbookID, songIDs, changes)
	return resolved, unresolved, nil
}

func resolvePendingChangesForIDs(songbookID string, songIDs []string, changes []*models.CatalogChange) (map[string]*models.Song, []string) {
	resolved := make(map[string]*models.Song, len(songIDs))
	unresolved := make([]string, 0, len(songIDs))
	for _, id := range songIDs {
		song, ok := models.ResolveCatalogChange(changes, id)
		if !ok {
			unresolved = append(unresolved, id)
			continue
		}
		if song != nil && song.SongbookID == songbookID {
			resolved[id] = song
		}
	}
	return resolved, unresolved
}

func (s *Service) resolveStaticBatch(ctx context.Context, songbookID string, unresolved []string, resolved map[string]*models.Song) error {
	if len(unresolved) == 0 {
		return nil
	}
	catalogSongs, err := s.listStaticCatalogSongs(ctx, songbookID)
	if err != nil {
		return err
	}
	resolveStaticSongsForIDs(songbookID, unresolved, resolved, catalogSongs)
	return nil
}

func resolveStaticSongsForIDs(songbookID string, unresolved []string, resolved map[string]*models.Song, catalogSongs []*models.Song) {
	byID := make(map[string]*models.Song, len(catalogSongs))
	for _, song := range catalogSongs {
		if song != nil && song.SongbookID == songbookID {
			byID[song.ID] = song
		}
	}
	for _, id := range unresolved {
		if song, ok := byID[id]; ok {
			resolved[id] = song
		}
	}
}

func collectResolvedSongs(uniqueIDs []string, resolved map[string]*models.Song) []*models.Song {
	ordered := make([]*models.Song, 0, len(resolved))
	for _, id := range uniqueIDs {
		if song, ok := resolved[id]; ok {
			ordered = append(ordered, song)
		}
	}
	return ordered
}
