// Command youtube-catalog-updater fetches YouTube karaoke creator catalogs from karaokenerds.com
// and publishes compact per-creator JSON indexes + manifest.json to S3 under reference/catalogs/.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/service/cloudfront"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"micup.live/server/internal/awsclient"
	"micup.live/server/internal/karaokenerds"
	"micup.live/server/internal/logging"
)

type runConfig struct {
	Bucket                   string
	Region                   string
	S3Endpoint               string
	CloudFrontDistributionID string
	OutDir                   string
	BaseURL                  string
	MaxPages                 int
	Delay                    time.Duration
	DryRun                   bool
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func run(ctx context.Context, cfg runConfig) error {
	if cfg.Bucket != "" && !cfg.DryRun && cfg.MaxPages > 0 {
		return fmt.Errorf("refusing S3 publish when -max-pages=%d (>0); use -dry-run or -bucket \"\" with -out-dir", cfg.MaxPages)
	}
	start := time.Now()
	logf := logging.Logf(logging.FromContext(ctx), slog.LevelInfo)

	manifest, catalogs, err := karaokenerds.FetchCreatorCatalogs(ctx, karaokenerds.FetchOptions{
		BaseURL:   cfg.BaseURL,
		PageDelay: cfg.Delay,
		MaxPages:  cfg.MaxPages,
		Logf:      logf,
	})
	if err != nil {
		return fmt.Errorf("fetch creator catalogs: %w", err)
	}

	var s3c *s3.Client
	var cfc *cloudfront.Client
	if cfg.Bucket != "" {
		s3Endpoint := cfg.S3Endpoint
		if !strings.Contains(strings.ToLower(cfg.Bucket), "local") &&
			(strings.Contains(s3Endpoint, "127.0.0.1") || strings.Contains(s3Endpoint, "localhost")) {
			s3Endpoint = ""
		}
		awsCfg, err := awsclient.Load(ctx, awsclient.Config{
			Region:     cfg.Region,
			S3Endpoint: s3Endpoint,
		})
		if err != nil {
			return fmt.Errorf("load aws config: %w", err)
		}
		s3c = awsclient.NewS3(awsCfg, s3Endpoint)
		if cfg.CloudFrontDistributionID != "" {
			cfc = cloudfront.NewFromConfig(awsCfg)
		}
	}

	err = karaokenerds.PublishCreatorCatalogs(ctx, manifest, catalogs, karaokenerds.PublishOptions{
		Bucket:                   cfg.Bucket,
		S3Client:                 s3c,
		CloudFrontClient:         cfc,
		CloudFrontDistributionID: cfg.CloudFrontDistributionID,
		OutDir:                   cfg.OutDir,
		DryRun:                   cfg.DryRun,
		Logf:                     logf,
	})
	if err != nil {
		return fmt.Errorf("publish creator catalogs: %w", err)
	}

	totalTracks := 0
	for _, c := range catalogs {
		totalTracks += len(c.Tracks)
	}
	logging.FromContext(ctx).Info("completed youtube catalog update",
		"creators", len(catalogs), "tracks", totalTracks, "elapsed", time.Since(start).Round(time.Millisecond))
	return nil
}

func main() {
	logging.Init("youtube-catalog-updater")
	ctx := context.Background()

	if os.Getenv("AWS_LAMBDA_FUNCTION_NAME") != "" {
		bucket := envOrDefault("REFERENCE_S3_BUCKET", os.Getenv("CATALOG_ASSET_BUCKET"))
		if bucket == "" {
			logging.Fatal("REFERENCE_S3_BUCKET or CATALOG_ASSET_BUCKET is required")
		}
		cfg := runConfig{
			Bucket:                   bucket,
			Region:                   envOrDefault("AWS_REGION", "us-east-2"),
			S3Endpoint:               strings.TrimSpace(os.Getenv("S3_ENDPOINT")),
			CloudFrontDistributionID: strings.TrimSpace(os.Getenv("CLOUDFRONT_DISTRIBUTION_ID")),
			Delay:                    karaokenerds.DefaultPageDelay,
			DryRun:                   os.Getenv("DRY_RUN") == "true",
		}
		lambda.Start(func(ctx context.Context) error {
			return run(logging.WithInvocation(ctx), cfg)
		})
		return
	}

	bucket := flag.String("bucket", envOrDefault("REFERENCE_S3_BUCKET", os.Getenv("CATALOG_ASSET_BUCKET")), "S3 bucket for reference/catalogs/ upload")
	region := flag.String("region", envOrDefault("AWS_REGION", "us-east-2"), "AWS region")
	s3Endpoint := flag.String("s3-endpoint", strings.TrimSpace(os.Getenv("S3_ENDPOINT")), "Optional S3 endpoint override")
	cfID := flag.String("cloudfront-id", strings.TrimSpace(os.Getenv("CLOUDFRONT_DISTRIBUTION_ID")), "Optional CloudFront distribution ID to invalidate /reference/catalogs/*")
	outDir := flag.String("out-dir", "", "Optional local directory to write manifest.json and creators/*.json.gz")
	baseURL := flag.String("base-url", karaokenerds.DefaultBaseURL, "KaraokeNerds base URL")
	maxPages := flag.Int("max-pages", 0, "Optional page limit for BrowseJson (0 = all pages)")
	delay := flag.Duration("delay", karaokenerds.DefaultPageDelay, "Delay between BrowseJson page requests")
	dryRun := flag.Bool("dry-run", false, "Fetch and build without uploading to S3 or writing files")
	flag.Parse()

	cfg := runConfig{
		Bucket:                   *bucket,
		Region:                   *region,
		S3Endpoint:               *s3Endpoint,
		CloudFrontDistributionID: *cfID,
		OutDir:                   *outDir,
		BaseURL:                  *baseURL,
		MaxPages:                 *maxPages,
		Delay:                    *delay,
		DryRun:                   *dryRun,
	}
	if err := run(ctx, cfg); err != nil {
		logging.Fatal("youtube-catalog-updater failed", "error", err)
	}
}
