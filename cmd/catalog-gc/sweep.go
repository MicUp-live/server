package main

import (
	"context"
	"fmt"
	"slices"
	"time"

	"micup.live/server/internal/logging"
	"micup.live/server/internal/store"
)

// taskSweepExpired is the EventBridge input {"task": "sweep-expired"} of the
// hourly expired-row schedule; the weekly GC schedule sends no task.
const taskSweepExpired = "sweep-expired"

// sweepDeadlineMargin stops the sweep early enough to log its report before
// the Lambda timeout; the next hourly run resumes.
const sweepDeadlineMargin = 15 * time.Second

type gcInvocation struct {
	Task string `json:"task"`
}

func dispatchInvocation(ctx context.Context, in gcInvocation, gc, sweep func(context.Context) error) error {
	switch in.Task {
	case "":
		return gc(ctx)
	case taskSweepExpired:
		return sweep(ctx)
	default:
		return fmt.Errorf("unknown catalog-gc task %q", in.Task)
	}
}

func runExpiredRowSweep(ctx context.Context, sweeper store.ExpiredRowSweeper, now time.Time) error {
	if deadline, ok := ctx.Deadline(); ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, deadline.Add(-sweepDeadlineMargin))
		defer cancel()
	}
	log := logging.FromContext(ctx)
	report, err := sweeper.SweepExpiredRows(ctx, now)
	attrs := sweepReportAttrs(report)
	if err != nil {
		log.Error("expired-row sweep failed", append(attrs, "error", err)...)
		return fmt.Errorf("sweep expired rows: %w", err)
	}
	log.Info("expired-row sweep finished", attrs...)
	return nil
}

func sweepReportAttrs(report store.ExpiredRowSweepReport) []any {
	tables := make([]string, 0, len(report.Deleted))
	for table := range report.Deleted {
		tables = append(tables, table)
	}
	slices.Sort(tables)
	attrs := []any{"category", "retention", "complete", report.Complete}
	for _, table := range tables {
		attrs = append(attrs, "deleted_"+table, report.Deleted[table])
	}
	return attrs
}
