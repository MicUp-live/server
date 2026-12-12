// Command catalog-worker consumes durable catalog build jobs.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"micup.live/server/internal/awsclient"
	"micup.live/server/internal/catalog"
	"micup.live/server/internal/config"
	"micup.live/server/internal/logging"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
	"micup.live/server/internal/store/backend"
)

type s3ManifestAPI interface {
	GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	DeleteObject(context.Context, *s3.DeleteObjectInput, ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
}

const malformedManifestReason = "invalid import manifest JSON"

type sourceManifest struct {
	Songs        []*models.Song `json:"songs"`
	PruneMissing *bool          `json:"prune_missing,omitempty"`
}

type workerRuntime struct {
	cfg      config.Config
	db       backend.Store
	s3Client *s3.Client
	sqsQueue string
	runner   *catalog.Runner
}

func initRuntime(ctx context.Context) (*workerRuntime, error) {
	cfg, err := config.LoadWorkerEnvironment()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.CatalogBucket) == "" {
		return nil, fmt.Errorf("CATALOG_ASSET_BUCKET is required")
	}
	db, err := backend.Open(ctx, cfg, false)
	if err != nil {
		return nil, err
	}
	awsCfg, err := awsclient.Load(ctx, awsclient.Config{
		Region:      cfg.AWSRegion,
		S3Endpoint:  cfg.S3Endpoint,
		SQSEndpoint: cfg.SQSEndpoint,
		SESEndpoint: cfg.SESEndpoint,
	})
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	s3Client := awsclient.NewS3(awsCfg, cfg.S3Endpoint)
	assets, err := catalog.NewS3AssetStore(cfg.CatalogBucket, s3Client)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	runner := &catalog.Runner{
		Books:   db,
		Changes: db,
		Imports: db,
		Reader:  &catalog.S3CatalogReader{Bucket: cfg.CatalogBucket, Client: s3Client},
		Builder: catalog.Builder{
			Catalogs:        db,
			Assets:          assets,
			Options:         catalog.Options{SchemaVersion: 1},
			LeaseDuration:   10 * time.Minute,
			MaxWaitDuration: 30 * time.Second,
			PollInterval:    250 * time.Millisecond,
		},
	}
	return &workerRuntime{
		cfg:      cfg,
		db:       db,
		s3Client: s3Client,
		sqsQueue: cfg.CatalogBuildQueueURL,
		runner:   runner,
	}, nil
}

func (w *workerRuntime) handle(ctx context.Context, event events.SQSEvent) error {
	ctx = logging.WithInvocation(ctx)
	for _, record := range event.Records {
		var job catalog.BuildJob
		if err := json.Unmarshal([]byte(record.Body), &job); err != nil {
			return fmt.Errorf("decode catalog job: %w", err)
		}
		ctx := logging.With(ctx, "message_id", record.MessageId, "songbook_id", job.SongbookID)
		var err error
		if job.Compaction {
			_, err = w.runner.CompactSongbook(ctx, job.SongbookID)
		} else if strings.TrimSpace(job.ManifestKey) != "" {
			err = buildFromManifestWithClient(ctx, w.runner, w.s3Client, w.cfg.CatalogBucket, job.SongbookID, job.ManifestKey, job.PruneMissing, job.JobGeneration)
		} else {
			_, err = w.runner.CompactSongbook(ctx, job.SongbookID)
		}
		if err != nil {
			logging.FromContext(ctx).Error("catalog job failed", "compaction", job.Compaction, "error", err)
			return err
		}
	}
	return nil
}

func main() {
	logging.Init("catalog-worker")
	ctx := context.Background()
	if os.Getenv("AWS_LAMBDA_FUNCTION_NAME") != "" {
		rt, err := initRuntime(ctx)
		if err != nil {
			logging.Fatal("init runtime", "error", err)
		}
		lambda.Start(rt.handle)
		return
	}

	poll := flag.Bool("poll", false, "poll the catalog build SQS queue continuously")
	songbookID := flag.String("songbook", "", "songbook ID to build catalog for")
	flag.Parse()

	if !*poll && strings.TrimSpace(*songbookID) == "" {
		fmt.Println("Usage: catalog-worker [-poll] [-songbook <songbook-id>]")
		os.Exit(1)
	}

	rt, err := initRuntime(ctx)
	if err != nil {
		logging.Fatal("init runner", "error", err)
	}
	defer rt.db.Close()

	if *poll {
		if rt.sqsQueue == "" {
			logging.Fatal("CATALOG_BUILD_QUEUE_URL is required to poll")
		}
		awsCfg, err := awsclient.Load(ctx, awsclient.Config{
			Region:      rt.cfg.AWSRegion,
			S3Endpoint:  rt.cfg.S3Endpoint,
			SQSEndpoint: rt.cfg.SQSEndpoint,
			SESEndpoint: rt.cfg.SESEndpoint,
		})
		if err != nil {
			logging.Fatal("load aws config", "error", err)
		}
		sqsc := awsclient.NewSQS(awsCfg, rt.cfg.SQSEndpoint)
		slog.Info("polling SQS for catalog build jobs")
		if err := awsclient.PollSQS(ctx, sqsc, rt.sqsQueue, "catalog-worker", rt.handle); err != nil {
			logging.Fatal("poll SQS", "error", err)
		}
		return
	}

	slog.Info("starting catalog compaction", "songbook_id", *songbookID)
	version, err := rt.runner.CompactSongbook(ctx, *songbookID)
	if err != nil {
		logging.Fatal("compact songbook failed", "songbook_id", *songbookID, "error", err)
	}
	if version == nil {
		slog.Info("no pending catalog changes", "songbook_id", *songbookID)
		return
	}
	slog.Info("catalog version is ready", "songbook_id", *songbookID, "catalog_version_id", version.ID, "song_count", version.SongCount, "asset_prefix", version.AssetPrefix)
}

type manifestRef struct {
	bucket     string
	key        string
	jobID      string
	songbookID string
}

func buildFromManifestWithClient(ctx context.Context, runner *catalog.Runner, client s3ManifestAPI, bucket, songbookID, key string, jobPruneMissing bool, jobGeneration int64) error {
	ref := manifestRef{
		bucket:     bucket,
		key:        key,
		jobID:      strings.TrimSuffix(strings.TrimPrefix(key, "imports/"), ".json"),
		songbookID: songbookID,
	}
	storedJob, done, err := checkExistingImportJob(ctx, runner, client, ref)
	if err != nil || done {
		return err
	}

	manifest, done, err := fetchSourceManifest(ctx, runner, client, ref)
	if err != nil || done {
		return err
	}

	pruneMissing := jobPruneMissing
	if manifest.PruneMissing != nil {
		pruneMissing = *manifest.PruneMissing
	}

	gen, err := resolveCatalogGeneration(ctx, runner, storedJob, ref, jobGeneration)
	if err != nil {
		return err
	}

	pubOpts := store.PublicationOptions{
		JobGeneration:  gen,
		JobID:          ref.jobID,
		ProcessedSongs: len(manifest.Songs),
	}
	if _, err := runner.BuildManifestCatalog(ctx, songbookID, manifest.Songs, pruneMissing, pubOpts); err != nil {
		return handleManifestBuildError(ctx, runner, client, ref, err)
	}
	return deleteSourceManifest(ctx, client, ref, "delete source manifest")
}

func checkExistingImportJob(ctx context.Context, runner *catalog.Runner, client s3ManifestAPI, ref manifestRef) (*models.ImportJob, bool, error) {
	if runner.Imports == nil {
		return nil, false, nil
	}
	job, getErr := runner.Imports.GetImportJob(ctx, ref.jobID)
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
		return nil, true, deleteSourceManifest(ctx, client, ref, "delete completed source manifest")
	}
	if job.Status == models.ImportJobFailed {
		logging.FromContext(ctx).Info("import is terminal failed; skipping manifest build", "job_id", ref.jobID)
		return nil, true, deleteSourceManifest(ctx, client, ref, "delete failed source manifest")
	}
	return job, false, nil
}

func fetchSourceManifest(ctx context.Context, runner *catalog.Runner, client s3ManifestAPI, ref manifestRef) (*sourceManifest, bool, error) {
	obj, err := client.GetObject(ctx, &s3.GetObjectInput{Bucket: &ref.bucket, Key: &ref.key})
	if err != nil {
		// If S3 returns an error (e.g. manifest deleted because job completed previously or concurrently),
		// reload receipt to check if the job was completed or terminal.
		if isTerminalImportJob(ctx, runner, ref.jobID) {
			return nil, true, nil
		}
		return nil, false, fmt.Errorf("read source manifest: %w", err)
	}
	body, readErr := io.ReadAll(obj.Body)
	obj.Body.Close()
	if readErr != nil {
		return nil, false, fmt.Errorf("read source manifest: %w", readErr)
	}
	var manifest sourceManifest
	if err := json.Unmarshal(body, &manifest); err != nil {
		return nil, true, rejectMalformedManifest(ctx, runner, client, ref, err)
	}
	normalizeManifestSongs(manifest.Songs, ref.songbookID)
	return &manifest, false, nil
}

// A manifest that fails to decode never succeeds on redelivery, so fail the job and
// acknowledge instead of cycling through SQS retries into the DLQ.
func rejectMalformedManifest(ctx context.Context, runner *catalog.Runner, client s3ManifestAPI, ref manifestRef, decodeErr error) error {
	if runner.Imports != nil {
		err := runner.Imports.FailImportJob(ctx, ref.jobID, malformedManifestReason)
		if err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, store.ErrImportJobAlreadyCompleted) && !errors.Is(err, store.ErrImportJobTerminal) {
			return fmt.Errorf("record malformed source manifest: %w", err)
		}
	}
	log := logging.FromContext(ctx).With("job_id", ref.jobID, "songbook_id", ref.songbookID)
	log.Warn("rejected malformed source manifest", "error", decodeErr)
	if err := deleteSourceManifest(ctx, client, ref, "delete malformed source manifest"); err != nil {
		log.Warn("failed to delete malformed source manifest; catalog-gc sweeps it after the grace period", "error", err)
	}
	return nil
}

func isTerminalImportJob(ctx context.Context, runner *catalog.Runner, jobID string) bool {
	if runner.Imports == nil {
		return false
	}
	latest, err := runner.Imports.GetImportJob(ctx, jobID)
	return err == nil && latest != nil && (latest.Status == models.ImportJobCompleted || latest.Status == models.ImportJobFailed)
}

// normalizeManifestSongs derives a missing song ID from (fingerprint, nth
// occurrence of that fingerprint) instead of the manifest position, so adding,
// removing, or reordering other songs keeps the IDs the Player maps to files.
func normalizeManifestSongs(songs []*models.Song, songbookID string) {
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

func resolveCatalogGeneration(ctx context.Context, runner *catalog.Runner, storedJob *models.ImportJob, ref manifestRef, jobGeneration int64) (int64, error) {
	gen := jobGeneration
	if gen == 0 && storedJob != nil {
		gen = storedJob.Generation
	}
	if gen != 0 {
		return gen, nil
	}
	// Legacy job queued before generation tracking was introduced.
	// Allocate a sequential generation from Songbooks and persist it durably.
	if runner.Books == nil || runner.Imports == nil {
		return 0, fmt.Errorf("cannot publish legacy import %s without durable generation assignment", ref.jobID)
	}
	allocatedGen, allocErr := runner.Books.NextCatalogGeneration(ctx, ref.songbookID)
	if allocErr != nil {
		return 0, fmt.Errorf("allocate legacy catalog generation: %w", allocErr)
	}
	assignedGen, assignErr := runner.Imports.AssignImportJobGeneration(ctx, ref.jobID, allocatedGen)
	if assignErr != nil {
		return 0, fmt.Errorf("persist legacy catalog generation: %w", assignErr)
	}
	if storedJob != nil {
		storedJob.Generation = assignedGen
	}
	return assignedGen, nil
}

func handleManifestBuildError(ctx context.Context, runner *catalog.Runner, client s3ManifestAPI, ref manifestRef, err error) error {
	switch {
	case errors.Is(err, store.ErrImportJobAlreadyCompleted):
		logging.FromContext(ctx).Info("import already completed; acknowledging redelivery", "job_id", ref.jobID)
		return deleteSourceManifest(ctx, client, ref, "delete completed source manifest")
	case errors.Is(err, store.ErrImportJobTerminal):
		logging.FromContext(ctx).Warn("import is terminal failed; discarding", "job_id", ref.jobID)
		return deleteSourceManifest(ctx, client, ref, "delete failed source manifest")
	case errors.Is(err, store.ErrPublicationSuperseded):
		logging.FromContext(ctx).Warn("import was superseded by newer catalog publication; marking failed", "job_id", ref.jobID, "songbook_id", ref.songbookID)
		if runner.Imports != nil {
			if failErr := runner.Imports.FailImportJob(ctx, ref.jobID, "import superseded by newer catalog publication"); failErr != nil {
				return fmt.Errorf("record import job supersession: %w", failErr)
			}
		}
		return deleteSourceManifest(ctx, client, ref, "delete superseded source manifest")
	default:
		// Base version conflict (or transient storage error): preserve manifest in S3 and return error for SQS retry.
		return err
	}
}

func deleteSourceManifest(ctx context.Context, client s3ManifestAPI, ref manifestRef, action string) error {
	if _, err := client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &ref.bucket, Key: &ref.key}); err != nil {
		return fmt.Errorf("%s: %w", action, err)
	}
	return nil
}
