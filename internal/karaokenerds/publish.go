package karaokenerds

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudfront"
	cftypes "github.com/aws/aws-sdk-go-v2/service/cloudfront/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

const (
	CatalogsS3Prefix   = "reference/catalogs"
	ManifestS3Key      = "reference/catalogs/manifest.json"
	DefaultMinCreators = 50
	DefaultMinTracks   = 10000
)

// S3API is the subset of *s3.Client used by PublishCreatorCatalogs.
type S3API interface {
	GetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	PutObject(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	ListObjectsV2(ctx context.Context, params *s3.ListObjectsV2Input, optFns ...func(*s3.Options)) (*s3.ListObjectsV2Output, error)
	DeleteObjects(ctx context.Context, params *s3.DeleteObjectsInput, optFns ...func(*s3.Options)) (*s3.DeleteObjectsOutput, error)
}

// CloudFrontInvalidator is the subset of *cloudfront.Client used by PublishCreatorCatalogs.
type CloudFrontInvalidator interface {
	CreateInvalidation(ctx context.Context, params *cloudfront.CreateInvalidationInput, optFns ...func(*cloudfront.Options)) (*cloudfront.CreateInvalidationOutput, error)
}

// PublishOptions configures writing creator catalogs to S3 (or local disk) and CloudFront invalidation.
type PublishOptions struct {
	Bucket                   string
	S3Client                 S3API
	CloudFrontClient         CloudFrontInvalidator
	CloudFrontDistributionID string
	OutDir                   string // Optional local output directory (used in CLI -out-dir mode)
	DryRun                   bool
	MinCreators              int // Minimum creator count required before overwriting S3 (0 = DefaultMinCreators, <0 = disabled)
	MinTracks                int // Minimum total track count required before overwriting S3 (0 = DefaultMinTracks, <0 = disabled)
	Logf                     func(format string, args ...any)
}

// PublishCreatorCatalogs writes per-creator .json.gz files and manifest.json to S3 under reference/catalogs/
// (and/or local OutDir), preserving existing Providers in manifest.json and pruning stale creator objects.
func PublishCreatorCatalogs(ctx context.Context, manifest *CatalogManifest, catalogs map[string]*CreatorCatalog, opts PublishOptions) error {
	logf := opts.Logf
	if logf == nil {
		logf = func(string, ...any) {
			// No-op default logger when caller omits Logf.
		}
	}

	outManifest := cloneManifest(manifest)
	hasS3Target := opts.S3Client != nil && opts.Bucket != ""

	if hasS3Target && !opts.DryRun {
		if err := checkPublishSanity(catalogs, opts); err != nil {
			return err
		}
		existing, err := FetchExistingManifest(ctx, opts.S3Client, opts.Bucket)
		if err != nil {
			return fmt.Errorf("read existing %s: %w", ManifestS3Key, err)
		}
		if existing != nil && len(existing.Providers) > 0 {
			outManifest.Providers = existing.Providers
		}
	}

	if opts.OutDir != "" && !opts.DryRun {
		if err := writeLocalCatalogs(opts.OutDir, &outManifest, catalogs); err != nil {
			return err
		}
		logf("wrote %d creator catalogs and manifest.json to %s", len(catalogs), opts.OutDir)
	}

	if !hasS3Target {
		return nil
	}
	if opts.DryRun {
		logf("[dry-run] would upload %d creator catalogs and manifest.json to s3://%s/%s/", len(catalogs), opts.Bucket, CatalogsS3Prefix)
		return nil
	}

	expectedKeys, err := uploadCatalogsToS3(ctx, opts.S3Client, opts.Bucket, &outManifest, catalogs)
	if err != nil {
		return err
	}
	logf("uploaded %d creator catalogs and %s to s3://%s", len(catalogs), ManifestS3Key, opts.Bucket)

	pruned, err := pruneStaleCreators(ctx, opts.S3Client, opts.Bucket, expectedKeys)
	if err != nil {
		return fmt.Errorf("prune stale creators: %w", err)
	}
	if pruned > 0 {
		logf("pruned %d stale creator object(s) under %s/creators/", pruned, CatalogsS3Prefix)
	}

	if err := InvalidateCloudFront(ctx, opts.CloudFrontClient, opts.CloudFrontDistributionID); err != nil {
		return err
	}
	if opts.CloudFrontClient != nil && strings.TrimSpace(opts.CloudFrontDistributionID) != "" {
		logf("created CloudFront invalidation for /reference/catalogs/* on %s", opts.CloudFrontDistributionID)
	}
	return nil
}

func cloneManifest(m *CatalogManifest) CatalogManifest {
	out := *m
	out.Creators = append([]ManifestEntry(nil), m.Creators...)
	out.Providers = append([]ManifestEntry(nil), m.Providers...)
	return out
}

func checkPublishSanity(catalogs map[string]*CreatorCatalog, opts PublishOptions) error {
	minCreators := opts.MinCreators
	if minCreators == 0 {
		minCreators = DefaultMinCreators
	}
	minTracks := opts.MinTracks
	if minTracks == 0 {
		minTracks = DefaultMinTracks
	}
	totalTracks := 0
	for _, cat := range catalogs {
		totalTracks += len(cat.Tracks)
	}
	if minCreators > 0 && len(catalogs) < minCreators {
		return fmt.Errorf("sanity guard: creator count %d below minimum %d; refusing S3 publish/prune", len(catalogs), minCreators)
	}
	if minTracks > 0 && totalTracks < minTracks {
		return fmt.Errorf("sanity guard: total tracks %d below minimum %d; refusing S3 publish/prune", totalTracks, minTracks)
	}
	return nil
}

func uploadCatalogsToS3(ctx context.Context, s3c S3API, bucket string, manifest *CatalogManifest, catalogs map[string]*CreatorCatalog) (map[string]struct{}, error) {
	expectedKeys := make(map[string]struct{}, len(catalogs))
	for slug, cat := range catalogs {
		gz, err := MarshalGzipJSON(cat)
		if err != nil {
			return nil, fmt.Errorf("marshal creator %s: %w", slug, err)
		}
		key := fmt.Sprintf("%s/creators/%s.json.gz", CatalogsS3Prefix, slug)
		expectedKeys[key] = struct{}{}
		_, err = s3c.PutObject(ctx, &s3.PutObjectInput{
			Bucket:          aws.String(bucket),
			Key:             aws.String(key),
			Body:            bytes.NewReader(gz),
			ContentType:     aws.String("application/json"),
			ContentEncoding: aws.String("gzip"),
			CacheControl:    aws.String("public, max-age=300"),
		})
		if err != nil {
			return nil, fmt.Errorf("upload %s: %w", key, err)
		}
	}

	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal manifest: %w", err)
	}
	_, err = s3c.PutObject(ctx, &s3.PutObjectInput{
		Bucket:       aws.String(bucket),
		Key:          aws.String(ManifestS3Key),
		Body:         bytes.NewReader(manifestBytes),
		ContentType:  aws.String("application/json"),
		CacheControl: aws.String("public, max-age=300"),
	})
	if err != nil {
		return nil, fmt.Errorf("upload %s: %w", ManifestS3Key, err)
	}
	return expectedKeys, nil
}

// InvalidateCloudFront invalidates /reference/catalogs/* on the given CloudFront distribution.
func InvalidateCloudFront(ctx context.Context, cfc CloudFrontInvalidator, distID string) error {
	if cfc == nil || strings.TrimSpace(distID) == "" {
		return nil
	}
	callerRef := fmt.Sprintf("yt-catalogs-%d", time.Now().UnixNano())
	_, err := cfc.CreateInvalidation(ctx, &cloudfront.CreateInvalidationInput{
		DistributionId: aws.String(distID),
		InvalidationBatch: &cftypes.InvalidationBatch{
			CallerReference: aws.String(callerRef),
			Paths: &cftypes.Paths{
				Quantity: aws.Int32(1),
				Items:    []string{"/reference/catalogs/*"},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("cloudfront invalidation: %w", err)
	}
	return nil
}

// IsS3NotFound reports whether err represents a missing S3 key/object.
func IsS3NotFound(err error) bool {
	var noSuchKey *s3types.NoSuchKey
	if errors.As(err, &noSuchKey) {
		return true
	}
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		code := apiErr.ErrorCode()
		return code == "NoSuchKey" || code == "NotFound"
	}
	return false
}

// FetchExistingManifest reads reference/catalogs/manifest.json from S3, returning (nil, nil) if absent.
func FetchExistingManifest(ctx context.Context, s3c S3API, bucket string) (*CatalogManifest, error) {
	out, err := s3c.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(ManifestS3Key),
	})
	if err != nil {
		if IsS3NotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	defer out.Body.Close()

	var m CatalogManifest
	if err := json.NewDecoder(out.Body).Decode(&m); err != nil {
		return nil, err
	}
	return &m, nil
}

func pruneStaleCreators(ctx context.Context, s3c S3API, bucket string, expectedKeys map[string]struct{}) (int, error) {
	stale, err := listStaleCreatorObjects(ctx, s3c, bucket, expectedKeys)
	if err != nil {
		return 0, err
	}

	pruned := 0
	for i := 0; i < len(stale); i += 1000 {
		end := min(i+1000, len(stale))
		_, err := s3c.DeleteObjects(ctx, &s3.DeleteObjectsInput{
			Bucket: aws.String(bucket),
			Delete: &s3types.Delete{
				Objects: stale[i:end],
				Quiet:   aws.Bool(true),
			},
		})
		if err != nil {
			return pruned, err
		}
		pruned += end - i
	}
	return pruned, nil
}

func listStaleCreatorObjects(ctx context.Context, s3c S3API, bucket string, expectedKeys map[string]struct{}) ([]s3types.ObjectIdentifier, error) {
	prefix := CatalogsS3Prefix + "/creators/"
	paginator := s3.NewListObjectsV2Paginator(s3c, &s3.ListObjectsV2Input{
		Bucket: aws.String(bucket),
		Prefix: aws.String(prefix),
	})

	var stale []s3types.ObjectIdentifier
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, obj := range page.Contents {
			key := aws.ToString(obj.Key)
			if key == "" {
				continue
			}
			if _, keep := expectedKeys[key]; !keep {
				stale = append(stale, s3types.ObjectIdentifier{Key: aws.String(key)})
			}
		}
	}
	return stale, nil
}

func writeLocalCatalogs(outDir string, manifest *CatalogManifest, catalogs map[string]*CreatorCatalog) error {
	creatorsDir := filepath.Join(outDir, "creators")
	if err := os.MkdirAll(creatorsDir, 0755); err != nil {
		return fmt.Errorf("create %s: %w", creatorsDir, err)
	}
	for slug, cat := range catalogs {
		gz, err := MarshalGzipJSON(cat)
		if err != nil {
			return fmt.Errorf("marshal creator %s: %w", slug, err)
		}
		if err := os.WriteFile(filepath.Join(creatorsDir, slug+".json.gz"), gz, 0644); err != nil {
			return fmt.Errorf("write %s.json.gz: %w", slug, err)
		}
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal manifest: %w", err)
	}
	return os.WriteFile(filepath.Join(outDir, "manifest.json"), manifestBytes, 0644)
}

// MarshalGzipJSON marshals v to gzip-compressed JSON.
func MarshalGzipJSON(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	if _, err := gw.Write(raw); err != nil {
		_ = gw.Close()
		return nil, err
	}
	if err := gw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
