package queue

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

type HostWalkup struct {
	RequestID  string `json:"request_id"`
	SingerName string `json:"singer_name"`
	SongTitle  string `json:"song_title"`
	SongArtist string `json:"song_artist"`
	SongID     string `json:"song_id,omitempty"`
	KeyChange  int    `json:"key_change"`
}

func (s *Service) AddHostWalkup(ctx context.Context, eventID, ownerID, key string, expected int64, walkup HostWalkup) (*store.QueueMutationResult, error) {
	id, err := uuid.Parse(walkup.RequestID)
	if err != nil || id.Version() != 4 || walkup.RequestID != id.String() {
		return nil, fmt.Errorf("request_id must be a UUIDv4: %w", os.ErrInvalid)
	}
	const route = "events/requests/walkups"
	hash := mutationHash(walkup)
	if result, found, err := s.Requests.GetIdempotencyResult(ctx, key, ownerID, route, eventID, hash); found || err != nil {
		return result, err
	}

	event, err := s.Events.GetEvent(ctx, eventID)
	if err != nil {
		return nil, err
	}
	if event == nil || event.OwnerID != ownerID {
		return nil, ErrEventNotFound
	}
	if event.Status == models.EventStatusEnded || event.QueueVersion != expected {
		if result, found, err := s.Requests.GetIdempotencyResult(ctx, key, ownerID, route, eventID, hash); found || err != nil {
			return result, err
		}
		if event.Status == models.EventStatusEnded {
			return nil, ErrShowEnded
		}
		return nil, &store.QueueVersionConflictError{Expected: expected, Current: event.QueueVersion}
	}

	policy := *event
	policy.AllowWriteIns, policy.AllowKeyChange = true, true
	input, err := validateSubmitInput(SubmitRequestCmd{
		SingerName: walkup.SingerName, SongTitle: walkup.SongTitle, SongArtist: walkup.SongArtist,
		SongID: walkup.SongID, KeyChange: walkup.KeyChange, IsWriteIn: strings.TrimSpace(walkup.SongID) == "",
	}, &policy)
	if err != nil {
		return nil, err
	}
	if !input.isWriteIn {
		song, err := s.resolveCatalogSong(ctx, event.SongbookID, input.songID)
		if err != nil && !errors.Is(err, ErrCatalogSongNotFound) {
			return nil, err
		}
		if song == nil {
			input.songID, input.isWriteIn = "", true
		} else {
			input.songID = song.ID
			input.songTitle = truncateUTF8(strings.TrimSpace(song.Title), 150)
			input.songArtist = truncateUTF8(strings.TrimSpace(song.Artist), 150)
		}
	}
	existing, err := s.Requests.ListRequestsByEvent(ctx, eventID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	request := &models.SongRequest{
		ID: walkup.RequestID, EventID: eventID, SongbookID: event.SongbookID,
		SongID: input.songID, IsWriteIn: input.isWriteIn, SongTitle: input.songTitle, SongArtist: input.songArtist,
		SingerName: input.singerName, KeyChange: input.keyChange,
		Status: models.StatusAccepted, CreatedAt: now, UpdatedAt: now,
	}
	if policy.RotationMode == models.RotationModeRoundRobin {
		active, _, _ := partitionPlacementRequests(request, existing)
		sortActiveByRank(active)
		for _, protected := range active[:stageBufferSize(len(active))] {
			policy.CurrentRound = max(policy.CurrentRound, models.ResolveRound(protected.Round, protected.Rank))
		}
	}
	placement := PlaceAcceptedRequest(&policy, request, existing, now)
	result, err := s.Requests.CreateHostWalkup(ctx, request, placement.ReorderIDs, expected, event.MaxActivePerSinger, key, ownerID, route, hash)
	if err == nil && !result.Replay {
		s.NotifyStageAlerts(ctx, eventID)
	}
	return result, err
}
