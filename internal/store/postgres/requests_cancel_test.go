package postgres

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

func TestCancelRequestBySingerGuardsStatusAtCommit(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	owner := createTestUser(t, s, "cancel-guard@example.com", true, true)
	sb := createTestSongbook(t, s, owner.ID, "", false)
	ev := createTestEvent(t, s, owner.ID, sb.ID, "CNCL")

	seed := func(singer string, status models.RequestStatus) *models.SongRequest {
		t.Helper()
		r := makeTestRequest(ev.ID, sb.ID, singer, "Song "+singer, 1, computeRequestRank(1, 0))
		r.Status = status
		if err := s.CreateRequest(ctx, r); err != nil {
			t.Fatalf("CreateRequest %s: %v", singer, err)
		}
		return r
	}
	version := func() int64 {
		t.Helper()
		current, err := s.GetEvent(ctx, ev.ID)
		if err != nil {
			t.Fatalf("GetEvent: %v", err)
		}
		return current.QueueVersion
	}

	pending := seed("Pending", models.StatusPending)
	before := version()
	if err := s.CancelRequestBySinger(ctx, ev.ID, pending.ID); err != nil {
		t.Fatalf("cancel pending: %v", err)
	}
	if got, _ := s.GetRequest(ctx, pending.ID); got.Status != models.StatusCancelled || version() != before+1 {
		t.Fatalf("pending cancel: status %s, version %d -> %d", got.Status, before, version())
	}

	// Controlled interleaving: the singer read "accepted", then the host called
	// the request to stage before the cancel committed.
	raced := seed("Raced", models.StatusAccepted)
	staleRead, err := s.GetRequest(ctx, raced.ID)
	if err != nil || staleRead.Status != models.StatusAccepted {
		t.Fatalf("stale read: %+v err=%v", staleRead, err)
	}
	hostCopy := *staleRead
	hostCopy.Status = models.StatusUpNext
	if err := s.UpdateRequest(ctx, &hostCopy); err != nil {
		t.Fatalf("host call to stage: %v", err)
	}
	for _, status := range []models.RequestStatus{models.StatusCompleted, models.StatusRejected, models.StatusCancelled} {
		seed(string(status), status)
	}
	list, err := s.ListRequestsByEvent(ctx, ev.ID)
	if err != nil {
		t.Fatalf("ListRequestsByEvent: %v", err)
	}
	for _, req := range list {
		if req.Status == models.StatusPending || req.Status == models.StatusAccepted {
			continue
		}
		before := version()
		want := os.ErrNotExist
		if req.Status == models.StatusUpNext {
			want = store.ErrRequestAlreadyCalled
		}
		if err := s.CancelRequestBySinger(ctx, ev.ID, req.ID); !errors.Is(err, want) {
			t.Fatalf("cancel %s: got %v, want %v", req.Status, err, want)
		}
		got, _ := s.GetRequest(ctx, req.ID)
		if got.Status != req.Status || version() != before {
			t.Fatalf("refused cancel of %s wrote status %s / version %d -> %d", req.Status, got.Status, before, version())
		}
	}

	if err := s.CancelRequestBySinger(ctx, "other-event", raced.ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cross-event cancel: got %v, want os.ErrNotExist", err)
	}
	if err := s.CancelRequestBySinger(ctx, ev.ID, "missing"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing cancel: got %v, want os.ErrNotExist", err)
	}
}

func TestClassifySingerCancelMissMatchesQueueService(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	owner := createTestUser(t, s, "cancel-miss@example.com", true, true)
	sb := createTestSongbook(t, s, owner.ID, "", false)
	ev := createTestEvent(t, s, owner.ID, sb.ID, "CNMS")

	for _, tc := range []struct {
		status models.RequestStatus
		want   error
	}{
		{models.StatusUpNext, store.ErrRequestAlreadyCalled},
		{models.StatusCompleted, os.ErrNotExist},
		{models.StatusRejected, os.ErrNotExist},
		{models.StatusCancelled, os.ErrNotExist},
		{models.StatusArchived, os.ErrNotExist},
	} {
		r := makeTestRequest(ev.ID, sb.ID, string(tc.status), "Song "+string(tc.status), 1, computeRequestRank(1, 0))
		r.Status = tc.status
		if err := s.CreateRequest(ctx, r); err != nil {
			t.Fatalf("CreateRequest %s: %v", tc.status, err)
		}
		// Simulate a concurrent change after the singer's read: classify the miss directly.
		var got error
		if err := s.withTx(ctx, func(tx pgx.Tx) error {
			got = classifySingerCancelMissTx(ctx, tx, ev.ID, r.ID)
			return nil
		}); err != nil {
			t.Fatalf("classify %s: %v", tc.status, err)
		}
		if !errors.Is(got, tc.want) {
			t.Fatalf("classify miss on %s: got %v, want %v", tc.status, got, tc.want)
		}
		if err := s.CancelRequestBySinger(ctx, ev.ID, r.ID); !errors.Is(err, tc.want) {
			t.Fatalf("cancel miss on %s: got %v, want %v", tc.status, err, tc.want)
		}
	}
}
