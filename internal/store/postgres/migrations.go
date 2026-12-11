package postgres

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

const (
	sqlStateUndefinedTable = "42P01"

	// Bookkeeping DDL lives here, not in migrations/, because it must exist
	// before any migration can be checked or recorded.
	createSchemaMigrationsSQL = `CREATE TABLE IF NOT EXISTS schema_migrations (
    version TEXT PRIMARY KEY,
    checksum TEXT NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL
)`
)

// ChecksumMismatchError reports an applied migration whose file content changed.
type ChecksumMismatchError struct {
	Version  string
	Recorded string
	Actual   string
}

func (e *ChecksumMismatchError) Error() string {
	return fmt.Sprintf("migration %s was modified after it was applied: recorded sha256 %s, file sha256 %s; applied migrations are immutable, add a new migration instead",
		e.Version, e.Recorded, e.Actual)
}

// MigrationReport lists what one run applied and skipped, in order.
type MigrationReport struct {
	Applied []string
	Skipped []string
}

// MigrationState is one embedded migration's status, from MigrationStatus.
type MigrationState struct {
	Version  string
	Checksum string
	// Status is "applied", "pending", or "modified" (recorded checksum differs).
	Status   string
	Recorded string
}

type migrationFile struct {
	version  string
	checksum string
	sql      string
}

// EnsureSchema applies pending embedded SQL migrations; see ApplyMigrations.
func (s *Store) EnsureSchema(ctx context.Context) error {
	_, err := s.ApplyMigrations(ctx)
	return err
}

// ApplyMigrations applies embedded migrations not yet recorded in
// schema_migrations and verifies the SHA-256 checksum of every recorded one.
//
// Aurora DSQL rejects multi-statement and mixed DDL/DML transactions, so each
// DDL statement runs alone and the schema_migrations row is written afterward
// in its own transaction. A crash between the two, or a concurrent migrator,
// only reruns idempotent DDL: every migration must stay idempotent.
//
// A database that predates tracking has no schema_migrations table; all
// migrations then count as pending and rerun harmlessly before being recorded.
func (s *Store) ApplyMigrations(ctx context.Context) (MigrationReport, error) {
	return s.applyMigrationFiles(ctx, migrationsFS, "migrations")
}

// MigrationStatus reports each embedded migration's status without changing the database.
func (s *Store) MigrationStatus(ctx context.Context) ([]MigrationState, error) {
	return s.migrationStates(ctx, migrationsFS, "migrations")
}

func (s *Store) migrationStates(ctx context.Context, fsys fs.FS, dir string) ([]MigrationState, error) {
	files, err := loadMigrationFiles(fsys, dir)
	if err != nil {
		return nil, err
	}
	recorded, err := s.recordedChecksums(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]MigrationState, 0, len(files))
	for _, f := range files {
		state := MigrationState{Version: f.version, Checksum: f.checksum, Status: "pending"}
		if rec, ok := recorded[f.version]; ok {
			state.Recorded = rec
			state.Status = "applied"
			if rec != f.checksum {
				state.Status = "modified"
			}
		}
		out = append(out, state)
	}
	return out, nil
}

func (s *Store) applyMigrationFiles(ctx context.Context, fsys fs.FS, dir string) (MigrationReport, error) {
	var report MigrationReport
	files, err := loadMigrationFiles(fsys, dir)
	if err != nil {
		return report, err
	}
	if _, err := s.pool.Exec(ctx, createSchemaMigrationsSQL); err != nil {
		return report, fmt.Errorf("create schema_migrations: %w", err)
	}
	recorded, err := s.recordedChecksums(ctx)
	if err != nil {
		return report, err
	}
	if err := verifyRecordedChecksums(files, recorded); err != nil {
		return report, err
	}
	for _, f := range files {
		if _, ok := recorded[f.version]; ok {
			report.Skipped = append(report.Skipped, f.version)
			continue
		}
		if err := s.applyMigrationFile(ctx, f); err != nil {
			return report, err
		}
		report.Applied = append(report.Applied, f.version)
	}
	return report, nil
}

// verifyRecordedChecksums fails on the first recorded migration whose file
// content changed, before anything is executed, so later migrations never run.
func verifyRecordedChecksums(files []migrationFile, recorded map[string]string) error {
	for _, f := range files {
		if rec, ok := recorded[f.version]; ok && rec != f.checksum {
			return &ChecksumMismatchError{Version: f.version, Recorded: rec, Actual: f.checksum}
		}
	}
	return nil
}

// applyMigrationFile runs one migration's statements, each alone for Aurora
// DSQL, then records it in a separate statement.
func (s *Store) applyMigrationFile(ctx context.Context, f migrationFile) error {
	for _, stmt := range splitSQLStatements(f.sql) {
		if s.dsqlMode {
			stmt = rewriteForDSQL(stmt)
		}
		if _, err := s.pool.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("exec migration %s (%s): %w", f.version, truncateSQL(stmt), err)
		}
	}
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO schema_migrations (version, checksum, applied_at) VALUES ($1, $2, $3) ON CONFLICT (version) DO NOTHING`,
		f.version, f.checksum, s.currentTime()); err != nil {
		return fmt.Errorf("record migration %s: %w", f.version, err)
	}
	return nil
}

// recordedChecksums returns version -> checksum; a missing table means nothing is recorded yet.
func (s *Store) recordedChecksums(ctx context.Context) (map[string]string, error) {
	out := map[string]string{}
	rows, err := s.pool.Query(ctx, `SELECT version, checksum FROM schema_migrations`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var version, checksum string
			if err = rows.Scan(&version, &checksum); err != nil {
				break
			}
			out[version] = checksum
		}
		if err == nil {
			err = rows.Err()
		}
	}
	if err == nil {
		return out, nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == sqlStateUndefinedTable {
		return map[string]string{}, nil
	}
	return nil, fmt.Errorf("read schema_migrations: %w", err)
}

func loadMigrationFiles(fsys fs.FS, dir string) ([]migrationFile, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations: %w", err)
	}
	var files []migrationFile
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		raw, err := fs.ReadFile(fsys, dir+"/"+entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", entry.Name(), err)
		}
		sum := sha256.Sum256(raw)
		files = append(files, migrationFile{
			version:  strings.TrimSuffix(entry.Name(), ".sql"),
			checksum: hex.EncodeToString(sum[:]),
			sql:      string(raw),
		})
	}
	slices.SortFunc(files, func(a, b migrationFile) int { return strings.Compare(a.version, b.version) })
	return files, nil
}

func splitSQLStatements(sqlText string) []string {
	parts := strings.Split(sqlText, ";")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		lines := strings.Split(part, "\n")
		cleaned := make([]string, 0, len(lines))
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "--") {
				continue
			}
			cleaned = append(cleaned, line)
		}
		stmt := strings.TrimSpace(strings.Join(cleaned, "\n"))
		if stmt != "" {
			out = append(out, stmt)
		}
	}
	return out
}

func rewriteForDSQL(stmt string) string {
	upper := strings.ToUpper(stmt)
	if strings.HasPrefix(upper, "CREATE UNIQUE INDEX ") && !strings.HasPrefix(upper, "CREATE UNIQUE INDEX ASYNC ") {
		return "CREATE UNIQUE INDEX ASYNC " + stmt[len("CREATE UNIQUE INDEX "):]
	}
	if strings.HasPrefix(upper, "CREATE INDEX ") && !strings.HasPrefix(upper, "CREATE INDEX ASYNC ") {
		return "CREATE INDEX ASYNC " + stmt[len("CREATE INDEX "):]
	}
	return stmt
}

func truncateSQL(stmt string) string {
	first, _, _ := strings.Cut(stmt, "\n")
	if len(first) > 80 {
		return first[:80] + "..."
	}
	return first
}
