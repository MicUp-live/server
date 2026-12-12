package queue_test

import (
	"testing"
	"time"

	"micup.live/server/internal/models"
	"micup.live/server/internal/queue"
)

// A closed Fair Priority rank gap renumbers the whole active queue; the new
// request must take its 1…N slot instead of keeping prevRank+1 (a millisecond
// value that would sort after every renumbered request).
func TestFairPriority_ClosedRankGapRanksNewRequestInSequence(t *testing.T) {
	base := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	baseRank := base.UnixMilli()
	event := &models.Event{
		ID:            "ev-gap",
		RotationMode:  models.RotationModeFairPriority,
		SingerWeights: map[string]int{"newbie": 5},
	}
	singers := []string{"a", "b", "c", "d", "e"}
	all := make([]*models.SongRequest, 0, len(singers))
	for i, singer := range singers {
		all = append(all, activeReq("r-"+singer, singer, baseRank+int64(i), base.Add(time.Duration(i)*time.Second)))
	}

	incoming := &models.SongRequest{
		ID: "r-new", EventID: event.ID, SingerName: "Newbie",
		Status: models.StatusAccepted, CreatedAt: base.Add(time.Minute),
	}
	res := queue.PlaceAcceptedRequest(event, incoming, all, incoming.CreatedAt)

	wantOrder := []string{"r-a", "r-b", "r-c", "r-new", "r-d", "r-e"}
	if !res.NeedsReorder || !equalStringSlices(res.ReorderIDs, wantOrder) {
		t.Fatalf("placement = %+v, want reorder %v", res, wantOrder)
	}
	if incoming.Rank != 4 || incoming.Round != 0 {
		t.Fatalf("incoming rank/round = %d/%d, want 4/0 (its renumbered slot)", incoming.Rank, incoming.Round)
	}
}
