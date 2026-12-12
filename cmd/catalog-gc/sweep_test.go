package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"micup.live/server/internal/store"
)

type fakeSweeper struct {
	report      store.ExpiredRowSweepReport
	err         error
	calls       int
	now         time.Time
	deadline    time.Time
	hasDeadline bool
}

func (f *fakeSweeper) SweepExpiredRows(ctx context.Context, now time.Time) (store.ExpiredRowSweepReport, error) {
	f.calls++
	f.now = now
	f.deadline, f.hasDeadline = ctx.Deadline()
	return f.report, f.err
}

func TestDispatchInvocationRoutesTasks(t *testing.T) {
	var ran []string
	gc := func(context.Context) error { ran = append(ran, "gc"); return nil }
	sweep := func(context.Context) error { ran = append(ran, "sweep"); return nil }
	ctx := context.Background()

	if err := dispatchInvocation(ctx, gcInvocation{}, gc, sweep); err != nil {
		t.Fatalf("default task: %v", err)
	}
	if err := dispatchInvocation(ctx, gcInvocation{Task: taskSweepExpired}, gc, sweep); err != nil {
		t.Fatalf("sweep task: %v", err)
	}
	if err := dispatchInvocation(ctx, gcInvocation{Task: "drop-tables"}, gc, sweep); err == nil {
		t.Fatal("unknown task must fail instead of running GC")
	}
	if len(ran) != 2 || ran[0] != "gc" || ran[1] != "sweep" {
		t.Fatalf("ran %v, want [gc sweep]", ran)
	}
}

func TestRunExpiredRowSweepReservesLoggingTime(t *testing.T) {
	now := time.Date(2026, 12, 12, 6, 0, 0, 0, time.UTC)
	lambdaDeadline := time.Now().Add(2 * time.Minute)
	ctx, cancel := context.WithDeadline(context.Background(), lambdaDeadline)
	defer cancel()

	sweeper := &fakeSweeper{report: store.ExpiredRowSweepReport{Deleted: map[string]int64{"rate_limits": 7}, Complete: false}}
	if err := runExpiredRowSweep(ctx, sweeper, now); err != nil {
		t.Fatalf("runExpiredRowSweep: %v", err)
	}
	if sweeper.calls != 1 || !sweeper.now.Equal(now) {
		t.Fatalf("sweeper called %d times with now %v", sweeper.calls, sweeper.now)
	}
	if !sweeper.hasDeadline || !sweeper.deadline.Equal(lambdaDeadline.Add(-sweepDeadlineMargin)) {
		t.Fatalf("sweep deadline %v (set %v), want %v", sweeper.deadline, sweeper.hasDeadline, lambdaDeadline.Add(-sweepDeadlineMargin))
	}
}

func TestRunExpiredRowSweepPropagatesStoreErrors(t *testing.T) {
	boom := errors.New("dsql unavailable")
	sweeper := &fakeSweeper{err: boom}
	if err := runExpiredRowSweep(context.Background(), sweeper, time.Now()); !errors.Is(err, boom) {
		t.Fatalf("got %v, want wrapped store error", err)
	}
	if sweeper.hasDeadline {
		t.Fatal("CLI runs without a deadline must not get one")
	}
}

func TestSweepReportAttrsAreSortedAndComplete(t *testing.T) {
	attrs := sweepReportAttrs(store.ExpiredRowSweepReport{
		Deleted: map[string]int64{"rate_limits": 2, "events": 1}, Complete: true,
	})
	want := []any{"category", "retention", "complete", true, "deleted_events", int64(1), "deleted_rate_limits", int64(2)}
	if len(attrs) != len(want) {
		t.Fatalf("attrs = %v, want %v", attrs, want)
	}
	for i := range want {
		if attrs[i] != want[i] {
			t.Fatalf("attrs = %v, want %v", attrs, want)
		}
	}
}
