package postgres

import (
	"context"
	"strconv"
	"testing"
	"time"

	"micup.live/server/internal/models"
)

// limitRequestUpdatesPerStatement makes any single UPDATE statement that
// rewrites more than limit event_requests rows fail, standing in for Aurora
// DSQL's per-transaction row cap on local Postgres.
func limitRequestUpdatesPerStatement(t *testing.T, s *Store, limit int) {
	t.Helper()
	ctx := context.Background()
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS test_request_update_counter (n INT NOT NULL)`,
		`CREATE OR REPLACE FUNCTION test_count_request_update() RETURNS trigger LANGUAGE plpgsql AS $$
		 DECLARE updated INT;
		 BEGIN
		   UPDATE test_request_update_counter SET n = n + 1 RETURNING n INTO updated;
		   IF updated > ` + strconv.Itoa(limit) + ` THEN
		     RAISE EXCEPTION 'statement updated more than % rows', ` + strconv.Itoa(limit) + `;
		   END IF;
		   RETURN NULL;
		 END $$`,
		`CREATE OR REPLACE FUNCTION test_reset_request_update_counter() RETURNS trigger LANGUAGE plpgsql AS $$
		 BEGIN
		   UPDATE test_request_update_counter SET n = 0;
		   RETURN NULL;
		 END $$`,
		`CREATE TRIGGER test_request_update_reset BEFORE UPDATE ON event_requests
		 FOR EACH STATEMENT EXECUTE FUNCTION test_reset_request_update_counter()`,
		`CREATE TRIGGER test_request_update_count AFTER UPDATE ON event_requests
		 FOR EACH ROW EXECUTE FUNCTION test_count_request_update()`,
	} {
		if _, err := s.Pool().Exec(ctx, stmt); err != nil {
			t.Fatalf("install update limit: %v", err)
		}
	}
	if _, err := s.Pool().Exec(ctx, `DELETE FROM test_request_update_counter; INSERT INTO test_request_update_counter VALUES (0)`); err != nil {
		t.Fatalf("reset update counter: %v", err)
	}
	t.Cleanup(func() {
		_, _ = s.Pool().Exec(ctx, `DROP TRIGGER IF EXISTS test_request_update_count ON event_requests;
			DROP TRIGGER IF EXISTS test_request_update_reset ON event_requests;
			DROP TABLE IF EXISTS test_request_update_counter`)
	})
}

func TestDetachEventFromSongbookBatchesRequestRetention(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	host := createTestUser(t, s, "detach-host@example.com", true, true)
	guest := createTestUser(t, s, "detach-guest@example.com", true, true)
	sb := createTestSongbook(t, s, host.ID, "", false)
	ev := createTestEvent(t, s, guest.ID, sb.ID, "DTCH")
	other := createTestEvent(t, s, guest.ID, sb.ID, "DTCO")
	const total = 2*dsqlBatchRows + 201
	seedBulkRequests(t, s, ev.ID, total)
	// Earlier show sessions keep their rows too; detach must stamp them all.
	if _, err := s.Pool().Exec(ctx, `UPDATE event_requests SET session_id = 'older-session' WHERE event_id = $1 AND id < $2`,
		ev.ID, ev.ID+"-300"); err != nil {
		t.Fatalf("mark older session: %v", err)
	}
	seedBulkRequests(t, s, other.ID, 3)
	limitRequestUpdatesPerStatement(t, s, dsqlBatchRows)

	detached, err := s.DetachEventFromSongbook(ctx, ev.ID, sb.ID, "Host Book", 7*24*time.Hour)
	if err != nil {
		t.Fatalf("DetachEventFromSongbook: %v", err)
	}
	if detached.Status != models.EventStatusEnded || detached.SongbookID != "" || detached.TTL == 0 {
		t.Fatalf("unexpected detached event: %+v", detached)
	}
	if n := countRequests(t, s, ev.ID, withRetention); n != total {
		t.Fatalf("%d of %d detached requests got retention", n, total)
	}
	var mismatched int
	if err := s.Pool().QueryRow(ctx, `
		SELECT count(*) FROM event_requests r JOIN events e ON e.id = r.event_id
		WHERE r.event_id = $1 AND r.expires_at IS DISTINCT FROM e.expires_at`, ev.ID).Scan(&mismatched); err != nil {
		t.Fatalf("compare retention: %v", err)
	}
	if mismatched != 0 {
		t.Fatalf("%d detached requests differ from the event retention deadline", mismatched)
	}

	// A retry after the detach committed converges without changing anything.
	if _, err := s.DetachEventFromSongbook(ctx, ev.ID, sb.ID, "Host Book", 7*24*time.Hour); err != nil {
		t.Fatalf("DetachEventFromSongbook retry: %v", err)
	}
	if n := countRequests(t, s, ev.ID, withRetention); n != total {
		t.Fatalf("retry left %d of %d detached requests with retention", n, total)
	}

	// An event still attached to its songbook is left alone.
	if _, err := s.DetachEventFromSongbook(ctx, other.ID, "another-book", "Other", 7*24*time.Hour); err != nil {
		t.Fatalf("DetachEventFromSongbook other book: %v", err)
	}
	if n := countRequests(t, s, other.ID, withRetention); n != 0 {
		t.Fatalf("detach for another songbook stamped %d requests", n)
	}
}

func TestClearingRestartClearsEarlierSessionRetention(t *testing.T) {
	s := openTestStore(t)
	f := newShowSessionFixture(t, s, models.RotationModeFCFS, "SESRT")
	f.playLastWeek()
	if n := countRequests(t, s, f.event.ID, withRetention); n != len(f.priorIDs) {
		t.Fatalf("ending the show stamped %d of %d requests", n, len(f.priorIDs))
	}
	first := f.restartClearing()
	if n := countRequests(t, s, f.event.ID, withRetention); n != 0 {
		t.Fatalf("%d earlier-session requests kept retention after clearing restart", n)
	}

	tonight := f.submit(regularSinger)
	f.complete(tonight)
	f.endShow()
	if n := countRequests(t, s, f.event.ID, withRetention); n == 0 {
		t.Fatal("ending the second session stamped no retention")
	}
	second := f.restartClearing()
	if second.SessionID == first.SessionID {
		t.Fatalf("second restart kept session %q", first.SessionID)
	}
	if n := countRequests(t, s, f.event.ID, withRetention); n != 0 {
		t.Fatalf("%d requests across sessions kept retention after second clearing restart", n)
	}
	var sessions int
	if err := s.Pool().QueryRow(f.ctx, `SELECT count(DISTINCT COALESCE(session_id, '')) FROM event_requests WHERE event_id = $1`,
		f.event.ID).Scan(&sessions); err != nil {
		t.Fatalf("count sessions: %v", err)
	}
	if sessions < 2 {
		t.Fatalf("expected requests from at least 2 sessions, got %d", sessions)
	}
}
