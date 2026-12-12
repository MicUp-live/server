package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"micup.live/server/internal/config"
	"micup.live/server/internal/email"
	"micup.live/server/internal/handlers"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
	pgstore "micup.live/server/internal/store/postgres"
)

type capturingEmailSender struct {
	mu           sync.Mutex
	lastVerify   string
	lastReset    string
	verifyTokens []string
	resetTokens  []string
}

func (s *capturingEmailSender) SendVerificationEmail(_ context.Context, _, _, verifyURL string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastVerify = verifyURL
	if u, err := url.Parse(verifyURL); err == nil {
		if tok := u.Query().Get("token"); tok != "" {
			s.verifyTokens = append(s.verifyTokens, tok)
		}
	}
	return nil
}

func (s *capturingEmailSender) SendPasswordResetEmail(_ context.Context, _, _, resetURL string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastReset = resetURL
	if u, err := url.Parse(resetURL); err == nil {
		if tok := u.Query().Get("token"); tok != "" {
			s.resetTokens = append(s.resetTokens, tok)
		}
	}
	return nil
}

func (s *capturingEmailSender) SendSongbookInvitationEmail(_ context.Context, _ email.SongbookInvitationEmail) error {
	return nil
}

type authFaultStore struct {
	*pgstore.Store
	resetErr error
}

func (s *authFaultStore) ResetPassword(ctx context.Context, reset store.PasswordResetCommit) error {
	if s.resetErr != nil {
		return s.resetErr
	}
	return s.Store.ResetPassword(ctx, reset)
}

type extractedAuthTokens struct {
	AccessToken  string
	RefreshToken string
	User         models.User
}

func extractAuthTokens(t *testing.T, rec *httptest.ResponseRecorder) extractedAuthTokens {
	t.Helper()
	var body struct {
		AccessToken string      `json:"access_token"`
		User        models.User `json:"user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode token response: %v (%s)", err, rec.Body.String())
	}
	if body.AccessToken == "" {
		t.Fatalf("expected non-empty access_token: %s", rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "micup_refresh" && c.Value != "" {
			return extractedAuthTokens{
				AccessToken:  body.AccessToken,
				RefreshToken: c.Value,
				User:         body.User,
			}
		}
	}
	t.Fatalf("expected HttpOnly micup_refresh cookie")
	return extractedAuthTokens{}
}

func refreshWithCookie(router http.Handler, refreshToken string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	req.AddCookie(&http.Cookie{Name: "micup_refresh", Value: refreshToken})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestRouterAuthSessionsProfileAndPasswords_Postgres(t *testing.T) {
	ctx, pgStore := openIsolatedContractPostgresStore(t)
	const secret = "test-signing-secret-with-at-least-32-bytes"
	sender := &capturingEmailSender{}

	router, err := NewRouter(config.Config{
		Environment:           config.Development,
		AuthSecret:            secret,
		PublicBaseURL:         "http://localhost:3000",
		AuthRateLimit:         100,
		PublicRequestLimit:    100,
		DeveloperKeyScopeMode: handlers.DeveloperKeyScopeEnforce,
	}, Dependencies{
		Auth:          pgStore,
		Passkeys:      pgStore,
		DeveloperKeys: pgStore,
		Events:        pgStore,
		Songbooks:     pgStore,
		Requests:      pgStore,
		EmailSender:   sender,
	})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}

	// 1. Unauthenticated /auth/me -> 401; bad login -> 401; register normalizes email & returns profile.
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet, Path: "/api/v1/auth/me",
	}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth GET /auth/me = %d; want 401", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/login",
		Body: json.RawMessage(`{"email":"missing@example.com","password":"secure-pass"}`),
	}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing login = %d; want 401", rec.Code)
	}

	regRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/register",
		Body: json.RawMessage(`{"email":"Host@Example.com","password":"secure-password","display_name":"Host"}`),
	})
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register = %d: %s", regRec.Code, regRec.Body.String())
	}
	tokens := extractAuthTokens(t, regRec)

	meRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet, Path: "/api/v1/auth/me",
		Headers: map[string]string{"Authorization": "Bearer " + tokens.AccessToken},
	})
	if meRec.Code != http.StatusOK {
		t.Fatalf("GET /auth/me = %d: %s", meRec.Code, meRec.Body.String())
	}
	var meUser models.User
	if err := json.Unmarshal(meRec.Body.Bytes(), &meUser); err != nil {
		t.Fatalf("decode me: %v", err)
	}
	if meUser.Email != "host@example.com" || meUser.DisplayName != "Host" || !meUser.IsHost {
		t.Fatalf("unexpected profile: %+v", meUser)
	}

	// 2. Refresh rotation, reuse rejection, and concurrent single-use race in PostgreSQL 16.
	refreshedRec := refreshWithCookie(router, tokens.RefreshToken)
	if refreshedRec.Code != http.StatusOK {
		t.Fatalf("refresh = %d: %s", refreshedRec.Code, refreshedRec.Body.String())
	}
	rotated := extractAuthTokens(t, refreshedRec)
	if rotated.RefreshToken == tokens.RefreshToken {
		t.Fatalf("refresh token was not rotated")
	}
	if reused := refreshWithCookie(router, tokens.RefreshToken); reused.Code != http.StatusUnauthorized {
		t.Fatalf("reused refresh = %d; want 401", reused.Code)
	}

	start := make(chan struct{})
	statuses := make(chan int, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			statuses <- refreshWithCookie(router, rotated.RefreshToken).Code
		}()
	}
	close(start)
	wg.Wait()
	close(statuses)
	okCount, unauthCount := 0, 0
	for code := range statuses {
		switch code {
		case http.StatusOK:
			okCount++
		case http.StatusUnauthorized:
			unauthCount++
		}
	}
	if okCount != 1 || unauthCount != 1 {
		t.Fatalf("concurrent refresh race: ok=%d unauth=%d; want 1 each", okCount, unauthCount)
	}

	// 3. Logout revokes active refresh sessions.
	loginRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/login",
		Body: json.RawMessage(`{"email":"host@example.com","password":"secure-password"}`),
	})
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login = %d: %s", loginRec.Code, loginRec.Body.String())
	}
	loggedIn := extractAuthTokens(t, loginRec)
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/logout",
		Headers: map[string]string{"Authorization": "Bearer " + loggedIn.AccessToken},
	}); rec.Code != http.StatusNoContent {
		t.Fatalf("logout = %d; want 204", rec.Code)
	}
	if rec := refreshWithCookie(router, loggedIn.RefreshToken); rec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh after logout = %d; want 401", rec.Code)
	}

	// 4. Profile update: display_name, is_host toggling (enforced on host routes), email conflict/update, password update, and >72-byte rejection.
	login2 := extractAuthTokens(t, executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/login",
		Body: json.RawMessage(`{"email":"host@example.com","password":"secure-password"}`),
	}))
	authHeader := map[string]string{"Authorization": "Bearer " + login2.AccessToken}

	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/auth/me", Headers: authHeader,
		Body: json.RawMessage(`{"display_name":"Rockstar Host","is_host":false}`),
	}); rec.Code != http.StatusOK {
		t.Fatalf("toggle is_host=false = %d: %s", rec.Code, rec.Body.String())
	} else {
		var u models.User
		if err := json.Unmarshal(rec.Body.Bytes(), &u); err != nil || u.IsHost || u.DisplayName != "Rockstar Host" {
			t.Fatalf("unexpected singer toggle user: %+v err=%v", u, err)
		}
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet, Path: "/api/v1/events", Headers: authHeader,
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("non-host on host route = %d; want 403", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/auth/me", Headers: authHeader,
		Body: json.RawMessage(`{"is_host":true}`),
	}); rec.Code != http.StatusOK {
		t.Fatalf("toggle is_host=true = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet, Path: "/api/v1/events", Headers: authHeader,
	}); rec.Code != http.StatusOK {
		t.Fatalf("host on host route = %d; want 200", rec.Code)
	}

	// Second user for email conflict test.
	reg2 := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/register",
		Body: json.RawMessage(`{"email":"user2@example.com","password":"secure-password-2"}`),
	})
	if reg2.Code != http.StatusCreated {
		t.Fatalf("register user2 = %d: %s", reg2.Code, reg2.Body.String())
	}
	// M3: email and password changes require re-authentication.
	for _, body := range []string{`{"email":"host.new@example.com"}`, `{"password":"brand-new-secure-password"}`,
		`{"email":"host.new@example.com","current_password":"wrong-password"}`} {
		if rec := executeContractRequest(t, router, contractRequestSpec{
			Method: http.MethodPatch, Path: "/api/v1/auth/me", Headers: authHeader, Body: json.RawMessage(body),
		}); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "reauth_required") {
			t.Fatalf("credential PATCH without valid proof %s = %d: %s", body, rec.Code, rec.Body.String())
		}
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/auth/me", Headers: authHeader,
		Body: json.RawMessage(`{"email":"user2@example.com","current_password":"secure-password"}`),
	}); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate email PATCH = %d; want 409", rec.Code)
	}

	// A second device's session must not survive the change; the caller's must.
	otherDevice := extractAuthTokens(t, executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/login",
		Body: json.RawMessage(`{"email":"host@example.com","password":"secure-password"}`),
	}))
	emailUpdate := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/auth/me", Headers: authHeader,
		Body: json.RawMessage(`{"email":"host.new@example.com","current_password":"secure-password"}`),
	})
	if emailUpdate.Code != http.StatusOK {
		t.Fatalf("valid email PATCH = %d: %s", emailUpdate.Code, emailUpdate.Body.String())
	}
	var emailSession struct {
		AccessToken string      `json:"access_token"`
		User        models.User `json:"user"`
	}
	if err := json.Unmarshal(emailUpdate.Body.Bytes(), &emailSession); err != nil || emailSession.AccessToken == "" {
		t.Fatalf("decode email change session: %v (%s)", err, emailUpdate.Body.String())
	}
	if emailSession.User.Email != "host.new@example.com" || emailSession.User.EmailVerified {
		t.Fatalf("unexpected email update result: %+v", emailSession.User)
	}
	callerRefresh := extractAuthTokens(t, emailUpdate).RefreshToken
	for name, headers := range map[string]map[string]string{
		"caller pre-change token": authHeader,
		"other device token":      {"Authorization": "Bearer " + otherDevice.AccessToken},
	} {
		if rec := executeContractRequest(t, router, contractRequestSpec{Method: http.MethodGet, Path: "/api/v1/auth/me", Headers: headers}); rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s after email change = %d; want 401", name, rec.Code)
		}
	}
	if rec := refreshWithCookie(router, otherDevice.RefreshToken); rec.Code != http.StatusUnauthorized {
		t.Fatalf("other device refresh after email change = %d; want 401", rec.Code)
	}
	if rec := refreshWithCookie(router, login2.RefreshToken); rec.Code != http.StatusUnauthorized {
		t.Fatalf("caller's pre-change refresh after email change = %d; want 401", rec.Code)
	}
	authHeader = map[string]string{"Authorization": "Bearer " + emailSession.AccessToken}
	if rec := executeContractRequest(t, router, contractRequestSpec{Method: http.MethodGet, Path: "/api/v1/auth/me", Headers: authHeader}); rec.Code != http.StatusOK {
		t.Fatalf("re-issued caller token = %d; want 200", rec.Code)
	}
	if rec := refreshWithCookie(router, callerRefresh); rec.Code != http.StatusOK {
		t.Fatalf("re-issued caller refresh cookie = %d; want 200", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/login",
		Body: json.RawMessage(`{"email":"host@example.com","password":"secure-password"}`),
	}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("old email login = %d; want 401", rec.Code)
	}

	// Short & overlong passwords rejected; valid password update succeeds on login.
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/auth/me", Headers: authHeader,
		Body: json.RawMessage(`{"password":"short","current_password":"secure-password"}`),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("short password PATCH = %d; want 400", rec.Code)
	}
	overlong := strings.Repeat("p", 73)
	for _, tc := range []struct {
		name, method, path, body string
		headers                  map[string]string
	}{
		{"register", http.MethodPost, "/api/v1/auth/register", `{"email":"long@example.com","password":"` + overlong + `"}`, nil},
		{"update_me", http.MethodPatch, "/api/v1/auth/me", `{"current_password":"secure-password","password":"` + overlong + `"}`, authHeader},
		{"reset_password", http.MethodPost, "/api/v1/auth/reset-password", `{"token":"dummy","password":"` + overlong + `"}`, nil},
	} {
		if rec := executeContractRequest(t, router, contractRequestSpec{
			Method: tc.method, Path: tc.path, Headers: tc.headers, Body: json.RawMessage(tc.body),
		}); rec.Code != http.StatusBadRequest {
			t.Fatalf("overlong password %s = %d; want 400", tc.name, rec.Code)
		}
	}

	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPatch, Path: "/api/v1/auth/me", Headers: authHeader,
		Body: json.RawMessage(`{"password":"brand-new-secure-password","current_password":"secure-password"}`),
	}); rec.Code != http.StatusOK {
		t.Fatalf("valid password PATCH = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/login",
		Body: json.RawMessage(`{"email":"host.new@example.com","password":"brand-new-secure-password"}`),
	}); rec.Code != http.StatusOK {
		t.Fatalf("login with updated password = %d: %s", rec.Code, rec.Body.String())
	}

	// Verify user persisted in Postgres.
	if stored, err := pgStore.GetUser(ctx, meUser.ID); err != nil || stored.Email != "host.new@example.com" {
		t.Fatalf("expected persisted updated user in Postgres, got %+v err=%v", stored, err)
	}
}

func TestRouterAuthVerificationPasswordResetAndPasskeys_Postgres(t *testing.T) {
	ctx, pgStore := openIsolatedContractPostgresStore(t)
	const secret = "test-signing-secret-with-at-least-32-bytes"
	sender := &capturingEmailSender{}
	fault := &authFaultStore{Store: pgStore}

	router, err := NewRouter(config.Config{
		Environment:           config.Development,
		AuthSecret:            secret,
		PublicBaseURL:         "http://localhost:3000",
		AuthRateLimit:         100,
		PublicRequestLimit:    100,
		DeveloperKeyScopeMode: handlers.DeveloperKeyScopeEnforce,
	}, Dependencies{
		Auth:          fault,
		Passkeys:      fault,
		DeveloperKeys: fault,
		Events:        fault,
		Songbooks:     fault,
		Requests:      fault,
		EmailSender:   sender,
	})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}

	// 1. Register user and exercise email verification flow.
	regRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/register",
		Body: json.RawMessage(`{"email":"verify@example.com","password":"oldpassword123","display_name":"Verify Host","is_host":true}`),
	})
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register = %d: %s", regRec.Code, regRec.Body.String())
	}
	tokens := extractAuthTokens(t, regRec)
	if tokens.User.EmailVerified {
		t.Fatalf("new user email_verified = true; want false")
	}

	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/verify-email/request",
		Headers: map[string]string{"Authorization": "Bearer " + tokens.AccessToken},
	}); rec.Code != http.StatusOK {
		t.Fatalf("verify-email/request = %d: %s", rec.Code, rec.Body.String())
	}
	if len(sender.verifyTokens) == 0 {
		t.Fatalf("expected captured verification token")
	}
	verifyToken := sender.verifyTokens[len(sender.verifyTokens)-1]

	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/verify-email/confirm",
		Body: json.RawMessage(`{"token":"invalid.token.here"}`),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid verify token = %d; want 400", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/verify-email/confirm",
		Body: json.RawMessage(`{"token":"` + verifyToken + `"}`),
	}); rec.Code != http.StatusOK {
		t.Fatalf("valid verify confirm = %d: %s", rec.Code, rec.Body.String())
	}
	meAfterVerify := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet, Path: "/api/v1/auth/me",
		Headers: map[string]string{"Authorization": "Bearer " + tokens.AccessToken},
	})
	var verifiedUser models.User
	if err := json.Unmarshal(meAfterVerify.Body.Bytes(), &verifiedUser); err != nil || !verifiedUser.EmailVerified {
		t.Fatalf("expected email_verified=true, got %+v err=%v", verifiedUser, err)
	}
	againRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/verify-email/request",
		Headers: map[string]string{"Authorization": "Bearer " + tokens.AccessToken},
	})
	if againRec.Code != http.StatusOK || !strings.Contains(againRec.Body.String(), "already verified") {
		t.Fatalf("repeat verify request = %d %s", againRec.Code, againRec.Body.String())
	}

	// 2. Password reset flow: fault-injected commit failure (500), invalid/short (400), valid commit (200), replay (400), and epoch revocation across RequireAuth, OptionalAuth, passkeys, & refresh.
	sb := &models.Songbook{ID: "sb_auth_reset", PublicID: "pub_auth_reset", OwnerID: tokens.User.ID, Name: "Reset Book", IsPublic: true}
	if err := pgStore.CreateSongbook(ctx, sb); err != nil {
		t.Fatalf("create songbook: %v", err)
	}
	now := time.Now().UTC()
	ev := &models.Event{ID: "evt_auth_reset", OwnerID: tokens.User.ID, SongbookID: sb.ID, Name: "Reset Show", Status: models.EventStatusActive, QueueVersion: 1, CreatedAt: now, UpdatedAt: now}
	if err := pgStore.CreateEvent(ctx, ev); err != nil {
		t.Fatalf("create event: %v", err)
	}
	req := &models.SongRequest{ID: "req_auth_reset", EventID: ev.ID, SingerName: "Singer", SongTitle: "Song", Status: models.StatusPending}
	if err := pgStore.CreateRequest(ctx, req); err != nil {
		t.Fatalf("create request: %v", err)
	}
	legacyToken := makeHostSessionToken(tokens.User.ID, "", []byte(secret))

	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/forgot-password",
		Body: json.RawMessage(`{"email":"verify@example.com"}`),
	}); rec.Code != http.StatusOK {
		t.Fatalf("forgot-password = %d: %s", rec.Code, rec.Body.String())
	}
	if len(sender.resetTokens) == 0 {
		t.Fatalf("expected captured password reset token")
	}
	resetToken := sender.resetTokens[len(sender.resetTokens)-1]

	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/reset-password",
		Body: json.RawMessage(`{"token":"invalid.token","password":"newpassword456"}`),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad reset token = %d; want 400", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/reset-password",
		Body: json.RawMessage(`{"token":"` + resetToken + `","password":"short"}`),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("short reset password = %d; want 400", rec.Code)
	}

	// Commit-boundary storage failure -> 500 without consuming reset token.
	fault.resetErr = errors.New("postgres reset commit failure")
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/reset-password",
		Body: json.RawMessage(`{"token":"` + resetToken + `","password":"newpassword456"}`),
	}); rec.Code != http.StatusInternalServerError {
		t.Fatalf("reset commit failure = %d; want 500", rec.Code)
	}
	fault.resetErr = nil

	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/reset-password",
		Body: json.RawMessage(`{"token":"` + resetToken + `","password":"newpassword456"}`),
	}); rec.Code != http.StatusOK {
		t.Fatalf("valid password reset = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/reset-password",
		Body: json.RawMessage(`{"token":"` + resetToken + `","password":"anotherpassword789"}`),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("reset token replay = %d; want 400", rec.Code)
	}

	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/login",
		Body: json.RawMessage(`{"email":"verify@example.com","password":"oldpassword123"}`),
	}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("old password login = %d; want 401", rec.Code)
	}
	newLoginRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/login",
		Body: json.RawMessage(`{"email":"verify@example.com","password":"newpassword456"}`),
	})
	if newLoginRec.Code != http.StatusOK {
		t.Fatalf("new password login = %d: %s", newLoginRec.Code, newLoginRec.Body.String())
	}
	freshTokens := extractAuthTokens(t, newLoginRec)

	// Revoked tokens (pre-reset epoch and legacy empty epoch) fail on RequireAuth, OptionalAuth, passkeys, and refresh.
	for _, oldTok := range []string{tokens.AccessToken, legacyToken} {
		if rec := executeContractRequest(t, router, contractRequestSpec{
			Method: http.MethodGet, Path: "/api/v1/auth/me",
			Headers: map[string]string{"Authorization": "Bearer " + oldTok},
		}); rec.Code != http.StatusUnauthorized {
			t.Fatalf("old token on /auth/me = %d; want 401", rec.Code)
		}
		if rec := executeContractRequest(t, router, contractRequestSpec{
			Method: http.MethodGet, Path: "/api/v1/auth/passkeys",
			Headers: map[string]string{"Authorization": "Bearer " + oldTok},
		}); rec.Code != http.StatusUnauthorized {
			t.Fatalf("old token on /auth/passkeys = %d; want 401", rec.Code)
		}
		if rec := executeContractRequest(t, router, contractRequestSpec{
			Method: http.MethodGet, Path: "/api/v1/events/" + ev.ID + "/requests/" + req.ID,
			Headers: map[string]string{"Authorization": "Bearer " + oldTok},
		}); rec.Code != http.StatusForbidden {
			t.Fatalf("old token on OptionalAuth GetRequest = %d; want 403", rec.Code)
		}
		if rec := executeContractRequest(t, router, contractRequestSpec{
			Method:  http.MethodPost,
			Path:    "/api/v1/auth/passkey/register-options",
			Headers: map[string]string{"Authorization": "Bearer " + oldTok},
			Body:    json.RawMessage(`{}`),
		}); rec.Code != http.StatusBadRequest {
			t.Fatalf("old token on PasskeyHandler.resolveUser register-options = %d; want 400", rec.Code)
		}
	}
	if rec := refreshWithCookie(router, tokens.RefreshToken); rec.Code != http.StatusUnauthorized {
		t.Fatalf("old refresh cookie after reset = %d; want 401", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet, Path: "/api/v1/events/" + ev.ID + "/requests/" + req.ID,
		Headers: map[string]string{"Authorization": "Bearer " + freshTokens.AccessToken},
	}); rec.Code != http.StatusOK {
		t.Fatalf("fresh token on OptionalAuth GetRequest = %d; want 200", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodPost,
		Path:    "/api/v1/auth/passkey/register-options",
		Headers: map[string]string{"Authorization": "Bearer " + freshTokens.AccessToken},
		Body:    json.RawMessage(`{}`),
	}); rec.Code != http.StatusOK {
		t.Fatalf("fresh token on PasskeyHandler.resolveUser register-options = %d; want 200: %s", rec.Code, rec.Body.String())
	}

	// 3. Passkey register-options, login-options, invalid register-verify, and list/delete in PostgreSQL.
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/passkey/register-options",
		Body: json.RawMessage(`{"display_name":"Dup","email":"verify@example.com"}`),
	}); rec.Code != http.StatusConflict {
		t.Fatalf("existing email passkey register-options = %d; want 409", rec.Code)
	}

	regOptRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/passkey/register-options",
		Body: json.RawMessage(`{"display_name":"Taylor","email":"taylor@example.com"}`),
	})
	if regOptRec.Code != http.StatusOK {
		t.Fatalf("passkey register-options = %d: %s", regOptRec.Code, regOptRec.Body.String())
	}
	var optResp struct {
		SessionID string                 `json:"session_id"`
		Options   map[string]interface{} `json:"options"`
	}
	if err := json.Unmarshal(regOptRec.Body.Bytes(), &optResp); err != nil {
		t.Fatalf("decode register-options: %v", err)
	}
	pkMap, ok := optResp.Options["publicKey"].(map[string]interface{})
	if optResp.SessionID == "" || !ok || pkMap["challenge"] == "" {
		t.Fatalf("unexpected register-options payload: %+v", optResp)
	}
	if _, err := pgStore.GetUserByEmail(ctx, "taylor@example.com"); err == nil {
		t.Fatalf("user should not exist in Postgres after register-options")
	}
	// Retry register-options for unclaimed email succeeds.
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/passkey/register-options",
		Body: json.RawMessage(`{"display_name":"Taylor","email":"taylor@example.com"}`),
	}); rec.Code != http.StatusOK {
		t.Fatalf("retry register-options = %d: %s", rec.Code, rec.Body.String())
	}
	// The ceremony ID travels only in X-Session-ID; the retired query form is ignored.
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/passkey/register-verify?session_id=" + optResp.SessionID,
		Body: json.RawMessage(`{"id":"invalid"}`),
	}); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "X-Session-ID header required") {
		t.Fatalf("query-string register-verify = %d: %s", rec.Code, rec.Body.String())
	}
	// Invalid register-verify (real session in X-Session-ID) fails the ceremony with a generic 400 and creates no user.
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/passkey/register-verify",
		Headers: map[string]string{"X-Session-ID": optResp.SessionID},
		Body:    json.RawMessage(`{"id":"invalid"}`),
	}); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Passkey registration could not be completed") {
		t.Fatalf("invalid register-verify = %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := pgStore.GetUserByEmail(ctx, "taylor@example.com"); err == nil {
		t.Fatalf("user should not exist in Postgres after failed register-verify")
	}

	loginOptRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/passkey/login-options",
		Body: json.RawMessage(`{}`),
	})
	if loginOptRec.Code != http.StatusOK {
		t.Fatalf("passkey login-options = %d: %s", loginOptRec.Code, loginOptRec.Body.String())
	}
	var loginOptResp struct {
		SessionID string                 `json:"session_id"`
		Options   map[string]interface{} `json:"options"`
	}
	if err := json.Unmarshal(loginOptRec.Body.Bytes(), &loginOptResp); err != nil {
		t.Fatalf("decode login-options: %v", err)
	}
	loginPK, ok := loginOptResp.Options["publicKey"].(map[string]interface{})
	if loginOptResp.SessionID == "" || !ok || loginPK["challenge"] == "" {
		t.Fatalf("unexpected login-options payload: %+v", loginOptResp)
	}

	// List & delete passkey credentials.
	if err := pgStore.SavePasskeyCredential(ctx, &models.PasskeyCredential{
		ID:           "cred-pg-1",
		UserID:       tokens.User.ID,
		PublicKey:    []byte("pub"),
		FriendlyName: "MacBook Touch ID",
		CreatedAt:    now,
	}); err != nil {
		t.Fatalf("seed passkey: %v", err)
	}
	freshAuth := map[string]string{"Authorization": "Bearer " + freshTokens.AccessToken}
	listPKRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet, Path: "/api/v1/auth/passkeys", Headers: freshAuth,
	})
	if listPKRec.Code != http.StatusOK {
		t.Fatalf("list passkeys = %d: %s", listPKRec.Code, listPKRec.Body.String())
	}
	var listPKBody struct {
		Passkeys []struct {
			ID           string `json:"id"`
			FriendlyName string `json:"friendly_name"`
		} `json:"passkeys"`
	}
	if err := json.Unmarshal(listPKRec.Body.Bytes(), &listPKBody); err != nil {
		t.Fatalf("decode list passkeys: %v", err)
	}
	if len(listPKBody.Passkeys) != 1 || listPKBody.Passkeys[0].FriendlyName != "MacBook Touch ID" {
		t.Fatalf("unexpected passkeys list: %+v", listPKBody.Passkeys)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodDelete, Path: "/api/v1/auth/passkeys/cred-pg-1", Headers: freshAuth,
	}); rec.Code != http.StatusOK {
		t.Fatalf("delete passkey = %d: %s", rec.Code, rec.Body.String())
	}
	remainingPK, err := pgStore.ListPasskeyCredentialsForUser(ctx, tokens.User.ID)
	if err != nil {
		t.Fatalf("ListPasskeyCredentialsForUser: %v", err)
	}
	if len(remainingPK) != 0 {
		t.Fatalf("expected 0 remaining passkeys, got %d", len(remainingPK))
	}
}
