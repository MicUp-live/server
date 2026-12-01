package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

func TestPostgresCatalogSnapshotPublishesAndRetiresTogether(t *testing.T) {
	s := openTestStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	owner := createTestUser(t, s, "catalog-snapshot@example.test", true, true)
	book := createTestSongbook(t, s, owner.ID, "", false)
	before := readyCatalogForSnapshotTest(t, ctx, s, "snapshot-before")
	after := readyCatalogForSnapshotTest(t, ctx, s, "snapshot-after")
	if err := s.PublishCatalogVersion(ctx, book.ID, before); err != nil {
		t.Fatal(err)
	}

	clock := time.Date(2026, 11, 30, 20, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	delta := &models.CatalogChange{SongbookID: book.ID, SongID: "manual-add", Song: &models.Song{
		ID: "manual-add", SongbookID: book.ID, Title: "Added", IsAvailable: true,
	}}
	if err := s.PutCatalogChange(ctx, delta); err != nil {
		t.Fatal(err)
	}
	atBuild := requireCatalogSnapshot(t, ctx, s, book.ID, before, 1)
	old := atBuild.Changes[0]
	options := store.PublicationOptions{ExpectedBaseVersion: &before, CompactedChanges: []store.CatalogChangeRevision{
		{SongID: old.SongID, UpdatedAt: old.UpdatedAt},
	}}

	// A same-clock replacement still has a distinct revision, so the stale
	// build can commit neither the new pointer nor a cutoff.
	delta.Song.Title = "Edited during build"
	if err := s.PutCatalogChange(ctx, delta); err != nil {
		t.Fatal(err)
	}
	if err := s.PublishCatalogVersion(ctx, book.ID, after, options); !errors.Is(err, store.ErrCatalogChangesConflict) {
		t.Fatalf("stale publish error = %v", err)
	}
	current := requireCatalogSnapshot(t, ctx, s, book.ID, before, 1)
	if !current.Cutoff.IsZero() || current.Changes[0].Song.Title != "Edited during build" {
		t.Fatalf("failed publication changed the snapshot: %+v", current)
	}
	options.CompactedChanges[0].UpdatedAt = current.Changes[0].UpdatedAt

	// Keep the publication transaction open and inspect from another
	// connection. Readers see either the old base plus the add, or the new
	// base without it, including before physical cleanup.
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := s.publishCatalogVersionTx(ctx, tx, book.ID, after, options); err != nil {
		t.Fatal(err)
	}
	var lockedID string
	err = s.pool.QueryRow(ctx, `SELECT id FROM songbooks WHERE id = $1 FOR UPDATE NOWAIT`, book.ID).Scan(&lockedID)
	var lockErr *pgconn.PgError
	if !errors.As(err, &lockErr) || lockErr.Code != "55P03" {
		t.Fatalf("publication did not fence concurrent override writers: %v", err)
	}
	requireCatalogSnapshot(t, ctx, s, book.ID, before, 1)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	published := requireCatalogSnapshot(t, ctx, s, book.ID, after, 0)
	if !published.Cutoff.Equal(delta.UpdatedAt) {
		t.Fatalf("publication cutoff = %v, want %v", published.Cutoff, delta.UpdatedAt)
	}
	if hasWork, err := s.HasCatalogWork(ctx, book.ID); err != nil || !hasWork {
		t.Fatalf("retired rows must remain eligible for cleanup: %v, %v", hasWork, err)
	}

	staleEdit := &models.CatalogChange{SongbookID: book.ID, SongID: delta.SongID, Deleted: true}
	if err := s.PutCatalogChange(store.WithCatalogRevision(ctx, current), staleEdit); !errors.Is(err, store.ErrCatalogChangesConflict) {
		t.Fatalf("write with a pre-publication identity error = %v", err)
	}
	requireCatalogSnapshot(t, ctx, s, book.ID, after, 0)

	// A slow writer's clock cannot place a valid new override below the cutoff.
	newer := &models.CatalogChange{SongbookID: book.ID, SongID: "compiled-track", Deleted: true, UpdatedAt: clock.Add(-time.Hour)}
	if err := s.PutCatalogChange(store.WithCatalogRevision(ctx, published), newer); err != nil {
		t.Fatal(err)
	}
	if err := s.PurgeRetiredCatalogChanges(ctx, book.ID); err != nil {
		t.Fatal(err)
	}
	final := requireCatalogSnapshot(t, ctx, s, book.ID, after, 1)
	if final.Changes[0].SongID != newer.SongID || !newer.UpdatedAt.After(published.Cutoff) {
		t.Fatalf("cleanup did not preserve the new revision: %+v", final.Changes)
	}
	// Reusing the same content-addressed version can still change which
	// overrides are visible. The cutoff also fences such publications.
	if err := s.PublishCatalogVersion(ctx, book.ID, after, store.PublicationOptions{
		ExpectedBaseVersion: &after,
		CompactedChanges:    []store.CatalogChangeRevision{{SongID: newer.SongID, UpdatedAt: newer.UpdatedAt}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutCatalogChange(store.WithCatalogRevision(ctx, final), staleEdit); !errors.Is(err, store.ErrCatalogChangesConflict) {
		t.Fatalf("same-version compaction did not invalidate the old cutoff: %v", err)
	}
	if err := s.PurgeRetiredCatalogChanges(ctx, book.ID); err != nil {
		t.Fatal(err)
	}
	if hasWork, err := s.HasCatalogWork(ctx, book.ID); err != nil || hasWork {
		t.Fatalf("only the durable cutoff should remain: %v, %v", hasWork, err)
	}
}

func TestPostgresCatalogCutoffHandlesLargeOverrideBacklog(t *testing.T) {
	s := openTestStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	owner := createTestUser(t, s, "catalog-large-snapshot@example.test", true, true)
	book := createTestSongbook(t, s, owner.ID, "", false)
	version := readyCatalogForSnapshotTest(t, ctx, s, "snapshot-large")
	const count = 3001
	at := time.Date(2026, 11, 30, 20, 0, 0, 0, time.UTC)
	if _, err := s.pool.Exec(ctx, `INSERT INTO catalog_changes (songbook_id, song_id, deleted, updated_at)
		SELECT $1, 'track-' || sequence, TRUE, $2 FROM generate_series(1, $3::int) AS sequence`,
		book.ID, at, count); err != nil {
		t.Fatal(err)
	}
	before := requireCatalogSnapshot(t, ctx, s, book.ID, "", count)
	revisions := make([]store.CatalogChangeRevision, 0, count)
	for _, change := range before.Changes {
		revisions = append(revisions, store.CatalogChangeRevision{SongID: change.SongID, UpdatedAt: change.UpdatedAt})
	}
	if err := s.PublishCatalogVersion(ctx, book.ID, version, store.PublicationOptions{
		ExpectedBaseVersion: &before.VersionID,
		CompactedChanges:    revisions,
	}); err != nil {
		t.Fatal(err)
	}
	requireCatalogSnapshot(t, ctx, s, book.ID, version, 0)
	if hasWork, err := s.HasCatalogWork(ctx, book.ID); err != nil || !hasWork {
		t.Fatalf("large backlog disappeared before physical cleanup: %v, %v", hasWork, err)
	}
	if err := s.PurgeRetiredCatalogChanges(ctx, book.ID); err != nil {
		t.Fatal(err)
	}
	if hasWork, err := s.HasCatalogWork(ctx, book.ID); err != nil || hasWork {
		t.Fatalf("retired backlog remains after batch cleanup: %v, %v", hasWork, err)
	}
}

func readyCatalogForSnapshotTest(t *testing.T, ctx context.Context, s *Store, id string) string {
	t.Helper()
	version := &models.CatalogVersion{ID: id, SchemaVersion: 1}
	if err := s.CreateCatalogVersion(ctx, version); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MarkCatalogVersionReady(ctx, id, "catalogs/"+id, 1, version.LeaseToken); err != nil {
		t.Fatal(err)
	}
	return id
}

func requireCatalogSnapshot(t *testing.T, ctx context.Context, s *Store, songbookID, versionID string, overrides int) store.CatalogSnapshot {
	t.Helper()
	snapshot, err := s.ReadCatalogSnapshot(ctx, songbookID)
	if err != nil || snapshot.VersionID != versionID || len(snapshot.Changes) != overrides {
		t.Fatalf("snapshot has version %q and %d overrides (err %v), want %q and %d",
			snapshot.VersionID, len(snapshot.Changes), err, versionID, overrides)
	}
	return snapshot
}

func TestPostgresCatalogWritesFenceClearAndTargetRevisions(t *testing.T) {
	s := openTestStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	owner := createTestUser(t, s, "catalog-clear-snapshot@example.test", true, true)
	book := createTestSongbook(t, s, owner.ID, "", false)
	clock := time.Date(2026, 11, 30, 20, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }

	put := func(ctx context.Context, id string, title string) error {
		return s.PutCatalogChange(ctx, &models.CatalogChange{SongbookID: book.ID, SongID: id, Song: &models.Song{
			ID: id, SongbookID: book.ID, Title: title, IsAvailable: true,
		}})
	}
	if err := put(ctx, "older-song", "Original"); err != nil {
		t.Fatal(err)
	}
	original := requireCatalogSnapshot(t, ctx, s, book.ID, "", 1)
	readContext := store.WithCatalogRevision(ctx, original)
	if err := put(readContext, "older-song", "First edit"); err != nil {
		t.Fatal(err)
	}
	if err := put(readContext, "older-song", "Stale edit"); !errors.Is(err, store.ErrCatalogChangesConflict) {
		t.Fatalf("record changed without a catalog publication, err = %v", err)
	}
	beforeClear := requireCatalogSnapshot(t, ctx, s, book.ID, "", 1)
	clock = clock.Add(-time.Second)
	if err := s.PutCatalogChange(ctx, &models.CatalogChange{SongbookID: book.ID, SongID: models.CatalogClearSongID, Clear: true}); err != nil {
		t.Fatal(err)
	}
	if err := put(store.WithCatalogRevision(ctx, beforeClear), "older-song", "Stale resurrection"); !errors.Is(err, store.ErrCatalogChangesConflict) {
		t.Fatalf("clear must fence earlier edits, err = %v", err)
	}
	clock = clock.Add(-time.Second)
	if err := put(ctx, "newer-song", "After clear"); err != nil {
		t.Fatal(err)
	}
	snapshot := requireCatalogSnapshot(t, ctx, s, book.ID, "", 3)
	songs := models.ApplyCatalogChanges(nil, snapshot.Changes)
	if len(songs) != 1 || songs["newer-song"] == nil {
		t.Fatalf("clock skew changed clear order: %+v", songs)
	}
}

func TestPostgresPrivateLocationsPointerPublicationAndFencing(t *testing.T) {
	s := openTestStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	owner := createTestUser(t, s, "private-loc-snapshot@example.test", true, true)
	book := createTestSongbook(t, s, owner.ID, "", false)
	ver := readyCatalogForSnapshotTest(t, ctx, s, "priv-loc-ver")

	// Uncommitted book returns Committed=false and is omitted from ListActivePrivateLocations.
	initialRef, err := s.GetPrivateLocations(ctx, book.ID)
	if err != nil || initialRef.Committed || initialRef.Key != "" {
		t.Fatalf("unexpected initial private locations ref: %+v, err=%v", initialRef, err)
	}
	initialSnap, err := s.ReadCatalogSnapshot(ctx, book.ID)
	if err != nil || initialSnap.PrivateLocations.Committed {
		t.Fatalf("unexpected initial snapshot private locations: %+v, err=%v", initialSnap.PrivateLocations, err)
	}

	// Publish first private locations pointer atomically with version.
	key1 := "private/songbooks/" + book.ID + "/" + ver + "/hash1/locations.json.gz"
	if err := s.PublishCatalogVersion(ctx, book.ID, ver, store.PublicationOptions{
		ExpectedBaseVersion:      &initialSnap.VersionID,
		ExpectedPrivateLocations: &initialSnap.PrivateLocations,
		PrivateLocationsKey:      &key1,
	}); err != nil {
		t.Fatalf("publish key1: %v", err)
	}

	snap1, err := s.ReadCatalogSnapshot(ctx, book.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !snap1.PrivateLocations.Committed || snap1.PrivateLocations.Key != key1 {
		t.Fatalf("snapshot private locations = %+v, want %q", snap1.PrivateLocations, key1)
	}

	// Marker must never leak into overrides, cleanup, or HasCatalogWork.
	if hasWork, err := s.HasCatalogWork(ctx, book.ID); err != nil || hasWork {
		t.Fatalf("HasCatalogWork = %v, %v; want false", hasWork, err)
	}
	if changes, err := s.ListCatalogChanges(ctx, book.ID); err != nil || len(changes) != 0 {
		t.Fatalf("ListCatalogChanges leaked marker: %+v, %v", changes, err)
	}
	if err := s.PutCatalogChange(ctx, &models.CatalogChange{SongbookID: book.ID, SongID: catalogPrivateLocations, Deleted: true}); err == nil {
		t.Fatal("PutCatalogChange must reject reserved private locations marker")
	}
	if err := s.DeleteCatalogChange(ctx, book.ID, catalogPrivateLocations, time.Time{}); err == nil {
		t.Fatal("DeleteCatalogChange must reject reserved private locations marker")
	}

	// Competing location-only update advances key1 -> key2; stale publication
	// expecting initialRef or key1 fails and rolls back without changing key2.
	key2 := "private/songbooks/" + book.ID + "/" + ver + "/hash2/locations.json.gz"
	if err := s.PublishCatalogVersion(ctx, book.ID, ver, store.PublicationOptions{
		ExpectedBaseVersion:      &ver,
		ExpectedPrivateLocations: &snap1.PrivateLocations,
		PrivateLocationsKey:      &key2,
	}); err != nil {
		t.Fatalf("publish key2: %v", err)
	}

	staleKey := "private/songbooks/" + book.ID + "/" + ver + "/stale/locations.json.gz"
	err = s.PublishCatalogVersion(ctx, book.ID, ver, store.PublicationOptions{
		ExpectedBaseVersion:      &ver,
		ExpectedPrivateLocations: &snap1.PrivateLocations,
		PrivateLocationsKey:      &staleKey,
	})
	if !errors.Is(err, store.ErrPublicationBaseConflict) || !errors.Is(err, store.ErrStalePublication) {
		t.Fatalf("stale location publish error = %v, want ErrPublicationBaseConflict", err)
	}
	afterStale, err := s.GetPrivateLocations(ctx, book.ID)
	if err != nil || !afterStale.Committed || afterStale.Key != key2 {
		t.Fatalf("failed publish mutated private locations: %+v, err=%v", afterStale, err)
	}

	// Stale override write using snap1 revision is fenced after location-only publish.
	if err := s.PutCatalogChange(store.WithCatalogRevision(ctx, snap1), &models.CatalogChange{
		SongbookID: book.ID,
		SongID:     "song-after-loc",
		Song:       &models.Song{ID: "song-after-loc", SongbookID: book.ID, Title: "Test", IsAvailable: true},
	}); !errors.Is(err, store.ErrCatalogChangesConflict) {
		t.Fatalf("stale override write after location publish error = %v", err)
	}

	// Publishing an empty key commits an explicitly cleared pointer.
	emptyKey := ""
	if err := s.PublishCatalogVersion(ctx, book.ID, ver, store.PublicationOptions{
		ExpectedBaseVersion:      &ver,
		ExpectedPrivateLocations: &afterStale,
		PrivateLocationsKey:      &emptyKey,
	}); err != nil {
		t.Fatalf("publish empty key: %v", err)
	}
	clearedRef, err := s.GetPrivateLocations(ctx, book.ID)
	if err != nil || !clearedRef.Committed || clearedRef.Key != "" {
		t.Fatalf("cleared private locations = %+v, err=%v", clearedRef, err)
	}
	activeMap, err := s.ListActivePrivateLocations(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := activeMap[book.ID]; !ok || !got.Committed || got.Key != "" {
		t.Fatalf("ListActivePrivateLocations[%s] = (%+v, %v), want committed empty", book.ID, got, ok)
	}

	// Backward clock skew without __catalog_write_clock__ still advances past __private_locations__.updated_at,
	// and PurgeRetiredCatalogChanges preserves __private_locations__ while purging retired overrides.
	pastClock := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return pastClock }
	retired := &models.CatalogChange{
		SongbookID: book.ID,
		SongID:     "retired-after-loc",
		Song:       &models.Song{ID: "retired-after-loc", SongbookID: book.ID, Title: "Retired", IsAvailable: true},
		UpdatedAt:  pastClock,
	}
	if err := s.PutCatalogChange(ctx, retired); err != nil {
		t.Fatalf("put override under backward clock: %v", err)
	}
	key3 := "private/songbooks/" + book.ID + "/" + ver + "/hash3/locations.json.gz"
	if err := s.PublishCatalogVersion(ctx, book.ID, ver, store.PublicationOptions{
		ExpectedBaseVersion:      &ver,
		ExpectedPrivateLocations: &clearedRef,
		PrivateLocationsKey:      &key3,
		CompactedChanges:         []store.CatalogChangeRevision{{SongID: retired.SongID, UpdatedAt: retired.UpdatedAt}},
	}); err != nil {
		t.Fatalf("compact retired override with private locations: %v", err)
	}
	if err := s.PurgeRetiredCatalogChanges(ctx, book.ID); err != nil {
		t.Fatalf("PurgeRetiredCatalogChanges: %v", err)
	}
	afterPurge, err := s.GetPrivateLocations(ctx, book.ID)
	if err != nil || !afterPurge.Committed || afterPurge.Key != key3 {
		t.Fatalf("PurgeRetiredCatalogChanges corrupted __private_locations__: %+v, err=%v", afterPurge, err)
	}

	// DeleteSongbook cascades cleanup of __private_locations__.
	if err := s.DeleteSongbook(ctx, book.ID); err != nil {
		t.Fatalf("DeleteSongbook: %v", err)
	}
	activeAfterDelete, err := s.ListActivePrivateLocations(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := activeAfterDelete[book.ID]; ok {
		t.Fatalf("expected deleted songbook %s removed from ListActivePrivateLocations", book.ID)
	}
}
