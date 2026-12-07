package karaokeversion

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"micup.live/server/internal/karaokenerds"
)

const (
	ProviderS3Key    = "reference/catalogs/providers/karaoke-version.json.gz"
	CheckpointS3Key  = "reference/catalogs/_state/kv-backfill.json"
	DefaultMinTracks = 50000
)

// PublishOptions configures writing karaoke-version.json.gz and updating manifest.json.
type PublishOptions struct {
	Bucket                   string
	S3Client                 karaokenerds.S3API
	CloudFrontClient         karaokenerds.CloudFrontInvalidator
	CloudFrontDistributionID string
	OutDir                   string
	DryRun                   bool
	MinTracks                int // 0 = DefaultMinTracks, <0 = disabled
	Logf                     func(format string, args ...any)
}

// LoadExistingTracksFromS3 reads reference/catalogs/providers/karaoke-version.json.gz if present.
// Returns (nil, nil) if not found in S3; fails on any non-404 error.
func LoadExistingTracksFromS3(ctx context.Context, s3c karaokenerds.S3API, bucket string) ([]Track, error) {
	if s3c == nil || bucket == "" {
		return nil, nil
	}
	out, err := s3c.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(ProviderS3Key),
	})
	if err != nil {
		if karaokenerds.IsS3NotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	defer out.Body.Close()

	gr, err := gzip.NewReader(out.Body)
	if err != nil {
		return nil, fmt.Errorf("gunzip %s: %w", ProviderS3Key, err)
	}
	defer gr.Close()

	var cat ProviderCatalog
	if err := json.NewDecoder(gr).Decode(&cat); err != nil {
		return nil, fmt.Errorf("decode %s: %w", ProviderS3Key, err)
	}

	tracks := make([]Track, 0, len(cat.Tracks))
	for _, row := range cat.Tracks {
		if len(row) < 4 {
			continue
		}
		code, _ := row[0].(string)
		artist, _ := row[1].(string)
		title, _ := row[2].(string)
		u, _ := row[3].(string)
		if code != "" && artist != "" && title != "" && u != "" {
			tracks = append(tracks, Track{Code: code, Artist: artist, Title: title, URL: u})
		}
	}
	return tracks, nil
}

// LoadCheckpointFromS3 loads reference/catalogs/_state/kv-backfill.json if present.
func LoadCheckpointFromS3(ctx context.Context, s3c karaokenerds.S3API, bucket string) (*BackfillCheckpoint, error) {
	if s3c == nil || bucket == "" {
		return nil, nil
	}
	out, err := s3c.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(CheckpointS3Key),
	})
	if err != nil {
		if karaokenerds.IsS3NotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	defer out.Body.Close()

	var cp BackfillCheckpoint
	if err := json.NewDecoder(out.Body).Decode(&cp); err != nil {
		return nil, err
	}
	return &cp, nil
}

// SaveCheckpointToS3 persists reference/catalogs/_state/kv-backfill.json.
func SaveCheckpointToS3(ctx context.Context, s3c karaokenerds.S3API, bucket string, cp *BackfillCheckpoint) error {
	if s3c == nil || bucket == "" {
		return nil
	}
	raw, err := json.Marshal(cp)
	if err != nil {
		return err
	}
	_, err = s3c.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(bucket),
		Key:         aws.String(CheckpointS3Key),
		Body:        bytes.NewReader(raw),
		ContentType: aws.String("application/json"),
	})
	return err
}

// PublishProviderCatalog writes karaoke-version.json.gz and updates manifest.json's providers array
// while preserving existing creators.
func PublishProviderCatalog(ctx context.Context, cat *ProviderCatalog, opts PublishOptions) error {
	logf := opts.Logf
	if logf == nil {
		logf = func(string, ...any) {
			// No-op default logger when caller omits Logf.
		}
	}

	hasS3Target := opts.S3Client != nil && opts.Bucket != ""
	manifest, err := resolveManifestForPublish(ctx, cat, opts, hasS3Target)
	if err != nil {
		return err
	}

	if opts.OutDir != "" && !opts.DryRun {
		if err := writeLocalProviderCatalog(opts.OutDir, manifest, cat); err != nil {
			return err
		}
		logf("wrote %s (%d tracks) and manifest.json to %s", ProviderSlug, len(cat.Tracks), opts.OutDir)
	}

	if !hasS3Target {
		return nil
	}
	if opts.DryRun {
		logf("[dry-run] would upload %s (%d tracks) to s3://%s/%s", ProviderSlug, len(cat.Tracks), opts.Bucket, ProviderS3Key)
		return nil
	}

	if err := uploadProviderToS3(ctx, opts.S3Client, opts.Bucket, manifest, cat); err != nil {
		return err
	}
	logf("uploaded %s (%d tracks) and %s to s3://%s", ProviderS3Key, len(cat.Tracks), karaokenerds.ManifestS3Key, opts.Bucket)

	if err := karaokenerds.InvalidateCloudFront(ctx, opts.CloudFrontClient, opts.CloudFrontDistributionID); err != nil {
		return err
	}
	if opts.CloudFrontClient != nil && strings.TrimSpace(opts.CloudFrontDistributionID) != "" {
		logf("created CloudFront invalidation for /reference/catalogs/* on %s", opts.CloudFrontDistributionID)
	}
	return nil
}

func resolveManifestForPublish(ctx context.Context, cat *ProviderCatalog, opts PublishOptions, hasS3Target bool) (*karaokenerds.CatalogManifest, error) {
	if !hasS3Target || opts.DryRun {
		return mergeProviderIntoManifest(nil, cat), nil
	}
	if err := checkProviderSanity(cat, opts.MinTracks); err != nil {
		return nil, err
	}
	existing, err := karaokenerds.FetchExistingManifest(ctx, opts.S3Client, opts.Bucket)
	if err != nil {
		return nil, fmt.Errorf("read existing %s: %w", karaokenerds.ManifestS3Key, err)
	}
	return mergeProviderIntoManifest(existing, cat), nil
}

func checkProviderSanity(cat *ProviderCatalog, minTracks int) error {
	floor := minTracks
	if floor == 0 {
		floor = DefaultMinTracks
	}
	if floor > 0 && len(cat.Tracks) < floor {
		return fmt.Errorf("sanity guard: %s track count %d below minimum %d; refusing S3 publish", ProviderSlug, len(cat.Tracks), floor)
	}
	return nil
}

func mergeProviderIntoManifest(existing *karaokenerds.CatalogManifest, cat *ProviderCatalog) *karaokenerds.CatalogManifest {
	out := &karaokenerds.CatalogManifest{
		Version:     1,
		GeneratedAt: cat.UpdatedAt,
		Attribution: "Community catalog metadata and links courtesy of KaraokeNerds (https://karaokenerds.com)",
		Creators:    []karaokenerds.ManifestEntry{},
		Providers:   []karaokenerds.ManifestEntry{},
	}
	if existing != nil {
		out.Version = existing.Version
		if existing.Attribution != "" {
			out.Attribution = existing.Attribution
		}
		out.Creators = append([]karaokenerds.ManifestEntry(nil), existing.Creators...)
		for _, p := range existing.Providers {
			if p.Slug != ProviderSlug {
				out.Providers = append(out.Providers, p)
			}
		}
	}

	out.Providers = append(out.Providers, karaokenerds.ManifestEntry{
		Slug:       ProviderSlug,
		Name:       ProviderName,
		Kind:       "provider",
		TrackCount: len(cat.Tracks),
		UpdatedAt:  cat.UpdatedAt,
		File:       "providers/" + ProviderSlug + ".json.gz",
	})
	sort.Slice(out.Providers, func(i, j int) bool {
		return strings.ToLower(out.Providers[i].Name) < strings.ToLower(out.Providers[j].Name)
	})
	return out
}

func uploadProviderToS3(ctx context.Context, s3c karaokenerds.S3API, bucket string, manifest *karaokenerds.CatalogManifest, cat *ProviderCatalog) error {
	gz, err := karaokenerds.MarshalGzipJSON(cat)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", ProviderSlug, err)
	}
	_, err = s3c.PutObject(ctx, &s3.PutObjectInput{
		Bucket:          aws.String(bucket),
		Key:             aws.String(ProviderS3Key),
		Body:            bytes.NewReader(gz),
		ContentType:     aws.String("application/json"),
		ContentEncoding: aws.String("gzip"),
		CacheControl:    aws.String("public, max-age=300"),
	})
	if err != nil {
		return fmt.Errorf("upload %s: %w", ProviderS3Key, err)
	}

	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal manifest: %w", err)
	}
	_, err = s3c.PutObject(ctx, &s3.PutObjectInput{
		Bucket:       aws.String(bucket),
		Key:          aws.String(karaokenerds.ManifestS3Key),
		Body:         bytes.NewReader(manifestBytes),
		ContentType:  aws.String("application/json"),
		CacheControl: aws.String("public, max-age=300"),
	})
	if err != nil {
		return fmt.Errorf("upload %s: %w", karaokenerds.ManifestS3Key, err)
	}
	return nil
}

func writeLocalProviderCatalog(outDir string, manifest *karaokenerds.CatalogManifest, cat *ProviderCatalog) error {
	providersDir := filepath.Join(outDir, "providers")
	if err := os.MkdirAll(providersDir, 0755); err != nil {
		return fmt.Errorf("create %s: %w", providersDir, err)
	}
	gz, err := karaokenerds.MarshalGzipJSON(cat)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", ProviderSlug, err)
	}
	if err := os.WriteFile(filepath.Join(providersDir, ProviderSlug+".json.gz"), gz, 0644); err != nil {
		return fmt.Errorf("write %s.json.gz: %w", ProviderSlug, err)
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal manifest: %w", err)
	}
	return os.WriteFile(filepath.Join(outDir, "manifest.json"), manifestBytes, 0644)
}
