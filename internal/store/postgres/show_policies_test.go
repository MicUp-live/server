package postgres

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

func setupHP1PolicyFixture(t *testing.T, s *Store) (context.Context, *models.Event, *models.SongRequest) {
	t.Helper()
	ctx := context.Background()
	owner := createTestUser(t, s, "hp1-host@example.com", true, true)
	sb := createTestSongbook(t, s, owner.ID, "hp1-book", true)
	ownerCtx := store.WithSongbookHostFence(ctx, store.SongbookHostFence{
		SongbookID: sb.ID, ActorID: owner.ID, IsOwner: true,
	})

	ev := &models.Event{
		ID:                   uuid.NewString(),
		OwnerID:              owner.ID,
		SongbookID:           sb.ID,
		Name:                 "HP1 Policy Show",
		JoinCode:             "HP1A",
		Status:               models.EventStatusActive,
		RotationMode:         models.RotationModeRoundRobin,
		CurrentRound:         1,
		AutoAccept:           true,
		AllowKeyChange:       false,
		AllowWriteIns:        false,
		AllowSongReplacement: true,
		QueueVersion:         1,
	}
	if err := s.CreateEvent(ownerCtx, ev); err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}

	req := &models.SongRequest{
		ID:         uuid.NewString(),
		EventID:    ev.ID,
		SongbookID: sb.ID,
		SongID:     "song-orig",
		SongTitle:  "Original Song",
		SongArtist: "Original Artist",
		SingerName: "Alice",
		Status:     models.StatusAccepted,
		Rank:       models.RoundRankMultiplier + 5,
		Round:      1,
		SingerTurn: 1,
		CreatedAt:  time.Now().UTC().Truncate(time.Second),
	}
	if err := s.CreateRequestAtVersion(ctx, req, 1, nil, ev.QueueVersion); err != nil {
		t.Fatalf("CreateRequestAtVersion: %v", err)
	}
	return ownerCtx, ev, req
}

func assertPolicyPersistedAndWriteInRejected(t *testing.T, s *Store, ev *models.Event, req *models.SongRequest) {
	t.Helper()
	ctx := context.Background()
	reloaded, err := s.GetEvent(ctx, ev.ID)
	if err != nil || !reloaded.AllowSongReplacement {
		t.Fatalf("expected AllowSongReplacement=true, got %+v err=%v", reloaded, err)
	}
	_, _, err = s.ReplaceRequestSongAtomic(ctx, ev.ID, req.ID, store.SongReplacementUpdate{
		IsWriteIn:  true,
		SongTitle:  "Custom Track",
		SongArtist: "Unknown",
	})
	if !errors.Is(err, store.ErrWriteInsDisabled) {
		t.Fatalf("expected ErrWriteInsDisabled, got %v", err)
	}
}

func assertPreCallReplacementPreservesPlacement(t *testing.T, s *Store, ev *models.Event, req *models.SongRequest) *models.SongRequest {
	t.Helper()
	updated, newVer, err := s.ReplaceRequestSongAtomic(context.Background(), ev.ID, req.ID, store.SongReplacementUpdate{
		SongID:     "song-new",
		SongTitle:  "Don't Stop Believin'",
		SongArtist: "Journey",
		KeyChange:  2,
		Notes:      "Swapped before my turn",
	})
	if err != nil {
		t.Fatalf("ReplaceRequestSongAtomic: %v", err)
	}
	if newVer != 3 || updated.SongTitle != "Don't Stop Believin'" || updated.SongID != "song-new" || updated.KeyChange != 0 {
		t.Fatalf("unexpected replacement result ver=%d req=%+v", newVer, updated)
	}
	if updated.Rank != req.Rank || updated.Round != req.Round || updated.SingerTurn != req.SingerTurn || updated.Status != models.StatusAccepted {
		t.Fatalf("replacement mutated queue placement or status: %+v", updated)
	}
	return updated
}

func assertDisabledPolicyAndUpNextFenced(t *testing.T, s *Store, ownerCtx context.Context, ev *models.Event, updated *models.SongRequest) {
	t.Helper()
	ctx := context.Background()
	curEv, err := s.GetEvent(ctx, ev.ID)
	if err != nil {
		t.Fatalf("GetEvent: %v", err)
	}
	curEv.AllowSongReplacement = false
	if err := s.UpdateEventWithVersion(ownerCtx, curEv, true); err != nil {
		t.Fatalf("UpdateEventWithVersion: %v", err)
	}
	if _, _, err := s.ReplaceRequestSongAtomic(ctx, ev.ID, updated.ID, store.SongReplacementUpdate{
		SongID: "song-blocked", SongTitle: "Should Fail",
	}); !errors.Is(err, store.ErrSongReplacementDisabled) {
		t.Fatalf("expected ErrSongReplacementDisabled, got %v", err)
	}

	curEv.AllowSongReplacement = true
	if err := s.UpdateEventWithVersion(ownerCtx, curEv, true); err != nil {
		t.Fatalf("UpdateEventWithVersion re-enable: %v", err)
	}
	updated.Status = models.StatusUpNext
	if err := s.UpdateRequest(ctx, updated); err != nil {
		t.Fatalf("UpdateRequest up_next: %v", err)
	}
	if _, _, err := s.ReplaceRequestSongAtomic(ctx, ev.ID, updated.ID, store.SongReplacementUpdate{
		SongID: "song-late", SongTitle: "Too Late",
	}); !errors.Is(err, store.ErrRequestAlreadyCalled) {
		t.Fatalf("expected ErrRequestAlreadyCalled after up_next, got %v", err)
	}

	afterFence, err := s.GetRequest(ctx, updated.ID)
	if err != nil || afterFence.SongTitle != "Don't Stop Believin'" {
		t.Fatalf("fenced replacement overwrote song: req=%+v err=%v", afterFence, err)
	}
}

func TestPostgresReplaceRequestSongAtomic_PreservesPositionAndFencesCallToStage(t *testing.T) {
	s := openTestStore(t)
	ownerCtx, ev, req := setupHP1PolicyFixture(t, s)

	assertPolicyPersistedAndWriteInRejected(t, s, ev, req)
	updated := assertPreCallReplacementPreservesPlacement(t, s, ev, req)
	assertDisabledPolicyAndUpNextFenced(t, s, ownerCtx, ev, updated)
}

func TestPostgresUpdateEventDetailsAndJoinCodeUniqueness(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	owner := createTestUser(t, s, "edit-details-host@example.com", true, true)
	sb1 := createTestSongbook(t, s, owner.ID, "edit-book-1", true)
	sb2 := createTestSongbook(t, s, owner.ID, "edit-book-2", true)
	ownerCtx1 := store.WithSongbookHostFence(ctx, store.SongbookHostFence{
		SongbookID: sb1.ID, ActorID: owner.ID, IsOwner: true,
	})
	ownerCtx2 := store.WithSongbookHostFence(ctx, store.SongbookHostFence{
		SongbookID: sb2.ID, ActorID: owner.ID, IsOwner: true,
	})

	ev1 := &models.Event{
		ID:           uuid.NewString(),
		OwnerID:      owner.ID,
		SongbookID:   sb1.ID,
		Name:         "Original Show",
		VenueName:    "Original Venue",
		JoinCode:     "ORIG1",
		Status:       models.EventStatusActive,
		RotationMode: models.RotationModeRoundRobin,
		CurrentRound: 1,
		QueueVersion: 1,
	}
	if err := s.CreateEvent(ownerCtx1, ev1); err != nil {
		t.Fatalf("CreateEvent ev1: %v", err)
	}
	ev2 := &models.Event{
		ID:           uuid.NewString(),
		OwnerID:      owner.ID,
		SongbookID:   sb1.ID,
		Name:         "Second Show",
		VenueName:    "Second Venue",
		JoinCode:     "TAKEN2",
		Status:       models.EventStatusActive,
		RotationMode: models.RotationModeRoundRobin,
		CurrentRound: 1,
		QueueVersion: 1,
	}
	if err := s.CreateEvent(ownerCtx1, ev2); err != nil {
		t.Fatalf("CreateEvent ev2: %v", err)
	}

	ev1.Name = "Renamed Show"
	ev1.VenueName = "Renamed Venue"
	ev1.JoinCode = "new2"
	ev1.SongbookID = sb2.ID
	if err := s.UpdateEventWithVersion(ownerCtx2, ev1, true); err != nil {
		t.Fatalf("UpdateEventWithVersion: %v", err)
	}
	if ev1.JoinCode != "NEW2" {
		t.Fatalf("expected normalized JoinCode NEW2, got %q", ev1.JoinCode)
	}

	reloaded, err := s.GetEvent(ctx, ev1.ID)
	if err != nil {
		t.Fatalf("GetEvent: %v", err)
	}
	if reloaded.Name != "Renamed Show" || reloaded.VenueName != "Renamed Venue" || reloaded.JoinCode != "NEW2" || reloaded.SongbookID != sb2.ID {
		t.Fatalf("unexpected reloaded event: %+v", reloaded)
	}

	byNew, err := s.GetEventByJoinCode(ctx, "new2")
	if err != nil || byNew.ID != ev1.ID {
		t.Fatalf("GetEventByJoinCode(new2) = (%+v, %v)", byNew, err)
	}
	if _, err := s.GetEventByJoinCode(ctx, "ORIG1"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected os.ErrNotExist for old join code, got %v", err)
	}

	// Clearing venue_name persists as empty string.
	reloaded.VenueName = ""
	if err := s.UpdateEventWithVersion(ownerCtx2, reloaded, true); err != nil {
		t.Fatalf("UpdateEventWithVersion clear venue: %v", err)
	}
	afterClear, err := s.GetEvent(ctx, ev1.ID)
	if err != nil || afterClear.VenueName != "" {
		t.Fatalf("expected empty VenueName, got (%+v, %v)", afterClear, err)
	}

	// Updating join_code to an existing event's code fails with os.ErrExist without advancing versions.
	prevQV, prevMV := afterClear.QueueVersion, afterClear.MetadataVersion
	afterClear.JoinCode = "TAKEN2"
	if err := s.UpdateEventWithVersion(ownerCtx2, afterClear, true); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected os.ErrExist for duplicate join_code, got %v", err)
	}
	unchanged, err := s.GetEvent(ctx, ev1.ID)
	if err != nil {
		t.Fatalf("GetEvent after conflict: %v", err)
	}
	if unchanged.JoinCode != "NEW2" || unchanged.QueueVersion != prevQV || unchanged.MetadataVersion != prevMV {
		t.Fatalf("duplicate join_code mutated event or versions: %+v (want QV=%d MV=%d)", unchanged, prevQV, prevMV)
	}
}
