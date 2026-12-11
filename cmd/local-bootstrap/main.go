// Command local-bootstrap applies the local PostgreSQL schema without contacting AWS.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"

	"micup.live/server/internal/config"
	"micup.live/server/internal/logging"
	pgstore "micup.live/server/internal/store/postgres"
)

func main() {
	logging.Init("local-bootstrap")
	cfg, err := config.LoadWorkerEnvironment()
	if err != nil {
		logging.Fatal("load local configuration", "error", err)
	}
	if cfg.PostgresDSQLMode {
		logging.Fatal("refusing to run local-bootstrap with POSTGRES_DSQL_MODE=true")
	}
	if err := requireLocalDatabaseURL(cfg.DatabaseURL); err != nil {
		logging.Fatal("refusing to continue", "error", err)
	}

	ctx := context.Background()
	store, err := pgstore.New(ctx, pgstore.Config{DSN: cfg.DatabaseURL})
	if err != nil {
		logging.Fatal("connect to PostgreSQL", "error", err)
	}
	defer func() { _ = store.Close() }()

	if err := store.EnsureSchema(ctx); err != nil {
		logging.Fatal("apply local PostgreSQL schema", "error", err)
	}
	slog.Info("local PostgreSQL schema is ready")
}

func requireLocalDatabaseURL(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return fmt.Errorf("DATABASE_URL is required; refusing to continue")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	switch strings.ToLower(parsed.Scheme) {
	case "postgres", "postgresql":
	default:
		return fmt.Errorf("DATABASE_URL %q must use postgres:// or postgresql:// scheme", raw)
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "localhost", "127.0.0.1", "::1", "postgres":
		return nil
	default:
		return fmt.Errorf("DATABASE_URL host %q is not local; refusing to continue", parsed.Hostname())
	}
}

func init() {
	// Prevent the AWS SDK from probing EC2 instance metadata if this command is
	// launched outside mise.
	_ = os.Setenv("AWS_EC2_METADATA_DISABLED", "true")
}
