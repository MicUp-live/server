// Command kv-catalog-updater fetches Karaoke Version (Recisio) catalogs directly from
// karaoke-version.com (preserving KV<id> track codes) and publishes to S3 under reference/catalogs/.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/service/cloudfront"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"micup.live/server/internal/awsclient"
	"micup.live/server/internal/karaokenerds"
	"micup.live/server/internal/karaokeversion"
)

type runConfig struct {
	Mode                     string
	Bucket                   string
	Region                   string
	S3Endpoint               string
	CloudFrontDistributionID string
	OutDir                   string
	CheckpointFile           string
	BaseURL                  string
	Workers                  int
	Delay                    time.Duration
	MaxArtists               int
	DryRun                   bool
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func initAWS(ctx context.Context, cfg runConfig) (karaokenerds.S3API, karaokenerds.CloudFrontInvalidator, error) {
	if cfg.Bucket == "" {
		return nil, nil, nil
	}
	awsCfg, err := awsclient.Load(ctx, awsclient.Config{
		Region:     cfg.Region,
		S3Endpoint: cfg.S3Endpoint,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("load aws config: %w", err)
	}
	s3c := awsclient.NewS3(awsCfg, cfg.S3Endpoint)
	var cfc karaokenerds.CloudFrontInvalidator
	if cfg.CloudFrontDistributionID != "" {
		cfc = cloudfront.NewFromConfig(awsCfg)
	}
	return s3c, cfc, nil
}

func run(ctx context.Context, cfg runConfig) error {
	if cfg.Bucket != "" && !cfg.DryRun && cfg.MaxArtists > 0 {
		return fmt.Errorf("refusing S3 publish when -max-artists=%d (>0); use -dry-run or -bucket \"\" with -out-dir", cfg.MaxArtists)
	}
	start := time.Now()
	logf := func(format string, args ...any) {
		log.Printf(format, args...)
	}

	s3c, cfc, err := initAWS(ctx, cfg)
	if err != nil {
		return err
	}

	var cat *karaokeversion.ProviderCatalog
	switch cfg.Mode {
	case "backfill":
		cat, err = runBackfill(ctx, cfg, s3c, logf)
	case "incremental", "":
		cat, err = runIncremental(ctx, cfg, s3c, logf)
	default:
		return fmt.Errorf("unknown mode %q (expected incremental or backfill)", cfg.Mode)
	}
	if err != nil {
		return err
	}

	err = karaokeversion.PublishProviderCatalog(ctx, cat, karaokeversion.PublishOptions{
		Bucket:                   cfg.Bucket,
		S3Client:                 s3c,
		CloudFrontClient:         cfc,
		CloudFrontDistributionID: cfg.CloudFrontDistributionID,
		OutDir:                   cfg.OutDir,
		DryRun:                   cfg.DryRun,
		Logf:                     logf,
	})
	if err != nil {
		return fmt.Errorf("publish karaoke-version catalog: %w", err)
	}

	log.Printf("completed kv-catalog-updater (mode=%s): tracks=%d elapsed=%v",
		cfg.Mode, len(cat.Tracks), time.Since(start).Round(time.Millisecond))
	return nil
}

func runIncremental(ctx context.Context, cfg runConfig, s3c karaokenerds.S3API, logf func(string, ...any)) (*karaokeversion.ProviderCatalog, error) {
	existing, err := karaokeversion.LoadExistingTracksFromS3(ctx, s3c, cfg.Bucket)
	if err != nil {
		return nil, fmt.Errorf("load existing S3 catalog: %w", err)
	}
	logf("loaded %d existing tracks from S3", len(existing))
	return karaokeversion.IncrementalUpdate(ctx, existing, karaokeversion.FetchOptions{
		BaseURL: cfg.BaseURL,
		Delay:   cfg.Delay,
		Logf:    logf,
	})
}

func runBackfill(ctx context.Context, cfg runConfig, s3c karaokenerds.S3API, logf func(string, ...any)) (*karaokeversion.ProviderCatalog, error) {
	cp, saveFn, err := loadCheckpoint(ctx, cfg, s3c)
	if err != nil {
		return nil, err
	}
	return karaokeversion.Backfill(ctx, karaokeversion.FetchOptions{
		BaseURL:        cfg.BaseURL,
		Workers:        cfg.Workers,
		Delay:          cfg.Delay,
		MaxArtists:     cfg.MaxArtists,
		Logf:           logf,
		Checkpoint:     cp,
		SaveCheckpoint: saveFn,
	})
}

func loadCheckpoint(ctx context.Context, cfg runConfig, s3c karaokenerds.S3API) (*karaokeversion.BackfillCheckpoint, func(context.Context, *karaokeversion.BackfillCheckpoint) error, error) {
	if cfg.CheckpointFile != "" {
		return loadLocalCheckpoint(cfg.CheckpointFile)
	}
	if s3c != nil && cfg.Bucket != "" && !cfg.DryRun {
		return loadS3Checkpoint(ctx, s3c, cfg.Bucket)
	}
	return nil, nil, nil
}

func loadLocalCheckpoint(path string) (*karaokeversion.BackfillCheckpoint, func(context.Context, *karaokeversion.BackfillCheckpoint) error, error) {
	var cp *karaokeversion.BackfillCheckpoint
	data, err := os.ReadFile(path)
	if err == nil {
		var loaded karaokeversion.BackfillCheckpoint
		if err := json.Unmarshal(data, &loaded); err != nil {
			return nil, nil, fmt.Errorf("decode checkpoint %s: %w", path, err)
		}
		cp = &loaded
	} else if !os.IsNotExist(err) {
		return nil, nil, err
	}

	save := func(_ context.Context, next *karaokeversion.BackfillCheckpoint) error {
		dir := filepath.Dir(path)
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
		raw, err := json.Marshal(next)
		if err != nil {
			return err
		}
		tmp, err := os.CreateTemp(dir, ".kv-checkpoint-*.tmp")
		if err != nil {
			return err
		}
		tmpName := tmp.Name()
		if _, err := tmp.Write(raw); err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
			return err
		}
		if err := tmp.Close(); err != nil {
			_ = os.Remove(tmpName)
			return err
		}
		return os.Rename(tmpName, path)
	}
	return cp, save, nil
}

func loadS3Checkpoint(ctx context.Context, s3c karaokenerds.S3API, bucket string) (*karaokeversion.BackfillCheckpoint, func(context.Context, *karaokeversion.BackfillCheckpoint) error, error) {
	cp, err := karaokeversion.LoadCheckpointFromS3(ctx, s3c, bucket)
	if err != nil {
		return nil, nil, fmt.Errorf("load S3 checkpoint: %w", err)
	}
	save := func(ctx context.Context, next *karaokeversion.BackfillCheckpoint) error {
		return karaokeversion.SaveCheckpointToS3(ctx, s3c, bucket, next)
	}
	return cp, save, nil
}

// Keep unused s3 import satisfied if initAWS changes; s3.Client is returned via awsclient.NewS3.
var _ *s3.Client

func main() {
	ctx := context.Background()

	if os.Getenv("AWS_LAMBDA_FUNCTION_NAME") != "" {
		bucket := envOrDefault("REFERENCE_S3_BUCKET", os.Getenv("CATALOG_ASSET_BUCKET"))
		if bucket == "" {
			log.Fatal("kv-catalog-updater: REFERENCE_S3_BUCKET or CATALOG_ASSET_BUCKET is required")
		}
		cfg := runConfig{
			Mode:                     "incremental",
			Bucket:                   bucket,
			Region:                   envOrDefault("AWS_REGION", "us-east-2"),
			S3Endpoint:               strings.TrimSpace(os.Getenv("S3_ENDPOINT")),
			CloudFrontDistributionID: strings.TrimSpace(os.Getenv("CLOUDFRONT_DISTRIBUTION_ID")),
			Delay:                    karaokeversion.DefaultPageDelay,
			DryRun:                   os.Getenv("DRY_RUN") == "true",
		}
		lambda.Start(func(ctx context.Context) error {
			return run(ctx, cfg)
		})
		return
	}

	mode := flag.String("mode", "incremental", "Execution mode: incremental or backfill")
	bucket := flag.String("bucket", envOrDefault("REFERENCE_S3_BUCKET", os.Getenv("CATALOG_ASSET_BUCKET")), "S3 bucket for reference/catalogs/ upload")
	region := flag.String("region", envOrDefault("AWS_REGION", "us-east-2"), "AWS region")
	s3Endpoint := flag.String("s3-endpoint", strings.TrimSpace(os.Getenv("S3_ENDPOINT")), "Optional S3 endpoint override")
	cfID := flag.String("cloudfront-id", strings.TrimSpace(os.Getenv("CLOUDFRONT_DISTRIBUTION_ID")), "Optional CloudFront distribution ID to invalidate /reference/catalogs/*")
	outDir := flag.String("out-dir", "", "Optional local directory to write manifest.json and providers/karaoke-version.json.gz")
	checkpoint := flag.String("checkpoint", "", "Optional local JSON checkpoint path for resumable backfill")
	baseURL := flag.String("base-url", karaokeversion.DefaultBaseURL, "Karaoke Version base URL")
	workers := flag.Int("workers", karaokeversion.DefaultWorkers, "Concurrent workers for backfill")
	delay := flag.Duration("delay", karaokeversion.DefaultPageDelay, "Polite delay between HTTP requests per worker")
	maxArtists := flag.Int("max-artists", 0, "Optional artist limit for backfill testing (0 = all)")
	dryRun := flag.Bool("dry-run", false, "Fetch and build without uploading to S3 or writing files")
	flag.Parse()

	cfg := runConfig{
		Mode:                     *mode,
		Bucket:                   *bucket,
		Region:                   *region,
		S3Endpoint:               *s3Endpoint,
		CloudFrontDistributionID: *cfID,
		OutDir:                   *outDir,
		CheckpointFile:           *checkpoint,
		BaseURL:                  *baseURL,
		Workers:                  *workers,
		Delay:                    *delay,
		MaxArtists:               *maxArtists,
		DryRun:                   *dryRun,
	}
	if err := run(ctx, cfg); err != nil {
		log.Fatal(err)
	}
}
