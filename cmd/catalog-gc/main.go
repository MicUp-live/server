// Command catalog-gc reports and removes catalog versions no longer referenced by songbooks.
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
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"micup.live/server/internal/account"
	"micup.live/server/internal/awsclient"
	"micup.live/server/internal/config"
	"micup.live/server/internal/logging"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
	"micup.live/server/internal/store/backend"
)

type gcRuntime struct {
	bucket string
	store  backend.Store
	s3c    *s3.Client
}

func initRuntime(ctx context.Context) (*gcRuntime, error) {
	cfg, err := config.LoadWorkerEnvironment()
	if err != nil {
		return nil, fmt.Errorf("load environment: %w", err)
	}
	if cfg.CatalogBucket == "" {
		return nil, fmt.Errorf("CATALOG_ASSET_BUCKET is required")
	}
	s, err := backend.Open(ctx, cfg, false)
	if err != nil {
		return nil, fmt.Errorf("connect to store: %w", err)
	}
	awsCfg, err := awsclient.Load(ctx, awsclient.Config{
		Region:      cfg.AWSRegion,
		S3Endpoint:  cfg.S3Endpoint,
		SQSEndpoint: cfg.SQSEndpoint,
		SESEndpoint: cfg.SESEndpoint,
	})
	if err != nil {
		_ = s.Close()
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	return &gcRuntime{
		bucket: cfg.CatalogBucket,
		store:  s,
		s3c:    awsclient.NewS3(awsCfg, cfg.S3Endpoint),
	}, nil
}

func main() {
	logging.Init("catalog-gc")
	ctx := context.Background()
	if os.Getenv("AWS_LAMBDA_FUNCTION_NAME") != "" {
		rt, err := initRuntime(ctx)
		if err != nil {
			logging.Fatal("init runtime", "error", err)
		}
		grace := 24 * time.Hour
		if g := os.Getenv("GC_GRACE_PERIOD"); g != "" {
			if d, err := time.ParseDuration(g); err == nil {
				grace = d
			} else {
				slog.Warn("invalid GC_GRACE_PERIOD; using default", "value", g, "error", err)
			}
		}
		dryRun := os.Getenv("GC_DRY_RUN") == "true"
		lambda.Start(func(ctx context.Context, in gcInvocation) error {
			ctx = logging.WithInvocation(ctx)
			return dispatchInvocation(ctx, in, func(ctx context.Context) error {
				logging.FromContext(ctx).Info("starting catalog-gc", "dry_run", dryRun, "grace", grace)
				return executeGC(ctx, rt.store, rt.s3c, rt.bucket, dryRun, grace)
			}, func(ctx context.Context) error {
				return runExpiredRowSweep(ctx, rt.store, time.Now().UTC())
			})
		})
		return
	}

	dryRun := flag.Bool("dry-run", true, "report candidates without deleting (default true)")
	grace := flag.Duration("grace", 24*time.Hour, "minimum age before deletion")
	listDeletingAccounts := flag.Bool("list-deleting-accounts", false, "list all accounts currently undergoing deletion")
	recoverDeletingAccounts := flag.Bool("recover-deleting-accounts", false, "resume and complete cascading deletion for all deleting accounts")
	recoverAccount := flag.String("recover-account", "", "resume and complete cascading deletion for a specific user ID")
	sweepExpired := flag.Bool("sweep-expired", false, "delete rows past expires_at (the scheduled "+taskSweepExpired+" task) and exit")
	flag.Parse()

	rt, err := initRuntime(ctx)
	if err != nil {
		logging.Fatal("init runtime", "error", err)
	}
	defer rt.store.Close()

	if *sweepExpired {
		if err := runExpiredRowSweep(ctx, rt.store, time.Now().UTC()); err != nil {
			logging.Fatal("expired-row sweep failed", "error", err)
		}
		return
	}

	opOpts := OperatorOptions{
		ListDeletingAccounts:    *listDeletingAccounts,
		RecoverDeletingAccounts: *recoverDeletingAccounts,
		RecoverAccount:          *recoverAccount,
	}

	if opOpts.ListDeletingAccounts || opOpts.RecoverDeletingAccounts || opOpts.RecoverAccount != "" {
		if err := ExecuteOperatorAction(ctx, rt.store, rt.s3c, rt.bucket, opOpts); err != nil {
			logging.Fatal("operator action failed", "error", err)
		}
		return
	}

	slog.Info("starting catalog-gc", "dry_run", *dryRun, "grace", *grace)
	if err := executeGC(ctx, rt.store, rt.s3c, rt.bucket, *dryRun, *grace); err != nil {
		logging.Fatal("catalog-gc failed", "error", err)
	}
}

type gcStore interface {
	ListSongbooks(ctx context.Context) ([]*models.Songbook, error)
	ListCatalogVersions(ctx context.Context) ([]*models.CatalogVersion, error)
	ListImportJobs(ctx context.Context) ([]*models.ImportJob, error)
	DeleteCatalogVersion(ctx context.Context, id string, leaseToken ...string) error
	DeleteImportJob(ctx context.Context, id string) error
	PurgeCatalogVersion(ctx context.Context, id string, purgeAssets func(assetPrefix string) error, opts ...store.PurgeCatalogOptions) error
	PurgeOrphanCatalogPrefix(ctx context.Context, prefix string, purgeAssets func(assetPrefix string) error, opts ...store.PurgeCatalogOptions) error
}

type s3Client interface {
	ListObjectsV2(ctx context.Context, params *s3.ListObjectsV2Input, optFns ...func(*s3.Options)) (*s3.ListObjectsV2Output, error)
	DeleteObject(ctx context.Context, params *s3.DeleteObjectInput, optFns ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
	DeleteObjects(ctx context.Context, params *s3.DeleteObjectsInput, optFns ...func(*s3.Options)) (*s3.DeleteObjectsOutput, error)
}

// OperatorOptions configures operator-driven inspection and recovery of accounts undergoing deletion.
type OperatorOptions struct {
	ListDeletingAccounts    bool
	RecoverDeletingAccounts bool
	RecoverAccount          string
}

type s3AssetPurger struct {
	client s3Client
	bucket string
}

func (p *s3AssetPurger) DeleteKey(ctx context.Context, key string) error {
	return deleteObject(ctx, p.client, p.bucket, key)
}

func (p *s3AssetPurger) DeletePrefix(ctx context.Context, prefix string) error {
	return deletePrefix(ctx, p.client, p.bucket, prefix)
}

type operatorAccountStore interface {
	store.AuthStore
	store.PasskeyStore
	store.DeveloperKeyStore
	store.SongbookStore
	store.SongbookAccessStore
	store.EventStore
	store.RequestStore
	store.CatalogStore
	store.CatalogChangeStore
	store.ImportJobStore
}

// ExecuteOperatorAction provides the runnable operator entry point to inspect or recover deleting accounts.
func ExecuteOperatorAction(ctx context.Context, s operatorAccountStore, s3c s3Client, bucket string, opts OperatorOptions) error {
	purger := &s3AssetPurger{client: s3c, bucket: bucket}
	svc := account.NewService(s, s, s, s, s, s, nil, s, s, purger).WithDeveloperKeys(s).WithAccess(s)

	if opts.ListDeletingAccounts {
		users, err := s.ListDeletingUsers(ctx)
		if err != nil {
			return fmt.Errorf("list deleting users: %w", err)
		}
		if len(users) == 0 {
			logging.FromContext(ctx).Info("no accounts currently undergoing deletion", "category", "operator")
			return nil
		}
		logging.FromContext(ctx).Info("found accounts undergoing deletion", "category", "operator", "count", len(users))
		for _, u := range users {
			logging.FromContext(ctx).Info("account undergoing deletion", "category", "operator",
				"user_id", u.ID, "step", u.DeletionStep, "deletion_error", u.DeletionError,
				"started_at", u.DeletionStartedAt.Format(time.RFC3339), "pending_catalogs", len(u.PendingCatalogVersions))
		}
		return nil
	}

	if opts.RecoverAccount != "" {
		userID := strings.TrimSpace(opts.RecoverAccount)
		logging.FromContext(ctx).Info("resuming account deletion", "category", "operator", "user_id", userID)
		if err := svc.ResumeAccountDeletion(ctx, userID); err != nil {
			return fmt.Errorf("recover account %s: %w", userID, err)
		}
		logging.FromContext(ctx).Info("completed account deletion", "category", "operator", "user_id", userID)
		return nil
	}

	if opts.RecoverDeletingAccounts {
		logging.FromContext(ctx).Info("recovering all deleting accounts", "category", "operator")
		completed, err := svc.RecoverDeletingAccounts(ctx)
		if err != nil {
			logging.FromContext(ctx).Warn("recovering deleting accounts partially completed", "category", "operator", "purged", completed, "error", err)
			return err
		}
		logging.FromContext(ctx).Info("completed deletion recovery", "category", "operator", "count", completed)
		return nil
	}

	return nil
}

func executeGC(ctx context.Context, s gcStore, s3c s3Client, bucket string, dryRun bool, grace time.Duration) error {
	books, err := s.ListSongbooks(ctx)
	if err != nil {
		return fmt.Errorf("list songbooks: %w", err)
	}
	versions, err := s.ListCatalogVersions(ctx)
	if err != nil {
		return fmt.Errorf("list catalog versions: %w", err)
	}
	jobs, err := s.ListImportJobs(ctx)
	if err != nil {
		return fmt.Errorf("list import jobs: %w", err)
	}

	target := gcTarget{
		store:  s,
		s3c:    s3c,
		bucket: bucket,
		dryRun: dryRun,
		cutoff: time.Now().UTC().Add(-grace),
		grace:  grace,
	}

	unrefCount := target.pruneUnreferencedCatalogs(ctx, books, versions)
	orphanPrefixCount, err := target.pruneOrphanPrefixes(ctx, versions)
	if err != nil {
		return err
	}
	orphanImportCount, err := target.pruneOrphanImports(ctx, jobs)
	if err != nil {
		return err
	}
	staleJobCount := target.pruneStaleImportJobs(ctx, jobs)
	orphanPrivateCount, err := target.pruneOrphanPrivateObjects(ctx, books, versions)
	if err != nil {
		return err
	}

	logging.FromContext(ctx).Info("catalog-gc completed",
		"dry_run", dryRun, "grace", grace, "unreferenced_catalogs", unrefCount, "orphan_prefixes", orphanPrefixCount,
		"orphan_imports", orphanImportCount, "stale_import_jobs", staleJobCount, "orphan_private_objects", orphanPrivateCount)
	return nil
}

type s3ObjectInfo struct {
	Key          string
	LastModified time.Time
}

func isPrefixWithinGrace(ctx context.Context, client s3Client, bucket, prefix string, cutoff time.Time) (bool, error) {
	var token *string
	for {
		page, err := client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
			Bucket:            aws.String(bucket),
			Prefix:            aws.String(prefix + "/"),
			ContinuationToken: token,
		})
		if err != nil {
			return false, err
		}
		for _, obj := range page.Contents {
			if obj.LastModified != nil && obj.LastModified.After(cutoff) {
				return true, nil
			}
		}
		if !aws.ToBool(page.IsTruncated) || page.NextContinuationToken == nil {
			break
		}
		token = page.NextContinuationToken
	}
	return false, nil
}

func listCommonPrefixes(ctx context.Context, client s3Client, bucket, prefix string) ([]string, error) {
	var token *string
	var prefixes []string
	for {
		page, err := client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
			Bucket:            aws.String(bucket),
			Prefix:            aws.String(prefix),
			Delimiter:         aws.String("/"),
			ContinuationToken: token,
		})
		if err != nil {
			return nil, fmt.Errorf("list prefixes under %s: %w", prefix, err)
		}
		for _, cp := range page.CommonPrefixes {
			p := strings.TrimSuffix(aws.ToString(cp.Prefix), "/")
			if p != "" {
				prefixes = append(prefixes, p)
			}
		}
		if !aws.ToBool(page.IsTruncated) || page.NextContinuationToken == nil {
			break
		}
		token = page.NextContinuationToken
	}
	return prefixes, nil
}

func listCatalogPrefixes(ctx context.Context, client s3Client, bucket string) ([]string, error) {
	topPrefixes, err := listCommonPrefixes(ctx, client, bucket, "catalogs/")
	if err != nil {
		return nil, fmt.Errorf("list catalog top prefixes: %w", err)
	}

	prefixes := make([]string, 0)
	for _, top := range topPrefixes {
		if top == "catalogs/epochs" {
			// Disjoint epoch namespace: catalogs/epochs/<catalog-id>/<epoch-token>/
			idPrefixes, err := listCommonPrefixes(ctx, client, bucket, "catalogs/epochs/")
			if err != nil {
				return nil, fmt.Errorf("list epoch catalog IDs: %w", err)
			}
			for _, idPrefix := range idPrefixes {
				epochPrefixes, err := listCommonPrefixes(ctx, client, bucket, idPrefix+"/")
				if err != nil {
					return nil, fmt.Errorf("list epochs under %s: %w", idPrefix, err)
				}
				prefixes = append(prefixes, epochPrefixes...)
			}
		} else {
			// Legacy layout: catalogs/<catalog-id>/
			// Legacy catalogs store assets directly under catalogs/<id>/ (manifest.json, search.json.gz)
			// and letter shards under catalogs/<id>/letters/.
			// The catalog prefix is top ("catalogs/<id>"). Internal subdirectories like "letters"
			// are NOT treated as epochs or separate prefixes.
			prefixes = append(prefixes, top)
		}
	}
	return prefixes, nil
}

func listObjects(ctx context.Context, client s3Client, bucket, prefix string) ([]s3ObjectInfo, error) {
	var token *string
	objects := make([]s3ObjectInfo, 0)
	for {
		page, err := client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
			Bucket:            aws.String(bucket),
			Prefix:            aws.String(prefix),
			ContinuationToken: token,
		})
		if err != nil {
			return nil, err
		}
		for _, object := range page.Contents {
			if object.Key != nil {
				var lastModified time.Time
				if object.LastModified != nil {
					lastModified = *object.LastModified
				}
				objects = append(objects, s3ObjectInfo{
					Key:          *object.Key,
					LastModified: lastModified,
				})
			}
		}
		if !aws.ToBool(page.IsTruncated) || page.NextContinuationToken == nil {
			break
		}
		token = page.NextContinuationToken
	}
	return objects, nil
}

func deleteObject(ctx context.Context, client s3Client, bucket, key string) error {
	_, err := client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	return err
}

func deletePrefix(ctx context.Context, client s3Client, bucket, prefix string) error {
	var token *string
	for {
		page, err := client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
			Bucket:            aws.String(bucket),
			Prefix:            aws.String(prefix + "/"),
			ContinuationToken: token,
		})
		if err != nil {
			return err
		}
		if len(page.Contents) > 0 {
			objects := make([]types.ObjectIdentifier, 0, len(page.Contents))
			for _, obj := range page.Contents {
				objects = append(objects, types.ObjectIdentifier{Key: obj.Key})
			}
			if _, err := client.DeleteObjects(ctx, &s3.DeleteObjectsInput{
				Bucket: aws.String(bucket),
				Delete: &types.Delete{Objects: objects, Quiet: aws.Bool(true)},
			}); err != nil {
				return err
			}
		}
		if !aws.ToBool(page.IsTruncated) || page.NextContinuationToken == nil {
			return nil
		}
		token = page.NextContinuationToken
	}
}
