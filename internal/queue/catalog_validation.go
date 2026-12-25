package queue

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"micup.live/server/internal/catalog"
	"micup.live/server/internal/models"
)

var (
	// ErrCatalogSongRequired indicates a non-write-in request omitted song_id.
	ErrCatalogSongRequired = errors.New("song_id is required for catalog requests")
	// ErrCatalogSongNotFound indicates song_id does not exist in the event's songbook.
	ErrCatalogSongNotFound = errors.New("requested song was not found in this show's songbook")
)

// SongLookup resolves a song ID against a songbook's published catalog plus
// pending overrides so non-write-in requests cannot bypass write-in controls.
type SongLookup interface {
	GetSong(ctx context.Context, songbookID, songID string) (*models.Song, error)
}

func (s *Service) resolveCatalogSong(ctx context.Context, songbookID, songID string) (*models.Song, error) {
	if s.SongLookup == nil {
		return nil, nil
	}
	songID = strings.TrimSpace(songID)
	if songID == "" {
		return nil, ErrCatalogSongRequired
	}
	songbookID = strings.TrimSpace(songbookID)
	if songbookID == "" {
		return nil, ErrCatalogSongNotFound
	}
	song, err := s.SongLookup.GetSong(ctx, songbookID, songID)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, catalog.ErrSongNotFound) {
		return nil, ErrCatalogSongNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("resolve catalog song %s: %w", songID, err)
	}
	if song == nil || strings.TrimSpace(song.Title) == "" {
		return nil, ErrCatalogSongNotFound
	}
	return song, nil
}

// ClearActiveRequests atomically archives all waiting (pending, accepted,
// up_next) requests in the event's current session without recording them as
// completed performances.
func (s *Service) ClearActiveRequests(ctx context.Context, eventID string) (int64, error) {
	if s.Requests == nil {
		return 0, ErrEventNotFound
	}
	return s.Requests.ClearActiveRequests(ctx, eventID)
}
