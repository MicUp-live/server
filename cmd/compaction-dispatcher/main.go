// Command compaction-dispatcher enqueues catalog compactions for changed books.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/aws/aws-lambda-go/lambda"

	"micup.live/server/internal/awsclient"
	"micup.live/server/internal/catalog"
	"micup.live/server/internal/config"
	"micup.live/server/internal/logging"
	"micup.live/server/internal/store/backend"
)

type dispatcherRuntime struct {
	db    backend.Store
	queue catalog.JobQueue
}

func initRuntime(ctx context.Context) (*dispatcherRuntime, error) {
	cfg, err := config.LoadWorkerEnvironment()
	if err != nil {
		return nil, err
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
	queue, err := catalog.NewSQSJobQueue(cfg.CatalogBuildQueueURL, awsclient.NewSQS(awsCfg, cfg.SQSEndpoint))
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return &dispatcherRuntime{db: db, queue: queue}, nil
}

func (d *dispatcherRuntime) handle(ctx context.Context) error {
	ctx = logging.WithInvocation(ctx)
	books, err := d.db.ListSongbooks(ctx)
	if err != nil {
		return err
	}
	for _, book := range books {
		hasWork, err := d.db.HasCatalogWork(ctx, book.ID)
		if err != nil {
			return err
		}
		if hasWork {
			if err := d.queue.Enqueue(ctx, catalog.BuildJob{SongbookID: book.ID, Compaction: true}); err != nil {
				return err
			}
			logging.FromContext(ctx).Info("enqueued catalog compaction", "songbook_id", book.ID)
		}
	}
	return nil
}

func main() {
	logging.Init("compaction-dispatcher")
	ctx := context.Background()
	rt, err := initRuntime(ctx)
	if err != nil {
		logging.Fatal("init runtime", "error", err)
	}
	if os.Getenv("AWS_LAMBDA_FUNCTION_NAME") != "" {
		lambda.Start(rt.handle)
		return
	}
	defer rt.db.Close()
	slog.Info("starting catalog compaction check")
	if err := rt.handle(ctx); err != nil {
		logging.Fatal("compaction failed", "error", err)
	}
	slog.Info("catalog compaction check completed")
}
