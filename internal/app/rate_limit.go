// Package app implements lightweight HTTP protections and distributed rate limiting.
package app

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"micup.live/server/internal/config"
	"micup.live/server/internal/handlers"
	"micup.live/server/internal/logging"
	"micup.live/server/internal/store"
)

type rateLimitEntry struct {
	count   int
	resetAt time.Time
}

const maxInMemoryRateLimitEntries = 10000

type rateLimiter struct {
	store      store.RateLimitStore
	scope      string
	limit      int
	window     time.Duration
	maxEntries int
	mu         sync.Mutex
	entries    map[string]rateLimitEntry
	nextSweep  time.Time
}

func newRateLimiter(rateStore store.RateLimitStore, scope string, limit int, window time.Duration) *rateLimiter {
	if limit < 1 {
		limit = 1
	}
	if window < time.Second {
		window = time.Minute
	}
	return &rateLimiter{
		store:   rateStore,
		scope:   scope,
		limit:   limit,
		window:  window,
		entries: make(map[string]rateLimitEntry),
	}
}

// middleware limits each client (see clientRateKey).
func (l *rateLimiter) middleware(next http.HandlerFunc) http.HandlerFunc {
	return l.by(clientRateKey)(next)
}

// by limits each distinct key that keyOf derives from a request. It must wrap
// the handler registered on the mux so path values are available.
func (l *rateLimiter) by(keyOf func(*http.Request) string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return l.guard(keyOf, next)
	}
}

func (l *rateLimiter) guard(keyOf func(*http.Request) string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		allowed, remaining, retryAfter := l.allow(r.Context(), keyOf(r))

		w.Header().Set("RateLimit-Limit", strconv.Itoa(l.limit))
		w.Header().Set("RateLimit-Remaining", strconv.Itoa(remaining))

		if !allowed {
			retrySeconds := int(retryAfter.Seconds())
			if retrySeconds < 1 {
				retrySeconds = 1
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", strconv.Itoa(retrySeconds))
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate_limited","message":"too many requests; try again shortly"}`))
			return
		}

		next.ServeHTTP(w, r)
	}
}

func (l *rateLimiter) allow(ctx context.Context, key string) (bool, int, time.Duration) {
	if l.store != nil {
		res, err := l.store.Allow(ctx, l.scope, key, l.limit, l.window)
		if err == nil {
			retryAfter := time.Until(res.ResetAt)
			if retryAfter < 0 {
				retryAfter = 0
			}
			return res.Allowed, res.Remaining, retryAfter
		}
		logging.FromContext(ctx).Warn("distributed rate limit check failed; falling back to in-memory",
			"category", "rate_limit", "scope", l.scope, "key", key, "error", err)
	}

	return l.allowInMemory(key)
}

func (l *rateLimiter) allowInMemory(key string) (bool, int, time.Duration) {
	now := time.Now()
	maxEntries := l.maxEntries
	if maxEntries <= 0 {
		maxEntries = maxInMemoryRateLimitEntries
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	if !now.Before(l.nextSweep) {
		for entryKey, entry := range l.entries {
			if !now.Before(entry.resetAt) {
				delete(l.entries, entryKey)
			}
		}
		l.nextSweep = now.Add(l.window)
	}

	entry, exists := l.entries[key]
	if !exists && len(l.entries) >= maxEntries {
		for evictKey := range l.entries {
			delete(l.entries, evictKey)
			break
		}
	}
	if entry.resetAt.IsZero() || !now.Before(entry.resetAt) {
		entry = rateLimitEntry{resetAt: now.Add(l.window)}
	}
	entry.count++
	l.entries[key] = entry

	remaining := l.limit - entry.count
	if remaining < 0 {
		remaining = 0
	}
	retryAfter := entry.resetAt.Sub(now)
	if retryAfter < 0 {
		retryAfter = 0
	}

	return entry.count <= l.limit, remaining, retryAfter
}

const (
	refreshLimitPerMinute    = 30
	joinLookupLimitPerMinute = 60
	kioskPINLimitPerMinute   = 10
)

type routeLimit func(http.HandlerFunc) http.HandlerFunc

// routeLimiters keeps unrelated traffic in separate buckets so a venue full of
// singers on one network cannot exhaust logins, and a PIN guesser cannot
// spread attempts across addresses.
type routeLimiters struct {
	auth     routeLimit // credential and account-recovery endpoints, per client
	refresh  routeLimit // session refresh, per client (looser: every tab refreshes)
	invite   routeLimit // invitation create, resend, preview, accept, per client
	join     routeLimit // join-code lookups, per client (loose: read-only)
	request  routeLimit // singer submissions and edits, per event and client
	kioskPIN routeLimit // kiosk exit PIN checks, per event across all clients
	account  routeLimit // signed-in profile/credential changes and passkey re-auth, per user
}

func newRouteLimiters(cfg config.Config, rateStore store.RateLimitStore) routeLimiters {
	authPerMinute := defaultInt(cfg.AuthRateLimit, 10)
	// Only brute-force-sensitive scopes write to DSQL; high-frequency show
	// traffic (refresh, join, request) stays in-memory to avoid WriteDPU burn
	// and OCC 40001 contention on shared venue NAT IPs.
	return routeLimiters{
		auth:     newRateLimiter(rateStore, "auth", authPerMinute, time.Minute).middleware,
		refresh:  newRateLimiter(nil, "refresh", refreshLimitPerMinute, time.Minute).middleware,
		invite:   newRateLimiter(rateStore, "invite", authPerMinute, time.Minute).middleware,
		join:     newRateLimiter(nil, "join", joinLookupLimitPerMinute, time.Minute).middleware,
		request:  newRateLimiter(nil, "request", defaultInt(cfg.PublicRequestLimit, 12), time.Minute).by(eventClientRateKey),
		kioskPIN: newRateLimiter(rateStore, "kiosk-pin", kioskPINLimitPerMinute, time.Minute).by(eventRateKey),
		account:  newRateLimiter(rateStore, "account", authPerMinute, time.Minute).by(userRateKey),
	}
}

// userRateKey keys signed-in routes on the account, so current-password
// guesses from a stolen session are capped no matter how many addresses send them.
func userRateKey(r *http.Request) string {
	if user := handlers.UserFromContext(r.Context()); user != nil {
		return "user:" + user.ID
	}
	return clientRateKey(r)
}

// eventIDPathValue folds case and surrounding space so spelling variants of
// one event ID cannot open fresh buckets.
func eventIDPathValue(r *http.Request) string {
	return strings.ToLower(strings.TrimSpace(r.PathValue("id")))
}

func eventRateKey(r *http.Request) string {
	return eventIDPathValue(r)
}

func eventClientRateKey(r *http.Request) string {
	return eventIDPathValue(r) + "|" + clientRateKey(r)
}
