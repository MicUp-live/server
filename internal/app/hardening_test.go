package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"micup.live/server/internal/catalog"
	"micup.live/server/internal/config"
	"micup.live/server/internal/handlers"
	"micup.live/server/internal/models"
)

type hardeningManifestWriter struct {
	presignCalls int
}

func (s *hardeningManifestWriter) Presign(_ context.Context, key string, _ int64) (string, error) {
	s.presignCalls++
	return "https://uploads.example.test/" + key, nil
}

func (s *hardeningManifestWriter) Put(_ context.Context, _ string, _ []byte) error {
	return nil
}

func (s *hardeningManifestWriter) DeleteKey(_ context.Context, _ string) error {
	return nil
}

func (s *hardeningManifestWriter) DeletePrefix(_ context.Context, _ string) error {
	return nil
}

func TestRouterHardening_M6ImportCapAndL1Validation_Postgres(t *testing.T) {
	ctx, pgStore := openIsolatedContractPostgresStore(t)
	const secret = "test-hardening-secret-with-at-least-32-bytes"

	host := &models.User{
		ID:          "usr_hardening_host",
		Email:       "hardening-host@micup.live",
		DisplayName: "Hardening Host",
		IsHost:      true,
		AuthEpoch:   "epoch_hardening_1",
	}
	if err := pgStore.CreateUser(ctx, host); err != nil {
		t.Fatalf("create host: %v", err)
	}
	sb := &models.Songbook{
		ID:      "sb_hardening_1",
		OwnerID: host.ID,
		Name:    "Hardening Book",
	}
	if err := pgStore.CreateSongbook(ctx, sb); err != nil {
		t.Fatalf("create songbook: %v", err)
	}

	manifestWriter := &hardeningManifestWriter{}
	router, err := NewRouter(config.Config{
		Environment: config.Development,
		AuthSecret:  secret,
	}, Dependencies{
		Auth:           pgStore,
		DeveloperKeys:  pgStore,
		Events:         pgStore,
		Songbooks:      pgStore,
		Requests:       pgStore,
		ImportJobs:     pgStore,
		ManifestWriter: manifestWriter,
	})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}
	hostToken := makeHostSessionToken(host.ID, host.AuthEpoch, []byte(secret))

	doJSON := func(method, path string, payload any) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+hostToken)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// M6: oversize presigned import upload returns 400 and does not allocate a job or presign URL.
	t.Run("M6 oversize import upload returns 400", func(t *testing.T) {
		rec := doJSON(http.MethodPost, "/api/v1/songbooks/"+sb.ID+"/import-uploads", map[string]any{
			"total_songs": 100,
			"size":        catalog.MaxImportManifestBytes + 1,
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("oversize import upload status = %d, body = %s; want 400", rec.Code, rec.Body.String())
		}
		if manifestWriter.presignCalls != 0 {
			t.Fatalf("presignCalls = %d; want 0", manifestWriter.presignCalls)
		}

		// Defense in depth: catalog.Service.CreateImportUpload rejects oversize directly too.
		catSvc := &catalog.Service{
			Songbooks:      pgStore,
			ImportJobs:     pgStore,
			ManifestWriter: manifestWriter,
		}
		if _, _, err := catSvc.CreateImportUpload(ctx, sb.ID, 100, catalog.MaxImportManifestBytes+1, false); !errors.Is(err, catalog.ErrInvalidUploadRequest) {
			t.Fatalf("CreateImportUpload oversize err = %v; want ErrInvalidUploadRequest", err)
		}
	})

	// L1: TipURL requires https (or empty) on both create and update.
	t.Run("L1 tip_url requires https", func(t *testing.T) {
		badURLs := []string{
			"http://venmo.com/u/kj",
			"javascript:alert(1)",
			"data:text/html,<script>alert(1)</script>",
			"https://user:pass@venmo.com/u/kj",
			"https://",
			"https:venmo.com/u/kj",
			"https://venmo.com/\r\nu/kj",
			"https://example.com/" + strings.Repeat("a", 2048),
		}
		for _, bad := range badURLs {
			rec := doJSON(http.MethodPost, "/api/v1/events", map[string]any{
				"name":        "Bad Tip Show",
				"songbook_id": sb.ID,
				"tip_url":     bad,
			})
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("create event with tip_url=%q status = %d, body = %s; want 400", bad, rec.Code, rec.Body.String())
			}
		}

		createRec := doJSON(http.MethodPost, "/api/v1/events", map[string]any{
			"name":        "Good Tip Show",
			"songbook_id": sb.ID,
			"tip_url":     "https://venmo.com/u/kj",
		})
		if createRec.Code != http.StatusCreated {
			t.Fatalf("create event with valid tip_url status = %d, body = %s; want 201", createRec.Code, createRec.Body.String())
		}
		var ev models.Event
		if err := json.Unmarshal(createRec.Body.Bytes(), &ev); err != nil {
			t.Fatalf("decode created event: %v", err)
		}

		for _, bad := range badURLs {
			rec := doJSON(http.MethodPatch, "/api/v1/events/"+ev.ID, map[string]any{
				"tip_url": bad,
			})
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("patch event with tip_url=%q status = %d, body = %s; want 400", bad, rec.Code, rec.Body.String())
			}
		}

		clearRec := doJSON(http.MethodPatch, "/api/v1/events/"+ev.ID, map[string]any{
			"tip_url": "",
		})
		if clearRec.Code != http.StatusOK {
			t.Fatalf("clear tip_url status = %d, body = %s; want 200", clearRec.Code, clearRec.Body.String())
		}
		var clearedEv models.Event
		if err := json.Unmarshal(clearRec.Body.Bytes(), &clearedEv); err != nil {
			t.Fatalf("decode cleared event: %v", err)
		}
		if clearedEv.TipURL != "" {
			t.Fatalf("cleared tip_url = %q; want empty", clearedEv.TipURL)
		}
	})

	// L1: AvatarURL requires https (or empty) on PATCH /auth/me.
	t.Run("L1 avatar_url requires https", func(t *testing.T) {
		badURLs := []string{
			"http://example.com/a.png",
			"javascript:alert(1)",
			"data:image/svg+xml,<svg/>",
			"https://user:pass@example.com/a.png",
			"https://",
			"https://example.com/" + strings.Repeat("a", 2048),
		}
		for _, bad := range badURLs {
			rec := doJSON(http.MethodPatch, "/api/v1/auth/me", map[string]any{
				"avatar_url": bad,
			})
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("patch avatar_url=%q status = %d, body = %s; want 400", bad, rec.Code, rec.Body.String())
			}
		}

		okRec := doJSON(http.MethodPatch, "/api/v1/auth/me", map[string]any{
			"avatar_url": "https://cdn.example.com/avatar.png",
		})
		if okRec.Code != http.StatusOK {
			t.Fatalf("valid avatar_url status = %d, body = %s; want 200", okRec.Code, okRec.Body.String())
		}
		clearRec := doJSON(http.MethodPatch, "/api/v1/auth/me", map[string]any{
			"avatar_url": "",
		})
		if clearRec.Code != http.StatusOK {
			t.Fatalf("clear avatar_url status = %d, body = %s; want 200", clearRec.Code, clearRec.Body.String())
		}
		var clearedUser models.User
		if err := json.Unmarshal(clearRec.Body.Bytes(), &clearedUser); err != nil {
			t.Fatalf("decode cleared user: %v", err)
		}
		if clearedUser.AvatarURL != "" {
			t.Fatalf("cleared avatar_url = %q; want empty", clearedUser.AvatarURL)
		}
	})

	// L1: Unknown developer key scopes return 400 and default scope mode is enforce.
	t.Run("L1 developer key rejects unknown scopes and enforces by default", func(t *testing.T) {
		for _, badScopes := range [][]string{
			{"admin:all"},
			{handlers.DeveloperScopeEventsRead, "event:write"},
		} {
			rec := doJSON(http.MethodPost, "/api/v1/api-keys", map[string]any{
				"name":   "Bad Scope Key",
				"scopes": badScopes,
			})
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("create key with scopes=%v status = %d, body = %s; want 400", badScopes, rec.Code, rec.Body.String())
			}
		}

		// Router above omitted DeveloperKeyScopeMode; verify it defaults to enforce.
		narrowRec := doJSON(http.MethodPost, "/api/v1/api-keys", map[string]any{
			"name":   "Requests Read Only",
			"scopes": []string{handlers.DeveloperScopeRequestsRead},
		})
		if narrowRec.Code != http.StatusCreated {
			t.Fatalf("create valid narrow key status = %d, body = %s; want 201", narrowRec.Code, narrowRec.Body.String())
		}
		var created models.KeyResponse
		if err := json.Unmarshal(narrowRec.Body.Bytes(), &created); err != nil {
			t.Fatalf("decode created key: %v", err)
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/events", nil)
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", created.RawKey))
		deniedRec := httptest.NewRecorder()
		router.ServeHTTP(deniedRec, req)
		if deniedRec.Code != http.StatusForbidden {
			t.Fatalf("default scope mode on insufficient scope = %d, body = %s; want 403", deniedRec.Code, deniedRec.Body.String())
		}
	})
}
