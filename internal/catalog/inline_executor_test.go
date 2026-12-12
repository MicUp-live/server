package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"

	"micup.live/server/internal/importjob"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

type fakeManifestS3 struct {
	objects   map[string][]byte
	gets      []string
	deleted   []string
	deleteErr error
}

func (f *fakeManifestS3) GetObject(_ context.Context, input *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	key := ""
	if input.Key != nil {
		key = *input.Key
	}
	f.gets = append(f.gets, key)
	body, ok := f.objects[key]
	if !ok {
		return nil, os.ErrNotExist
	}
	return &s3.GetObjectOutput{
		Body: io.NopCloser(bytes.NewReader(body)),
	}, nil
}

func (f *fakeManifestS3) DeleteObject(_ context.Context, input *s3.DeleteObjectInput, _ ...func(*s3.Options)) (*s3.DeleteObjectOutput, error) {
	key := ""
	if input.Key != nil {
		key = *input.Key
	}
	f.deleted = append(f.deleted, key)
	if f.deleteErr != nil {
		return nil, f.deleteErr
	}
	delete(f.objects, key)
	return &s3.DeleteObjectOutput{}, nil
}

func TestInlineExecutor_RunImport_PublishesCatalogAndDeletesManifest(t *testing.T) {
	ctx := context.Background()
	catalogs := newFakeCatalogStore()
	var capturedOpts store.PublicationOptions
	catalogs.publishErrFunc = func(_ string, _ string, opts ...store.PublicationOptions) error {
		if len(opts) > 0 {
			capturedOpts = opts[0]
		}
		return nil
	}
	assets := &fakeAssetStore{}
	books := &fakeSongbookStore{
		books: map[string]*models.Songbook{
			"sb-1": {ID: "sb-1"},
		},
	}
	imports := &fakeServiceImportJobStore{
		jobs: map[string]*models.ImportJob{
			"job-1": {
				ID:            "job-1",
				SongbookID:    "sb-1",
				ManifestKey:   "imports/job-1.json",
				Status:        models.ImportJobQueued,
				DispatchReady: true,
				TotalSongs:    2,
				Generation:    3,
			},
		},
	}

	manifestBody, err := json.Marshal(sourceManifest{
		Songs: []*models.Song{
			{Artist: "Queen", Title: "Bohemian Rhapsody", Fingerprint: "fp-1", IsAvailable: true},
			{Artist: "Adele", Title: "Hello", Fingerprint: "fp-2", IsAvailable: true},
		},
	})
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	s3Fake := &fakeManifestS3{
		objects: map[string][]byte{
			"imports/job-1.json": manifestBody,
		},
	}

	runner := &Runner{
		Books:   books,
		Imports: imports,
		Reader:  &fakeCatalogReader{},
		Builder: Builder{Catalogs: catalogs, Assets: assets, Options: Options{SchemaVersion: 1}},
	}
	exec, err := NewInlineExecutor(runner, "test-bucket", s3Fake)
	if err != nil {
		t.Fatalf("NewInlineExecutor: %v", err)
	}

	if err := exec.ImportQueue().Enqueue(ctx, importjob.Job{
		ID:          "job-1",
		ManifestKey: "imports/job-1.json",
		Generation:  3,
	}); err != nil {
		t.Fatalf("RunImport: %v", err)
	}

	if len(s3Fake.gets) != 1 {
		t.Fatalf("expected 1 S3 manifest read, got %d", len(s3Fake.gets))
	}
	if len(s3Fake.deleted) != 1 || s3Fake.deleted[0] != "imports/job-1.json" {
		t.Fatalf("expected source manifest deletion, got %v", s3Fake.deleted)
	}
	publishedID := catalogs.published["sb-1"]
	if publishedID == "" {
		t.Fatalf("expected published catalog version for sb-1")
	}
	version := catalogs.versions[publishedID]
	if version == nil || version.SongCount != 2 {
		t.Fatalf("expected 2 published songs, got %+v", version)
	}
	if capturedOpts.JobID != "job-1" || capturedOpts.JobGeneration != 3 || capturedOpts.ProcessedSongs != 2 {
		t.Fatalf("unexpected publication options: %+v", capturedOpts)
	}
	if imports.jobs["job-1"].ProcessedSongs != 2 {
		t.Fatalf("expected processed_songs=2, got %d", imports.jobs["job-1"].ProcessedSongs)
	}
}

func TestInlineExecutor_RunImport_MalformedManifestFailsJobAndDeletesObject(t *testing.T) {
	ctx := context.Background()
	catalogs := newFakeCatalogStore()
	assets := &fakeAssetStore{}
	imports := &fakeServiceImportJobStore{
		jobs: map[string]*models.ImportJob{
			"job-bad": {
				ID:            "job-bad",
				SongbookID:    "sb-1",
				ManifestKey:   "imports/job-bad.json",
				Status:        models.ImportJobQueued,
				DispatchReady: true,
				Generation:    1,
			},
		},
	}
	s3Fake := &fakeManifestS3{
		objects: map[string][]byte{
			"imports/job-bad.json": []byte("{not-json"),
		},
	}
	runner := &Runner{
		Imports: imports,
		Reader:  &fakeCatalogReader{},
		Builder: Builder{Catalogs: catalogs, Assets: assets, Options: Options{SchemaVersion: 1}},
	}
	exec, err := NewInlineExecutor(runner, "test-bucket", s3Fake)
	if err != nil {
		t.Fatalf("NewInlineExecutor: %v", err)
	}

	if err := exec.RunImport(ctx, importjob.Job{
		ID:          "job-bad",
		ManifestKey: "imports/job-bad.json",
		Generation:  1,
	}); err != nil {
		t.Fatalf("expected nil error after rejecting malformed manifest, got %v", err)
	}

	job := imports.jobs["job-bad"]
	if job.Status != models.ImportJobFailed || job.Error != malformedManifestReason {
		t.Fatalf("expected failed job with %q, got status=%q error=%q", malformedManifestReason, job.Status, job.Error)
	}
	if len(s3Fake.deleted) != 1 || s3Fake.deleted[0] != "imports/job-bad.json" {
		t.Fatalf("expected malformed manifest deletion, got %v", s3Fake.deleted)
	}
}

func TestInlineExecutor_RunImport_AlreadyCompletedIsNoOp(t *testing.T) {
	ctx := context.Background()
	imports := &fakeServiceImportJobStore{
		jobs: map[string]*models.ImportJob{
			"job-done": {
				ID:         "job-done",
				SongbookID: "sb-1",
				Status:     models.ImportJobCompleted,
			},
		},
	}
	s3Fake := &fakeManifestS3{objects: map[string][]byte{}}
	runner := &Runner{
		Imports: imports,
		Reader:  &fakeCatalogReader{},
		Builder: Builder{Catalogs: newFakeCatalogStore(), Assets: &fakeAssetStore{}, Options: Options{SchemaVersion: 1}},
	}
	exec, err := NewInlineExecutor(runner, "test-bucket", s3Fake)
	if err != nil {
		t.Fatalf("NewInlineExecutor: %v", err)
	}

	if err := exec.RunImport(ctx, importjob.Job{
		ID:          "job-done",
		ManifestKey: "imports/job-done.json",
	}); err != nil {
		t.Fatalf("expected nil for already completed job, got %v", err)
	}
	if len(s3Fake.gets) != 0 {
		t.Fatalf("expected 0 S3 calls for completed job, got %d", len(s3Fake.gets))
	}
}

func TestInlineExecutor_RunBuild_CompactsPendingChanges(t *testing.T) {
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
	runner := prepareFakeCompaction(Runner{
		Books:   books,
		Changes: changes,
		Reader:  &fakeCatalogReader{},
		Builder: Builder{Catalogs: catalogs, Assets: assets, Options: Options{SchemaVersion: 1}},
	})
	exec, err := NewInlineExecutor(&runner, "test-bucket", &fakeManifestS3{})
	if err != nil {
		t.Fatalf("NewInlineExecutor: %v", err)
	}

	if err := exec.BuildQueue().Enqueue(ctx, BuildJob{SongbookID: "songbook-1", Compaction: true}); err != nil {
		t.Fatalf("RunBuild compaction: %v", err)
	}

	if catalogs.published["songbook-1"] == "" {
		t.Fatalf("expected published catalog version after inline compaction")
	}
	if len(changes.deletedWithTime) != 1 {
		t.Fatalf("expected 1 retired change, got %d", len(changes.deletedWithTime))
	}
}

func TestNormalizeManifestSongs_DeterministicIDs(t *testing.T) {
	songs := []*models.Song{
		{Fingerprint: "dup-fp", Artist: "A", Title: "1"},
		{Fingerprint: "dup-fp", Artist: "A", Title: "2"},
		{ID: "keep-me", Fingerprint: "other-fp", Artist: "B", Title: "3"},
	}
	NormalizeManifestSongs(songs, "sb-9")
	if songs[0].SongbookID != "sb-9" || songs[1].SongbookID != "sb-9" || songs[2].SongbookID != "sb-9" {
		t.Fatalf("expected songbook_id sb-9 on all songs")
	}
	if !strings.HasPrefix(songs[0].ID, "import-") || !strings.HasPrefix(songs[1].ID, "import-") {
		t.Fatalf("expected import- prefix, got %q and %q", songs[0].ID, songs[1].ID)
	}
	if songs[0].ID == songs[1].ID {
		t.Fatalf("expected distinct IDs for duplicate fingerprints, got %q", songs[0].ID)
	}
	if songs[2].ID != "keep-me" {
		t.Fatalf("expected existing ID to be preserved, got %q", songs[2].ID)
	}
}

func TestInlineExecutor_RunImport_FailureAfterClaimMarksJobFailed(t *testing.T) {
	ctx := context.Background()
	imports := &fakeServiceImportJobStore{
		jobs: map[string]*models.ImportJob{
			"job-missing": {
				ID:            "job-missing",
				SongbookID:    "sb-1",
				ManifestKey:   "imports/job-missing.json",
				Status:        models.ImportJobQueued,
				DispatchReady: true,
				Generation:    1,
			},
		},
	}
	runner := &Runner{
		Imports: imports,
		Reader:  &fakeCatalogReader{},
		Builder: Builder{Catalogs: newFakeCatalogStore(), Assets: &fakeAssetStore{}, Options: Options{SchemaVersion: 1}},
	}
	exec, err := NewInlineExecutor(runner, "test-bucket", &fakeManifestS3{objects: map[string][]byte{}})
	if err != nil {
		t.Fatalf("NewInlineExecutor: %v", err)
	}

	if err := exec.RunImport(ctx, importjob.Job{
		ID:          "job-missing",
		ManifestKey: "imports/job-missing.json",
		Generation:  1,
	}); err == nil {
		t.Fatalf("expected error when source manifest is missing")
	}

	job := imports.jobs["job-missing"]
	if job.Status != models.ImportJobFailed {
		t.Fatalf("expected failed status instead of wedged processing, got %q", job.Status)
	}
	if !strings.Contains(job.Error, "read source manifest") {
		t.Fatalf("expected error reason on failed job, got %q", job.Error)
	}
}

func TestInlineExecutor_RunImport_PostPublishDeleteFailureStillSucceeds(t *testing.T) {
	ctx := context.Background()
	catalogs := newFakeCatalogStore()
	books := &fakeSongbookStore{books: map[string]*models.Songbook{"sb-1": {ID: "sb-1"}}}
	imports := &fakeServiceImportJobStore{
		jobs: map[string]*models.ImportJob{
			"job-del": {
				ID:            "job-del",
				SongbookID:    "sb-1",
				ManifestKey:   "imports/job-del.json",
				Status:        models.ImportJobQueued,
				DispatchReady: true,
				Generation:    1,
			},
		},
	}
	manifestBody, err := json.Marshal(sourceManifest{
		Songs: []*models.Song{{Artist: "Queen", Title: "Radio Ga Ga", Fingerprint: "fp-1", IsAvailable: true}},
	})
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	s3Fake := &fakeManifestS3{
		objects:   map[string][]byte{"imports/job-del.json": manifestBody},
		deleteErr: errors.New("s3 delete throttled"),
	}
	runner := &Runner{
		Books:   books,
		Imports: imports,
		Reader:  &fakeCatalogReader{},
		Builder: Builder{Catalogs: catalogs, Assets: &fakeAssetStore{}, Options: Options{SchemaVersion: 1}},
	}
	exec, err := NewInlineExecutor(runner, "test-bucket", s3Fake)
	if err != nil {
		t.Fatalf("NewInlineExecutor: %v", err)
	}

	if err := exec.RunImport(ctx, importjob.Job{
		ID:          "job-del",
		ManifestKey: "imports/job-del.json",
		Generation:  1,
	}); err != nil {
		t.Fatalf("expected nil error when only post-publish manifest delete fails, got %v", err)
	}
	if catalogs.published["sb-1"] == "" {
		t.Fatalf("expected catalog to remain published")
	}
}

func TestInlineExecutor_RunImport_OversizedManifestFailsJobAndDeletesObject(t *testing.T) {
	ctx := context.Background()
	imports := &fakeServiceImportJobStore{
		jobs: map[string]*models.ImportJob{
			"job-big": {
				ID:            "job-big",
				SongbookID:    "sb-1",
				ManifestKey:   "imports/job-big.json",
				Status:        models.ImportJobQueued,
				DispatchReady: true,
				Generation:    1,
			},
		},
	}
	s3Fake := &fakeManifestS3{
		objects: map[string][]byte{"imports/job-big.json": []byte(strings.Repeat("a", 128))},
	}
	runner := &Runner{
		Imports: imports,
		Reader:  &fakeCatalogReader{},
		Builder: Builder{Catalogs: newFakeCatalogStore(), Assets: &fakeAssetStore{}, Options: Options{SchemaVersion: 1}},
	}
	exec, err := NewInlineExecutor(runner, "test-bucket", s3Fake)
	if err != nil {
		t.Fatalf("NewInlineExecutor: %v", err)
	}
	exec.MaxManifestBytes = 64

	if err := exec.RunImport(ctx, importjob.Job{
		ID:          "job-big",
		ManifestKey: "imports/job-big.json",
		Generation:  1,
	}); err != nil {
		t.Fatalf("expected nil after rejecting oversized manifest, got %v", err)
	}
	job := imports.jobs["job-big"]
	if job.Status != models.ImportJobFailed || job.Error != oversizedManifestReason {
		t.Fatalf("expected failed oversized job, got status=%q error=%q", job.Status, job.Error)
	}
	if len(s3Fake.deleted) != 1 || s3Fake.deleted[0] != "imports/job-big.json" {
		t.Fatalf("expected oversized manifest deletion, got %v", s3Fake.deleted)
	}
}
