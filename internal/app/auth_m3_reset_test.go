package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"micup.live/server/internal/auth"
	"micup.live/server/internal/config"
	"micup.live/server/internal/handlers"
	"micup.live/server/internal/models"
)

func TestRouterPasswordResetRevokesCredentials_M3_Postgres(t *testing.T) {
	ctx, pgStore := openIsolatedContractPostgresStore(t)
	const secret = "test-m3-reset-secret-with-at-least-32-bytes"

	router, err := NewRouter(config.Config{
		Environment:           config.Development,
		AuthSecret:            secret,
		DeveloperKeyScopeMode: handlers.DeveloperKeyScopeEnforce,
	}, Dependencies{
		Auth:          pgStore,
		DeveloperKeys: pgStore,
		Events:        pgStore,
		Songbooks:     pgStore,
		Requests:      pgStore,
		Passkeys:      pgStore,
	})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}

	resetSvc := auth.NewService(pgStore, secret)

	postReset := func(payload map[string]any) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal reset payload: %v", err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/reset-password", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// Case 1: Unverified account (pre-account hijacking) — reset proves email ownership,
	// sets email_verified=true, and unconditionally wipes foreign passkeys, WebAuthn
	// sessions, and developer PATs even when revoke flags are omitted.
	t.Run("unverified account reset wipes foreign passkeys and PATs", func(t *testing.T) {
		victim := &models.User{
			ID:            "usr_m3_unverified",
			Email:         "victim@micup.live",
			DisplayName:   "Victim",
			IsHost:        true,
			EmailVerified: false,
			AuthEpoch:     "epoch_unverified_1",
		}
		if err := pgStore.CreateUser(ctx, victim); err != nil {
			t.Fatalf("create victim: %v", err)
		}
		if err := pgStore.SavePasskeyCredential(ctx, &models.PasskeyCredential{
			ID:           "cred_foreign_attacker",
			UserID:       victim.ID,
			PublicKey:    []byte("attacker-pub-key"),
			FriendlyName: "Attacker Key",
			CreatedAt:    time.Now().UTC(),
		}); err != nil {
			t.Fatalf("save foreign passkey: %v", err)
		}
		if err := pgStore.SaveWebAuthnSession(ctx, &models.WebAuthnSession{
			SessionID:   "wa_sess_attacker",
			UserID:      victim.ID,
			Challenge:   "chal",
			SessionData: []byte(`{}`),
			ExpiresAt:   time.Now().UTC().Add(10 * time.Minute),
		}); err != nil {
			t.Fatalf("save webauthn session: %v", err)
		}
		attackerPAT := "mk_live_attacker000000000000000000000000000000000000000000000000"
		if err := pgStore.CreateDeveloperKey(ctx, attackerPAT, &models.DeveloperKey{
			OwnerID:      victim.ID,
			Name:         "Attacker PAT",
			KeyPrefix:    attackerPAT[:12],
			Scopes:       []string{handlers.DeveloperScopeEventsRead},
			ScopeVersion: 1,
		}); err != nil {
			t.Fatalf("create attacker PAT: %v", err)
		}

		token, err := resetSvc.IssueResetToken(victim)
		if err != nil {
			t.Fatalf("issue reset token: %v", err)
		}

		rec := postReset(map[string]any{
			"token":    token,
			"password": "real-owner-new-password",
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("unverified reset status = %d, body = %s; want 200", rec.Code, rec.Body.String())
		}

		loaded, err := pgStore.GetUser(ctx, victim.ID)
		if err != nil {
			t.Fatalf("reload victim: %v", err)
		}
		if !loaded.EmailVerified {
			t.Fatalf("expected email_verified=true after reset")
		}
		if loaded.AuthEpoch == victim.AuthEpoch {
			t.Fatalf("expected auth_epoch rotated after reset")
		}

		creds, err := pgStore.ListPasskeyCredentialsForUser(ctx, victim.ID)
		if err != nil {
			t.Fatalf("list passkeys: %v", err)
		}
		if len(creds) != 0 {
			t.Fatalf("expected foreign passkeys wiped, got %d", len(creds))
		}
		if _, err := pgStore.ConsumeWebAuthnSession(ctx, "wa_sess_attacker"); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected attacker webauthn session deleted, got err=%v", err)
		}

		patReq := httptest.NewRequest(http.MethodGet, "/api/v1/events", nil)
		patReq.Header.Set("Authorization", "Bearer "+attackerPAT)
		patRec := httptest.NewRecorder()
		router.ServeHTTP(patRec, patReq)
		if patRec.Code != http.StatusForbidden {
			t.Fatalf("attacker PAT after unverified reset = %d; want 403", patRec.Code)
		}
	})

	// Case 2: Verified account — preserves passkeys and PATs by default, and revokes
	// them atomically when revoke_passkeys / revoke_api_keys are requested.
	t.Run("verified account preserves by default and revokes when requested", func(t *testing.T) {
		host := &models.User{
			ID:            "usr_m3_verified",
			Email:         "verified-host@micup.live",
			DisplayName:   "Verified Host",
			IsHost:        true,
			EmailVerified: true,
			AuthEpoch:     "epoch_verified_1",
		}
		if err := pgStore.CreateUser(ctx, host); err != nil {
			t.Fatalf("create verified host: %v", err)
		}
		if err := pgStore.SavePasskeyCredential(ctx, &models.PasskeyCredential{
			ID:           "cred_host_own",
			UserID:       host.ID,
			PublicKey:    []byte("host-pub-key"),
			FriendlyName: "Host Laptop",
			CreatedAt:    time.Now().UTC(),
		}); err != nil {
			t.Fatalf("save host passkey: %v", err)
		}
		hostPAT := "mk_live_hostown0000000000000000000000000000000000000000000000000"
		if err := pgStore.CreateDeveloperKey(ctx, hostPAT, &models.DeveloperKey{
			OwnerID:      host.ID,
			Name:         "Host PAT",
			KeyPrefix:    hostPAT[:12],
			Scopes:       []string{handlers.DeveloperScopeEventsRead},
			ScopeVersion: 1,
		}); err != nil {
			t.Fatalf("create host PAT: %v", err)
		}

		// Reset 1: default flags (false) preserve passkey and PAT.
		tok1, err := resetSvc.IssueResetToken(host)
		if err != nil {
			t.Fatalf("issue reset token 1: %v", err)
		}
		if rec := postReset(map[string]any{
			"token":    tok1,
			"password": "verified-new-password-1",
		}); rec.Code != http.StatusOK {
			t.Fatalf("verified reset 1 status = %d, body = %s; want 200", rec.Code, rec.Body.String())
		}
		creds, err := pgStore.ListPasskeyCredentialsForUser(ctx, host.ID)
		if err != nil || len(creds) != 1 {
			t.Fatalf("expected passkey preserved on default verified reset, got len=%d err=%v", len(creds), err)
		}
		patReq1 := httptest.NewRequest(http.MethodGet, "/api/v1/events", nil)
		patReq1.Header.Set("Authorization", "Bearer "+hostPAT)
		patRec1 := httptest.NewRecorder()
		router.ServeHTTP(patRec1, patReq1)
		if patRec1.Code != http.StatusOK {
			t.Fatalf("expected PAT preserved on default verified reset, got %d", patRec1.Code)
		}

		// Reset 2: explicit revoke_passkeys + revoke_api_keys revokes both.
		reloaded, err := pgStore.GetUser(ctx, host.ID)
		if err != nil {
			t.Fatalf("reload host: %v", err)
		}
		tok2, err := resetSvc.IssueResetToken(reloaded)
		if err != nil {
			t.Fatalf("issue reset token 2: %v", err)
		}
		if rec := postReset(map[string]any{
			"token":           tok2,
			"password":        "verified-new-password-2",
			"revoke_passkeys": true,
			"revoke_api_keys": true,
		}); rec.Code != http.StatusOK {
			t.Fatalf("verified reset 2 status = %d, body = %s; want 200", rec.Code, rec.Body.String())
		}
		creds2, err := pgStore.ListPasskeyCredentialsForUser(ctx, host.ID)
		if err != nil || len(creds2) != 0 {
			t.Fatalf("expected passkeys wiped on opt-in reset, got len=%d err=%v", len(creds2), err)
		}
		patReq2 := httptest.NewRequest(http.MethodGet, "/api/v1/events", nil)
		patReq2.Header.Set("Authorization", "Bearer "+hostPAT)
		patRec2 := httptest.NewRecorder()
		router.ServeHTTP(patRec2, patReq2)
		if patRec2.Code != http.StatusForbidden {
			t.Fatalf("expected PAT revoked on opt-in reset, got %d; want 403", patRec2.Code)
		}
	})
}
