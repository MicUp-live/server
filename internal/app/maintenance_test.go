package app

import (
	"context"
	"testing"
	"time"

	"micup.live/server/internal/catalog"
	"micup.live/server/internal/config"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

type stubSweeper struct {
	report store.ExpiredRowSweepReport
	err    error
	called bool
}

func (s *stubSweeper) SweepExpiredRows(_ context.Context, _ time.Time) (store.ExpiredRowSweepReport, error) {
	s.called = true
	return s.report, s.err
}

type stubPendingCompactionLister struct {
	ids []string
}

func (s *stubPendingCompactionLister) ListSongbooksWithCatalogChanges(_ context.Context) ([]string, error) {
	return s.ids, nil
}

type stubBuildQueue struct {
	jobs []catalog.BuildJob
}

func (s *stubBuildQueue) Enqueue(_ context.Context, job catalog.BuildJob) error {
	s.jobs = append(s.jobs, job)
	return nil
}

type stubCatalogVersionLister struct {
	versions []*models.CatalogVersion
}

func (s *stubCatalogVersionLister) ListCatalogVersions(_ context.Context) ([]*models.CatalogVersion, error) {
	return s.versions, nil
}

type stubMaintenanceSongbooks struct {
	store.SongbookStore
	songbooks []*models.Songbook
}

func (s *stubMaintenanceSongbooks) ListSongbooks(_ context.Context) ([]*models.Songbook, error) {
	return s.songbooks, nil
}

type stubMaintenanceCatalogs struct {
	store.CatalogStore
	purgedIDs []string
}

func (s *stubMaintenanceCatalogs) PurgeCatalogVersion(_ context.Context, id string, _ func(string) error, _ ...store.PurgeCatalogOptions) error {
	s.purgedIDs = append(s.purgedIDs, id)
	return nil
}

type stubMaintenanceManifestWriter struct{}

func (stubMaintenanceManifestWriter) Put(context.Context, string, []byte) error { return nil }
func (stubMaintenanceManifestWriter) Presign(context.Context, string, int64) (string, error) {
	return "", nil
}
func (stubMaintenanceManifestWriter) DeleteKey(context.Context, string) error    { return nil }
func (stubMaintenanceManifestWriter) DeletePrefix(context.Context, string) error { return nil }

type stubMaintenanceImportJobs struct {
	store.ImportJobStore
	jobs       []*models.ImportJob
	failedIDs  []string
	deletedIDs []string
}

func (s *stubMaintenanceImportJobs) ListImportJobs(_ context.Context) ([]*models.ImportJob, error) {
	return s.jobs, nil
}

func (s *stubMaintenanceImportJobs) FailImportJob(_ context.Context, id, _ string) error {
	s.failedIDs = append(s.failedIDs, id)
	return nil
}

func (s *stubMaintenanceImportJobs) DeleteImportJob(_ context.Context, id string) error {
	s.deletedIDs = append(s.deletedIDs, id)
	return nil
}

func TestRunMaintenance_SweepsAndCompactsPendingOverlays(t *testing.T) {
	sweeper := &stubSweeper{
		report: store.ExpiredRowSweepReport{
			Complete: true,
			Deleted:  map[string]int64{"auth_sessions": 3},
		},
	}
	queue := &stubBuildQueue{}
	deps := Dependencies{
		ExpiredRowSweeper:       sweeper,
		PendingCompactionLister: &stubPendingCompactionLister{ids: []string{"sb-1", "sb-2"}},
		CatalogJobs:             queue,
	}

	report, err := RunMaintenance(context.Background(), config.Config{}, deps)
	if err != nil {
		t.Fatalf("RunMaintenance: %v", err)
	}
	if !sweeper.called || !report.Sweep.Complete || report.Sweep.Deleted["auth_sessions"] != 3 {
		t.Fatalf("unexpected sweep report: %+v", report.Sweep)
	}
	if report.CompactedSongbooks != 2 || len(queue.jobs) != 2 {
		t.Fatalf("expected 2 compacted songbooks, got report=%d jobs=%d", report.CompactedSongbooks, len(queue.jobs))
	}
}

func TestRunMaintenance_PurgesOnlyUnreferencedCatalogsOutsideGrace(t *testing.T) {
	old := time.Now().UTC().Add(-time.Hour)
	recent := time.Now().UTC().Add(-time.Minute)
	catalogs := &stubMaintenanceCatalogs{}
	deps := Dependencies{
		Songbooks: &stubMaintenanceSongbooks{
			songbooks: []*models.Songbook{
				{ID: "sb-1", CatalogVersionID: "cv-active"},
			},
		},
		CatalogVersionLister: &stubCatalogVersionLister{
			versions: []*models.CatalogVersion{
				{ID: "cv-active", CreatedAt: old},
				{ID: "cv-recent", CreatedAt: recent},
				{ID: "cv-orphan", CreatedAt: old},
			},
		},
		Catalogs:       catalogs,
		ManifestWriter: stubMaintenanceManifestWriter{},
	}

	report, err := RunMaintenance(context.Background(), config.Config{}, deps)
	if err != nil {
		t.Fatalf("RunMaintenance: %v", err)
	}
	if report.PurgedCatalogs != 1 || len(catalogs.purgedIDs) != 1 || catalogs.purgedIDs[0] != "cv-orphan" {
		t.Fatalf("expected only cv-orphan to be purged, got report=%d purged=%v", report.PurgedCatalogs, catalogs.purgedIDs)
	}
}

func TestRunMaintenance_CleansStaleAndOldImportJobs(t *testing.T) {
	now := time.Now().UTC()
	jobs := &stubMaintenanceImportJobs{
		jobs: []*models.ImportJob{
			{ID: "stale-proc", Status: models.ImportJobProcessing, UpdatedAt: now.Add(-10 * time.Minute)},
			{ID: "fresh-proc", Status: models.ImportJobProcessing, UpdatedAt: now.Add(-time.Minute)},
			{ID: "old-done", Status: models.ImportJobCompleted, UpdatedAt: now.Add(-8 * 24 * time.Hour)},
			{ID: "old-pending", Status: models.ImportJobPending, CreatedAt: now.Add(-8 * 24 * time.Hour)},
			{ID: "fresh-pending", Status: models.ImportJobPending, UpdatedAt: now.Add(-time.Hour)},
		},
	}
	deps := Dependencies{ImportJobs: jobs}

	report, err := RunMaintenance(context.Background(), config.Config{}, deps)
	if err != nil {
		t.Fatalf("RunMaintenance: %v", err)
	}
	if report.FailedStaleImports != 1 || len(jobs.failedIDs) != 1 || jobs.failedIDs[0] != "stale-proc" {
		t.Fatalf("expected stale-proc failed, got report=%d failed=%v", report.FailedStaleImports, jobs.failedIDs)
	}
	if report.PrunedImportJobs != 2 || len(jobs.deletedIDs) != 2 {
		t.Fatalf("expected 2 pruned jobs (old-done, old-pending), got report=%d deleted=%v", report.PrunedImportJobs, jobs.deletedIDs)
	}
}

func TestSweepBudget_RespectsCallerDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 14*time.Second)
	defer cancel()

	got := sweepBudget(ctx)
	if got < maintenanceMinPhaseHeadroom || got > 7*time.Second {
		t.Fatalf("expected sweep budget bounded by remaining deadline minus tail reserve, got %v", got)
	}
}
