package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

const (
	pollEventID      = "evt-1"
	pollReadsFailure = "status = %d, event reads = %d; want %d and 1"
)

type countingEventStore struct {
	store.EventStore
	event *models.Event
	reads int
}

func (s *countingEventStore) GetEvent(_ context.Context, id string) (*models.Event, error) {
	s.reads++
	if s.event == nil || s.event.ID != id {
		return nil, os.ErrNotExist
	}
	copied := *s.event
	return &copied, nil
}

type pollRequestStore struct {
	store.RequestStore
	requests []*models.SongRequest
}

func (s *pollRequestStore) ListRequestsByEvent(_ context.Context, _ string) ([]*models.SongRequest, error) {
	return s.requests, nil
}

func newPollFixture() (*countingEventStore, *QueueHandler, *EventHandler) {
	events := &countingEventStore{event: &models.Event{
		ID: pollEventID, OwnerID: "host-1", Status: models.EventStatusActive, QueueVersion: 7, CurrentRound: 1,
	}}
	requests := &pollRequestStore{requests: []*models.SongRequest{
		{ID: "req-1", EventID: pollEventID, Status: models.StatusAccepted, Rank: 1, SingerName: "Ana"},
	}}
	return events, &QueueHandler{Events: events, Requests: requests}, &EventHandler{Events: events, Requests: requests}
}

func pollRequest(path string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.SetPathValue("id", pollEventID)
	return req
}

func TestQueuePollsReadEventOnce(t *testing.T) {
	cases := []struct {
		name  string
		since string
		want  int
	}{
		{"full response", "", http.StatusOK},
		{"unchanged version", "?since=7", http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run("public "+tc.name, func(t *testing.T) {
			events, queueHandler, _ := newPollFixture()
			resp := httptest.NewRecorder()
			queueHandler.GetEventPublicQueue(resp, pollRequest("/api/v1/events/"+pollEventID+"/queue"+tc.since))
			if resp.Code != tc.want || events.reads != 1 {
				t.Fatalf(pollReadsFailure, resp.Code, events.reads, tc.want)
			}
		})
		t.Run("host "+tc.name, func(t *testing.T) {
			events, queueHandler, eventHandler := newPollFixture()
			req := pollRequest("/api/v1/events/" + pollEventID + "/requests" + tc.since)
			req = req.WithContext(context.WithValue(req.Context(), userContextKey, &models.User{ID: "host-1", IsHost: true}))
			resp := httptest.NewRecorder()
			eventHandler.RequireOwnership(queueHandler.ListEventRequests)(resp, req)
			if resp.Code != tc.want || events.reads != 1 {
				t.Fatalf(pollReadsFailure, resp.Code, events.reads, tc.want)
			}
		})
	}
}

func TestOwnedEventFromContextRequiresMatchingID(t *testing.T) {
	req := withOwnedEvent(httptest.NewRequest(http.MethodGet, "/", nil), &models.Event{ID: pollEventID})
	if ownedEventFromContext(req.Context(), "evt-2") != nil {
		t.Fatal("event for a different ID must not be reused")
	}
	if ownedEventFromContext(req.Context(), pollEventID) == nil {
		t.Fatal("expected the guarded event")
	}
}
