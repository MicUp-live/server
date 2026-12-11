// Command pg-migrate applies embedded PostgreSQL / Aurora DSQL migrations, recording a
// SHA-256 checksum per file in schema_migrations. Pass -status to inspect without changing anything.
package main

import (
	"context"
	"flag"
	"log/slog"

	"micup.live/server/internal/config"
	"micup.live/server/internal/logging"
	pgstore "micup.live/server/internal/store/postgres"
)

func main() {
	logging.Init("pg-migrate")
	status := flag.Bool("status", false, "print each migration's status without applying anything")
	flag.Parse()

	cfg, err := config.LoadWorkerEnvironment()
	if err != nil {
		logging.Fatal("load configuration", "error", err)
	}
	ctx := context.Background()
	s, err := pgstore.New(ctx, pgstore.Config{
		DSN:          cfg.DatabaseURL,
		DSQLMode:     cfg.PostgresDSQLMode,
		DSQLEndpoint: cfg.DSQLEndpoint,
		DSQLRegion:   cfg.AWSRegion,
		DSQLUser:     cfg.DSQLUser,
	})
	if err != nil {
		logging.Fatal("connect to postgres/dsql", "error", err)
	}
	defer func() { _ = s.Close() }()

	if *status {
		states, err := s.MigrationStatus(ctx)
		if err != nil {
			logging.Fatal("migration status", "error", err)
		}
		modified := 0
		for _, st := range states {
			slog.Info("migration status", "status", st.Status, "version", st.Version, "sha256", st.Checksum)
			if st.Status == "modified" {
				modified++
				slog.Warn("applied migration was modified", "version", st.Version, "recorded_sha256", st.Recorded)
			}
		}
		if modified > 0 {
			logging.Fatal("applied migrations were modified", "count", modified)
		}
		return
	}

	report, err := s.ApplyMigrations(ctx)
	for _, v := range report.Skipped {
		slog.Info("skipped migration (already applied, checksum verified)", "version", v)
	}
	for _, v := range report.Applied {
		slog.Info("applied migration", "version", v)
	}
	if err != nil {
		logging.Fatal("apply migrations", "error", err)
	}
	slog.Info("schema migration complete",
		"applied", len(report.Applied), "skipped", len(report.Skipped), "dsql_mode", cfg.PostgresDSQLMode)
}
