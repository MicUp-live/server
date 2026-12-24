package models

import "time"

const (
	// PushStageOnDeck identifies the "one song away" stage alert.
	PushStageOnDeck = "on_deck"
	// PushStageUpNext identifies the "called to stage" alert.
	PushStageUpNext = "up_next"
)

// PushSubscription binds a browser Web Push subscription to a single song request.
type PushSubscription struct {
	RequestID      string    `json:"request_id"`
	EventID        string    `json:"event_id"`
	Endpoint       string    `json:"endpoint"`
	P256DH         string    `json:"p256dh"`
	Auth           string    `json:"auth"`
	NotifiedOnDeck bool      `json:"notified_on_deck"`
	NotifiedUpNext bool      `json:"notified_up_next"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	ExpiresAt      time.Time `json:"expires_at"`
}
