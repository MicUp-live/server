package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"

	"micup.live/server/internal/importjob"
	"micup.live/server/internal/logging"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

const (
	// MaxImportManifestBytes bounds presigned import manifests read into memory
	// inside the API Lambda.
	MaxImportManifestBytes int64 = 50 << 20

	malformedManifestReason = "invalid import manifest JSON"
	oversizedManifestReason = "import manifest exceeds maximum allowed size"
)

type manifestObjectAPI interface {
	GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	DeleteObject(context.Context, *s3.DeleteObjectInput, ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
}

type sourceManifestSong struct {
	models.Song
	IsAvailable *bool `json:"is_available,omitempty"`
}

type rawSourceManifest struct {
	Songs        []*sourceManifestSong `json:"songs"`
	PruneMissing *bool                 `json:"prune_missing,omitempty"`
}

type sourceManifest struct {
	Songs        []*models.Song `json:"songs"`
	PruneMissing *bool          `json:"prune_missing,omitempty"`
}

type manifestRef struct {
	bucket     string
	key        string
	jobID      string
	songbookID string
}

// InlineExecutor executes catalog compaction and manifest import jobs in-process
// instead of enqueueing them to SQS workers.
type InlineExecutor struct {
	Runner           *Runner
	Bucket           string
	Client           manifestObjectAPI
	MaxManifestBytes int64
}

// NewInlineExecutor constructs an in-process catalog build and import executor.
func NewInlineExecutor(runner *Runner, bucket string, client manifestObjectAPI) (*InlineExecutor, error) {
	if runner == nil {
		return nil, fmt.Errorf("new inline executor: runner is required")
	}
	if strings.TrimSpace(bucket) == "" {
		return nil, fmt.Errorf("new inline executor: bucket is required")
	}
	if client == nil {
		return nil, fmt.Errorf("new inline executor: S3 client is required")
	}
	return &InlineExecutor{
		Runner: runner,
		Bucket: strings.TrimSpace(bucket),
		Client: client,
	}, nil
}

// BuildQueue adapts InlineExecutor to JobQueue.
func (e *InlineExecutor) BuildQueue() JobQueue {
	return inlineBuildQueue{exec: e}
}

// ImportQueue adapts InlineExecutor to ImportQueue.
func (e *InlineExecutor) ImportQueue() ImportQueue {
	return inlineImportQueue{exec: e}
}

type inlineBuildQueue struct {
	exec *InlineExecutor
}

func (q inlineBuildQueue) Enqueue(ctx context.Context, job BuildJob) error {
	return q.exec.RunBuild(ctx, job)
}

type inlineImportQueue struct {
	exec *InlineExecutor
}

func (q inlineImportQueue) Enqueue(ctx context.Context, job importjob.Job) error {
	return q.exec.RunImport(ctx, job)
}

// RunBuild executes a catalog compaction or manifest build synchronously.
func (e *InlineExecutor) RunBuild(ctx context.Context, job BuildJob) error {
	if strings.TrimSpace(job.SongbookID) == "" {
		return fmt.Errorf("inline catalog build: songbook ID is required")
	}
	ctx = logging.With(ctx, "songbook_id", job.SongbookID)
	if job.Compaction || strings.TrimSpace(job.ManifestKey) == "" {
		_, err := e.Runner.CompactSongbook(ctx, job.SongbookID)
		return err
	}
	return e.buildFromManifest(ctx, job.SongbookID, job.ManifestKey, job.PruneMissing, job.JobGeneration)
}

// RunImport claims, compiles, and publishes a manifest-backed import job in a
// single pass without an intermediate SQS hop or duplicate S3 manifest read.
func (e *InlineExecutor) RunImport(ctx context.Context, job importjob.Job) error {
	if strings.TrimSpace(job.ID) == "" || strings.TrimSpace(job.ManifestKey) == "" {
		return fmt.Errorf("inline import: job ID and manifest key are required")
	}
	if e.Runner.Imports == nil {
		return fmt.Errorf("inline import: import job store is required")
	}
	ctx = logging.With(ctx, "job_id", job.ID)

	status, err := e.Runner.Imports.ClaimImportJobProcessing(ctx, job.ID)
	if isImportJobFinishedErr(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("claim import job %s processing: %w", job.ID, err)
	}

	ctx = logging.With(ctx, "songbook_id", status.SongbookID)
	if runErr := e.executeClaimedImport(ctx, job, status); runErr != nil {
		e.failImportJobBestEffort(ctx, job.ID, runErr.Error())
		return runErr
	}
	return nil
}

func (e *InlineExecutor) executeClaimedImport(ctx context.Context, job importjob.Job, status *models.ImportJob) error {
	ref := manifestRef{
		bucket:     e.Bucket,
		key:        job.ManifestKey,
		jobID:      job.ID,
		songbookID: status.SongbookID,
	}

	manifest, done, err := e.fetchSourceManifest(ctx, ref)
	if err != nil || done {
		return err
	}

	if updateErr := e.Runner.Imports.UpdateImportJobProgress(ctx, job.ID, len(manifest.Songs)); updateErr != nil {
		if isImportJobFinishedErr(updateErr) {
			return nil
		}
		return fmt.Errorf("update import job %s progress: %w", job.ID, updateErr)
	}

	pruneMissing := job.PruneMissing || status.PruneMissing
	if manifest.PruneMissing != nil {
		pruneMissing = *manifest.PruneMissing
	}

	gen, err := e.resolveCatalogGeneration(ctx, status, ref, job.Generation)
	if err != nil {
		return err
	}

	return e.publishManifest(ctx, ref, manifest.Songs, pruneMissing, gen)
}

func (e *InlineExecutor) failImportJobBestEffort(ctx context.Context, jobID, reason string) {
	if e.Runner.Imports == nil {
		return
	}
	failCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := e.Runner.Imports.FailImportJob(failCtx, jobID, reason); err != nil && !errors.Is(err, os.ErrNotExist) && !isImportJobFinishedErr(err) {
		logging.FromContext(ctx).Warn("failed to mark import job failed after inline error", "job_id", jobID, "error", err)
	}
}

func (e *InlineExecutor) buildFromManifest(ctx context.Context, songbookID, key string, jobPruneMissing bool, jobGeneration int64) error {
	ref := manifestRef{
		bucket:     e.Bucket,
		key:        key,
		jobID:      strings.TrimSuffix(strings.TrimPrefix(key, "imports/"), ".json"),
		songbookID: songbookID,
	}
	storedJob, done, err := e.checkExistingImportJob(ctx, ref)
	if err != nil || done {
		return err
	}

	manifest, done, err := e.fetchSourceManifest(ctx, ref)
	if err != nil || done {
		return err
	}

	pruneMissing := jobPruneMissing
	if manifest.PruneMissing != nil {
		pruneMissing = *manifest.PruneMissing
	}

	gen, err := e.resolveCatalogGeneration(ctx, storedJob, ref, jobGeneration)
	if err != nil {
		return err
	}

	return e.publishManifest(ctx, ref, manifest.Songs, pruneMissing, gen)
}

func (e *InlineExecutor) publishManifest(ctx context.Context, ref manifestRef, songs []*models.Song, pruneMissing bool, gen int64) error {
	pubOpts := store.PublicationOptions{
		JobGeneration:  gen,
		JobID:          ref.jobID,
		ProcessedSongs: len(songs),
	}
	if _, err := e.Runner.BuildManifestCatalog(ctx, ref.songbookID, songs, pruneMissing, pubOpts); err != nil {
		return e.handleManifestBuildError(ctx, ref, err)
	}
	if err := e.deleteSourceManifest(ctx, ref, "delete source manifest"); err != nil {
		logging.FromContext(ctx).Warn("failed to delete source manifest after publish", "job_id", ref.jobID, "error", err)
	}
	return nil
}

func (e *InlineExecutor) checkExistingImportJob(ctx context.Context, ref manifestRef) (*models.ImportJob, bool, error) {
	if e.Runner.Imports == nil {
		return nil, false, nil
	}
	job, getErr := e.Runner.Imports.GetImportJob(ctx, ref.jobID)
	if getErr != nil {
		if errors.Is(getErr, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("load import job %s: %w", ref.jobID, getErr)
	}
	if job == nil {
		return nil, false, nil
	}
	if job.Status == models.ImportJobCompleted {
		logging.FromContext(ctx).Info("import already completed; skipping manifest build", "job_id", ref.jobID)
		return nil, true, e.deleteSourceManifest(ctx, ref, "delete completed source manifest")
	}
	if job.Status == models.ImportJobFailed {
		logging.FromContext(ctx).Info("import is terminal failed; skipping manifest build", "job_id", ref.jobID)
		return nil, true, e.deleteSourceManifest(ctx, ref, "delete failed source manifest")
	}
	return job, false, nil
}

func (e *InlineExecutor) fetchSourceManifest(ctx context.Context, ref manifestRef) (*sourceManifest, bool, error) {
	obj, err := e.Client.GetObject(ctx, &s3.GetObjectInput{Bucket: &ref.bucket, Key: &ref.key})
	if err != nil {
		if e.isTerminalImportJob(ctx, ref.jobID) {
			return nil, true, nil
		}
		return nil, false, fmt.Errorf("read source manifest: %w", err)
	}
	maxBytes := e.MaxManifestBytes
	if maxBytes <= 0 {
		maxBytes = MaxImportManifestBytes
	}
	body, readErr := io.ReadAll(io.LimitReader(obj.Body, maxBytes+1))
	obj.Body.Close()
	if readErr != nil {
		return nil, false, fmt.Errorf("read source manifest: %w", readErr)
	}
	if int64(len(body)) > maxBytes {
		return nil, true, e.rejectSourceManifest(ctx, ref, oversizedManifestReason, fmt.Errorf("manifest exceeds %d bytes", maxBytes))
	}
	var raw rawSourceManifest
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, true, e.rejectSourceManifest(ctx, ref, malformedManifestReason, err)
	}
	songs := make([]*models.Song, 0, len(raw.Songs))
	for _, entry := range raw.Songs {
		if entry == nil {
			continue
		}
		song := entry.Song
		// Presigned manifest uploaders (e.g. MicUp Hoster) omit is_available;
		// default omitted entries to available while preserving explicit false.
		if entry.IsAvailable == nil {
			song.IsAvailable = true
		} else {
			song.IsAvailable = *entry.IsAvailable
		}
		songs = append(songs, &song)
	}
	manifest := sourceManifest{
		Songs:        songs,
		PruneMissing: raw.PruneMissing,
	}
	NormalizeManifestSongs(manifest.Songs, ref.songbookID)
	return &manifest, false, nil
}

func (e *InlineExecutor) rejectSourceManifest(ctx context.Context, ref manifestRef, reason string, cause error) error {
	if e.Runner.Imports != nil {
		err := e.Runner.Imports.FailImportJob(ctx, ref.jobID, reason)
		if err != nil && !errors.Is(err, os.ErrNotExist) && !isImportJobFinishedErr(err) {
			return fmt.Errorf("record rejected source manifest: %w", err)
		}
	}
	log := logging.FromContext(ctx).With("job_id", ref.jobID, "songbook_id", ref.songbookID)
	log.Warn("rejected source manifest", "reason", reason, "error", cause)
	if err := e.deleteSourceManifest(ctx, ref, "delete rejected source manifest"); err != nil {
		log.Warn("failed to delete rejected source manifest", "error", err)
	}
	return nil
}

func (e *InlineExecutor) isTerminalImportJob(ctx context.Context, jobID string) bool {
	if e.Runner.Imports == nil {
		return false
	}
	latest, err := e.Runner.Imports.GetImportJob(ctx, jobID)
	return err == nil && latest != nil && (latest.Status == models.ImportJobCompleted || latest.Status == models.ImportJobFailed)
}

func (e *InlineExecutor) resolveCatalogGeneration(ctx context.Context, storedJob *models.ImportJob, ref manifestRef, jobGeneration int64) (int64, error) {
	gen := jobGeneration
	if gen == 0 && storedJob != nil {
		gen = storedJob.Generation
	}
	if gen != 0 {
		return gen, nil
	}
	if e.Runner.Books == nil || e.Runner.Imports == nil {
		return 0, fmt.Errorf("cannot publish legacy import %s without durable generation assignment", ref.jobID)
	}
	allocatedGen, allocErr := e.Runner.Books.NextCatalogGeneration(ctx, ref.songbookID)
	if allocErr != nil {
		return 0, fmt.Errorf("allocate legacy catalog generation: %w", allocErr)
	}
	assignedGen, assignErr := e.Runner.Imports.AssignImportJobGeneration(ctx, ref.jobID, allocatedGen)
	if assignErr != nil {
		return 0, fmt.Errorf("persist legacy catalog generation: %w", assignErr)
	}
	if storedJob != nil {
		storedJob.Generation = assignedGen
	}
	return assignedGen, nil
}

func (e *InlineExecutor) handleManifestBuildError(ctx context.Context, ref manifestRef, err error) error {
	switch {
	case errors.Is(err, store.ErrImportJobAlreadyCompleted):
		logging.FromContext(ctx).Info("import already completed; skipping manifest build", "job_id", ref.jobID)
		return e.deleteSourceManifest(ctx, ref, "delete completed source manifest")
	case errors.Is(err, store.ErrImportJobTerminal):
		logging.FromContext(ctx).Warn("import is terminal failed; discarding", "job_id", ref.jobID)
		return e.deleteSourceManifest(ctx, ref, "delete failed source manifest")
	case errors.Is(err, store.ErrPublicationSuperseded):
		logging.FromContext(ctx).Warn("import was superseded by newer catalog publication; marking failed", "job_id", ref.jobID, "songbook_id", ref.songbookID)
		if e.Runner.Imports != nil {
			if failErr := e.Runner.Imports.FailImportJob(ctx, ref.jobID, "import superseded by newer catalog publication"); failErr != nil {
				return fmt.Errorf("record import job supersession: %w", failErr)
			}
		}
		return e.deleteSourceManifest(ctx, ref, "delete superseded source manifest")
	default:
		return err
	}
}

func (e *InlineExecutor) deleteSourceManifest(ctx context.Context, ref manifestRef, action string) error {
	if _, err := e.Client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &ref.bucket, Key: &ref.key}); err != nil {
		return fmt.Errorf("%s: %w", action, err)
	}
	return nil
}

func isImportJobFinishedErr(err error) bool {
	return errors.Is(err, store.ErrImportJobAlreadyCompleted) || errors.Is(err, store.ErrImportJobTerminal)
}

// NormalizeManifestSongs derives a missing song ID from (fingerprint, nth
// occurrence of that fingerprint) instead of manifest position, so adding,
// removing, or reordering other songs keeps the IDs the Player maps to files.
func NormalizeManifestSongs(songs []*models.Song, songbookID string) {
	occurrences := make(map[string]int)
	for _, song := range songs {
		if song == nil {
			continue
		}
		song.SongbookID = songbookID
		if song.ID == "" {
			n := occurrences[song.Fingerprint]
			occurrences[song.Fingerprint] = n + 1
			sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", song.Fingerprint, n)))
			song.ID = "import-" + hex.EncodeToString(sum[:])[:24]
		}
	}
}
