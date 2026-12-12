package handlers

import (
	"testing"
	"time"

	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

func TestDeveloperKeyTouchDue(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name     string
		lastUsed time.Time
		want     bool
	}{
		{"never used", time.Time{}, true},
		{"used just now", now, false},
		{"used inside interval", now.Add(-store.DeveloperKeyTouchInterval + time.Second), false},
		{"used at interval", now.Add(-store.DeveloperKeyTouchInterval), true},
		{"used long ago", now.Add(-time.Hour), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			key := &models.DeveloperKey{LastUsedAt: tc.lastUsed}
			if got := developerKeyTouchDue(key, now); got != tc.want {
				t.Fatalf("developerKeyTouchDue = %v, want %v", got, tc.want)
			}
		})
	}
}
