package handlers

import (
	"errors"
	"fmt"
	"strings"

	"micup.live/server/internal/models"
)

const publicQueueCacheControl = "public, max-age=2, s-maxage=3"

func publicQueueETag(event *models.Event) string {
	if event.CatalogRevision != "" {
		return fmt.Sprintf(`"%s-%d-%d-%s"`, event.ID, event.QueueVersion, event.MetadataVersion, event.CatalogRevision)
	}
	return fmt.Sprintf(`"%s-%d-%d"`, event.ID, event.QueueVersion, event.MetadataVersion)
}

// ifNoneMatchMatches evaluates RFC 9110 §13.1.2 weak comparison for If-None-Match.
func ifNoneMatchMatches(header, etag string) bool {
	if header == "" || etag == "" {
		return false
	}
	want := strings.TrimPrefix(etag, "W/")
	for _, candidate := range strings.Split(header, ",") {
		tag := strings.TrimSpace(candidate)
		if tag == "*" || strings.TrimPrefix(tag, "W/") == want {
			return true
		}
	}
	return false
}

func buildPublicQueuePayload(event *models.Event, items []models.PublicQueueItem) map[string]interface{} {
	currentRound := event.CurrentRound
	if currentRound <= 0 {
		currentRound = 1
	}
	payload := map[string]interface{}{
		"event_id":         event.ID,
		"event_name":       event.Name,
		"venue_name":       event.VenueName,
		"join_code":        event.JoinCode,
		"event_status":     event.Status,
		"songbook_id":      event.SongbookID,
		"tip_url":          event.TipURL,
		"announcement":     event.Announcement,
		"rotation_mode":    event.RotationMode,
		"auto_accept":      event.AutoAccept,
		"submission_delay": event.SubmissionDelay,
		"current_round":    currentRound,
		"queue_version":    event.QueueVersion,
		"queue":            items,
	}
	if event.AllowSongReplacement {
		payload["allow_song_replacement"] = true
	}
	if event.CatalogRevision != "" {
		payload["catalog_revision"] = event.CatalogRevision
	}
	return payload
}

func normalizeUpdateStatus(field **models.RequestStatus) error {
	if *field == nil {
		return nil
	}
	status := **field
	switch status {
	case models.StatusPending, models.StatusAccepted, models.StatusUpNext, models.StatusCompleted, models.StatusRejected, models.StatusCancelled:
	case "playing":
		status = models.StatusUpNext
	case "declined":
		status = models.StatusRejected
	default:
		return errors.New("invalid status")
	}
	*field = &status
	return nil
}

func trimRequiredString(field **string, emptyMsg string) error {
	if *field == nil {
		return nil
	}
	trimmed := strings.TrimSpace(**field)
	if trimmed == "" {
		return errors.New(emptyMsg)
	}
	*field = &trimmed
	return nil
}

func trimOptionalString(field **string) {
	if *field == nil {
		return
	}
	trimmed := strings.TrimSpace(**field)
	*field = &trimmed
}

func clampKeyChange(field **int) {
	if *field == nil {
		return
	}
	keyChange := **field
	if keyChange < -6 {
		keyChange = -6
	} else if keyChange > 6 {
		keyChange = 6
	}
	*field = &keyChange
}
