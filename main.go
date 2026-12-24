package main

import (
	"context"
	"encoding/json"
	"flag"
	"log/slog"
	"os"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/awslabs/aws-lambda-go-api-proxy/httpadapter"

	"micup.live/server/internal/app"
	"micup.live/server/internal/awsclient"
	"micup.live/server/internal/catalog"
	"micup.live/server/internal/config"
	"micup.live/server/internal/email"
	"micup.live/server/internal/importjob"
	"micup.live/server/internal/logging"
	"micup.live/server/internal/push"
	"micup.live/server/internal/reference"
	"micup.live/server/internal/secrets"
	pgstore "micup.live/server/internal/store/postgres"
)

type scheduledEvent struct {
	Action string `json:"action"`
}

func main() {
	maintenanceFlag := flag.Bool("maintenance", false, "run expired-row sweep and deleting-account recovery, then exit")
	flag.Parse()

	logging.Init("api")
	var (
		cfg config.Config
		err error
	)
	if *maintenanceFlag {
		cfg, err = config.LoadWorkerEnvironment()
	} else {
		cfg, err = loadConfig(context.Background())
	}
	if err != nil {
		logging.Fatal("configure application", "error", err)
	}
	dependencies, closeStore, err := loadStore(cfg)
	if err != nil {
		logging.Fatal("configure store", "error", err)
	}
	defer closeStore()

	if *maintenanceFlag {
		report, err := app.RunMaintenance(context.Background(), cfg, dependencies)
		if err != nil {
			logging.Fatal("maintenance failed", "error", err)
		}
		slog.Info("maintenance complete",
			"complete", report.Sweep.Complete,
			"deleted", report.Sweep.Deleted,
			"recovered_accounts", report.RecoveredAccounts,
			"purged_catalogs", report.PurgedCatalogs,
			"compacted_songbooks", report.CompactedSongbooks,
		)
		return
	}

	handler, err := app.NewRouter(cfg, dependencies)
	if err != nil {
		logging.Fatal("configure router", "error", err)
	}

	if os.Getenv("AWS_LAMBDA_FUNCTION_NAME") != "" {
		adapter := httpadapter.NewV2(handler)
		lambda.Start(func(ctx context.Context, raw json.RawMessage) (any, error) {
			var ev scheduledEvent
			if err := json.Unmarshal(raw, &ev); err == nil && ev.Action == "maintenance" {
				return app.RunMaintenance(ctx, cfg, dependencies)
			}
			var req events.APIGatewayV2HTTPRequest
			if err := json.Unmarshal(raw, &req); err != nil {
				return nil, err
			}
			return adapter.ProxyWithContext(ctx, req)
		})
		return
	}

	slog.Info("starting server", "port", cfg.Port)
	server := app.NewHTTPServer(cfg, handler)
	if err := server.ListenAndServe(); err != nil {
		logging.Fatal("server failed", "error", err)
	}
}

// loadConfig reads the environment and, when AUTH_SECRET_PARAM or
// ORIGIN_VERIFY_PARAM is set, those SecureStrings from SSM. Values live only in memory for the
// lifetime of this process (one Lambda execution environment).
func loadConfig(ctx context.Context) (config.Config, error) {
	store := secrets.NewStore(func(ctx context.Context) (secrets.ParameterAPI, error) {
		awsCfg, err := awsclient.Load(ctx, awsclient.Config{Region: os.Getenv("AWS_REGION")})
		if err != nil {
			return nil, err
		}
		return awsclient.NewSSM(awsCfg), nil
	}, logging.Logf(slog.Default(), slog.LevelInfo))
	return config.LoadEnvironmentWithSecrets(ctx, func(ctx context.Context, name string) (string, error) {
		value, err := store.Get(ctx, name)
		if err != nil {
			slog.Warn("could not load secret", "category", "secrets", "source", "ssm", "parameter", name, "error", err)
			return "", err
		}
		slog.Info("loaded secret", "category", "secrets", "source", "ssm", "parameter", name)
		return value, nil
	})
}

func loadStore(cfg config.Config) (app.Dependencies, func(), error) {
	s, err := openStore(context.Background(), cfg, cfg.Environment == config.Development)
	if err != nil {
		return app.Dependencies{}, func() {
			// No-op cleanup returned when opening the store fails.
		}, err
	}

	referenceStore := &reference.HybridStore{
		LocalPublicDir: "./web/public",
		LocalDistDir:   "./dist",
	}
	s3Client, emailSender, err := configureAWS(cfg, referenceStore)
	if err != nil {
		_ = s.Close()
		return app.Dependencies{}, func() {
			// No-op cleanup returned when AWS configuration fails.
		}, err
	}

	deps := app.Dependencies{
		Auth:                    s,
		Favorites:               s,
		Passkeys:                s,
		Songbooks:               s,
		Requests:                s,
		Events:                  s,
		CatalogChanges:          s,
		Catalogs:                s,
		ReferenceStore:          referenceStore,
		DeveloperKeys:           s,
		RateLimits:              s,
		SongbookAccess:          s,
		EmailSender:             emailSender,
		PushSubs:                s,
		ExpiredRowSweeper:       s,
		CatalogVersionLister:    s,
		PendingCompactionLister: s,
	}
	inlineExec, err := buildInlineCatalogExecutor(cfg, s, s3Client)
	if err != nil {
		_ = s.Close()
		return app.Dependencies{}, func() {
			// No-op cleanup returned when inline catalog setup fails.
		}, err
	}
	if cfg.VAPIDPrivateKey != "" {
		pushSender, pushErr := push.NewWebPushSender(cfg.VAPIDPrivateKey, cfg.VAPIDSubject)
		if pushErr != nil {
			slog.Warn("invalid VAPID private key; web push disabled", "category", "push", "error", pushErr)
		} else {
			deps.PushSender = pushSender
		}
	}
	configureCatalog(&deps, cfg, s3Client, inlineExec)
	configureImport(&deps, cfg, s, s3Client, inlineExec)

	return deps, func() { _ = s.Close() }, nil
}

func openStore(ctx context.Context, cfg config.Config, ensureDevSchema bool) (*pgstore.Store, error) {
	s, err := pgstore.New(ctx, pgstore.Config{
		DSN:          cfg.DatabaseURL,
		DSQLMode:     cfg.PostgresDSQLMode,
		DSQLEndpoint: cfg.DSQLEndpoint,
		DSQLRegion:   cfg.AWSRegion,
		DSQLUser:     cfg.DSQLUser,
	})
	if err != nil {
		return nil, err
	}
	if ensureDevSchema {
		if err := s.EnsureSchema(ctx); err != nil {
			_ = s.Close()
			return nil, err
		}
	}
	return s, nil
}

func needsAWS(cfg config.Config) bool {
	return cfg.CatalogBucket != "" || cfg.EmailTransport == "ses"
}

func configureAWS(cfg config.Config, referenceStore *reference.HybridStore) (*s3.Client, email.Sender, error) {
	emailSender := email.Sender(email.NewLogSender())
	if !needsAWS(cfg) {
		return nil, emailSender, nil
	}

	awsCfg, awsErr := awsclient.Load(context.Background(), awsclient.Config{
		Region:      cfg.AWSRegion,
		S3Endpoint:  cfg.S3Endpoint,
		SESEndpoint: cfg.SESEndpoint,
	})
	if awsErr != nil {
		if cfg.CatalogBucket != "" {
			return nil, emailSender, awsErr
		}
		if cfg.EmailTransport == "ses" {
			slog.Warn("failed to load AWS config for SES; falling back to log sender", "category", "email", "error", awsErr)
		}
		return nil, emailSender, nil
	}

	var s3Client *s3.Client
	if cfg.CatalogBucket != "" {
		s3Client = awsclient.NewS3(awsCfg, cfg.S3Endpoint)
		referenceStore.Bucket = cfg.CatalogBucket
		referenceStore.Client = s3Client
		referenceStore.Presigner = s3.NewPresignClient(s3Client)
	}
	if cfg.EmailTransport == "ses" {
		sesClient := awsclient.NewSES(awsCfg, cfg.SESEndpoint)
		emailSender = email.NewSESSender(sesClient, "MicUp.live <noreply@micup.live>")
		slog.Info("configured AWS SESv2 sender", "category", "email", "region", cfg.AWSRegion)
	}
	return s3Client, emailSender, nil
}

func buildInlineCatalogExecutor(cfg config.Config, s *pgstore.Store, s3Client *s3.Client) (*catalog.InlineExecutor, error) {
	if cfg.CatalogBucket == "" || s3Client == nil {
		return nil, nil
	}
	assets, err := catalog.NewS3AssetStore(cfg.CatalogBucket, s3Client)
	if err != nil {
		return nil, err
	}
	runner := &catalog.Runner{
		Books:   s,
		Changes: s,
		Imports: s,
		Reader:  &catalog.S3CatalogReader{Bucket: cfg.CatalogBucket, Client: s3Client},
		// Bound inline wait below API Gateway's 29s integration timeout.
		Builder: catalog.Builder{
			Catalogs:        s,
			Assets:          assets,
			Options:         catalog.Options{SchemaVersion: 2},
			LeaseDuration:   45 * time.Second,
			MaxWaitDuration: 15 * time.Second,
			PollInterval:    250 * time.Millisecond,
		},
	}
	return catalog.NewInlineExecutor(runner, cfg.CatalogBucket, s3Client)
}

func configureCatalog(deps *app.Dependencies, cfg config.Config, s3Client *s3.Client, inlineExec *catalog.InlineExecutor) {
	if cfg.CatalogBucket != "" && s3Client != nil {
		deps.CatalogReader = &catalog.S3CatalogReader{Bucket: cfg.CatalogBucket, Client: s3Client}
	}
	if inlineExec != nil {
		deps.CatalogJobs = inlineExec.BuildQueue()
	}
}

func configureImport(deps *app.Dependencies, cfg config.Config, s *pgstore.Store, s3Client *s3.Client, inlineExec *catalog.InlineExecutor) {
	if cfg.CatalogBucket == "" || s3Client == nil {
		return
	}
	if inlineExec != nil {
		deps.ImportQueue = inlineExec.ImportQueue()
	}
	deps.ManifestWriter = &importjob.ManifestWriter{
		Bucket:    cfg.CatalogBucket,
		Client:    s3Client,
		Presigner: s3.NewPresignClient(s3Client),
	}
	deps.ImportJobs = s
}
