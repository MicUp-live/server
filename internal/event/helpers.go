package event

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net/url"
	"os"
	"strings"

	"micup.live/server/internal/models"
)

const maxEventURLBytes = 2048

// GenerateJoinCode generates a random 5-letter join code excluding confusing characters.
func GenerateJoinCode() string {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ" // Exclude I, O to avoid confusion
	bytes := make([]byte, 5)
	if _, err := rand.Read(bytes); err != nil {
		panic(fmt.Errorf("generate join code: crypto/rand failed: %w", err))
	}
	for i, b := range bytes {
		bytes[i] = chars[int(b)%len(chars)]
	}
	return string(bytes)
}

// GenerateKioskPIN generates a 4-digit PIN.
func GenerateKioskPIN() string {
	const digits = "0123456789"
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Errorf("generate kiosk PIN: crypto/rand failed: %w", err))
	}
	for i := range b {
		b[i] = digits[int(b[i])%len(digits)]
	}
	return string(b)
}

// HashKioskPIN computes SHA-256 hex string of the PIN.
func HashKioskPIN(pin string) string {
	sum := sha256.Sum256([]byte(pin))
	return fmt.Sprintf("%x", sum[:])
}

func isValidJoinCode(code string) bool {
	if len(code) < 1 || len(code) > 16 {
		return false
	}
	for i := 0; i < len(code); i++ {
		c := code[i]
		if !((c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	return true
}

func validateOptionalHTTPSURL(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if len(trimmed) > maxEventURLBytes {
		return fmt.Errorf("tip_url must be at most %d characters: %w", maxEventURLBytes, os.ErrInvalid)
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] < 0x20 || trimmed[i] == 0x7f {
			return fmt.Errorf("tip_url must be a valid https URL: %w", os.ErrInvalid)
		}
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.Hostname() == "" || parsed.User != nil {
		return fmt.Errorf("tip_url must be a valid https URL: %w", os.ErrInvalid)
	}
	return nil
}

func validateEventUpdate(update models.EventUpdate) error {
	if update.Name != nil && strings.TrimSpace(*update.Name) == "" {
		return fmt.Errorf("event name is required: %w", os.ErrInvalid)
	}
	if update.JoinCode != nil {
		code := strings.ToUpper(strings.TrimSpace(*update.JoinCode))
		if !isValidJoinCode(code) {
			return fmt.Errorf("join code must be 1 to 16 letters or digits: %w", os.ErrInvalid)
		}
	}
	if update.TipURL != nil {
		if err := validateOptionalHTTPSURL(*update.TipURL); err != nil {
			return err
		}
	}
	if update.SingerWeights != nil {
		if err := models.ValidateSingerWeights(*update.SingerWeights); err != nil {
			return err
		}
	}
	return nil
}

func applyEventSettingsUpdate(event *models.Event, update models.EventUpdate) {
	applyTrimmedString(&event.Name, update.Name)
	applyTrimmedString(&event.VenueName, update.VenueName)
	if update.JoinCode != nil {
		event.JoinCode = strings.ToUpper(strings.TrimSpace(*update.JoinCode))
	}
	applyTrimmedString(&event.TipURL, update.TipURL)
	applyTrimmedString(&event.Announcement, update.Announcement)
	applyKioskPINUpdate(event, update.KioskPIN)
	if update.CurrentRound != nil && *update.CurrentRound > 0 {
		event.CurrentRound = *update.CurrentRound
	}
	if update.SingerWeights != nil {
		event.SingerWeights = models.NormalizeSingerWeights(*update.SingerWeights)
	}
	if update.BlockedSingerDevices != nil {
		event.BlockedSingerDevices = models.NormalizeBlockedSingerDevices(*update.BlockedSingerDevices)
	}
	applySubmissionDelayUpdate(event, update.SubmissionDelay)
	applyMaxActiveUpdate(event, update.MaxActivePerSinger)
	applyBoolIfPresent(&event.AutoAccept, update.AutoAccept)
	applyBoolIfPresent(&event.Recurring, update.Recurring)
	applyBoolIfPresent(&event.AllowKeyChange, update.AllowKeyChange)
	applyBoolIfPresent(&event.AllowWriteIns, update.AllowWriteIns)
	applyBoolIfPresent(&event.AllowSongReplacement, update.AllowSongReplacement)
}

func applyTrimmedString(dst, src *string) {
	if src != nil {
		*dst = strings.TrimSpace(*src)
	}
}

func applyBoolIfPresent(dst, src *bool) {
	if src != nil {
		*dst = *src
	}
}

func applyKioskPINUpdate(event *models.Event, rawPIN *string) {
	if rawPIN == nil {
		return
	}
	if pin := strings.TrimSpace(*rawPIN); pin != "" {
		event.KioskPIN = pin
	}
}

func applySubmissionDelayUpdate(event *models.Event, delay *int) {
	if delay == nil {
		return
	}
	event.SubmissionDelay = min(max(*delay, 0), 600)
}

func applyMaxActiveUpdate(event *models.Event, maxActive *int) {
	if maxActive == nil {
		return
	}
	event.MaxActivePerSinger = max(*maxActive, 0)
}
