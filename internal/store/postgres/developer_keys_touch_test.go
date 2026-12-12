package postgres

import (
	"context"
	"testing"
	"time"

	"micup.live/server/internal/models"
)

func TestTouchDeveloperKeyLastUsedThrottlesWrites(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	u := createTestUser(t, s, "touch@example.com", true, true)
	const rawKey = "mk_live_touch_throttle"
	if err := s.CreateDeveloperKey(ctx, rawKey, &models.DeveloperKey{
		OwnerID: u.ID, Name: "Touch", KeyPrefix: "mk_live_touc", Scopes: []string{"requests:read"},
	}); err != nil {
		t.Fatalf("CreateDeveloperKey: %v", err)
	}
	id := hashRawKey(rawKey)

	base := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	steps := []struct {
		name   string
		at     time.Time
		wantAt time.Time
	}{
		{"first use writes", base, base},
		{"use within interval is skipped", base.Add(9 * time.Minute), base},
		{"use after interval writes", base.Add(11 * time.Minute), base.Add(11 * time.Minute)},
	}
	for _, step := range steps {
		at := step.at
		s.now = func() time.Time { return at }
		if err := s.TouchDeveloperKeyLastUsed(ctx, id); err != nil {
			t.Fatalf("%s: TouchDeveloperKeyLastUsed: %v", step.name, err)
		}
		loaded, err := s.GetDeveloperKey(ctx, rawKey)
		if err != nil {
			t.Fatalf("%s: GetDeveloperKey: %v", step.name, err)
		}
		if !loaded.LastUsedAt.Equal(step.wantAt) {
			t.Fatalf("%s: last_used_at = %v, want %v", step.name, loaded.LastUsedAt, step.wantAt)
		}
	}

	if err := s.TouchDeveloperKeyLastUsed(ctx, "missing-key"); err != nil {
		t.Fatalf("unknown key should be a no-op, got %v", err)
	}
}
