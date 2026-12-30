// Package catalog tests songbook build execution.
package catalog

import (
	"context"
	"errors"
	"testing"
	"time"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

func TestCompactSongbook_PublishesInitialCatalogWhenNoActiveVersion(t *testing.T) {
	ctx := context.Background()
	catalogs := newFakeCatalogStore()
	assets := &fakeAssetStore{}
	books := &fakeSongbookStore{
		books: map[string]*models.Songbook{
			"songbook-1": {ID: "songbook-1"},
		},
	}
	changes := newFakeCatalogChangeStore()
	_ = changes.PutCatalogChange(ctx, &models.CatalogChange{
		SongbookID: "songbook-1",
		SongID:     "song-1",
		Song:       &models.Song{ID: "song-1", SongbookID: "songbook-1", Artist: "Adele", Title: "Hello", IsAvailable: true},
		UpdatedAt:  time.Now().UTC(),
	})
	runner := Runner{
		Books:   books,
		Changes: changes,
		Reader:  &fakeCatalogReader{},
		Builder: Builder{Catalogs: catalogs, Assets: assets, Options: Options{SchemaVersion: 1}},
	}
	runner = prepareFakeCompaction(runner)
	version, err := runner.CompactSongbook(ctx, "songbook-1")
	if err != nil {
		t.Fatalf("compact initial songbook: %v", err)
	}
	if version == nil || version.SongCount != 1 || catalogs.published["songbook-1"] != version.ID {
		t.Fatalf("runner result = %+v, published = %+v", version, catalogs.published)
	}
	if len(changes.deletedWithTime) != 1 {
		t.Fatalf("expected 1 retired change, got %d", len(changes.deletedWithTime))
	}
}

func TestBuildManifestCatalog_PruneMissingFalse_MergesExistingCatalog(t *testing.T) {
	ctx := context.Background()
	catalogs := newFakeCatalogStore()
	assets := &fakeAssetStore{}
	builder := Builder{Catalogs: catalogs, Assets: assets, Options: Options{SchemaVersion: 1}}

	// First, build a prior catalog version with Queen
	priorVersion, err := builder.BuildAndPublish(ctx, "book-1", []*models.Song{
		{Artist: "Queen", Title: "Bohemian Rhapsody", Disc: "SC01", IsAvailable: true},
	})
	if err != nil {
		t.Fatalf("setup prior catalog: %v", err)
	}

	bookStore := &fakeSongbookStore{
		books: map[string]*models.Songbook{
			"book-1": {ID: "book-1", CatalogVersionID: priorVersion.ID},
		},
	}
	reader := &fakeCatalogReader{
		songsByPrefix: map[string][]*models.Song{
			priorVersion.AssetPrefix: {
				{ID: "trk_queen", Artist: "Queen", Title: "Bohemian Rhapsody", Disc: "SC01", IsAvailable: true},
			},
		},
	}

	runner := Runner{
		Books:   bookStore,
		Builder: builder,
		Reader:  reader,
	}

	// Incoming manifest has The Beatles
	incoming := []*models.Song{
		{Artist: "The Beatles", Title: "Yesterday", Disc: "SC02", IsAvailable: true},
	}

	// Build with pruneMissing = false
	newVersion, err := runner.BuildManifestCatalog(ctx, "book-1", incoming, false)
	if err != nil {
		t.Fatalf("BuildManifestCatalog failed: %v", err)
	}

	if newVersion.SongCount != 2 {
		t.Fatalf("expected 2 songs in merged catalog, got %d", newVersion.SongCount)
	}
}

func TestBuildManifestCatalog_PruneMissingTrue_ReplacesCatalog(t *testing.T) {
	ctx := context.Background()
	catalogs := newFakeCatalogStore()
	assets := &fakeAssetStore{}
	builder := Builder{Catalogs: catalogs, Assets: assets, Options: Options{SchemaVersion: 1}}

	priorVersion, err := builder.BuildAndPublish(ctx, "book-1", []*models.Song{
		{Artist: "Queen", Title: "Bohemian Rhapsody", Disc: "SC01", IsAvailable: true},
	})
	if err != nil {
		t.Fatalf("setup prior catalog: %v", err)
	}

	bookStore := &fakeSongbookStore{
		books: map[string]*models.Songbook{
			"book-1": {ID: "book-1", CatalogVersionID: priorVersion.ID},
		},
	}
	reader := &fakeCatalogReader{
		songsByPrefix: map[string][]*models.Song{
			priorVersion.AssetPrefix: {
				{ID: "trk_queen", Artist: "Queen", Title: "Bohemian Rhapsody", Disc: "SC01", IsAvailable: true},
			},
		},
	}

	runner := Runner{
		Books:   bookStore,
		Builder: builder,
		Reader:  reader,
	}

	incoming := []*models.Song{
		{Artist: "The Beatles", Title: "Yesterday", Disc: "SC02", IsAvailable: true},
	}

	// Build with pruneMissing = true (replacement)
	newVersion, err := runner.BuildManifestCatalog(ctx, "book-1", incoming, true)
	if err != nil {
		t.Fatalf("BuildManifestCatalog failed: %v", err)
	}

	if newVersion.SongCount != 1 {
		t.Fatalf("expected 1 song in replaced catalog, got %d", newVersion.SongCount)
	}
}

func TestBuildManifestCatalog_PruneMissingFalse_NoPriorCatalog(t *testing.T) {
	ctx := context.Background()
	catalogs := newFakeCatalogStore()
	assets := &fakeAssetStore{}
	builder := Builder{Catalogs: catalogs, Assets: assets, Options: Options{SchemaVersion: 1}}

	bookStore := &fakeSongbookStore{
		books: map[string]*models.Songbook{
			"book-1": {ID: "book-1", CatalogVersionID: ""},
		},
	}
	reader := &fakeCatalogReader{}

	runner := Runner{
		Books:   bookStore,
		Builder: builder,
		Reader:  reader,
	}

	incoming := []*models.Song{
		{Artist: "ABBA", Title: "Dancing Queen", IsAvailable: true},
	}

	newVersion, err := runner.BuildManifestCatalog(ctx, "book-1", incoming, false)
	if err != nil {
		t.Fatalf("BuildManifestCatalog failed: %v", err)
	}

	if newVersion.SongCount != 1 {
		t.Fatalf("expected 1 song, got %d", newVersion.SongCount)
	}
}

func TestBuildManifestCatalog_PruneMissingFalse_ReaderErrorFails(t *testing.T) {
	ctx := context.Background()
	catalogs := newFakeCatalogStore()
	assets := &fakeAssetStore{}
	builder := Builder{Catalogs: catalogs, Assets: assets, Options: Options{SchemaVersion: 1}}

	bookStore := &fakeSongbookStore{
		books: map[string]*models.Songbook{
			"book-1": {ID: "book-1", CatalogVersionID: "cat-1"},
		},
	}
	catalogs.versions["cat-1"] = &models.CatalogVersion{ID: "cat-1", Status: models.CatalogVersionReady, AssetPrefix: "catalogs/cat-1"}
	reader := &fakeCatalogReader{err: errors.New("s3 download failed")}

	runner := Runner{
		Books:   bookStore,
		Builder: builder,
		Reader:  reader,
	}

	incoming := []*models.Song{
		{Artist: "ABBA", Title: "Dancing Queen", IsAvailable: true},
	}

	_, err := runner.BuildManifestCatalog(ctx, "book-1", incoming, false)
	if err == nil {
		t.Fatal("expected error when reader fails, got nil")
	}
}

type fakeSongbookStore struct {
	store.SongbookStore
	books map[string]*models.Songbook
}

func (f *fakeSongbookStore) CreateSongbook(_ context.Context, sb *models.Songbook) error { return nil }
func (f *fakeSongbookStore) UpdateSongbook(_ context.Context, sb *models.Songbook) error { return nil }
func (f *fakeSongbookStore) DeleteSongbook(_ context.Context, id string) error           { return nil }
func (f *fakeSongbookStore) GetSongbook(_ context.Context, id string) (*models.Songbook, error) {
	if b, ok := f.books[id]; ok {
		return b, nil
	}
	return nil, errors.New("not found")
}
func (f *fakeSongbookStore) GetPublicSongbook(_ context.Context, _ string) (*models.Songbook, error) {
	return nil, nil
}
func (f *fakeSongbookStore) GetSongbookBySlug(_ context.Context, _ string) (*models.Songbook, error) {
	return nil, nil
}
func (f *fakeSongbookStore) ListSongbooks(_ context.Context) ([]*models.Songbook, error) {
	return nil, nil
}
func (f *fakeSongbookStore) ListSongbooksByOwner(_ context.Context, _ string) ([]*models.Songbook, error) {
	return nil, nil
}
func (f *fakeSongbookStore) NextCatalogGeneration(_ context.Context, _ string) (int64, error) {
	return 1, nil
}
func (f *fakeSongbookStore) BeginSongbookDeletion(_ context.Context, id string) (*models.Songbook, error) {
	if b, ok := f.books[id]; ok {
		b.Deleting = true
		copy := *b
		return &copy, nil
	}
	return &models.Songbook{ID: id, Deleting: true}, nil
}

type fakeCatalogReader struct {
	songsByPrefix map[string][]*models.Song
	err           error
}

func (f *fakeCatalogReader) ListSongs(_ context.Context, assetPrefix, _ string) ([]*models.Song, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.songsByPrefix[assetPrefix], nil
}

type fakeCatalogChangeStore struct {
	changes         map[string][]*models.CatalogChange
	deletedWithTime map[string]time.Time
}

type fakeCompactionStore struct {
	*fakeCatalogChangeStore
	books    store.SongbookStore
	catalogs *fakeCatalogStore
}

// The worker fixture retires matched overrides as part of publication.
func prepareFakeCompaction(runner Runner) Runner {
	changes := runner.Changes.(*fakeCatalogChangeStore)
	catalogs, _ := runner.Builder.Catalogs.(*fakeCatalogStore)
	runner.Changes = &fakeCompactionStore{fakeCatalogChangeStore: changes, books: runner.Books, catalogs: catalogs}
	if catalogs != nil {
		catalogs.compactionCommit = changes.compactionCommit
	}
	return runner
}

func (f *fakeCompactionStore) ReadCatalogSnapshot(ctx context.Context, id string) (store.CatalogSnapshot, error) {
	book, err := f.books.GetSongbook(ctx, id)
	if err != nil {
		return store.CatalogSnapshot{}, err
	}
	var priv store.PrivateLocationsRef
	if f.catalogs != nil {
		priv, _ = f.catalogs.GetPrivateLocations(ctx, id)
	}
	return store.CatalogSnapshot{VersionID: book.CatalogVersionID, PrivateLocations: priv, Changes: f.changes[id]}, nil
}

func (f *fakeCompactionStore) PurgeRetiredCatalogChanges(context.Context, string) error {
	return nil
}

func (f *fakeCompactionStore) HasCatalogWork(_ context.Context, id string) (bool, error) {
	return len(f.changes[id]) != 0, nil
}

func (f *fakeCatalogChangeStore) compactionCommit(id string, opt store.PublicationOptions) error {
	changes := f.changes[id]
	if len(changes) != len(opt.CompactedChanges) {
		return store.ErrCatalogChangesConflict
	}
	for i, change := range changes {
		revision := opt.CompactedChanges[i]
		if change.SongID != revision.SongID || !change.UpdatedAt.Equal(revision.UpdatedAt) {
			return store.ErrCatalogChangesConflict
		}
	}
	for _, revision := range opt.CompactedChanges {
		if err := f.DeleteCatalogChange(context.Background(), id, revision.SongID, revision.UpdatedAt); err != nil {
			return err
		}
	}
	return nil
}

func newFakeCatalogChangeStore() *fakeCatalogChangeStore {
	return &fakeCatalogChangeStore{
		changes:         make(map[string][]*models.CatalogChange),
		deletedWithTime: make(map[string]time.Time),
	}
}

func (f *fakeCatalogChangeStore) PutCatalogChange(_ context.Context, change *models.CatalogChange) error {
	f.changes[change.SongbookID] = append(f.changes[change.SongbookID], change)
	return nil
}

func (f *fakeCatalogChangeStore) ListCatalogChanges(_ context.Context, songbookID string) ([]*models.CatalogChange, error) {
	return f.changes[songbookID], nil
}

func (f *fakeCatalogChangeStore) DeleteCatalogChange(_ context.Context, songbookID, songID string, updatedAt time.Time) error {
	f.deletedWithTime[songID] = updatedAt
	current := f.changes[songbookID]
	var remaining []*models.CatalogChange
	for _, c := range current {
		if c.SongID == songID {
			// Conditional delete: if a newer update was written, preserve it
			if !updatedAt.IsZero() && c.UpdatedAt.After(updatedAt) {
				remaining = append(remaining, c)
				continue
			}
		} else {
			remaining = append(remaining, c)
		}
	}
	f.changes[songbookID] = remaining
	return nil
}

func TestCompactSongbook_AppliesChangesAndConditionalDeletes(t *testing.T) {
	ctx := context.Background()
	catalogs := newFakeCatalogStore()
	assets := &fakeAssetStore{}
	builder := Builder{Catalogs: catalogs, Assets: assets, Options: Options{SchemaVersion: 1}}

	// Prior catalog version
	priorVersion, err := builder.BuildAndPublish(ctx, "sb-compact", []*models.Song{
		{ID: "song-1", Artist: "Original Artist", Title: "Original Title", IsAvailable: true},
	})
	if err != nil {
		t.Fatalf("setup prior catalog: %v", err)
	}

	bookStore := &fakeSongbookStore{
		books: map[string]*models.Songbook{
			"sb-compact": {ID: "sb-compact", CatalogVersionID: priorVersion.ID},
		},
	}
	reader := &fakeCatalogReader{
		songsByPrefix: map[string][]*models.Song{
			priorVersion.AssetPrefix: {
				{ID: "song-1", Artist: "Original Artist", Title: "Original Title", IsAvailable: true},
			},
		},
	}

	changeStore := newFakeCatalogChangeStore()
	t1 := time.Date(2026, 9, 13, 11, 0, 0, 0, time.UTC)
	changeStore.changes["sb-compact"] = []*models.CatalogChange{
		{
			SongbookID: "sb-compact",
			SongID:     "song-1",
			Song:       &models.Song{ID: "song-1", Artist: "Updated Artist", Title: "Updated Title", IsAvailable: true},
			UpdatedAt:  t1,
		},
	}

	runner := Runner{
		Books:   bookStore,
		Reader:  reader,
		Changes: changeStore,
		Builder: builder,
	}

	// 1. Run compaction
	runner = prepareFakeCompaction(runner)
	newVersion, err := runner.CompactSongbook(ctx, "sb-compact")
	if err != nil {
		t.Fatalf("compact songbook: %v", err)
	}
	if newVersion == nil || newVersion.ID == priorVersion.ID {
		t.Fatalf("expected new catalog version after compaction, got %v", newVersion)
	}

	// Verify change was deleted with snapshot timestamp t1
	if deletedAt, ok := changeStore.deletedWithTime["song-1"]; !ok || !deletedAt.Equal(t1) {
		t.Fatalf("expected DeleteCatalogChange to be called with timestamp %v, got %v", t1, deletedAt)
	}
	if len(changeStore.changes["sb-compact"]) != 0 {
		t.Fatalf("expected 0 changes remaining, got %d", len(changeStore.changes["sb-compact"]))
	}

	// 2. Test race condition: newer write during compaction survives
	tSnapshot := time.Date(2026, 9, 13, 11, 5, 0, 0, time.UTC)
	tNewer := time.Date(2026, 9, 13, 11, 5, 10, 0, time.UTC)

	changeStore.changes["sb-compact"] = []*models.CatalogChange{
		{
			SongbookID: "sb-compact",
			SongID:     "song-2",
			Song:       &models.Song{ID: "song-2", Title: "Snapshot Edit"},
			UpdatedAt:  tSnapshot,
		},
	}

	// Simulate concurrent write arriving during compaction
	changeStore.changes["sb-compact"][0].Song.Title = "Concurrent Newer Edit"
	changeStore.changes["sb-compact"][0].UpdatedAt = tNewer

	// Attempt conditional delete using the older snapshot timestamp
	if err := changeStore.DeleteCatalogChange(ctx, "sb-compact", "song-2", tSnapshot); err != nil {
		t.Fatalf("delete catalog change: %v", err)
	}

	// Newer edit MUST still remain in the change store
	if len(changeStore.changes["sb-compact"]) != 1 {
		t.Fatalf("expected newer change to survive conditional delete, got %d", len(changeStore.changes["sb-compact"]))
	}
	if changeStore.changes["sb-compact"][0].Song.Title != "Concurrent Newer Edit" {
		t.Fatalf("expected concurrent edit to be preserved, got %s", changeStore.changes["sb-compact"][0].Song.Title)
	}
}

func TestCompactSongbook_StaleBaseVersionRetriesAndSucceeds(t *testing.T) {
	ctx := context.Background()
	catalogs := newFakeCatalogStore()
	assets := &fakeAssetStore{}
	builder := Builder{Catalogs: catalogs, Assets: assets, Options: Options{SchemaVersion: 1}}

	priorVersion, err := builder.BuildAndPublish(ctx, "sb-retry", []*models.Song{
		{Artist: "Queen", Title: "Bohemian Rhapsody", IsAvailable: true},
	})
	if err != nil {
		t.Fatalf("build prior version: %v", err)
	}

	bookStore := &fakeSongbookStore{
		books: map[string]*models.Songbook{
			"sb-retry": {ID: "sb-retry", CatalogVersionID: priorVersion.ID},
		},
	}
	reader := &fakeCatalogReader{
		songsByPrefix: map[string][]*models.Song{
			priorVersion.AssetPrefix: {
				{ID: "song-1", Artist: "Queen", Title: "Bohemian Rhapsody", IsAvailable: true},
			},
		},
	}
	changeStore := newFakeCatalogChangeStore()
	changeStore.changes["sb-retry"] = []*models.CatalogChange{
		{
			SongbookID: "sb-retry",
			SongID:     "song-2",
			Song:       &models.Song{ID: "song-2", Artist: "Queen", Title: "Don't Stop Me Now", IsAvailable: true},
			UpdatedAt:  time.Now().UTC(),
		},
	}

	publishAttempts := 0
	catalogs.publishErrFunc = func(songbookID, catalogID string, opts ...store.PublicationOptions) error {
		publishAttempts++
		if publishAttempts == 1 {
			// First attempt fails with ErrStalePublication
			return store.ErrStalePublication
		}
		// Subsequent attempts succeed
		return nil
	}

	runner := Runner{
		Books:   bookStore,
		Changes: changeStore,
		Builder: builder,
		Reader:  reader,
	}

	runner = prepareFakeCompaction(runner)
	result, err := runner.CompactSongbook(ctx, "sb-retry")
	if err != nil {
		t.Fatalf("compact songbook should have succeeded on retry, got err: %v", err)
	}
	if result == nil {
		t.Fatal("expected result version, got nil")
	}
	if publishAttempts != 2 {
		t.Fatalf("expected 2 publish attempts, got %d", publishAttempts)
	}
	// Overrides deleted after successful retry
	if len(changeStore.changes["sb-retry"]) != 0 {
		t.Fatalf("expected overrides deleted after successful compaction, got %d", len(changeStore.changes["sb-retry"]))
	}
}

func TestBuildManifestCatalog_SupersededImportRejected(t *testing.T) {
	ctx := context.Background()
	catalogs := newFakeCatalogStore()
	assets := &fakeAssetStore{}
	builder := Builder{Catalogs: catalogs, Assets: assets, Options: Options{SchemaVersion: 1}}

	bookStore := &fakeSongbookStore{
		books: map[string]*models.Songbook{
			"sb-stale": {
				ID:                "sb-stale",
				CatalogGeneration: 5, // Songbook is already at generation 5
			},
		},
	}
	reader := &fakeCatalogReader{}

	runner := Runner{
		Books:   bookStore,
		Builder: builder,
		Reader:  reader,
	}

	incoming := []*models.Song{
		{Artist: "Queen", Title: "Somebody to Love", IsAvailable: true},
	}

	// Incoming import has older generation 2
	_, err := runner.BuildManifestCatalog(ctx, "sb-stale", incoming, false, store.PublicationOptions{
		JobGeneration: 2,
	})
	if err == nil {
		t.Fatal("expected superseded import to be rejected, but it succeeded")
	}
	if !errors.Is(err, store.ErrStalePublication) {
		t.Fatalf("expected ErrStalePublication, got: %v", err)
	}
}

func TestCompactSongbook_NoActiveVersionAndNoChanges_ReturnsNilWithoutPublish(t *testing.T) {
	ctx := context.Background()
	catalogs := newFakeCatalogStore()
	books := &fakeSongbookStore{
		books: map[string]*models.Songbook{
			"sb-empty": {ID: "sb-empty"},
		},
	}
	runner := Runner{
		Books:   books,
		Changes: newFakeCatalogChangeStore(),
		Reader:  &fakeCatalogReader{},
		Builder: Builder{Catalogs: catalogs, Assets: &fakeAssetStore{}, Options: Options{SchemaVersion: 1}},
	}
	runner = prepareFakeCompaction(runner)
	version, err := runner.CompactSongbook(ctx, "sb-empty")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if version != nil {
		t.Fatalf("expected nil version when no active catalog and no changes, got %+v", version)
	}
	if len(catalogs.published) != 0 {
		t.Fatalf("expected no catalog publication, got %+v", catalogs.published)
	}
}

func TestCompactSongbook_InitialPublishConflictRetriesWithNewBase(t *testing.T) {
	ctx := context.Background()
	catalogs := newFakeCatalogStore()
	assets := &fakeAssetStore{}
	builder := Builder{Catalogs: catalogs, Assets: assets, Options: Options{SchemaVersion: 1}}

	concurrentVersion, err := builder.BuildAndPublish(ctx, "sb-init-race", []*models.Song{
		{ID: "s-base", SongbookID: "sb-init-race", Artist: "Base", Title: "Track", IsAvailable: true},
	})
	if err != nil {
		t.Fatalf("setup concurrent version: %v", err)
	}

	books := &fakeSongbookStore{
		books: map[string]*models.Songbook{
			"sb-init-race": {ID: "sb-init-race"}, // Initially no active catalog
		},
	}
	reader := &fakeCatalogReader{
		songsByPrefix: map[string][]*models.Song{
			concurrentVersion.AssetPrefix: {
				{ID: "s-base", SongbookID: "sb-init-race", Artist: "Base", Title: "Track", IsAvailable: true},
			},
		},
	}
	changes := newFakeCatalogChangeStore()
	_ = changes.PutCatalogChange(ctx, &models.CatalogChange{
		SongbookID: "sb-init-race",
		SongID:     "s-delta",
		Song:       &models.Song{ID: "s-delta", SongbookID: "sb-init-race", Artist: "Delta", Title: "Track", IsAvailable: true},
		UpdatedAt:  time.Now().UTC(),
	})

	initialPriv := catalogs.privateLocations["sb-init-race"]
	delete(catalogs.privateLocations, "sb-init-race")

	attempts := 0
	catalogs.publishErrFunc = func(songbookID, catalogID string, opts ...store.PublicationOptions) error {
		attempts++
		if attempts == 1 {
			// Concurrent import published concurrentVersion while we started from empty base
			books.books["sb-init-race"].CatalogVersionID = concurrentVersion.ID
			catalogs.privateLocations["sb-init-race"] = initialPriv
			return store.ErrPublicationBaseConflict
		}
		return nil
	}

	runner := Runner{Books: books, Changes: changes, Reader: reader, Builder: builder}
	runner = prepareFakeCompaction(runner)
	result, err := runner.CompactSongbook(ctx, "sb-init-race")
	if err != nil {
		t.Fatalf("CompactSongbook retry failed: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("expected 2 publish attempts, got %d", attempts)
	}
	if result == nil || result.SongCount != 2 {
		t.Fatalf("expected merged 2-song catalog after retry, got %+v", result)
	}
}

func TestCompactSongbook_ConcurrentLocationCompactionFencesAndRetriesWithoutClobbering(t *testing.T) {
	ctx := context.Background()
	catalogs := newFakeCatalogStore()
	assets := &fakeAssetStore{}
	builder := Builder{Catalogs: catalogs, Assets: assets, Options: Options{SchemaVersion: 1}}

	songID := trackID(publicTrack{Artist: "Queen", Title: "Heroes"})
	baseSongs := []*models.Song{{
		ID: songID, SongbookID: "sb-loc-race", Artist: "Queen", Title: "Heroes", Location: `C:\v1\heroes.cdg`, IsAvailable: true,
	}}
	v1, err := builder.BuildAndPublish(ctx, "sb-loc-race", baseSongs)
	if err != nil {
		t.Fatalf("setup v1: %v", err)
	}
	v1Loc := catalogs.privateLocations["sb-loc-race"]

	// Simulate a competing location-only compaction publishing v2 (same public CatalogID,
	// newer private locations) before this compaction publishes.
	v2Compiled, err := Compile([]*models.Song{{
		ID: songID, SongbookID: "sb-loc-race", Artist: "Queen", Title: "Heroes", Location: `C:\v2\heroes.cdg`, IsAvailable: true,
	}}, builder.Options)
	if err != nil {
		t.Fatal(err)
	}
	v2Key := PrivateLocationsKey("sb-loc-race", v2Compiled.CatalogID, v2Compiled.LocationsHash)

	books := &fakeSongbookStore{
		books: map[string]*models.Songbook{
			"sb-loc-race": {ID: "sb-loc-race", CatalogVersionID: v1.ID},
		},
	}
	changes := newFakeCatalogChangeStore()
	changes.changes["sb-loc-race"] = []*models.CatalogChange{{
		SongbookID: "sb-loc-race",
		SongID:     songID,
		Song: &models.Song{
			ID: songID, SongbookID: "sb-loc-race", Artist: "Queen", Title: "Heroes", Location: `C:\v3\heroes.cdg`, IsAvailable: true,
		},
		UpdatedAt: time.Now().UTC(),
	}}

	s3Reader := &S3CatalogReader{
		Bucket: "test-bucket",
		Client: &fakeCatalogObjectAPI{objects: assets.objects},
	}

	attempts := 0
	catalogs.publishErrFunc = func(songbookID, catalogID string, opts ...store.PublicationOptions) error {
		attempts++
		if attempts == 1 {
			// Concurrent compaction wins with v2 private locations; let
			// fakeCatalogStore's real ExpectedPrivateLocations fence reject attempt 1.
			if err := assets.Put(ctx, PrivateLocationsPrefix("sb-loc-race", v2Compiled.CatalogID, v2Compiled.LocationsHash), []Asset{*v2Compiled.LocationsAsset}); err != nil {
				return err
			}
			catalogs.privateLocations["sb-loc-race"] = store.PrivateLocationsRef{Committed: true, Key: v2Key}
		}
		return nil
	}

	runner := Runner{Books: books, Changes: changes, Reader: s3Reader, Builder: builder}
	runner = prepareFakeCompaction(runner)
	if _, err := runner.CompactSongbook(ctx, "sb-loc-race"); err != nil {
		t.Fatalf("CompactSongbook retry failed: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("expected 2 publish attempts, got %d", attempts)
	}
	// Verify v1, v2, and final v3 private location objects are distinct immutable keys.
	finalLoc := catalogs.privateLocations["sb-loc-race"]
	if !finalLoc.Committed || finalLoc.Key == "" || finalLoc.Key == v1Loc.Key || finalLoc.Key == v2Key {
		t.Fatalf("expected distinct final immutable key, got %+v (v1=%+v, v2=%q)", finalLoc, v1Loc, v2Key)
	}
	// v2's object was never overwritten by the winning or stale build.
	v2Read, err := s3Reader.ListSongs(store.WithPrivateLocations(ctx, store.PrivateLocationsRef{Committed: true, Key: v2Key}), v1.AssetPrefix, "sb-loc-race")
	if err != nil || len(v2Read) != 1 || v2Read[0].Location != `C:\v2\heroes.cdg` {
		t.Fatalf("v2 private locations object was mutated: err=%v songs=%+v", err, v2Read)
	}
	finalRead, err := s3Reader.ListSongs(store.WithPrivateLocations(ctx, finalLoc), v1.AssetPrefix, "sb-loc-race")
	if err != nil || len(finalRead) != 1 || finalRead[0].Location != `C:\v3\heroes.cdg` {
		t.Fatalf("final private locations mismatch: err=%v songs=%+v", err, finalRead)
	}
}

func TestBuildManifestCatalog_MergeFencesConcurrentLocationUpdateAndReplaceClears(t *testing.T) {
	ctx := context.Background()
	catalogs := newFakeCatalogStore()
	assets := &fakeAssetStore{}
	builder := Builder{Catalogs: catalogs, Assets: assets, Options: Options{SchemaVersion: 1}}

	v1, err := builder.BuildAndPublish(ctx, "sb-imp", []*models.Song{
		{Artist: "Queen", Title: "Heroes", Location: `C:\v1\heroes.cdg`, IsAvailable: true},
	})
	if err != nil {
		t.Fatalf("setup v1: %v", err)
	}
	v2Compiled, err := Compile([]*models.Song{
		{Artist: "Queen", Title: "Heroes", Location: `C:\v2\heroes.cdg`, IsAvailable: true},
	}, builder.Options)
	if err != nil {
		t.Fatal(err)
	}
	v2Key := PrivateLocationsKey("sb-imp", v2Compiled.CatalogID, v2Compiled.LocationsHash)

	books := &fakeSongbookStore{
		books: map[string]*models.Songbook{
			"sb-imp": {ID: "sb-imp", CatalogVersionID: v1.ID},
		},
	}
	s3Reader := &S3CatalogReader{
		Bucket: "test-bucket",
		Client: &fakeCatalogObjectAPI{objects: assets.objects},
	}

	attempts := 0
	catalogs.publishErrFunc = func(songbookID, catalogID string, opts ...store.PublicationOptions) error {
		attempts++
		if attempts == 1 {
			if err := assets.Put(ctx, PrivateLocationsPrefix("sb-imp", v2Compiled.CatalogID, v2Compiled.LocationsHash), []Asset{*v2Compiled.LocationsAsset}); err != nil {
				return err
			}
			catalogs.privateLocations["sb-imp"] = store.PrivateLocationsRef{Committed: true, Key: v2Key}
		}
		return nil
	}

	runner := Runner{Books: books, Reader: s3Reader, Builder: builder}
	mergedVer, err := runner.BuildManifestCatalog(ctx, "sb-imp", []*models.Song{
		{Artist: "Adele", Title: "Hello", Location: `C:\v2\hello.cdg`, IsAvailable: true},
	}, false)
	if err != nil {
		t.Fatalf("merge import failed: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("expected 2 merge publish attempts after private location conflict, got %d", attempts)
	}
	mergedLoc, _ := catalogs.GetPrivateLocations(ctx, "sb-imp")
	mergedSongs, err := s3Reader.ListSongs(store.WithPrivateLocations(ctx, mergedLoc), mergedVer.AssetPrefix, "sb-imp")
	if err != nil || len(mergedSongs) != 2 {
		t.Fatalf("unexpected merged songs: err=%v songs=%+v", err, mergedSongs)
	}
	byTitle := map[string]string{}
	for _, s := range mergedSongs {
		byTitle[s.Title] = s.Location
	}
	if byTitle["Heroes"] != `C:\v2\heroes.cdg` || byTitle["Hello"] != `C:\v2\hello.cdg` {
		t.Fatalf("merge did not preserve newer base location and incoming location: %+v", byTitle)
	}

	// Replace import without locations clears the committed private locations pointer.
	replacedVer, err := runner.BuildManifestCatalog(ctx, "sb-imp", []*models.Song{
		{Artist: "Adele", Title: "Hello", Location: "", IsAvailable: true},
	}, true)
	if err != nil {
		t.Fatalf("replace import failed: %v", err)
	}
	clearedLoc, _ := catalogs.GetPrivateLocations(ctx, "sb-imp")
	if !clearedLoc.Committed || clearedLoc.Key != "" {
		t.Fatalf("expected committed empty private locations after replace, got %+v", clearedLoc)
	}
	replacedSongs, err := s3Reader.ListSongs(store.WithPrivateLocations(ctx, clearedLoc), replacedVer.AssetPrefix, "sb-imp")
	if err != nil || len(replacedSongs) != 1 || replacedSongs[0].Location != "" {
		t.Fatalf("expected cleared locations after replace: err=%v songs=%+v", err, replacedSongs)
	}
}

func TestHiddenSongSurvivesCompactionForHostsAndIsExcludedFromPublicCatalog(t *testing.T) {
	ctx := context.Background()
	catalogs := newFakeCatalogStore()
	assets := &fakeAssetStore{}
	builder := Builder{Catalogs: catalogs, Assets: assets, Options: Options{SchemaVersion: 1}}

	baseSong := &models.Song{Artist: "Queen", Title: "Bohemian Rhapsody", Disc: "SC01", IsAvailable: true}
	ver, err := builder.BuildAndPublish(ctx, "sb-vis", []*models.Song{baseSong})
	if err != nil {
		t.Fatalf("publish base: %v", err)
	}
	s3Reader := &S3CatalogReader{
		Bucket: "test-bucket",
		Client: &fakeCatalogObjectAPI{objects: assets.objects},
	}
	publishedSongs, err := s3Reader.ListSongs(ctx, ver.AssetPrefix, "sb-vis")
	if err != nil || len(publishedSongs) != 1 {
		t.Fatalf("expected 1 published song, got err=%v len=%d", err, len(publishedSongs))
	}
	songID := publishedSongs[0].ID

	changes := newFakeCatalogChangeStore()
	books := &fakeSongbookStore{
		books: map[string]*models.Songbook{
			"sb-vis": {ID: "sb-vis", CatalogVersionID: ver.ID},
		},
	}
	runner := prepareFakeCompaction(Runner{
		Books:   books,
		Builder: builder,
		Reader:  s3Reader,
		Changes: changes,
	})

	hidden := *publishedSongs[0]
	hidden.IsAvailable = false
	if err := changes.PutCatalogChange(ctx, &models.CatalogChange{
		SongbookID: "sb-vis",
		SongID:     songID,
		Song:       &hidden,
		UpdatedAt:  time.Now().UTC(),
	}); err != nil {
		t.Fatalf("put hidden change: %v", err)
	}

	rawChanges, _ := changes.ListCatalogChanges(ctx, "sb-vis")
	pubChanges := publicCatalogChanges(rawChanges)
	if len(pubChanges) != 1 || !pubChanges[0].Deleted || pubChanges[0].Song != nil {
		t.Fatalf("expected public hidden override as Deleted=true without Song, got %+v", pubChanges)
	}

	// Compaction removes the hidden song from public search.json.gz, stores it in private hidden.json.gz,
	// and retires catalog_changes cleanly alongside other changes.
	addedSong := &models.Song{ID: "trk_added_visible", Artist: "Adele", Title: "Hello", IsAvailable: true}
	if err := changes.PutCatalogChange(ctx, &models.CatalogChange{
		SongbookID: "sb-vis",
		SongID:     addedSong.ID,
		Song:       addedSong,
		UpdatedAt:  time.Now().UTC().Add(100 * time.Millisecond),
	}); err != nil {
		t.Fatalf("put added song: %v", err)
	}
	ver2, err := runner.CompactSongbook(ctx, "sb-vis")
	if err != nil {
		t.Fatalf("compact hidden + visible songs: %v", err)
	}
	// Public catalog without private context only sees the 1 visible song (Adele).
	pubOnly, err := s3Reader.ListSongs(ctx, ver2.AssetPrefix, "sb-vis")
	if err != nil || len(pubOnly) != 1 || pubOnly[0].Title != "Hello" {
		t.Fatalf("expected 1 public song (Hello), got err=%v songs=%+v", err, pubOnly)
	}
	// Host catalog with committed private locations sees BOTH Hello (available) and Bohemian Rhapsody (hidden).
	locRef, _ := catalogs.GetPrivateLocations(ctx, "sb-vis")
	hostSongs, err := s3Reader.ListSongs(store.WithPrivateLocations(ctx, locRef), ver2.AssetPrefix, "sb-vis")
	if err != nil || len(hostSongs) != 2 {
		t.Fatalf("expected 2 host songs (1 visible + 1 hidden), got err=%v len=%d", err, len(hostSongs))
	}
	hiddenFound := false
	for _, s := range hostSongs {
		if s.ID == songID && !s.IsAvailable {
			hiddenFound = true
		}
	}
	if !hiddenFound {
		t.Fatalf("expected hidden song %s with IsAvailable=false in host list, got %+v", songID, hostSongs)
	}
	// All catalog_changes retired cleanly (zero compaction loop / cutoff conflict).
	surviving, _ := changes.ListCatalogChanges(ctx, "sb-vis")
	if len(surviving) != 0 {
		t.Fatalf("expected all catalog_changes retired after compaction, got %+v", surviving)
	}

	// Un-hiding restores the song to public search.json.gz.
	books.books["sb-vis"].CatalogVersionID = ver2.ID
	visible := hidden
	visible.IsAvailable = true
	changes.changes["sb-vis"] = []*models.CatalogChange{{
		SongbookID: "sb-vis",
		SongID:     songID,
		Song:       &visible,
		UpdatedAt:  time.Now().UTC().Add(time.Second),
	}}
	ver3, err := runner.CompactSongbook(ctx, "sb-vis")
	if err != nil {
		t.Fatalf("compact unhidden song: %v", err)
	}
	pubRestored, err := s3Reader.ListSongs(ctx, ver3.AssetPrefix, "sb-vis")
	if err != nil || len(pubRestored) != 2 {
		t.Fatalf("expected 2 public songs after un-hiding, got err=%v len=%d", err, len(pubRestored))
	}
}
