package queue

import (
	"context"
	"errors"
	"os"
	"testing"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

const (
	guardEventID   = "event-1"
	guardRequestID = "req-1"
)

type cancelGuardStore struct {
	store.RequestStore
	req         *models.SongRequest
	getErr      error
	cancelErr   error
	cancelCalls int
	updateCalls int
}

func (s *cancelGuardStore) GetRequest(context.Context, string) (*models.SongRequest, error) {
	return s.req, s.getErr
}

func (s *cancelGuardStore) CancelRequestBySinger(context.Context, string, string) error {
	s.cancelCalls++
	return s.cancelErr
}

func (s *cancelGuardStore) UpdateRequest(context.Context, *models.SongRequest) error {
	s.updateCalls++
	return nil
}

func TestSingerCancelGuardsCalledAndTerminalRequests(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    models.RequestStatus
		cancelErr error
		want      error
		calls     int
	}{
		{name: "pending", status: models.StatusPending, calls: 1},
		{name: "accepted", status: models.StatusAccepted, calls: 1},
		{name: "up_next", status: models.StatusUpNext, want: ErrRequestAlreadyCalled},
		{name: "completed", status: models.StatusCompleted, want: ErrRequestNotFound},
		{name: "archived", status: models.RequestStatus("archived"), want: ErrRequestNotFound},
		{name: "race to stage", status: models.StatusAccepted, cancelErr: store.ErrRequestAlreadyCalled, want: ErrRequestAlreadyCalled, calls: 1},
		{name: "race to delete", status: models.StatusPending, cancelErr: os.ErrNotExist, want: ErrRequestNotFound, calls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requests := &cancelGuardStore{
				req:       &models.SongRequest{ID: guardRequestID, EventID: guardEventID, Status: tc.status},
				cancelErr: tc.cancelErr,
			}
			err := NewService(requests, nil, []byte("test-secret")).DeleteRequest(context.Background(), DeleteRequestCmd{
				EventID: guardEventID, RequestID: guardRequestID, SingerCancel: true,
			})
			if !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
				t.Fatalf("DeleteRequest err = %v, want %v", err, tc.want)
			}
			if requests.cancelCalls != tc.calls || requests.updateCalls != 0 {
				t.Fatalf("cancel calls = %d (want %d), full-row updates = %d (want 0)", requests.cancelCalls, tc.calls, requests.updateCalls)
			}
		})
	}
}

func TestUpdateEventRequestRejectsMissingOrForeignRequest(t *testing.T) {
	status := models.StatusAccepted
	for _, tc := range []struct {
		name string
		req  *models.SongRequest
	}{
		{name: "nil request", req: nil},
		{name: "empty event", req: &models.SongRequest{ID: guardRequestID, Status: models.StatusPending}},
		{name: "other event", req: &models.SongRequest{ID: guardRequestID, EventID: "event-2", Status: models.StatusPending}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requests := &cancelGuardStore{req: tc.req}
			_, _, err := NewService(requests, nil, []byte("test-secret")).UpdateEventRequest(context.Background(), UpdateEventRequestCmd{
				EventID: guardEventID, RequestID: guardRequestID, Update: models.RequestUpdate{Status: &status},
			})
			if !errors.Is(err, ErrRequestNotFound) || requests.updateCalls != 0 {
				t.Fatalf("UpdateEventRequest err = %v with %d writes; want ErrRequestNotFound and none", err, requests.updateCalls)
			}
		})
	}
}
