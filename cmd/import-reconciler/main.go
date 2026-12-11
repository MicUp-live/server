// Command import-reconciler scans for unconfirmed dispatch-ready import jobs and dispatches them to SQS.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strconv"

	"github.com/aws/aws-lambda-go/lambda"

	"micup.live/server/internal/awsclient"
	"micup.live/server/internal/catalog"
	"micup.live/server/internal/config"
	"micup.live/server/internal/importjob"
	"micup.live/server/internal/logging"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store/backend"
)

type reconcilerService interface {
	ReconcileUndispatchedJobs(ctx context.Context, maxAttempts int) (int, error)
	ListExhaustedImportJobs(ctx context.Context, maxAttempts int) ([]*models.ImportJob, error)
	ResetImportJobDispatch(ctx context.Context, jobID string) error
}

func initService(ctx context.Context) (*catalog.Service, func(), error) {
	cfg, err := config.LoadWorkerEnvironment()
	if err != nil {
		return nil, func() {
			// No-op cleanup returned when loading worker environment fails.
		}, fmt.Errorf("load environment: %w", err)
	}
	db, err := backend.Open(ctx, cfg, false)
	if err != nil {
		return nil, func() {
			// No-op cleanup returned when connecting to the store fails.
		}, fmt.Errorf("connect to store: %w", err)
	}
	awsCfg, err := awsclient.Load(ctx, awsclient.Config{
		Region:      cfg.AWSRegion,
		S3Endpoint:  cfg.S3Endpoint,
		SQSEndpoint: cfg.SQSEndpoint,
		SESEndpoint: cfg.SESEndpoint,
	})
	if err != nil {
		_ = db.Close()
		return nil, func() {
			// No-op cleanup returned after db is closed on AWS config failure.
		}, fmt.Errorf("load aws config: %w", err)
	}
	queue := &importjob.Queue{URL: cfg.ImportJobQueueURL, Client: awsclient.NewSQS(awsCfg, cfg.SQSEndpoint)}
	svc := &catalog.Service{
		ImportJobs:  db,
		ImportQueue: queue,
	}
	return svc, func() { _ = db.Close() }, nil
}

func main() {
	logging.Init("import-reconciler")
	ctx := context.Background()
	if os.Getenv("AWS_LAMBDA_FUNCTION_NAME") != "" {
		svc, _, err := initService(ctx)
		if err != nil {
			logging.Fatal("init", "error", err)
		}
		maxAttempts := 5
		if envMax := os.Getenv("RECONCILE_MAX_ATTEMPTS"); envMax != "" {
			if val, err := strconv.Atoi(envMax); err == nil && val > 0 {
				maxAttempts = val
			}
		}
		lambda.Start(func(ctx context.Context) error {
			return runReconciliation(ctx, svc, maxAttempts)
		})
		return
	}

	maxAttempts := flag.Int("max-attempts", 5, "maximum dispatch attempts before job is flagged as exhausted")
	resetJobID := flag.String("reset-job", "", "import job ID to reset dispatch attempts and claim state for")
	listExhausted := flag.Bool("list-exhausted", false, "list unconfirmed jobs that reached maximum dispatch attempts")
	flag.Parse()

	svc, closeFn, err := initService(ctx)
	if err != nil {
		logging.Fatal("init", "error", err)
	}
	defer closeFn()

	if *resetJobID != "" {
		if err := svc.ResetImportJobDispatch(ctx, *resetJobID); err != nil {
			logging.Fatal("reset job failed", "job_id", *resetJobID, "error", err)
		}
		slog.Info("reset dispatch attempts for job", "job_id", *resetJobID)
		return
	}

	if *listExhausted {
		exhausted, err := svc.ListExhaustedImportJobs(ctx, *maxAttempts)
		if err != nil {
			logging.Fatal("list exhausted jobs failed", "error", err)
		}
		slog.Info("found exhausted jobs", "count", len(exhausted), "max_attempts", *maxAttempts)
		for _, j := range exhausted {
			slog.Info("exhausted job", "job_id", j.ID, "songbook_id", j.SongbookID, "attempts", j.DispatchAttempts, "status", j.Status, "job_error", j.Error)
		}
		return
	}

	if err := runReconciliation(ctx, svc, *maxAttempts); err != nil {
		logging.Fatal("reconciliation failed", "error", err)
	}
}

func runReconciliation(ctx context.Context, svc reconcilerService, maxAttempts int) error {
	ctx = logging.WithInvocation(ctx)
	reconciled, err := svc.ReconcileUndispatchedJobs(ctx, maxAttempts)
	if err != nil {
		return fmt.Errorf("reconcile undispatched jobs: %w", err)
	}
	logging.FromContext(ctx).Info("reconciled and dispatched jobs", "count", reconciled)

	exhausted, err := svc.ListExhaustedImportJobs(ctx, maxAttempts)
	if err != nil {
		return fmt.Errorf("list exhausted import jobs: %w", err)
	}
	if len(exhausted) > 0 {
		logging.FromContext(ctx).Error("import jobs reached attempt limit and require operator attention", "alert", true, "count", len(exhausted), "max_attempts", maxAttempts)
		for _, j := range exhausted {
			logging.FromContext(ctx).Error("exhausted import job", "job_id", j.ID, "songbook_id", j.SongbookID, "attempts", j.DispatchAttempts, "job_error", j.Error)
		}
	}
	return nil
}
