package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"micup.live/server/internal/event"
	"micup.live/server/internal/models"
	"micup.live/server/internal/queue"
	"micup.live/server/internal/store"
)

const regularSinger = "Regular"

// restartArchiveRows mirrors the event service's restart archive batch size.
const restartArchiveRows = 500

type showSessionFixture struct {
	t        *testing.T
	ctx      context.Context
	store    *Store
	events   *event.Service
	queue    *queue.Service
	event    *models.Event
	priorIDs []string
}

func newShowSessionFixture(t *testing.T, s *Store, mode, joinCode string) *showSessionFixture {
	t.Helper()
	ctx := context.Background()
	owner := createTestUser(t, s, "session-"+joinCode+"@example.com", true, true)
	sb := createTestSongbook(t, s, owner.ID, "", false)
	ev := &models.Event{
		ID: "evt-" + joinCode, OwnerID: owner.ID, SongbookID: sb.ID, Name: "Weekly " + mode, JoinCode: joinCode,
		Status: models.EventStatusActive, Recurring: true, RotationMode: mode, CurrentRound: 1, AutoAccept: true,
	}
	if err := s.CreateEvent(ctx, ev); err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}
	return &showSessionFixture{
		t: t, ctx: ctx, store: s, event: ev,
		events: event.NewService(s, s, s, 14*24*time.Hour),
		queue:  queue.NewService(s, s, []byte("session-test-secret-with-at-least-32-bytes")),
	}
}

func (f *showSessionFixture) submit(singer string) *models.SongRequest {
	f.t.Helper()
	req, err := f.queue.SubmitRequest(f.ctx, queue.SubmitRequestCmd{
		EventID: f.event.ID, SingerName: singer, SongTitle: "Song by " + singer, SongArtist: "Artist",
	})
	if err != nil {
		f.t.Fatalf("SubmitRequest %s: %v", singer, err)
	}
	return req
}

func (f *showSessionFixture) complete(req *models.SongRequest) {
	f.t.Helper()
	status := models.StatusCompleted
	if _, _, err := f.queue.UpdateEventRequest(f.ctx, queue.UpdateEventRequestCmd{
		EventID: f.event.ID, RequestID: req.ID, Update: models.RequestUpdate{Status: &status},
	}); err != nil {
		f.t.Fatalf("complete %s: %v", req.SingerName, err)
	}
}

// playLastWeek reproduces the H2 report: a regular sang four songs, another
// singer was still waiting at close, and the show reached round 5.
func (f *showSessionFixture) playLastWeek() {
	f.t.Helper()
	for i := 0; i < 4; i++ {
		req := f.submit(regularSinger)
		f.complete(req)
		f.priorIDs = append(f.priorIDs, req.ID)
	}
	leftover := f.submit("Leftover")
	f.priorIDs = append(f.priorIDs, leftover.ID)
	if _, err := f.store.Pool().Exec(f.ctx, `UPDATE events SET current_round = 5 WHERE id = $1`, f.event.ID); err != nil {
		f.t.Fatalf("advance round: %v", err)
	}
	f.endShow()
}

func (f *showSessionFixture) endShow() {
	f.t.Helper()
	ended := models.EventStatusEnded
	if _, err := f.events.UpdateEvent(f.ctx, f.event.ID, models.EventUpdate{Status: &ended}); err != nil {
		f.t.Fatalf("end show: %v", err)
	}
}

func (f *showSessionFixture) restartClearing() *models.Event {
	f.t.Helper()
	restarted, err := f.events.RestartEvent(f.ctx, f.event.ID, true)
	if err != nil {
		f.t.Fatalf("RestartEvent: %v", err)
	}
	return restarted
}

func (f *showSessionFixture) activeOrder() []string {
	f.t.Helper()
	list, err := f.store.ListRequestsByEvent(f.ctx, f.event.ID)
	if err != nil {
		f.t.Fatalf("ListRequestsByEvent: %v", err)
	}
	var names []string
	for _, req := range list {
		if req.Status == models.StatusAccepted || req.Status == models.StatusUpNext {
			names = append(names, req.SingerName)
		}
	}
	return names
}

func TestClearingRestartStartsFreshShowSession(t *testing.T) {
	s := openTestStore(t)
	for _, tc := range []struct {
		mode string
		code string
	}{
		{mode: models.RotationModeRoundRobin, code: "SESRR"},
		{mode: models.RotationModeFairPriority, code: "SESFP"},
		{mode: models.RotationModeFCFS, code: "SESFC"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			f := newShowSessionFixture(t, s, tc.mode, tc.code)
			f.playLastWeek()
			restarted := f.restartClearing()
			assertFreshSession(t, f, restarted)

			for _, singer := range []string{"Ava", "Ben", "Cal"} {
				f.submit(singer)
			}
			regular := f.submit(regularSinger)
			f.submit("Newcomer")

			if regular.SingerTurn != 1 {
				t.Fatalf("returning singer SingerTurn = %d, want 1", regular.SingerTurn)
			}
			if tc.mode == models.RotationModeRoundRobin && regular.Round != 1 {
				t.Fatalf("returning singer placed in round %d, want 1", regular.Round)
			}
			want := []string{"Ava", "Ben", "Cal", regularSinger, "Newcomer"}
			if got := f.activeOrder(); !equalStrings(got, want) {
				t.Fatalf("active order = %v, want %v", got, want)
			}
		})
	}
}

func assertFreshSession(t *testing.T, f *showSessionFixture, restarted *models.Event) {
	t.Helper()
	if restarted.CurrentRound != 1 || restarted.SessionID == "" || restarted.Status != models.EventStatusActive {
		t.Fatalf("restarted event round %d session %q status %s; want round 1 in a new session", restarted.CurrentRound, restarted.SessionID, restarted.Status)
	}
	if list, err := f.store.ListRequestsByEvent(f.ctx, f.event.ID); err != nil || len(list) != 0 {
		t.Fatalf("new session lists %d requests (err %v), want none", len(list), err)
	}
	for i, id := range f.priorIDs {
		stored, err := f.store.GetRequest(f.ctx, id)
		if err != nil {
			t.Fatalf("prior request %s: %v", id, err)
		}
		wantStatus := models.StatusCompleted
		if i == len(f.priorIDs)-1 {
			wantStatus = models.StatusArchived
		}
		if stored.Status != wantStatus || (wantStatus == models.StatusArchived) != (stored.CompletedAt == nil) || stored.TTL != 0 {
			t.Fatalf("prior request %s = %s completed_at %v ttl %d; want %s", stored.SingerName, stored.Status, stored.CompletedAt, stored.TTL, wantStatus)
		}
	}
}

func TestSecondClearingRestartRotatesSessionAgain(t *testing.T) {
	s := openTestStore(t)
	f := newShowSessionFixture(t, s, models.RotationModeRoundRobin, "SES2X")
	f.playLastWeek()
	first := f.restartClearing()

	tonight := f.submit(regularSinger)
	f.complete(tonight)
	f.endShow()
	second := f.restartClearing()
	if second.SessionID == "" || second.SessionID == first.SessionID {
		t.Fatalf("second restart session %q, first %q; want a new session", second.SessionID, first.SessionID)
	}
	if again := f.submit(regularSinger); again.SingerTurn != 1 {
		t.Fatalf("third-night SingerTurn = %d, want 1", again.SingerTurn)
	}
	stored, err := f.store.GetRequest(f.ctx, tonight.ID)
	if err != nil || stored.SessionID != first.SessionID || stored.Status != models.StatusCompleted {
		t.Fatalf("second-night history = %+v err=%v; want completed in session %s", stored, err, first.SessionID)
	}
}

func TestNonClearingRestartKeepsSession(t *testing.T) {
	s := openTestStore(t)
	f := newShowSessionFixture(t, s, models.RotationModeRoundRobin, "SESKP")
	waiting := f.submit("Waiting")
	f.endShow()
	restarted, err := f.events.RestartEvent(f.ctx, f.event.ID, false)
	if err != nil {
		t.Fatalf("RestartEvent keep: %v", err)
	}
	if restarted.SessionID != "" {
		t.Fatalf("non-clearing restart changed session to %q", restarted.SessionID)
	}
	if got := f.activeOrder(); !equalStrings(got, []string{waiting.SingerName}) {
		t.Fatalf("non-clearing restart queue = %v", got)
	}
}

func TestClearingRestartArchivesLongShowInBatches(t *testing.T) {
	s := openTestStore(t)
	f := newShowSessionFixture(t, s, models.RotationModeFCFS, "SESBG")
	const waiting = 2*restartArchiveRows + 37
	if _, err := s.Pool().Exec(f.ctx, `
		INSERT INTO event_requests (id, event_id, song_title, song_artist, singer_name, status, rank, created_at, updated_at)
		SELECT $1 || '-' || g, $1, 'Song', 'Artist', 'Singer ' || g,
			CASE WHEN g % 3 = 0 THEN 'pending' WHEN g % 3 = 1 THEN 'accepted' ELSE 'completed' END, g, now(), now()
		FROM generate_series(1, $2::int) AS g`, f.event.ID, waiting); err != nil {
		t.Fatalf("seed long show: %v", err)
	}
	f.endShow()
	f.restartClearing()

	var archived, completed, expiring, completedMissingAt int
	if err := s.Pool().QueryRow(f.ctx, `SELECT
			count(*) FILTER (WHERE status = 'archived'),
			count(*) FILTER (WHERE status = 'completed'),
			count(*) FILTER (WHERE expires_at IS NOT NULL),
			count(*) FILTER (WHERE status = 'completed' AND completed_at IS NULL)
		FROM event_requests WHERE event_id = $1`, f.event.ID).Scan(&archived, &completed, &expiring, &completedMissingAt); err != nil {
		t.Fatalf("count archived: %v", err)
	}
	wantCompleted := 0
	for g := 1; g <= waiting; g++ {
		if g%3 == 2 {
			wantCompleted++
		}
	}
	if archived+completed != waiting || completed != wantCompleted || expiring != 0 || completedMissingAt != 0 {
		t.Fatalf("archived %d completed %d expiring %d missing completed_at %d of %d", archived, completed, expiring, completedMissingAt, waiting)
	}
}

func TestArchiveRestartBatchFencesEachStatusGroup(t *testing.T) {
	s := openTestStore(t)
	f := newShowSessionFixture(t, s, models.RotationModeFCFS, "SESFN")
	first := f.submit("First")
	second := f.submit("Second")
	current, err := s.GetEvent(f.ctx, f.event.ID)
	if err != nil {
		t.Fatalf("GetEvent: %v", err)
	}
	if err := s.BeginQueueRestart(f.ctx, current); err != nil {
		t.Fatalf("BeginQueueRestart: %v", err)
	}
	stale := *second
	stale.Status = models.StatusUpNext // the batch was read before a status change
	err = s.ArchiveRestartBatch(f.ctx, f.event.ID, current.QueueVersion+1, []*models.SongRequest{first, &stale})
	if !errors.Is(err, store.ErrAdmissionConflict) {
		t.Fatalf("stale archive batch: got %v, want ErrAdmissionConflict", err)
	}
	for _, id := range []string{first.ID, second.ID} {
		if got, _ := s.GetRequest(f.ctx, id); got.Status != models.StatusAccepted {
			t.Fatalf("conflicting batch partially archived %s as %s", got.SingerName, got.Status)
		}
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
