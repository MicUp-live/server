package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"micup.live/server/internal/config"
	"micup.live/server/internal/handlers"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
	pgstore "micup.live/server/internal/store/postgres"
)

type recordingManifestPurger struct {
	deletedKeys     []string
	deletedPrefixes []string
}

func (r *recordingManifestPurger) Put(_ context.Context, _ string, _ []byte) error { return nil }
func (r *recordingManifestPurger) Presign(_ context.Context, key string, _ int64) (string, error) {
	return "https://uploads.example.test/" + key, nil
}
func (r *recordingManifestPurger) DeleteKey(_ context.Context, key string) error {
	r.deletedKeys = append(r.deletedKeys, key)
	return nil
}
func (r *recordingManifestPurger) DeletePrefix(_ context.Context, prefix string) error {
	r.deletedPrefixes = append(r.deletedPrefixes, prefix)
	return nil
}

type privacyFaultStore struct {
	*pgstore.Store
	listPasskeysErr error
	listBooksErr    error
	listEventsErr   error
	getCatalogErr   error
	listChangesErr  error
	deleteBookErr   error
}

func (s *privacyFaultStore) ListPasskeyCredentialsForUser(ctx context.Context, userID string) ([]*models.PasskeyCredential, error) {
	if s.listPasskeysErr != nil {
		return nil, s.listPasskeysErr
	}
	return s.Store.ListPasskeyCredentialsForUser(ctx, userID)
}

func (s *privacyFaultStore) ListSongbooksByOwner(ctx context.Context, ownerID string) ([]*models.Songbook, error) {
	if s.listBooksErr != nil {
		return nil, s.listBooksErr
	}
	return s.Store.ListSongbooksByOwner(ctx, ownerID)
}

func (s *privacyFaultStore) ListEventsByOwner(ctx context.Context, ownerID string) ([]*models.Event, error) {
	if s.listEventsErr != nil {
		return nil, s.listEventsErr
	}
	return s.Store.ListEventsByOwner(ctx, ownerID)
}

func (s *privacyFaultStore) GetCatalogVersion(ctx context.Context, id string) (*models.CatalogVersion, error) {
	if s.getCatalogErr != nil {
		return nil, s.getCatalogErr
	}
	return s.Store.GetCatalogVersion(ctx, id)
}

func (s *privacyFaultStore) ListCatalogChanges(ctx context.Context, songbookID string) ([]*models.CatalogChange, error) {
	if s.listChangesErr != nil {
		return nil, s.listChangesErr
	}
	return s.Store.ListCatalogChanges(ctx, songbookID)
}

func (s *privacyFaultStore) ReadCatalogSnapshot(ctx context.Context, songbookID string) (store.CatalogSnapshot, error) {
	if s.listChangesErr != nil {
		return store.CatalogSnapshot{}, s.listChangesErr
	}
	return s.Store.ReadCatalogSnapshot(ctx, songbookID)
}

func (s *privacyFaultStore) DeleteSongbook(ctx context.Context, id string) error {
	if s.deleteBookErr != nil {
		return s.deleteBookErr
	}
	return s.Store.DeleteSongbook(ctx, id)
}

func newPrivacyTestRouter(t *testing.T, fault *privacyFaultStore, purger *recordingManifestPurger) http.Handler {
	t.Helper()
	const secret = "test-signing-secret-with-at-least-32-bytes"
	router, err := NewRouter(config.Config{
		Environment:           config.Development,
		AuthSecret:            secret,
		AuthRateLimit:         100,
		PublicRequestLimit:    100,
		DeveloperKeyScopeMode: handlers.DeveloperKeyScopeEnforce,
	}, Dependencies{
		Auth:           fault,
		Passkeys:       fault,
		DeveloperKeys:  fault,
		Songbooks:      fault,
		Events:         fault,
		Requests:       fault,
		Catalogs:       fault,
		CatalogChanges: fault,
		ImportJobs:     fault,
		ManifestWriter: purger,
		SongbookAccess: fault,
	})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}
	return router
}

func TestRouterPrivacyExportAndFailurePropagation_Postgres(t *testing.T) {
	ctx, pgStore := openIsolatedContractPostgresStore(t)
	fault := &privacyFaultStore{Store: pgStore}
	purger := &recordingManifestPurger{}
	router := newPrivacyTestRouter(t, fault, purger)

	regRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/register",
		Body: json.RawMessage(`{"email":"host-export@example.com","password":"password123","display_name":"Export Host"}`),
	})
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register = %d: %s", regRec.Code, regRec.Body.String())
	}
	tokens := extractAuthTokens(t, regRec)
	authHeader := map[string]string{"Authorization": "Bearer " + tokens.AccessToken}

	now := time.Now().UTC()
	if err := pgStore.SavePasskeyCredential(ctx, &models.PasskeyCredential{
		ID: "pk-exp-1", UserID: tokens.User.ID, PublicKey: []byte("pub"), FriendlyName: "MacBook TouchID", CreatedAt: now,
	}); err != nil {
		t.Fatalf("seed passkey: %v", err)
	}
	sb := &models.Songbook{ID: "sb-exp-1", PublicID: "pub-exp-1", OwnerID: tokens.User.ID, Name: "Friday Karaoke"}
	if err := pgStore.CreateSongbook(ctx, sb); err != nil {
		t.Fatalf("seed songbook: %v", err)
	}
	ver := &models.CatalogVersion{
		ID: "cv-exp-1", SchemaVersion: 1, Status: models.CatalogVersionBuilding,
		LeaseToken: "lease-exp-1", LeaseExpiresAt: now.Add(time.Minute),
	}
	if err := pgStore.CreateCatalogVersion(ctx, ver); err != nil {
		t.Fatalf("seed catalog version: %v", err)
	}
	if _, err := pgStore.MarkCatalogVersionReady(ctx, ver.ID, "catalogs/cv-exp-1/", 10, ver.LeaseToken); err != nil {
		t.Fatalf("mark catalog ready: %v", err)
	}
	emptyBase := ""
	if err := pgStore.PublishCatalogVersion(ctx, sb.ID, ver.ID, store.PublicationOptions{ExpectedBaseVersion: &emptyBase}); err != nil {
		t.Fatalf("publish catalog: %v", err)
	}

	expRec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodGet, Path: "/api/v1/auth/me/export", Headers: authHeader,
	})
	if expRec.Code != http.StatusOK {
		t.Fatalf("export = %d: %s", expRec.Code, expRec.Body.String())
	}
	if disp := expRec.Header().Get("Content-Disposition"); !strings.Contains(disp, "attachment; filename=") {
		t.Fatalf("expected attachment Content-Disposition, got %q", disp)
	}
	if strings.Contains(expRec.Body.String(), "password_hash") {
		t.Fatalf("export leaked password_hash")
	}
	var export handlers.UserDataExport
	if err := json.Unmarshal(expRec.Body.Bytes(), &export); err != nil {
		t.Fatalf("decode export: %v", err)
	}
	if export.User == nil || export.User.Email != "host-export@example.com" ||
		len(export.Passkeys) != 1 || export.Passkeys[0].ID != "pk-exp-1" ||
		len(export.Songbooks) != 1 || export.Songbooks[0].Songbook.ID != "sb-exp-1" {
		t.Fatalf("unexpected export contents: %+v", export)
	}

	// Required export read-source failures must return 500 without attachment header.
	injectedErr := errors.New("postgres read failure")
	for _, tc := range []struct {
		name  string
		setup func()
		clear func()
	}{
		{"passkeys read failure", func() { fault.listPasskeysErr = injectedErr }, func() { fault.listPasskeysErr = nil }},
		{"songbooks read failure", func() { fault.listBooksErr = injectedErr }, func() { fault.listBooksErr = nil }},
		{"events read failure", func() { fault.listEventsErr = injectedErr }, func() { fault.listEventsErr = nil }},
		{"catalog version read failure", func() { fault.getCatalogErr = injectedErr }, func() { fault.getCatalogErr = nil }},
		{"catalog changes read failure", func() { fault.listChangesErr = injectedErr }, func() { fault.listChangesErr = nil }},
	} {
		tc.setup()
		rec := executeContractRequest(t, router, contractRequestSpec{
			Method: http.MethodGet, Path: "/api/v1/auth/me/export", Headers: authHeader,
		})
		tc.clear()
		if rec.Code != http.StatusInternalServerError || rec.Header().Get("Content-Disposition") != "" {
			t.Fatalf("%s: status=%d disp=%q body=%s", tc.name, rec.Code, rec.Header().Get("Content-Disposition"), rec.Body.String())
		}
		var errBody map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil || errBody["detail"] != "failed to export user data" {
			t.Fatalf("%s: unexpected error body %+v err=%v", tc.name, errBody, err)
		}
	}
}

func TestRouterPrivacyDeleteAccountAndRecovery_Postgres(t *testing.T) {
	ctx, pgStore := openIsolatedContractPostgresStore(t)
	fault := &privacyFaultStore{Store: pgStore}
	purger := &recordingManifestPurger{}
	router := newPrivacyTestRouter(t, fault, purger)
	now := time.Now().UTC()

	// 1. Complete cascade deletion.
	regDel := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/register",
		Body: json.RawMessage(`{"email":"delete-all@example.com","password":"password123","display_name":"Full Purge"}`),
	})
	if regDel.Code != http.StatusCreated {
		t.Fatalf("register delete-all = %d: %s", regDel.Code, regDel.Body.String())
	}
	delTokens := extractAuthTokens(t, regDel)
	delAuth := map[string]string{"Authorization": "Bearer " + delTokens.AccessToken}

	sb1 := &models.Songbook{ID: "sb-del-1", PublicID: "pub-del-1", OwnerID: delTokens.User.ID, Name: "Purge Karaoke"}
	if err := pgStore.CreateSongbook(ctx, sb1); err != nil {
		t.Fatalf("create sb1: %v", err)
	}
	cvUser := &models.CatalogVersion{
		ID: "cv-user-del", SchemaVersion: 1, Status: models.CatalogVersionBuilding,
		LeaseToken: "lease-user-del", LeaseExpiresAt: now.Add(time.Minute),
	}
	if err := pgStore.CreateCatalogVersion(ctx, cvUser); err != nil {
		t.Fatalf("create cvUser: %v", err)
	}
	if _, err := pgStore.MarkCatalogVersionReady(ctx, cvUser.ID, "catalogs/cv-user/", 5, cvUser.LeaseToken); err != nil {
		t.Fatalf("mark cvUser ready: %v", err)
	}
	emptyBase := ""
	if err := pgStore.PublishCatalogVersion(ctx, sb1.ID, cvUser.ID, store.PublicationOptions{ExpectedBaseVersion: &emptyBase}); err != nil {
		t.Fatalf("publish cvUser: %v", err)
	}
	if err := pgStore.SavePasskeyCredential(ctx, &models.PasskeyCredential{
		ID: "pk-del-1", UserID: delTokens.User.ID, PublicKey: []byte("pub"), FriendlyName: "TouchID", CreatedAt: now,
	}); err != nil {
		t.Fatalf("create passkey: %v", err)
	}
	ev1 := &models.Event{ID: "ev-del-1", OwnerID: delTokens.User.ID, SongbookID: sb1.ID, Name: "Sat Karaoke", Status: models.EventStatusActive, QueueVersion: 1, CreatedAt: now, UpdatedAt: now}
	if err := pgStore.CreateEvent(ctx, ev1); err != nil {
		t.Fatalf("create ev1: %v", err)
	}
	for _, rID := range []string{"req-del-1", "req-del-2"} {
		if err := pgStore.CreateRequest(ctx, &models.SongRequest{ID: rID, EventID: ev1.ID, SingerName: "Singer", SongTitle: "Song", Status: models.StatusPending}); err != nil {
			t.Fatalf("create request %s: %v", rID, err)
		}
	}
	if err := pgStore.PutCatalogChange(ctx, &models.CatalogChange{SongbookID: sb1.ID, SongID: "song-del-1", Song: &models.Song{ID: "song-del-1", Title: "Song 1"}}); err != nil {
		t.Fatalf("create catalog change: %v", err)
	}
	if err := pgStore.CreateImportJob(ctx, &models.ImportJob{ID: "job-del-1", SongbookID: sb1.ID, ManifestKey: "manifests/job-1.json", Status: models.ImportJobQueued, Generation: 1}); err != nil {
		t.Fatalf("create import job: %v", err)
	}

	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodDelete, Path: "/api/v1/auth/me", Headers: delAuth, Body: json.RawMessage(`{"confirm":"no"}`),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("delete without DELETE confirm = %d; want 400", rec.Code)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodDelete, Path: "/api/v1/auth/me", Headers: delAuth, Body: json.RawMessage(`{"confirm":"DELETE"}`),
	}); rec.Code != http.StatusNoContent {
		t.Fatalf("complete delete = %d: %s", rec.Code, rec.Body.String())
	}

	if _, err := pgStore.GetUser(ctx, delTokens.User.ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected user deleted, err=%v", err)
	}
	if _, err := pgStore.GetSongbook(ctx, sb1.ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected songbook deleted, err=%v", err)
	}
	if _, err := pgStore.GetEvent(ctx, ev1.ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected event deleted, err=%v", err)
	}
	if _, err := pgStore.GetCatalogVersion(ctx, cvUser.ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected unshared catalog version deleted, err=%v", err)
	}
	if pks, err := pgStore.ListPasskeyCredentialsForUser(ctx, delTokens.User.ID); err != nil || len(pks) != 0 {
		t.Fatalf("expected 0 passkeys remaining, got %d err=%v", len(pks), err)
	}
	if reqs, err := pgStore.ListRequestsByEvent(ctx, ev1.ID); err != nil || len(reqs) != 0 {
		t.Fatalf("expected 0 requests remaining, got %d err=%v", len(reqs), err)
	}
	if changes, err := pgStore.ListCatalogChanges(ctx, sb1.ID); err != nil || len(changes) != 0 {
		t.Fatalf("expected 0 catalog changes remaining, got %d err=%v", len(changes), err)
	}
	if _, err := pgStore.GetImportJob(ctx, "job-del-1"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected import job deleted, err=%v", err)
	}
	if len(purger.deletedKeys) != 1 || purger.deletedKeys[0] != "manifests/job-1.json" {
		t.Fatalf("expected import manifest key purged, got %v", purger.deletedKeys)
	}
	if len(purger.deletedPrefixes) != 1 || purger.deletedPrefixes[0] != "catalogs/cv-user/" {
		t.Fatalf("expected unshared catalog prefix purged, got %v", purger.deletedPrefixes)
	}

	// 2. Shared catalog preservation across tenants.
	regA := extractAuthTokens(t, executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/register",
		Body: json.RawMessage(`{"email":"shared-a@example.com","password":"password123","display_name":"User A"}`),
	}))
	regB := extractAuthTokens(t, executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/register",
		Body: json.RawMessage(`{"email":"shared-b@example.com","password":"password123","display_name":"User B"}`),
	}))
	sbA := &models.Songbook{ID: "sb-shared-a", PublicID: "pub-shared-a", OwnerID: regA.User.ID, Name: "Book A"}
	sbB := &models.Songbook{ID: "sb-shared-b", PublicID: "pub-shared-b", OwnerID: regB.User.ID, Name: "Book B"}
	for _, sb := range []*models.Songbook{sbA, sbB} {
		if err := pgStore.CreateSongbook(ctx, sb); err != nil {
			t.Fatalf("create %s: %v", sb.ID, err)
		}
	}
	sharedCV := &models.CatalogVersion{
		ID: "cv-shared", SchemaVersion: 1, Status: models.CatalogVersionBuilding,
		LeaseToken: "lease-shared", LeaseExpiresAt: now.Add(time.Minute),
	}
	if err := pgStore.CreateCatalogVersion(ctx, sharedCV); err != nil {
		t.Fatalf("create sharedCV: %v", err)
	}
	if _, err := pgStore.MarkCatalogVersionReady(ctx, sharedCV.ID, "catalogs/shared-cv/", 25, sharedCV.LeaseToken); err != nil {
		t.Fatalf("mark sharedCV ready: %v", err)
	}
	for _, sb := range []*models.Songbook{sbA, sbB} {
		if err := pgStore.PublishCatalogVersion(ctx, sb.ID, sharedCV.ID, store.PublicationOptions{ExpectedBaseVersion: &emptyBase}); err != nil {
			t.Fatalf("publish sharedCV to %s: %v", sb.ID, err)
		}
	}

	purger.deletedPrefixes = nil
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodDelete,
		Path:    "/api/v1/auth/me",
		Headers: map[string]string{"Authorization": "Bearer " + regA.AccessToken},
		Body:    json.RawMessage(`{"confirm":"DELETE"}`),
	}); rec.Code != http.StatusNoContent {
		t.Fatalf("delete User A with shared catalog = %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := pgStore.GetSongbook(ctx, sbA.ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected sbA deleted, err=%v", err)
	}
	if len(purger.deletedPrefixes) != 0 {
		t.Fatalf("shared catalog prefix should not be purged: %v", purger.deletedPrefixes)
	}
	if _, err := pgStore.GetCatalogVersion(ctx, sharedCV.ID); err != nil {
		t.Fatalf("expected shared catalog version preserved: %v", err)
	}

	// 3. Partial cascade failure returns 500 + X-Deletion-Token, rejects cross-account pairing (403), and completes via X-Deletion-Token retry (204).
	regC := extractAuthTokens(t, executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodPost, Path: "/api/v1/auth/register",
		Body: json.RawMessage(`{"email":"recover-c@example.com","password":"password123","display_name":"User C"}`),
	}))
	sbC := &models.Songbook{ID: "sb-rec-c", PublicID: "pub-rec-c", OwnerID: regC.User.ID, Name: "Recover Book"}
	if err := pgStore.CreateSongbook(ctx, sbC); err != nil {
		t.Fatalf("create sbC: %v", err)
	}

	fault.deleteBookErr = errors.New("injected delete songbook error")
	failRec := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodDelete,
		Path:    "/api/v1/auth/me",
		Headers: map[string]string{"Authorization": "Bearer " + regC.AccessToken},
		Body:    json.RawMessage(`{"confirm":"DELETE"}`),
	})
	fault.deleteBookErr = nil
	if failRec.Code != http.StatusInternalServerError {
		t.Fatalf("failed delete status = %d; want 500", failRec.Code)
	}
	delToken := failRec.Header().Get("X-Deletion-Token")
	if delToken == "" {
		t.Fatalf("expected X-Deletion-Token header on partial failure")
	}
	var failBody map[string]any
	if err := json.Unmarshal(failRec.Body.Bytes(), &failBody); err != nil || failBody["deleting"] != true {
		t.Fatalf("expected deleting=true in failure body, got %+v err=%v", failBody, err)
	}
	storedC, err := pgStore.GetUser(ctx, regC.User.ID)
	if err != nil || !storedC.Deleting {
		t.Fatalf("expected User C in deleting=true state in Postgres, got %+v err=%v", storedC, err)
	}

	// Cross-account bearer + User C's X-Deletion-Token -> 403.
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method: http.MethodDelete,
		Path:   "/api/v1/auth/me",
		Headers: map[string]string{
			"Authorization":    "Bearer " + regB.AccessToken,
			"X-Deletion-Token": delToken,
		},
		Body: json.RawMessage(`{"confirm":"DELETE"}`),
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-account X-Deletion-Token = %d; want 403", rec.Code)
	}

	// Retry with X-Deletion-Token completes deletion (204); repeat call also returns 204.
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodDelete,
		Path:    "/api/v1/auth/me",
		Headers: map[string]string{"X-Deletion-Token": delToken},
		Body:    json.RawMessage(`{"confirm":"DELETE"}`),
	}); rec.Code != http.StatusNoContent {
		t.Fatalf("recovery retry = %d; want 204: %s", rec.Code, rec.Body.String())
	}
	if _, err := pgStore.GetUser(ctx, regC.User.ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected User C deleted after recovery retry, err=%v", err)
	}
	if rec := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodDelete,
		Path:    "/api/v1/auth/me",
		Headers: map[string]string{"X-Deletion-Token": delToken},
		Body:    json.RawMessage(`{"confirm":"DELETE"}`),
	}); rec.Code != http.StatusNoContent {
		t.Fatalf("repeat recovery delete after user deleted = %d; want 204", rec.Code)
	}
}
