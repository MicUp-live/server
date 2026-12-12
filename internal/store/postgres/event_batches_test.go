package postgres

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

const withRetention = "expires_at IS NOT NULL"

func seedBulkRequests(t *testing.T, s *Store, eventID string, n int) {
	t.Helper()
	_, err := s.Pool().Exec(context.Background(), `
		INSERT INTO event_requests (id, event_id, song_title, song_artist, singer_name, status, rank, created_at, updated_at)
		SELECT $1 || '-' || g, $1, 'Song', 'Artist', 'Singer ' || g, 'completed', g, now(), now()
		FROM generate_series(1, $2::int) AS g`, eventID, n)
	if err != nil {
		t.Fatalf("seed %d requests: %v", n, err)
	}
}

func countRequests(t *testing.T, s *Store, eventID, where string) int {
	t.Helper()
	var n int
	if err := s.Pool().QueryRow(context.Background(),
		`SELECT count(*) FROM event_requests WHERE event_id = $1 AND `+where, eventID).Scan(&n); err != nil {
		t.Fatalf("count requests: %v", err)
	}
	return n
}

func setEventStatus(t *testing.T, s *Store, eventID string, status models.EventStatus, restarting bool) {
	t.Helper()
	if _, err := s.Pool().Exec(context.Background(),
		`UPDATE events SET status = $1, restarting = $2 WHERE id = $3`, string(status), restarting, eventID); err != nil {
		t.Fatalf("set event status: %v", err)
	}
}

func TestSetRequestsTTLByEventRunsInDSQLSizedBatches(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	owner := createTestUser(t, s, "ttl-batches@example.com", true, true)
	sb := createTestSongbook(t, s, owner.ID, "", false)
	ev := createTestEvent(t, s, owner.ID, sb.ID, "TTLB")
	other := createTestEvent(t, s, owner.ID, sb.ID, "TTLO")
	seedBulkRequests(t, s, ev.ID, 2*dsqlBatchRows+201)
	seedBulkRequests(t, s, other.ID, 3)

	// An active show keeps its requests unexpired.
	expiresAt := time.Now().Add(14 * 24 * time.Hour)
	if batches, err := s.setRequestsTTLInBatches(ctx, ev.ID, expiresAt); err != nil || batches != 1 {
		t.Fatalf("active show retention = %d batches, %v", batches, err)
	}
	if n := countRequests(t, s, ev.ID, withRetention); n != 0 {
		t.Fatalf("active show got %d expiring requests", n)
	}

	setEventStatus(t, s, ev.ID, models.EventStatusEnded, false)
	batches, err := s.setRequestsTTLInBatches(ctx, ev.ID, expiresAt)
	if err != nil || batches != 3 {
		t.Fatalf("set retention = %d batches, %v; want 3 (500 + 500 + 201)", batches, err)
	}
	if n := countRequests(t, s, ev.ID, "expires_at IS NULL"); n != 0 {
		t.Fatalf("%d requests missed retention", n)
	}
	if n := countRequests(t, s, other.ID, withRetention); n != 0 {
		t.Fatalf("retention leaked to another event's %d requests", n)
	}
	// A retry with the same deadline converges without rewriting rows.
	if batches, err := s.setRequestsTTLInBatches(ctx, ev.ID, expiresAt); err != nil || batches != 1 {
		t.Fatalf("retention retry = %d batches, %v; want 1", batches, err)
	}

	setEventStatus(t, s, ev.ID, models.EventStatusEnded, true)
	if err := s.SetRequestsTTLByEvent(ctx, ev.ID, time.Time{}); !errors.Is(err, store.ErrAdmissionConflict) {
		t.Fatalf("retention during restart: got %v, want ErrAdmissionConflict", err)
	}

	setEventStatus(t, s, ev.ID, models.EventStatusActive, false)
	if batches, err := s.setRequestsTTLInBatches(ctx, ev.ID, time.Time{}); err != nil || batches != 3 {
		t.Fatalf("clear retention = %d batches, %v; want 3", batches, err)
	}
	if n := countRequests(t, s, ev.ID, withRetention); n != 0 {
		t.Fatalf("%d requests kept retention after clear", n)
	}
}

func TestDeleteEventRunsInDSQLSizedBatches(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	owner := createTestUser(t, s, "delete-batches@example.com", true, true)
	sb := createTestSongbook(t, s, owner.ID, "", false)

	for _, tc := range []struct {
		code     string
		requests int
		batches  int
	}{
		{code: "DEL0", requests: 0, batches: 1},
		{code: "DEL1", requests: dsqlBatchRows - 1, batches: 1},
		{code: "DEL2", requests: 2 * dsqlBatchRows, batches: 3},
		{code: "DEL3", requests: 2*dsqlBatchRows + 1, batches: 3},
	} {
		ev := createTestEvent(t, s, owner.ID, sb.ID, tc.code)
		keep := createTestEvent(t, s, owner.ID, sb.ID, tc.code+"K")
		seedBulkRequests(t, s, ev.ID, tc.requests)
		seedBulkRequests(t, s, keep.ID, 2)

		batches, err := s.deleteEventInBatches(ctx, ev.ID)
		if err != nil || batches != tc.batches {
			t.Fatalf("%s: delete = %d batches, %v; want %d", tc.code, batches, err, tc.batches)
		}
		if _, err := s.GetEvent(ctx, ev.ID); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s: event still exists: %v", tc.code, err)
		}
		if n := countRequests(t, s, ev.ID, "TRUE"); n != 0 {
			t.Fatalf("%s: %d requests survived", tc.code, n)
		}
		if n := countRequests(t, s, keep.ID, "TRUE"); n != 2 {
			t.Fatalf("%s: another event lost requests (%d left)", tc.code, n)
		}
	}
	if err := s.DeleteEvent(ctx, "missing-event"); err != nil {
		t.Fatalf("deleting a missing event: %v", err)
	}
}
