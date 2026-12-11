// Command pg-migrate applies embedded PostgreSQL / Aurora DSQL migrations, recording a
// SHA-256 checksum per file in schema_migrations. Pass -status to inspect without changing anything.
package main

import (
	"context"
	"flag"
	"log"

	"micup.live/server/internal/config"
	pgstore "micup.live/server/internal/store/postgres"
)

func main() {
	status := flag.Bool("status", false, "print each migration's status without applying anything")
	flag.Parse()

	cfg, err := config.LoadWorkerEnvironment()
	if err != nil {
		log.Fatalf("load configuration: %v", err)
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
		log.Fatalf("connect to postgres/dsql: %v", err)
	}
	defer func() { _ = s.Close() }()

	if *status {
		states, err := s.MigrationStatus(ctx)
		if err != nil {
			log.Fatalf("migration status: %v", err)
		}
		modified := 0
		for _, st := range states {
			log.Printf("%-9s %s sha256=%s", st.Status, st.Version, st.Checksum)
			if st.Status == "modified" {
				modified++
				log.Printf("          recorded sha256=%s", st.Recorded)
			}
		}
		if modified > 0 {
			log.Fatalf("%d applied migration(s) were modified", modified)
		}
		return
	}

	report, err := s.ApplyMigrations(ctx)
	for _, v := range report.Skipped {
		log.Printf("skipped  %s (already applied, checksum verified)", v)
	}
	for _, v := range report.Applied {
		log.Printf("applied  %s", v)
	}
	if err != nil {
		log.Fatalf("apply migrations: %v", err)
	}
	log.Printf("schema migration complete: %d applied, %d skipped (dsql_mode=%v)",
		len(report.Applied), len(report.Skipped), cfg.PostgresDSQLMode)
}
