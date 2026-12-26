// Package handlers provides HTTP endpoints for the MicUp API. The developer
// handler issues and manages scoped Personal Access Tokens and authenticates
// third-party integrations (Hazz, OpenKJ, custom scripts) that use them.
package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"micup.live/server/internal/logging"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

const (
	// developerKeyPrefix is the human-identifiable prefix of a raw API key.
	developerKeyPrefix = "mk_live_"
	// developerKeySecretLen is the number of random bytes in the key secret.
	developerKeySecretLen = 32
	// developerKeyDisplayLen is the number of characters shown for a key prefix.
	developerKeyDisplayLen = 12
	// DeveloperKeyScopeReport preserves access while logging missing scopes.
	DeveloperKeyScopeReport = "report"
	// DeveloperKeyScopeEnforce returns 403 for missing scopes.
	DeveloperKeyScopeEnforce = "enforce"
	// DeveloperScopeEventsRead authorizes event reads.
	DeveloperScopeEventsRead = "events:read"
	// DeveloperScopeEventsWrite authorizes event controls and mutations.
	DeveloperScopeEventsWrite = "events:write"
	// DeveloperScopeRequestsRead authorizes queue reads.
	DeveloperScopeRequestsRead = "requests:read"
	// DeveloperScopeRequestsWrite authorizes queue mutations.
	DeveloperScopeRequestsWrite = "requests:write"
	// DeveloperScopeCatalogsRead authorizes songbook and catalog reads (including host-private locations).
	DeveloperScopeCatalogsRead = "catalogs:read"
	// DeveloperScopeCatalogsWrite authorizes catalog and import operations.
	DeveloperScopeCatalogsWrite = "catalogs:write"
)

// DeveloperKeyContextKey carries the resolved developer key into the request context.
type DeveloperKeyContextKey struct{}

type createKeyRequest struct {
	Name          string   `json:"name"`
	Scopes        []string `json:"scopes"`
	ExpiresInDays *int     `json:"expires_in_days"`
}

// DeveloperHandler issues and manages scoped Personal Access Tokens.
type DeveloperHandler struct {
	store     store.DeveloperKeyStore
	authStore store.AuthStore
	// ScopeMode is enforce by default. Set it to report only when auditing
	// legacy integrations without rejecting requests.
	ScopeMode string
}

// NewDeveloperHandler wires the developer token store and auth store.
func NewDeveloperHandler(keyStore store.DeveloperKeyStore, authStore store.AuthStore) *DeveloperHandler {
	return &DeveloperHandler{store: keyStore, authStore: authStore, ScopeMode: DeveloperKeyScopeEnforce}
}

// CreateKey issues a new scoped key and returns the raw secret exactly once.
func (h *DeveloperHandler) CreateKey(w http.ResponseWriter, r *http.Request) {
	user := UserFromContext(r.Context())
	var req createKeyRequest
	if err := decodeJSON(w, r, &req, authBodyLimit); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	scopes, unknown := normalizeScopes(req.Scopes)
	if unknown != "" {
		http.Error(w, fmt.Sprintf("unknown scope: %q", unknown), http.StatusBadRequest)
		return
	}

	rawKey, err := newRawKey()
	if err != nil {
		http.Error(w, "unable to generate key", http.StatusInternalServerError)
		return
	}
	key := &models.DeveloperKey{
		OwnerID:      user.ID,
		Name:         name,
		KeyPrefix:    displayPrefix(rawKey),
		Scopes:       scopes,
		ScopeVersion: 1,
	}
	if req.ExpiresInDays != nil && *req.ExpiresInDays > 0 {
		key.ExpiresAt = time.Now().UTC().Add(time.Duration(*req.ExpiresInDays) * 24 * time.Hour)
	}
	if err := h.store.CreateDeveloperKey(r.Context(), rawKey, key); err != nil {
		logging.FromContext(r.Context()).Error("failed to create developer key", "category", "devkey", "user_id", user.ID, "error", err)
		http.Error(w, "unable to create key", http.StatusInternalServerError)
		return
	}
	loaded, err := h.store.GetDeveloperKey(r.Context(), rawKey)
	if err != nil {
		http.Error(w, "unable to load created key", http.StatusInternalServerError)
		return
	}
	logging.FromContext(r.Context()).Info("developer key created", "category", "devkey", "key_id", loaded.ID, "user_id", user.ID)
	writeDeveloperJSON(w, http.StatusCreated, models.KeyResponse{DeveloperKey: *loaded, RawKey: rawKey})
}

// ListKeys returns every key issued to the authenticated host, newest first.
func (h *DeveloperHandler) ListKeys(w http.ResponseWriter, r *http.Request) {
	user := UserFromContext(r.Context())
	keys, err := h.store.ListDeveloperKeys(r.Context(), user.ID)
	if err != nil {
		http.Error(w, "unable to list keys", http.StatusInternalServerError)
		return
	}
	sort.Slice(keys, func(i, j int) bool {
		return keys[i].CreatedAt.After(keys[j].CreatedAt)
	})
	writeDeveloperJSON(w, http.StatusOK, keys)
}

// RevokeKey permanently deletes a key after verifying it belongs to the host.
func (h *DeveloperHandler) RevokeKey(w http.ResponseWriter, r *http.Request) {
	user := UserFromContext(r.Context())
	if err := h.store.RevokeDeveloperKey(r.Context(), r.PathValue("id"), user.ID); err != nil {
		http.Error(w, "unable to revoke key", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DeveloperFromContext returns the resolved developer key added by RequireDeveloperKey.
func DeveloperFromContext(ctx context.Context) *models.DeveloperKey {
	key, _ := ctx.Value(DeveloperKeyContextKey{}).(*models.DeveloperKey)
	return key
}

// RequireDeveloperKey authenticates a Bearer mk_live_ credential, loads its record,
// verifies it is unrevoked and unexpired, and attaches it to the request context.
func (h *DeveloperHandler) RequireDeveloperKey(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key, ok := h.authenticateDeveloperKey(w, r)
		if !ok {
			return
		}
		if developerKeyTouchDue(key, time.Now()) {
			_ = h.store.TouchDeveloperKeyLastUsed(r.Context(), key.ID)
		}
		user, ok := h.resolveDeveloperUser(w, r, key)
		if !ok {
			return
		}
		ctx := context.WithValue(r.Context(), userContextKey, user)
		ctx = context.WithValue(ctx, DeveloperKeyContextKey{}, key)
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}

func (h *DeveloperHandler) authenticateDeveloperKey(w http.ResponseWriter, r *http.Request) (*models.DeveloperKey, bool) {
	token := strings.TrimSpace(r.Header.Get("Authorization"))
	token = strings.TrimPrefix(token, "Bearer ")
	if !strings.HasPrefix(token, developerKeyPrefix) {
		h.fail(w, http.StatusUnauthorized, "developer key required", "")
		return nil, false
	}
	key, err := h.store.GetDeveloperKey(r.Context(), token)
	if err != nil || key == nil {
		h.fail(w, http.StatusUnauthorized, "invalid developer key", ref(token))
		return nil, false
	}
	if key.Revoked {
		h.fail(w, http.StatusForbidden, "developer key revoked", key.ID)
		return nil, false
	}
	if !key.ExpiresAt.IsZero() && time.Now().UTC().After(key.ExpiresAt) {
		h.fail(w, http.StatusForbidden, "developer key expired", key.ID)
		return nil, false
	}
	return key, true
}

func (h *DeveloperHandler) resolveDeveloperUser(w http.ResponseWriter, r *http.Request, key *models.DeveloperKey) (*models.User, bool) {
	if h.authStore == nil {
		return &models.User{
			ID:     key.OwnerID,
			IsHost: true,
		}, true
	}
	user, err := h.authStore.GetUser(r.Context(), key.OwnerID)
	if err != nil || user == nil || user.Deleting {
		h.fail(w, http.StatusUnauthorized, "developer key owner not found", key.ID)
		return nil, false
	}
	if !user.IsHost {
		h.fail(w, http.StatusForbidden, "host access is required", key.ID)
		return nil, false
	}
	return user, true
}

// RequireScope checks the route scope after RequireDeveloperKey has attached a
// developer key. JWT/session requests pass through unchanged because this
// middleware is only mounted in the developer-key branch of the router.
func (h *DeveloperHandler) RequireScope(scope string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := DeveloperFromContext(r.Context())
		if key == nil || hasDeveloperScope(key, scope) {
			next.ServeHTTP(w, r)
			return
		}
		mode := h.ScopeMode
		if mode != DeveloperKeyScopeReport {
			writeDeveloperJSON(w, http.StatusForbidden, map[string]string{
				"error":          "insufficient_scope",
				"detail":         "developer key does not include the required scope",
				"required_scope": scope,
			})
			return
		}
		// Scope reports deliberately contain no raw token, key prefix, or other
		// credential material.
		logging.FromContext(r.Context()).Warn("developer key scope report: would deny", "category", "devkey", "scope", scope, "owner_id", key.OwnerID, "key_id", key.ID)
		next.ServeHTTP(w, r)
	}
}

func hasDeveloperScope(key *models.DeveloperKey, required string) bool {
	if key.ScopeVersion == 0 || len(key.Scopes) == 0 {
		// Records created before route scope enforcement have no scope version.
		// They retain their intended access while operators migrate them explicitly.
		return true
	}
	for _, scope := range key.Scopes {
		trimmed := strings.TrimSpace(scope)
		if trimmed == required {
			return true
		}
		if required == DeveloperScopeCatalogsRead && trimmed == DeveloperScopeCatalogsWrite {
			return true
		}
	}
	return false
}

// fail writes a structured JSON error and logs it with the appropriate severity.
func (h *DeveloperHandler) fail(w http.ResponseWriter, status int, msg, ref string) {
	if status >= 500 {
		slog.Error("developer request failed", "category", "devkey", "status", status, "detail", msg)
	} else if status >= 400 {
		slog.Warn("developer request rejected", "category", "devkey", "status", status, "detail", msg, "ref", ref)
	}
	writeDeveloperJSON(w, status, map[string]string{"detail": msg})
}

// newRawKey generates a fresh mk_live_ token with 32 random bytes of entropy.
func newRawKey() (string, error) {
	buf := make([]byte, developerKeySecretLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return developerKeyPrefix + hex.EncodeToString(buf), nil
}

// displayPrefix returns a short, safe-to-log prefix of a raw key.
func displayPrefix(rawKey string) string {
	if len(rawKey) <= developerKeyDisplayLen {
		return rawKey
	}
	return rawKey[:developerKeyDisplayLen]
}

// ref returns a short, non-sensitive reference to a raw key for logging.
func ref(rawKey string) string {
	p := strings.TrimPrefix(rawKey, developerKeyPrefix)
	if len(p) > 4 {
		p = p[:4]
	}
	return developerKeyPrefix + p
}

func isKnownDeveloperScope(scope string) bool {
	switch scope {
	case DeveloperScopeEventsRead,
		DeveloperScopeEventsWrite,
		DeveloperScopeRequestsRead,
		DeveloperScopeRequestsWrite,
		DeveloperScopeCatalogsRead,
		DeveloperScopeCatalogsWrite:
		return true
	default:
		return false
	}
}

// normalizeScopes de-duplicates requested scopes, defaulting to least-privilege
// show/queue scopes (never granting catalogs:write or events:write by default),
// and returns the first unrecognized scope string if any is present.
func normalizeScopes(scopes []string) ([]string, string) {
	seen := make(map[string]struct{})
	result := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		scope = strings.TrimSpace(scope)
		if scope == "" {
			continue
		}
		if !isKnownDeveloperScope(scope) {
			return nil, scope
		}
		if _, ok := seen[scope]; ok {
			continue
		}
		seen[scope] = struct{}{}
		result = append(result, scope)
	}
	if len(result) == 0 {
		return []string{DeveloperScopeEventsRead, DeveloperScopeRequestsRead, DeveloperScopeRequestsWrite}, ""
	}
	return result, ""
}

func writeDeveloperJSON(w http.ResponseWriter, status int, value interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Error("failed to encode developer response", "category", "devkey", "error", err)
	}
}

// developerKeyTouchDue reports whether the loaded key's last_used_at is unset or
// older than store.DeveloperKeyTouchInterval. It skips the write transaction for
// keys used recently; the store repeats the check in its UPDATE.
func developerKeyTouchDue(key *models.DeveloperKey, now time.Time) bool {
	return key.LastUsedAt.IsZero() || now.Sub(key.LastUsedAt) >= store.DeveloperKeyTouchInterval
}
