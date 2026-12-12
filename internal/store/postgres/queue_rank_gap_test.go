package postgres

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

// INV1 #1: when Fair Priority closes a rank gap, CreateRequestAtVersion
// renumbers the listed queue and must give the inserted request its slot.
func TestCreateRequestAtVersionClosedRankGapRanksNewRequest(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	owner := createTestUser(t, s, "rankgap@example.com", true, true)
	sb := createTestSongbook(t, s, owner.ID, "", false)
	ev := createTestEvent(t, s, owner.ID, sb.ID, "GAP1")

	baseRank := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC).UnixMilli()
	ids := make([]string, 0, 5)
	for i, singer := range []string{"A", "B", "C", "D", "E"} {
		r := makeTestRequest(ev.ID, sb.ID, singer, "Song "+singer, 0, baseRank+int64(i))
		if err := s.CreateRequest(ctx, r); err != nil {
			t.Fatalf("CreateRequest %s: %v", singer, err)
		}
		ids = append(ids, r.ID)
	}
	current, err := s.GetEvent(ctx, ev.ID)
	if err != nil {
		t.Fatalf("GetEvent: %v", err)
	}

	// The domain plan left prevRank+1 on the new request before this fix.
	newcomer := makeTestRequest(ev.ID, sb.ID, "Newbie", "New Song", 0, baseRank+3)
	reorder := []string{ids[0], ids[1], ids[2], newcomer.ID, ids[3], ids[4]}
	if err := s.CreateRequestAtVersion(ctx, newcomer, 0, reorder, current.QueueVersion); err != nil {
		t.Fatalf("CreateRequestAtVersion: %v", err)
	}
	if newcomer.Rank != 4 {
		t.Fatalf("returned rank = %d, want 4", newcomer.Rank)
	}

	list, err := s.ListRequestsByEvent(ctx, ev.ID)
	if err != nil {
		t.Fatalf("ListRequestsByEvent: %v", err)
	}
	if len(list) != len(reorder) {
		t.Fatalf("listed %d requests, want %d", len(list), len(reorder))
	}
	for i, req := range list {
		if req.ID != reorder[i] || req.Rank != int64(i+1) {
			t.Fatalf("position %d = %s rank %d, want %s rank %d", i, req.ID, req.Rank, reorder[i], i+1)
		}
	}
}

func TestCreateRequestAtVersionRejectsReorderWithoutNewRequest(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	owner := createTestUser(t, s, "rankgap-missing@example.com", true, true)
	sb := createTestSongbook(t, s, owner.ID, "", false)
	ev := createTestEvent(t, s, owner.ID, sb.ID, "GAP2")

	existing := makeTestRequest(ev.ID, sb.ID, "A", "Song A", 0, 1)
	if err := s.CreateRequest(ctx, existing); err != nil {
		t.Fatalf("CreateRequest: %v", err)
	}
	current, err := s.GetEvent(ctx, ev.ID)
	if err != nil {
		t.Fatalf("GetEvent: %v", err)
	}
	stray := makeTestRequest(ev.ID, sb.ID, "B", "Song B", 0, 2)
	err = s.CreateRequestAtVersion(ctx, stray, 0, []string{existing.ID}, current.QueueVersion)
	if !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("expected os.ErrInvalid for a reorder list without the new request, got %v", err)
	}
	if _, err := s.GetRequest(ctx, stray.ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("rejected admission must not insert, got %v", err)
	}
}
