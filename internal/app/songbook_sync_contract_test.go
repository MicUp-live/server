package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"

	"micup.live/server/internal/catalog"
	"micup.live/server/internal/config"
	"micup.live/server/internal/handlers"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

type syncContractBucket struct {
	mu      sync.Mutex
	objects map[string][]byte
}

func newSyncContractBucket() *syncContractBucket {
	return &syncContractBucket{objects: make(map[string][]byte)}
}

func (b *syncContractBucket) Put(_ context.Context, key string, body []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.objects[key] = append([]byte(nil), body...)
	return nil
}

func (b *syncContractBucket) Presign(_ context.Context, key string, _ int64) (string, error) {
	return "https://uploads.micup.test/" + key + "?sig=contract", nil
}

func (b *syncContractBucket) DeleteKey(_ context.Context, key string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.objects, key)
	return nil
}

func (b *syncContractBucket) DeletePrefix(_ context.Context, prefix string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for k := range b.objects {
		if strings.HasPrefix(k, prefix) {
			delete(b.objects, k)
		}
	}
	return nil
}

type syncContractAssetStore struct {
	bucket *syncContractBucket
}

func (a syncContractAssetStore) Put(ctx context.Context, prefix string, assets []catalog.Asset) error {
	for _, asset := range assets {
		key := strings.TrimSuffix(prefix, "/") + "/" + strings.TrimPrefix(asset.Path, "/")
		if prefix == "" {
			key = strings.TrimPrefix(asset.Path, "/")
		}
		if err := a.bucket.Put(ctx, key, asset.Body); err != nil {
			return err
		}
	}
	return nil
}

func (b *syncContractBucket) GetObject(_ context.Context, input *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	raw, ok := b.objects[*input.Key]
	if !ok {
		return nil, os.ErrNotExist
	}
	return &s3.GetObjectOutput{Body: io.NopCloser(bytes.NewReader(raw))}, nil
}

func (b *syncContractBucket) DeleteObject(_ context.Context, input *s3.DeleteObjectInput, _ ...func(*s3.Options)) (*s3.DeleteObjectOutput, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.objects, *input.Key)
	return &s3.DeleteObjectOutput{}, nil
}

type syncContractStore struct {
	store.SongbookStore
	store.CatalogStore
	store.CatalogChangeStore
	store.ImportJobStore

	mu          sync.Mutex
	books       map[string]*models.Songbook
	versions    map[string]*models.CatalogVersion
	changes     map[string][]*models.CatalogChange
	jobs        map[string]*models.ImportJob
	privateLocs map[string]store.PrivateLocationsRef
}

func newSyncContractStore() *syncContractStore {
	return &syncContractStore{
		books: map[string]*models.Songbook{
			"sb_contract_01": {
				ID:       "sb_contract_01",
				PublicID: "pub_sb_contract_01",
				OwnerID:  "usr_host_01",
				Name:     "Main Host Songbook",
				IsPublic: true,
			},
		},
		versions:    make(map[string]*models.CatalogVersion),
		changes:     make(map[string][]*models.CatalogChange),
		jobs:        make(map[string]*models.ImportJob),
		privateLocs: make(map[string]store.PrivateLocationsRef),
	}
}

func (s *syncContractStore) GetSongbook(_ context.Context, id string) (*models.Songbook, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sb, ok := s.books[id]
	if !ok {
		return nil, os.ErrNotExist
	}
	cp := *sb
	return &cp, nil
}

func (s *syncContractStore) NextCatalogGeneration(_ context.Context, songbookID string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sb, ok := s.books[songbookID]
	if !ok {
		return 0, os.ErrNotExist
	}
	sb.CatalogGeneration++
	return sb.CatalogGeneration, nil
}

func (s *syncContractStore) CreateCatalogVersion(_ context.Context, v *models.CatalogVersion) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.versions[v.ID]; exists {
		return os.ErrExist
	}
	cp := *v
	cp.Status = models.CatalogVersionBuilding
	cp.LeaseToken = "lease-" + v.ID
	v.LeaseToken = cp.LeaseToken
	s.versions[v.ID] = &cp
	return nil
}

func (s *syncContractStore) GetCatalogVersion(_ context.Context, id string) (*models.CatalogVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.versions[id]
	if !ok {
		return nil, os.ErrNotExist
	}
	cp := *v
	return &cp, nil
}

func (s *syncContractStore) MarkCatalogVersionReady(_ context.Context, id, assetPrefix string, songCount int, _ ...string) (*models.CatalogVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.versions[id]
	if !ok {
		return nil, os.ErrNotExist
	}
	v.Status = models.CatalogVersionReady
	v.AssetPrefix = assetPrefix
	v.SongCount = songCount
	cp := *v
	return &cp, nil
}

func (s *syncContractStore) FailCatalogVersion(_ context.Context, id, _ string, _ ...string) (*models.CatalogVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := s.versions[id]; ok {
		v.Status = models.CatalogVersionFailed
		cp := *v
		return &cp, nil
	}
	return nil, os.ErrNotExist
}

func (s *syncContractStore) PublishCatalogVersion(_ context.Context, songbookID, versionID string, opts ...store.PublicationOptions) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sb, ok := s.books[songbookID]
	if !ok {
		return os.ErrNotExist
	}
	sb.CatalogVersionID = versionID
	if v, ok := s.versions[versionID]; ok {
		sb.SongCount = v.SongCount
	}
	if len(opts) > 0 {
		opt := opts[0]
		if opt.PrivateLocationsKey != nil {
			s.privateLocs[songbookID] = store.PrivateLocationsRef{Committed: true, Key: *opt.PrivateLocationsKey}
		}
		if opt.JobID != "" {
			if job, exists := s.jobs[opt.JobID]; exists {
				now := time.Now().UTC()
				job.Status = models.ImportJobCompleted
				job.ProcessedSongs = opt.ProcessedSongs
				job.CatalogVersionID = versionID
				job.UpdatedAt = now
				job.CompletedAt = now
			}
		}
	}
	return nil
}

func (s *syncContractStore) GetPrivateLocations(_ context.Context, songbookID string) (store.PrivateLocationsRef, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.privateLocs[songbookID], nil
}

func (s *syncContractStore) ListActivePrivateLocations(_ context.Context) (map[string]store.PrivateLocationsRef, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]store.PrivateLocationsRef, len(s.privateLocs))
	for k, v := range s.privateLocs {
		out[k] = v
	}
	return out, nil
}

func (s *syncContractStore) ReadCatalogSnapshot(_ context.Context, songbookID string) (store.CatalogSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sb, ok := s.books[songbookID]
	if !ok {
		return store.CatalogSnapshot{}, os.ErrNotExist
	}
	return store.CatalogSnapshot{
		VersionID:        sb.CatalogVersionID,
		PrivateLocations: s.privateLocs[songbookID],
		Changes:          append([]*models.CatalogChange(nil), s.changes[songbookID]...),
	}, nil
}

func (s *syncContractStore) PurgeRetiredCatalogChanges(_ context.Context, _ string) error {
	return nil
}

func (s *syncContractStore) HasCatalogWork(_ context.Context, songbookID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.changes[songbookID]) > 0, nil
}

func (s *syncContractStore) ListCatalogChanges(_ context.Context, songbookID string) ([]*models.CatalogChange, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*models.CatalogChange(nil), s.changes[songbookID]...), nil
}

func (s *syncContractStore) CreateImportJob(_ context.Context, job *models.ImportJob) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *job
	s.jobs[job.ID] = &cp
	return nil
}

func (s *syncContractStore) GetImportJob(_ context.Context, id string) (*models.ImportJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.jobs[id]
	if !ok {
		return nil, os.ErrNotExist
	}
	cp := *job
	return &cp, nil
}

func (s *syncContractStore) LatestImportJob(_ context.Context, songbookID string) (*models.ImportJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var latest *models.ImportJob
	for _, job := range s.jobs {
		if job.SongbookID == songbookID {
			if latest == nil || job.CreatedAt.After(latest.CreatedAt) {
				cp := *job
				latest = &cp
			}
		}
	}
	if latest == nil {
		return nil, os.ErrNotExist
	}
	return latest, nil
}

func (s *syncContractStore) MarkImportJobDispatchReady(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.jobs[id]
	if !ok {
		return os.ErrNotExist
	}
	job.DispatchReady = true
	job.Status = models.ImportJobQueued
	return nil
}

func (s *syncContractStore) ClaimImportJobDispatch(_ context.Context, id string, _ time.Duration) (*models.ImportJob, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.jobs[id]
	if !ok {
		return nil, "", os.ErrNotExist
	}
	token := "claim-" + id
	job.DispatchClaimToken = token
	cp := *job
	return &cp, token, nil
}

func (s *syncContractStore) ConfirmImportJobDispatch(_ context.Context, id, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.jobs[id]
	if !ok {
		return os.ErrNotExist
	}
	if job.Status == models.ImportJobCompleted {
		return store.ErrImportJobAlreadyCompleted
	}
	now := time.Now().UTC()
	job.DispatchedAt = &now
	return nil
}

func (s *syncContractStore) RecordDispatchError(_ context.Context, id, _, msg string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if job, ok := s.jobs[id]; ok {
		job.Error = msg
	}
	return nil
}

func (s *syncContractStore) ClaimImportJobProcessing(_ context.Context, id string) (*models.ImportJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.jobs[id]
	if !ok {
		return nil, os.ErrNotExist
	}
	job.Status = models.ImportJobProcessing
	cp := *job
	return &cp, nil
}

func (s *syncContractStore) UpdateImportJobProgress(_ context.Context, id string, processed int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if job, ok := s.jobs[id]; ok {
		job.ProcessedSongs = processed
	}
	return nil
}

func (s *syncContractStore) FailImportJob(_ context.Context, id, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if job, ok := s.jobs[id]; ok {
		job.Status = models.ImportJobFailed
		job.Error = reason
	}
	return nil
}

func TestContractFixtures_SongbookSyncPushPullAndPagination(t *testing.T) {
	var fixture struct {
		SongbookID   string `json:"songbook_id"`
		ImportUpload struct {
			Request  contractRequestSpec `json:"request"`
			Response struct {
				Status            int               `json:"status"`
				Headers           map[string]string `json:"headers"`
				ExpectedJobFields map[string]any    `json:"expected_job_fields"`
			} `json:"response"`
		} `json:"import_upload"`
		Manifest       json.RawMessage `json:"manifest"`
		CompleteUpload struct {
			Request struct {
				Method       string            `json:"method"`
				PathTemplate string            `json:"path_template"`
				Headers      map[string]string `json:"headers"`
				Body         json.RawMessage   `json:"body"`
			} `json:"request"`
			Response contractResponseSpec `json:"response"`
		} `json:"complete_upload"`
		GetImportJob struct {
			Request struct {
				Method       string            `json:"method"`
				PathTemplate string            `json:"path_template"`
				Headers      map[string]string `json:"headers"`
			} `json:"request"`
			Response contractResponseSpec `json:"response"`
		} `json:"get_import_job"`
		GetLatestImportJob struct {
			Request  contractRequestSpec  `json:"request"`
			Response contractResponseSpec `json:"response"`
		} `json:"get_latest_import_job"`
		ListSongsPages []struct {
			Name     string              `json:"name"`
			Request  contractRequestSpec `json:"request"`
			Response struct {
				Status        int               `json:"status"`
				Headers       map[string]string `json:"headers"`
				AbsentHeaders []string          `json:"absent_headers"`
				ExpectedSongs []models.Song     `json:"expected_songs"`
				ExpectedCount int               `json:"expected_count"`
			} `json:"response"`
		} `json:"list_songs_pages"`
		ScopeDenials []struct {
			Name          string               `json:"name"`
			GrantedScopes []string             `json:"granted_scopes"`
			Request       contractRequestSpec  `json:"request"`
			Response      contractResponseSpec `json:"response"`
		} `json:"scope_denials"`
	}
	loadContractFixture(t, "songbook_sync.json", &fixture)

	bucket := newSyncContractBucket()
	syncStore := newSyncContractStore()
	reader := &catalog.S3CatalogReader{Bucket: "contract-bucket", Client: bucket}
	runner := &catalog.Runner{
		Books:   syncStore,
		Changes: syncStore,
		Imports: syncStore,
		Reader:  reader,
		Builder: catalog.Builder{
			Catalogs: syncStore,
			Assets:   syncContractAssetStore{bucket: bucket},
			Options:  catalog.Options{SchemaVersion: 2},
		},
	}
	exec, err := catalog.NewInlineExecutor(runner, "contract-bucket", bucket)
	if err != nil {
		t.Fatalf("new inline executor: %v", err)
	}

	keys := map[string]*models.DeveloperKey{
		"mk_live_contract_hoster_full": {
			ID: "key_hoster", OwnerID: "usr_host_01", ScopeVersion: 1,
			Scopes: []string{
				handlers.DeveloperScopeEventsRead,
				handlers.DeveloperScopeEventsWrite,
				handlers.DeveloperScopeRequestsRead,
				handlers.DeveloperScopeRequestsWrite,
				handlers.DeveloperScopeCatalogsRead,
				handlers.DeveloperScopeCatalogsWrite,
			},
		},
		"mk_live_contract_catalogs_read": {
			ID: "key_cat_read", OwnerID: "usr_host_01", ScopeVersion: 1,
			Scopes: []string{handlers.DeveloperScopeCatalogsRead},
		},
		"mk_live_contract_catalogs_write_only": {
			ID: "key_cat_write_only", OwnerID: "usr_host_01", ScopeVersion: 1,
			Scopes: []string{handlers.DeveloperScopeCatalogsWrite},
		},
		"mk_live_contract_default_only": {
			ID: "key_default", OwnerID: "usr_host_01", ScopeVersion: 1,
			Scopes: []string{
				handlers.DeveloperScopeEventsRead,
				handlers.DeveloperScopeRequestsRead,
				handlers.DeveloperScopeRequestsWrite,
			},
		},
	}

	router, err := NewRouter(
		config.Config{
			Environment:           config.Development,
			AuthSecret:            "contract-test-signing-secret-at-least-32-bytes",
			AllowedOrigins:        []string{"http://localhost:5173"},
			DeveloperKeyScopeMode: handlers.DeveloperKeyScopeEnforce,
		},
		Dependencies{
			Auth: &keyRouteAuthStore{users: map[string]*models.User{
				"usr_host_01": {ID: "usr_host_01", Email: "host@micup.live", DisplayName: "KJ Host", IsHost: true},
			}},
			DeveloperKeys:  &keyRouteStore{keys: keys},
			Songbooks:      syncStore,
			Catalogs:       syncStore,
			CatalogReader:  reader,
			CatalogChanges: syncStore,
			ImportJobs:     syncStore,
			ImportQueue:    exec.ImportQueue(),
			CatalogJobs:    exec.BuildQueue(),
			ManifestWriter: bucket,
		},
	)
	if err != nil {
		t.Fatalf("create router: %v", err)
	}

	// 1. Initialize presigned import upload.
	initRec := executeContractRequest(t, router, fixture.ImportUpload.Request)
	if initRec.Code != fixture.ImportUpload.Response.Status {
		t.Fatalf("import-uploads status = %d, body = %s; want %d", initRec.Code, initRec.Body.String(), fixture.ImportUpload.Response.Status)
	}
	assertResponseHeaders(t, "import-uploads", initRec.Header(), fixture.ImportUpload.Response.Headers)

	var uploadResp struct {
		Job       map[string]any `json:"job"`
		UploadURL string         `json:"upload_url"`
	}
	if err := json.Unmarshal(initRec.Body.Bytes(), &uploadResp); err != nil {
		t.Fatalf("decode import-uploads response: %v", err)
	}
	jobID, _ := uploadResp.Job["id"].(string)
	if jobID == "" || uploadResp.UploadURL == "" {
		t.Fatalf("expected non-empty job.id and upload_url, got %+v", uploadResp)
	}
	for k, want := range fixture.ImportUpload.Response.ExpectedJobFields {
		if got := uploadResp.Job[k]; got != want {
			t.Fatalf("import-uploads job.%s = %v (%T); want %v (%T)", k, got, got, want, want)
		}
	}

	// 2. Simulate presigned S3 PUT of Hoster's manifest (which omits is_available).
	if err := bucket.Put(context.Background(), "imports/"+jobID+".json", fixture.Manifest); err != nil {
		t.Fatalf("put manifest: %v", err)
	}

	// 3. Complete import upload -> executes inline build & publication.
	completeRec := executeContractRequest(t, router, contractRequestSpec{
		Method:  fixture.CompleteUpload.Request.Method,
		Path:    strings.ReplaceAll(fixture.CompleteUpload.Request.PathTemplate, "{jobID}", jobID),
		Headers: fixture.CompleteUpload.Request.Headers,
		Body:    fixture.CompleteUpload.Request.Body,
	})
	if completeRec.Code != fixture.CompleteUpload.Response.Status {
		jobErr := ""
		if j, ok := syncStore.jobs[jobID]; ok {
			jobErr = j.Error
		}
		t.Fatalf("complete status = %d, body = %s, job_error = %q; want %d", completeRec.Code, completeRec.Body.String(), jobErr, fixture.CompleteUpload.Response.Status)
	}
	assertResponseHeaders(t, "complete_upload", completeRec.Header(), fixture.CompleteUpload.Response.Headers)
	var completeBody map[string]any
	if err := json.Unmarshal(completeRec.Body.Bytes(), &completeBody); err != nil {
		t.Fatalf("decode complete body: %v", err)
	}
	for k, want := range fixture.CompleteUpload.Response.ExpectedFields {
		if got := completeBody[k]; got != want {
			t.Fatalf("complete.%s = %v; want %v", k, got, want)
		}
	}

	// 4. Poll import-jobs/{jobID} and import-jobs/latest with catalogs:read.
	jobRec := executeContractRequest(t, router, contractRequestSpec{
		Method:  fixture.GetImportJob.Request.Method,
		Path:    strings.ReplaceAll(fixture.GetImportJob.Request.PathTemplate, "{jobID}", jobID),
		Headers: fixture.GetImportJob.Request.Headers,
	})
	if jobRec.Code != fixture.GetImportJob.Response.Status {
		t.Fatalf("get import job status = %d, body = %s; want %d", jobRec.Code, jobRec.Body.String(), fixture.GetImportJob.Response.Status)
	}
	assertResponseHeaders(t, "get_import_job", jobRec.Header(), fixture.GetImportJob.Response.Headers)
	var jobBody map[string]any
	if err := json.Unmarshal(jobRec.Body.Bytes(), &jobBody); err != nil {
		t.Fatalf("decode get import job body: %v", err)
	}
	for k, want := range fixture.GetImportJob.Response.ExpectedFields {
		if got := jobBody[k]; got != want {
			t.Fatalf("get import job.%s = %v; want %v", k, got, want)
		}
	}

	latestRec := executeContractRequest(t, router, fixture.GetLatestImportJob.Request)
	if latestRec.Code != fixture.GetLatestImportJob.Response.Status {
		t.Fatalf("latest import job status = %d, body = %s; want %d", latestRec.Code, latestRec.Body.String(), fixture.GetLatestImportJob.Response.Status)
	}
	assertResponseHeaders(t, "get_latest_import_job", latestRec.Header(), fixture.GetLatestImportJob.Response.Headers)
	var latestBody map[string]any
	if err := json.Unmarshal(latestRec.Body.Bytes(), &latestBody); err != nil {
		t.Fatalf("decode latest import job body: %v", err)
	}
	for k, want := range fixture.GetLatestImportJob.Response.ExpectedFields {
		if got := latestBody[k]; got != want {
			t.Fatalf("latest import job.%s = %v; want %v", k, got, want)
		}
	}

	// 5. Pull songs with pagination, cursor, full export, and private location preservation.
	for _, tc := range fixture.ListSongsPages {
		t.Run(tc.Name, func(t *testing.T) {
			rec := executeContractRequest(t, router, tc.Request)
			if rec.Code != tc.Response.Status {
				t.Fatalf("status = %d, body = %s; want %d", rec.Code, rec.Body.String(), tc.Response.Status)
			}
			assertResponseHeaders(t, tc.Name, rec.Header(), tc.Response.Headers)
			for _, h := range tc.Response.AbsentHeaders {
				if got := rec.Header().Get(h); got != "" {
					t.Fatalf("expected header %s to be absent, got %q", h, got)
				}
			}
			var gotSongs []models.Song
			if err := json.Unmarshal(rec.Body.Bytes(), &gotSongs); err != nil {
				t.Fatalf("decode songs JSON: %v (body=%s)", err, rec.Body.String())
			}
			if tc.Response.ExpectedCount > 0 && len(gotSongs) != tc.Response.ExpectedCount {
				t.Fatalf("len(songs) = %d; want %d", len(gotSongs), tc.Response.ExpectedCount)
			}
			if len(tc.Response.ExpectedSongs) > 0 {
				if len(gotSongs) != len(tc.Response.ExpectedSongs) {
					t.Fatalf("len(songs) = %d; want %d", len(gotSongs), len(tc.Response.ExpectedSongs))
				}
				for i, want := range tc.Response.ExpectedSongs {
					got := gotSongs[i]
					if got.ID == "" {
						t.Fatalf("song[%d] missing generated song_id", i)
					}
					if got.Artist != want.Artist || got.Title != want.Title || got.Disc != want.Disc ||
						got.Source != want.Source || got.Genre != want.Genre || got.Location != want.Location ||
						got.IsAvailable != want.IsAvailable {
						t.Fatalf("song[%d] = %+v; want %+v", i, got, want)
					}
				}
			}
		})
	}

	// 6. Verify past-end offset returns JSON array [] (never null).
	emptyRec := executeContractRequest(t, router, contractRequestSpec{
		Method:  http.MethodGet,
		Path:    "/api/v1/songbooks/sb_contract_01/songs?offset=999",
		Headers: map[string]string{"Authorization": "Bearer mk_live_contract_catalogs_read"},
	})
	if emptyRec.Code != http.StatusOK || strings.TrimSpace(emptyRec.Body.String()) != "[]" {
		t.Fatalf("past-end offset = (%d, %q); want (200, \"[]\")", emptyRec.Code, emptyRec.Body.String())
	}

	// 7. Verify invalid pagination query parameters return 400 Bad Request.
	for _, badQuery := range []string{"offset=abc", "offset=-1", "cursor=bad", "cursor=-2", "limit=0", "limit=-5", "limit=abc"} {
		t.Run("invalid_query_"+badQuery, func(t *testing.T) {
			rec := executeContractRequest(t, router, contractRequestSpec{
				Method:  http.MethodGet,
				Path:    "/api/v1/songbooks/sb_contract_01/songs?" + badQuery,
				Headers: map[string]string{"Authorization": "Bearer mk_live_contract_catalogs_read"},
			})
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("query %q status = %d, body = %q; want 400", badQuery, rec.Code, rec.Body.String())
			}
		})
	}

	// 8. Verify all=true returns 413 when catalog exceeds MaxListSongsLimit.
	t.Run("all_true_exceeding_max_limit_returns_413", func(t *testing.T) {
		oversized := make([]*models.CatalogChange, 0, catalog.MaxListSongsLimit+1)
		for i := 0; i <= catalog.MaxListSongsLimit; i++ {
			id := "s-" + string(rune('a'+(i%26))) + "-" + time.Duration(i).String()
			oversized = append(oversized, &models.CatalogChange{
				SongbookID: "sb_contract_01",
				SongID:     id,
				Song: &models.Song{
					ID:          id,
					SongbookID:  "sb_contract_01",
					Artist:      "Artist",
					Title:       "Title",
					IsAvailable: true,
				},
			})
		}
		syncStore.mu.Lock()
		prevChanges := syncStore.changes["sb_contract_01"]
		syncStore.changes["sb_contract_01"] = oversized
		syncStore.mu.Unlock()
		defer func() {
			syncStore.mu.Lock()
			syncStore.changes["sb_contract_01"] = prevChanges
			syncStore.mu.Unlock()
		}()

		rec := executeContractRequest(t, router, contractRequestSpec{
			Method:  http.MethodGet,
			Path:    "/api/v1/songbooks/sb_contract_01/songs?all=true",
			Headers: map[string]string{"Authorization": "Bearer mk_live_contract_catalogs_read"},
		})
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("all=true oversized status = %d, body = %q; want 413", rec.Code, rec.Body.String())
		}
	})

	// 9. Verify scope denials (403 insufficient_scope).
	for _, tc := range fixture.ScopeDenials {
		t.Run(tc.Name, func(t *testing.T) {
			rec := executeContractRequest(t, router, tc.Request)
			if rec.Code != tc.Response.Status {
				t.Fatalf("status = %d, body = %s; want %d", rec.Code, rec.Body.String(), tc.Response.Status)
			}
			assertResponseHeaders(t, tc.Name, rec.Header(), tc.Response.Headers)
			assertJSONEqual(t, tc.Name, rec.Body.Bytes(), tc.Response.Body)
		})
	}
}
