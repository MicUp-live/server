package app

import (
	"context"
	"testing"
	"time"

	"micup.live/server/internal/catalog"
	"micup.live/server/internal/config"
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

func TestSweepBudget_RespectsCallerDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 14*time.Second)
	defer cancel()

	got := sweepBudget(ctx)
	if got < maintenanceMinPhaseHeadroom || got > 7*time.Second {
		t.Fatalf("expected sweep budget bounded by remaining deadline minus tail reserve, got %v", got)
	}
}
