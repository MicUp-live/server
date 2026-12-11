package postgres

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// openMigrationStore returns a store on a fresh, empty schema so migration
// tests never see tables created by other tests.
func openMigrationStore(t *testing.T) *Store {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	schema := "mig_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	admin, err := New(ctx, Config{DSN: dsn})
	if err != nil {
		t.Fatalf("New admin store: %v", err)
	}
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Pool().Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		_ = admin.Close()
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Pool().Exec(context.Background(), "DROP SCHEMA IF EXISTS "+quoted+" CASCADE")
		_ = admin.Close()
	})

	s, err := New(ctx, Config{DSN: dsn + "&search_path=" + schema})
	if err != nil {
		t.Fatalf("New isolated store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func testMigrations(files map[string]string) fstest.MapFS {
	out := fstest.MapFS{}
	for name, body := range files {
		out["migrations/"+name] = &fstest.MapFile{Data: []byte(body)}
	}
	return out
}

func recordedMigrations(t *testing.T, s *Store) map[string]string {
	t.Helper()
	got, err := s.recordedChecksums(context.Background())
	if err != nil {
		t.Fatalf("recordedChecksums: %v", err)
	}
	return got
}

func tableExists(t *testing.T, s *Store, table string) bool {
	t.Helper()
	var exists bool
	err := s.Pool().QueryRow(context.Background(),
		`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = $1)`,
		table).Scan(&exists)
	if err != nil {
		t.Fatalf("tableExists(%s): %v", table, err)
	}
	return exists
}

const (
	migOne = "CREATE TABLE IF NOT EXISTS mig_one (id TEXT PRIMARY KEY);\nCREATE INDEX IF NOT EXISTS idx_mig_one_id ON mig_one (id);\n"
	migTwo = "CREATE TABLE IF NOT EXISTS mig_two (id TEXT PRIMARY KEY);\n"
)

func TestApplyMigrationsFreshRunRecordsChecksums(t *testing.T) {
	s := openMigrationStore(t)
	ctx := context.Background()
	fsys := testMigrations(map[string]string{"0001_one.sql": migOne, "0002_two.sql": migTwo})

	report, err := s.applyMigrationFiles(ctx, fsys, "migrations")
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got := strings.Join(report.Applied, ","); got != "0001_one,0002_two" || len(report.Skipped) != 0 {
		t.Fatalf("report = %+v, want applied 0001_one,0002_two and none skipped", report)
	}
	if !tableExists(t, s, "mig_one") || !tableExists(t, s, "mig_two") {
		t.Fatal("migration tables were not created")
	}
	got := recordedMigrations(t, s)
	if got["0001_one"] != sha256Hex(migOne) || got["0002_two"] != sha256Hex(migTwo) || len(got) != 2 {
		t.Fatalf("recorded checksums = %v", got)
	}
	var appliedAt time.Time
	if err := s.Pool().QueryRow(ctx, `SELECT applied_at FROM schema_migrations WHERE version = '0001_one'`).Scan(&appliedAt); err != nil || appliedAt.IsZero() {
		t.Fatalf("applied_at = %v, err = %v", appliedAt, err)
	}
}

func TestApplyMigrationsRerunSkipsApplied(t *testing.T) {
	s := openMigrationStore(t)
	ctx := context.Background()
	fsys := testMigrations(map[string]string{"0001_one.sql": migOne, "0002_two.sql": migTwo})
	if _, err := s.applyMigrationFiles(ctx, fsys, "migrations"); err != nil {
		t.Fatalf("first apply: %v", err)
	}

	// Dropping a table proves the second run does not re-execute the migration.
	if _, err := s.Pool().Exec(ctx, `DROP TABLE mig_two`); err != nil {
		t.Fatalf("drop: %v", err)
	}
	report, err := s.applyMigrationFiles(ctx, fsys, "migrations")
	if err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if len(report.Applied) != 0 || strings.Join(report.Skipped, ",") != "0001_one,0002_two" {
		t.Fatalf("report = %+v, want everything skipped", report)
	}
	if tableExists(t, s, "mig_two") {
		t.Fatal("skipped migration was executed again")
	}
}

func TestApplyMigrationsDetectsModifiedMigration(t *testing.T) {
	s := openMigrationStore(t)
	ctx := context.Background()
	if _, err := s.applyMigrationFiles(ctx, testMigrations(map[string]string{"0001_one.sql": migOne}), "migrations"); err != nil {
		t.Fatalf("first apply: %v", err)
	}

	edited := migOne + "CREATE TABLE IF NOT EXISTS mig_sneaky (id TEXT PRIMARY KEY);\n"
	fsys := testMigrations(map[string]string{"0001_one.sql": edited, "0002_two.sql": migTwo})
	report, err := s.applyMigrationFiles(ctx, fsys, "migrations")

	var mismatch *ChecksumMismatchError
	if !errors.As(err, &mismatch) {
		t.Fatalf("err = %v, want *ChecksumMismatchError", err)
	}
	if mismatch.Version != "0001_one" || mismatch.Recorded != sha256Hex(migOne) || mismatch.Actual != sha256Hex(edited) {
		t.Fatalf("mismatch = %+v", mismatch)
	}
	for _, want := range []string{"0001_one", sha256Hex(migOne), sha256Hex(edited)} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %q", err, want)
		}
	}
	if len(report.Applied) != 0 || tableExists(t, s, "mig_two") || tableExists(t, s, "mig_sneaky") {
		t.Fatalf("mismatch must fail fast before applying anything; report = %+v", report)
	}

	states := mustStatus(t, s, fsys)
	if states["0001_one"] != "modified" || states["0002_two"] != "pending" {
		t.Fatalf("status = %v", states)
	}
}

func TestApplyMigrationsAppliesOnlyNewMigration(t *testing.T) {
	s := openMigrationStore(t)
	ctx := context.Background()
	if _, err := s.applyMigrationFiles(ctx, testMigrations(map[string]string{"0001_one.sql": migOne}), "migrations"); err != nil {
		t.Fatalf("first apply: %v", err)
	}
	if _, err := s.Pool().Exec(ctx, `DROP TABLE mig_one`); err != nil {
		t.Fatalf("drop: %v", err)
	}

	report, err := s.applyMigrationFiles(ctx, testMigrations(map[string]string{"0001_one.sql": migOne, "0002_two.sql": migTwo}), "migrations")
	if err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if strings.Join(report.Applied, ",") != "0002_two" || strings.Join(report.Skipped, ",") != "0001_one" {
		t.Fatalf("report = %+v", report)
	}
	if tableExists(t, s, "mig_one") || !tableExists(t, s, "mig_two") {
		t.Fatal("only the new migration should have executed")
	}
}

func TestApplyMigrationsFailedMigrationIsNotRecorded(t *testing.T) {
	s := openMigrationStore(t)
	ctx := context.Background()
	broken := "CREATE TABLE IF NOT EXISTS mig_two (id TEXT PRIMARY KEY);\nCREATE TABLE IF NOT EXISTS mig_bad (id NOT_A_TYPE);\n"
	fsys := testMigrations(map[string]string{"0001_one.sql": migOne, "0002_two.sql": broken})

	report, err := s.applyMigrationFiles(ctx, fsys, "migrations")
	if err == nil || !strings.Contains(err.Error(), "0002_two") {
		t.Fatalf("err = %v, want failure naming 0002_two", err)
	}
	if strings.Join(report.Applied, ",") != "0001_one" {
		t.Fatalf("report = %+v", report)
	}
	got := recordedMigrations(t, s)
	if _, ok := got["0002_two"]; ok || got["0001_one"] == "" {
		t.Fatalf("recorded = %v, want only 0001_one", got)
	}

	// The corrected file is a different checksum than anything recorded, so it applies cleanly.
	fixed := testMigrations(map[string]string{"0001_one.sql": migOne, "0002_two.sql": migTwo})
	report, err = s.applyMigrationFiles(ctx, fixed, "migrations")
	if err != nil || strings.Join(report.Applied, ",") != "0002_two" {
		t.Fatalf("retry report = %+v, err = %v", report, err)
	}
}

// Production predates schema_migrations: its schema exists from untracked runs of
// the embedded migrations. The first tracked run must keep data, execute only
// idempotent DDL, and record the checksum of every embedded file.
func TestEnsureSchemaBootstrapsExistingUntrackedDatabase(t *testing.T) {
	s := openMigrationStore(t)
	ctx := context.Background()

	files, err := loadMigrationFiles(migrationsFS, "migrations")
	if err != nil || len(files) < 2 {
		t.Fatalf("loadMigrationFiles: %v (%d files)", err, len(files))
	}
	for _, f := range files {
		for _, stmt := range splitSQLStatements(f.sql) {
			if _, err := s.Pool().Exec(ctx, stmt); err != nil {
				t.Fatalf("seed legacy schema %s: %v", f.version, err)
			}
		}
	}
	if tableExists(t, s, "schema_migrations") {
		t.Fatal("legacy database must not have schema_migrations")
	}
	now := time.Now().UTC()
	if _, err := s.Pool().Exec(ctx,
		`INSERT INTO users (id, email, created_at, updated_at) VALUES ('legacy-user', 'legacy@example.com', $1, $1)`, now); err != nil {
		t.Fatalf("seed legacy row: %v", err)
	}

	if err := s.EnsureSchema(ctx); err != nil {
		t.Fatalf("first tracked EnsureSchema on legacy database: %v", err)
	}
	got := recordedMigrations(t, s)
	if len(got) != len(files) {
		t.Fatalf("recorded %d migrations, want %d: %v", len(got), len(files), got)
	}
	for _, f := range files {
		if got[f.version] != f.checksum {
			t.Errorf("recorded checksum for %s = %q, want %q", f.version, got[f.version], f.checksum)
		}
	}
	var email string
	if err := s.Pool().QueryRow(ctx, `SELECT email FROM users WHERE id = 'legacy-user'`).Scan(&email); err != nil || email != "legacy@example.com" {
		t.Fatalf("legacy row lost: email=%q err=%v", email, err)
	}

	report, err := s.ApplyMigrations(ctx)
	if err != nil || len(report.Applied) != 0 || len(report.Skipped) != len(files) {
		t.Fatalf("second run report = %+v, err = %v; want all skipped", report, err)
	}
}

// Rolling back to an older release must not fail just because the database has
// recorded migrations the older binary does not embed.
func TestApplyMigrationsIgnoresRecordedMigrationMissingFromBinary(t *testing.T) {
	s := openMigrationStore(t)
	ctx := context.Background()
	if _, err := s.applyMigrationFiles(ctx, testMigrations(map[string]string{"0001_one.sql": migOne, "0002_two.sql": migTwo}), "migrations"); err != nil {
		t.Fatalf("apply: %v", err)
	}
	report, err := s.applyMigrationFiles(ctx, testMigrations(map[string]string{"0001_one.sql": migOne}), "migrations")
	if err != nil || strings.Join(report.Skipped, ",") != "0001_one" {
		t.Fatalf("report = %+v, err = %v", report, err)
	}
}

func TestMigrationStatusIsReadOnly(t *testing.T) {
	s := openMigrationStore(t)
	ctx := context.Background()

	states, err := s.MigrationStatus(ctx)
	if err != nil {
		t.Fatalf("MigrationStatus: %v", err)
	}
	for _, st := range states {
		if st.Status != "pending" {
			t.Errorf("%s status = %s, want pending", st.Version, st.Status)
		}
	}
	if tableExists(t, s, "schema_migrations") || tableExists(t, s, "users") {
		t.Fatal("MigrationStatus must not change the database")
	}

	if err := s.EnsureSchema(ctx); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}
	states, err = s.MigrationStatus(ctx)
	if err != nil {
		t.Fatalf("MigrationStatus after apply: %v", err)
	}
	for _, st := range states {
		if st.Status != "applied" || st.Recorded != st.Checksum {
			t.Errorf("%+v, want applied with matching checksum", st)
		}
	}
}

// Embedded migrations are recorded by checksum, so editing one after release is
// a deploy-blocking change; this pins today's files to idempotent DDL so the
// first production run can safely replay them.
func TestEmbeddedMigrationsAreIdempotentStatements(t *testing.T) {
	files, err := loadMigrationFiles(migrationsFS, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		for _, stmt := range splitSQLStatements(f.sql) {
			upper := strings.ToUpper(stmt)
			ok := strings.HasPrefix(upper, "CREATE TABLE IF NOT EXISTS ") ||
				strings.HasPrefix(upper, "CREATE INDEX IF NOT EXISTS ") ||
				strings.HasPrefix(upper, "CREATE UNIQUE INDEX IF NOT EXISTS ") ||
				(strings.HasPrefix(upper, "ALTER TABLE ") && strings.Contains(upper, " ADD COLUMN IF NOT EXISTS "))
			if !ok {
				t.Errorf("%s: statement is not idempotent additive DDL: %s", f.version, truncateSQL(stmt))
			}
		}
	}
}

func mustStatus(t *testing.T, s *Store, fsys fstest.MapFS) map[string]string {
	t.Helper()
	states, err := s.migrationStates(context.Background(), fsys, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, st := range states {
		out[st.Version] = st.Status
	}
	return out
}
