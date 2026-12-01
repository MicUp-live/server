// Package catalog runs a catalog build for one existing songbook.
package catalog

import (
	"context"
	"errors"
	"fmt"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

// Runner loads a songbook snapshot only when an asynchronous worker executes.
type Runner struct {
	Builder Builder
	Books   store.SongbookStore
	Changes store.CatalogChangeStore
	Imports store.ImportJobStore
	Reader  interface {
		ListSongs(context.Context, string, string) ([]*models.Song, error)
	}
}

const (
	maxCompactionRetries = 3
	maxImportRetries     = 3
)

// CompactSongbook folds pending overrides into the active immutable catalog.
func (r Runner) CompactSongbook(ctx context.Context, songbookID string) (*models.CatalogVersion, error) {
	snapshots, ok := r.Changes.(store.CatalogSnapshotStore)
	if !ok || r.Builder.Catalogs == nil || r.Reader == nil {
		return nil, fmt.Errorf("compact songbook: atomic catalog snapshots, catalog versions, and reader are required")
	}

	var conflict error
	for attempt := 0; attempt < maxCompactionRetries; attempt++ {
		result, err := r.compactAttempt(ctx, snapshots, songbookID)
		if errors.Is(err, store.ErrPublicationSuperseded) {
			return nil, err
		}
		if errors.Is(err, store.ErrCatalogChangesConflict) || errors.Is(err, store.ErrPublicationBaseConflict) || errors.Is(err, store.ErrStalePublication) {
			conflict = err
			continue
		}
		return result, err
	}
	return nil, fmt.Errorf("compact songbook %s: %w", songbookID, conflict)
}

func (r Runner) compactAttempt(ctx context.Context, snapshots store.CatalogSnapshotStore, songbookID string) (*models.CatalogVersion, error) {
	snapshot, err := snapshots.ReadCatalogSnapshot(ctx, songbookID)
	if err != nil {
		return nil, err
	}

	var version *models.CatalogVersion
	if snapshot.VersionID != "" {
		version, err = r.Builder.Catalogs.GetCatalogVersion(ctx, snapshot.VersionID)
		if err != nil {
			return nil, err
		}
	}
	if len(snapshot.Changes) != 0 {
		version, err = r.publishCompaction(ctx, songbookID, version, snapshot)
		if err != nil {
			return nil, err
		}
	}
	// The cutoff is already committed. Cleanup is safe to retry after interruption.
	if err := snapshots.PurgeRetiredCatalogChanges(ctx, songbookID); err != nil {
		return nil, err
	}
	return version, nil
}

func (r Runner) publishCompaction(ctx context.Context, songbookID string, version *models.CatalogVersion, snapshot store.CatalogSnapshot) (*models.CatalogVersion, error) {
	var songs []*models.Song
	if version != nil {
		var err error
		songs, err = r.Reader.ListSongs(store.WithPrivateLocations(ctx, snapshot.PrivateLocations), version.AssetPrefix, songbookID)
		if err != nil {
			return nil, err
		}
	}
	revisions := make([]store.CatalogChangeRevision, 0, len(snapshot.Changes))
	for _, change := range snapshot.Changes {
		revisions = append(revisions, store.CatalogChangeRevision{SongID: change.SongID, UpdatedAt: change.UpdatedAt})
	}
	expectedLocations := snapshot.PrivateLocations
	return r.Builder.BuildAndPublish(ctx, songbookID, mergeCatalogChanges(songs, snapshot.Changes), store.PublicationOptions{
		ExpectedBaseVersion:      &snapshot.VersionID,
		ExpectedPrivateLocations: &expectedLocations,
		CompactedChanges:         revisions,
	})
}

func mergeCatalogChanges(songs []*models.Song, changes []*models.CatalogChange) []*models.Song {
	byID := models.ApplyCatalogChanges(songs, changes)
	merged := make([]*models.Song, 0, len(byID))
	for _, song := range byID {
		merged = append(merged, song)
	}
	return merged
}

// BuildManifestCatalog compiles and publishes a catalog from manifest songs,
// merging with the active catalog version when pruneMissing is false.
func (r Runner) BuildManifestCatalog(ctx context.Context, songbookID string, manifestSongs []*models.Song, pruneMissing bool, opts ...store.PublicationOptions) (*models.CatalogVersion, error) {
	if pruneMissing {
		return r.buildReplaceCatalog(ctx, songbookID, manifestSongs, opts)
	}
	return r.buildMergeCatalog(ctx, songbookID, manifestSongs, opts)
}

func (r Runner) buildReplaceCatalog(ctx context.Context, songbookID string, manifestSongs []*models.Song, opts []store.PublicationOptions) (*models.CatalogVersion, error) {
	pubOpts := buildPublicationOptions(opts, nil)
	if r.Books != nil {
		book, err := r.Books.GetSongbook(ctx, songbookID)
		if err != nil {
			return nil, fmt.Errorf("load songbook for catalog replace: %w", err)
		}
		if err := checkJobSuperseded(songbookID, book, pubOpts.JobGeneration); err != nil {
			return nil, err
		}
	}

	result, err := r.Builder.BuildAndPublish(ctx, songbookID, manifestSongs, pubOpts)
	if err == nil {
		return result, nil
	}
	if isTerminalPublishError(err) {
		return nil, err
	}
	if errors.Is(err, store.ErrStalePublication) {
		if supErr := r.checkCurrentBookSuperseded(ctx, songbookID, pubOpts.JobGeneration); supErr != nil {
			return nil, supErr
		}
	}
	return nil, err
}

func (r Runner) buildMergeCatalog(ctx context.Context, songbookID string, manifestSongs []*models.Song, opts []store.PublicationOptions) (*models.CatalogVersion, error) {
	for attempt := 0; attempt < maxImportRetries; attempt++ {
		result, retry, err := r.buildMergeAttempt(ctx, songbookID, manifestSongs, opts)
		if retry {
			continue
		}
		return result, err
	}

	return nil, fmt.Errorf("import merge for songbook %s: %w: %w", songbookID, store.ErrPublicationBaseConflict, store.ErrStalePublication)
}

func (r Runner) buildMergeAttempt(ctx context.Context, songbookID string, manifestSongs []*models.Song, opts []store.PublicationOptions) (*models.CatalogVersion, bool, error) {
	baseOpts := buildPublicationOptions(opts, nil)
	baseVersion, baseLocations, existing, err := r.loadSongsForMerge(ctx, songbookID, baseOpts.JobGeneration)
	if err != nil {
		return nil, false, err
	}

	songs := manifestSongs
	if len(existing) > 0 {
		songs = MergeSongs(existing, manifestSongs)
	}

	pubOpts := buildPublicationOptions(opts, &baseVersion)
	pubOpts.ExpectedPrivateLocations = &baseLocations
	result, err := r.Builder.BuildAndPublish(ctx, songbookID, songs, pubOpts)
	if err == nil {
		return result, false, nil
	}
	if isTerminalPublishError(err) {
		return nil, false, err
	}
	if errors.Is(err, store.ErrPublicationBaseConflict) || errors.Is(err, store.ErrStalePublication) {
		if supErr := r.checkCurrentBookSuperseded(ctx, songbookID, pubOpts.JobGeneration); supErr != nil {
			return nil, false, supErr
		}
		return nil, true, nil
	}
	return nil, false, err
}

func (r Runner) loadSongsForMerge(ctx context.Context, songbookID string, jobGen int64) (string, store.PrivateLocationsRef, []*models.Song, error) {
	if r.Books == nil || r.Reader == nil || r.Builder.Catalogs == nil {
		return "", store.PrivateLocationsRef{}, nil, nil
	}
	book, err := r.Books.GetSongbook(ctx, songbookID)
	if err != nil {
		return "", store.PrivateLocationsRef{}, nil, fmt.Errorf("load songbook for catalog merge: %w", err)
	}
	if err := checkJobSuperseded(songbookID, book, jobGen); err != nil {
		return "", store.PrivateLocationsRef{}, nil, err
	}
	baseVersion := book.CatalogVersionID
	var baseLocations store.PrivateLocationsRef
	if snapshots, ok := r.Changes.(store.CatalogSnapshotStore); ok {
		snapshot, err := snapshots.ReadCatalogSnapshot(ctx, songbookID)
		if err != nil {
			return "", store.PrivateLocationsRef{}, nil, fmt.Errorf("load catalog snapshot for merge: %w", err)
		}
		baseVersion = snapshot.VersionID
		baseLocations = snapshot.PrivateLocations
	} else if locs, ok := r.Builder.Catalogs.(store.PrivateLocationsStore); ok {
		baseLocations, err = locs.GetPrivateLocations(ctx, songbookID)
		if err != nil {
			return "", store.PrivateLocationsRef{}, nil, fmt.Errorf("load private locations for merge: %w", err)
		}
	}
	if baseVersion == "" {
		return "", baseLocations, nil, nil
	}
	version, err := r.Builder.Catalogs.GetCatalogVersion(ctx, baseVersion)
	if err != nil {
		return "", store.PrivateLocationsRef{}, nil, fmt.Errorf("load catalog version for merge: %w", err)
	}
	existingSongs, err := r.Reader.ListSongs(store.WithPrivateLocations(ctx, baseLocations), version.AssetPrefix, songbookID)
	if err != nil {
		return "", store.PrivateLocationsRef{}, nil, fmt.Errorf("load existing songs for catalog merge: %w", err)
	}
	return baseVersion, baseLocations, existingSongs, nil
}

func buildPublicationOptions(opts []store.PublicationOptions, baseVersion *string) store.PublicationOptions {
	pubOpts := store.PublicationOptions{
		ExpectedBaseVersion: baseVersion,
	}
	if len(opts) > 0 {
		pubOpts.JobGeneration = opts[0].JobGeneration
		pubOpts.JobID = opts[0].JobID
		pubOpts.ProcessedSongs = opts[0].ProcessedSongs
	}
	return pubOpts
}

func checkJobSuperseded(songbookID string, book *models.Songbook, jobGen int64) error {
	if jobGen > 0 && book.CatalogGeneration > jobGen {
		return fmt.Errorf("import for songbook %s superseded (songbook generation %d > job generation %d): %w: %w",
			songbookID, book.CatalogGeneration, jobGen, store.ErrPublicationSuperseded, store.ErrStalePublication)
	}
	return nil
}

func (r Runner) checkCurrentBookSuperseded(ctx context.Context, songbookID string, jobGen int64) error {
	if r.Books == nil {
		return nil
	}
	currentBook, err := r.Books.GetSongbook(ctx, songbookID)
	if err != nil {
		return nil
	}
	return checkJobSuperseded(songbookID, currentBook, jobGen)
}

func isTerminalPublishError(err error) bool {
	return errors.Is(err, store.ErrPublicationSuperseded) ||
		errors.Is(err, store.ErrImportJobAlreadyCompleted) ||
		errors.Is(err, store.ErrImportJobTerminal)
}
