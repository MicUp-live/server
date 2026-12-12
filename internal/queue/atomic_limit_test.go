package queue

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"micup.live/server/internal/store"
)

func TestReorderEventRequestsRejectsListsOverAtomicLimit(t *testing.T) {
	order := make([]string, store.MaxAtomicQueueRows+1)
	for i := range order {
		order[i] = fmt.Sprintf("req-%d", i)
	}
	_, err := (&Service{}).ReorderEventRequests(context.Background(), ReorderEventRequestsCmd{EventID: "evt", Order: order})
	if !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("err = %v, want os.ErrInvalid", err)
	}
}
