package postgres

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"micup.live/server/internal/models"
)

const rateLimitsTable = "rate_limits"

type sweepFixture struct {
	t     *testing.T
	ctx   context.Context
	store *Store
	now   time.Time
	user  *models.User
	book  *models.Songbook
}

func (f *sweepFixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.store.Pool().Exec(f.ctx, query, args...); err != nil {
		f.t.Fatalf("exec %q: %v", query, err)
	}
}

func (f *sweepFixture) count(query string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.store.Pool().QueryRow(f.ctx, query, args...).Scan(&n); err != nil {
		f.t.Fatalf("count %q: %v", query, err)
	}
	return n
}

// event creates a show in the given state with expires_at offset from now.
func (f *sweepFixture) event(code string, status models.EventStatus, expiresIn time.Duration, restarting, detaching bool, requests int) string {
	f.t.Helper()
	ev := createTestEvent(f.t, f.store, f.user.ID, f.book.ID, code)
	seedBulkRequests(f.t, f.store, ev.ID, requests)
	expiresAt := f.now.Add(expiresIn)
	f.exec(`UPDATE events SET status = $1, expires_at = $2, restarting = $3, detaching = $4 WHERE id = $5`,
		string(status), expiresAt, restarting, detaching, ev.ID)
	f.exec(`UPDATE event_requests SET expires_at = $1 WHERE event_id = $2`, expiresAt, ev.ID)
	return ev.ID
}

func (f *sweepFixture) seedKeyedRows(prefix string, expiresIn time.Duration, n int) {
	f.t.Helper()
	expiresAt := f.now.Add(expiresIn)
	f.exec(`INSERT INTO auth_sessions (token_hash, user_id, expires_at)
		SELECT $1 || g, $2, $3 FROM generate_series(1, $4::int) AS g`, prefix, f.user.ID, expiresAt, n)
	f.exec(`INSERT INTO webauthn_sessions (session_id, user_id, challenge, session_data, expires_at)
		SELECT $1 || g, $2, 'challenge', '\x00', $3 FROM generate_series(1, $4::int) AS g`, prefix, f.user.ID, expiresAt, n)
	f.exec(`INSERT INTO idempotency_records (idempotency_key, owner_id, route, entity_id, request_hash, status_code, response_body, queue_version, expires_at)
		SELECT $1 || g, $2, 'route', 'entity', 'hash', 200, '\x7b7d', 1, $3 FROM generate_series(1, $4::int) AS g`, prefix, f.user.ID, expiresAt, n)
	f.exec(`INSERT INTO rate_limits (bucket_key, hits, expires_at)
		SELECT $1 || g, 1, $2 FROM generate_series(1, $3::int) AS g`, prefix, expiresAt, n)
}

func newSweepFixture(t *testing.T) *sweepFixture {
	t.Helper()
	s := openTestStore(t)
	user := createTestUser(t, s, "sweeper@example.com", true, true)
	return &sweepFixture{
		t: t, ctx: context.Background(), store: s, now: time.Now().UTC().Truncate(time.Microsecond),
		user: user, book: createTestSongbook(t, s, user.ID, "", false),
	}
}

func TestSweepExpiredRowsAcrossTTLTables(t *testing.T) {
	f := newSweepFixture(t)
	const expiredKeyed = 2*dsqlBatchRows + 7
	f.seedKeyedRows("expired-", -time.Minute, expiredKeyed)
	f.seedKeyedRows("live-", time.Hour, 3)

	gone := f.event("SWX1", models.EventStatusEnded, -time.Hour, false, false, 2*dsqlBatchRows+1)
	keptLive := f.event("SWK1", models.EventStatusEnded, time.Hour, false, false, 2)
	keptActive := f.event("SWK2", models.EventStatusActive, -time.Hour, false, false, 2)
	keptRestart := f.event("SWK3", models.EventStatusEnded, -time.Hour, true, false, 2)
	keptDetach := f.event("SWK4", models.EventStatusEnded, -time.Hour, false, true, 2)
	// Requests already past retention on an ended show that is not yet.
	f.exec(`UPDATE event_requests SET expires_at = $1 WHERE event_id = $2 AND id = $2 || '-1'`, f.now.Add(-time.Second), keptLive)

	report, err := f.store.SweepExpiredRows(f.ctx, f.now)
	if err != nil || !report.Complete {
		t.Fatalf("SweepExpiredRows = %+v, %v", report, err)
	}
	if report.Deleted[sweepEventsTable] != 1 || report.Deleted["event_requests"] != 1 {
		t.Fatalf("deleted events %d, requests %d; want 1 and 1", report.Deleted[sweepEventsTable], report.Deleted["event_requests"])
	}
	for _, table := range []string{"auth_sessions", "webauthn_sessions", "idempotency_records", rateLimitsTable} {
		if report.Deleted[table] != expiredKeyed {
			t.Fatalf("%s deleted %d, want %d", table, report.Deleted[table], expiredKeyed)
		}
		if left := f.count(`SELECT count(*) FROM ` + table); left != 3 {
			t.Fatalf("%s kept %d rows, want the 3 live ones", table, left)
		}
	}

	if _, err := f.store.GetEvent(f.ctx, gone); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expired ended show survived: %v", err)
	}
	if n := f.count(`SELECT count(*) FROM event_requests WHERE event_id = $1`, gone); n != 0 {
		t.Fatalf("expired show kept %d requests", n)
	}
	for id, want := range map[string]int{keptLive: 1, keptActive: 2, keptRestart: 2, keptDetach: 2} {
		if _, err := f.store.GetEvent(f.ctx, id); err != nil {
			t.Fatalf("show %s was swept: %v", id, err)
		}
		if n := f.count(`SELECT count(*) FROM event_requests WHERE event_id = $1`, id); n != want {
			t.Fatalf("show %s kept %d requests, want %d", id, n, want)
		}
	}

	again, err := f.store.SweepExpiredRows(f.ctx, f.now)
	if err != nil || !again.Complete || again.Deleted[rateLimitsTable] != 0 || again.Deleted[sweepEventsTable] != 0 {
		t.Fatalf("second sweep = %+v, %v; want a complete no-op", again, err)
	}
}

func TestSweepExpiredRowsStopsCleanlyWhenBudgetEnds(t *testing.T) {
	f := newSweepFixture(t)
	f.seedKeyedRows("expired-", -time.Minute, 5)
	f.event("SWB1", models.EventStatusEnded, -time.Hour, false, false, 3)

	ctx, cancel := context.WithCancel(f.ctx)
	cancel()
	report, err := f.store.SweepExpiredRows(ctx, f.now)
	if err != nil || report.Complete {
		t.Fatalf("cancelled sweep = %+v, %v; want incomplete without error", report, err)
	}
	if n := f.count(`SELECT count(*) FROM rate_limits`); n != 5 {
		t.Fatalf("cancelled sweep deleted rate limits (%d left)", n)
	}

	resumed, err := f.store.SweepExpiredRows(f.ctx, f.now)
	if err != nil || !resumed.Complete || resumed.Deleted[sweepEventsTable] != 1 || resumed.Deleted[rateLimitsTable] != 5 {
		t.Fatalf("resumed sweep = %+v, %v", resumed, err)
	}
}

func TestSweepExpiredRowsResumesInterruptedEventDeletion(t *testing.T) {
	f := newSweepFixture(t)
	id := f.event("SWR1", models.EventStatusEnded, -time.Hour, false, false, 4)
	// A previous sweep claimed the show and failed before deleting it.
	f.exec(`UPDATE events SET deleting = TRUE WHERE id = $1`, id)

	report, err := f.store.SweepExpiredRows(f.ctx, f.now)
	if err != nil || report.Deleted[sweepEventsTable] != 1 {
		t.Fatalf("resume sweep = %+v, %v", report, err)
	}
	if _, err := f.store.GetEvent(f.ctx, id); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("interrupted show survived: %v", err)
	}
}
