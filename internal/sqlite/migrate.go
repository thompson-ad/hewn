package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// migration is one embedded migrations/NNNN_name.sql file.
type migration struct {
	version    int
	name       string
	sql        string
	foreignOff bool // the file starts with "-- hewn:foreign_keys=off"
}

// MigrateResult says what Migrate did.
type MigrateResult struct {
	From, To int    // user_version before and after
	Snapshot string // the pre-migration snapshot's path, if one was taken
}

// ErrSchemaAhead means the database's user_version is newer than this
// binary's migrations: a rollback. serve warns and carries on (migrations are
// additive, so the older binary still works); migrate refuses.
var ErrSchemaAhead = errors.New("database schema is ahead of this binary")

// keepSnapshots is how many pre-migration snapshots Migrate keeps.
const keepSnapshots = 5

// Latest is the schema version this binary's migrations reach.
func Latest() int {
	ms, err := loadMigrations(migrationFiles)
	if err != nil {
		panic(err) // the embedded files are checked by the tests
	}
	return len(ms)
}

// SchemaVersion reads PRAGMA user_version.
func (db *DB) SchemaVersion(ctx context.Context) (int, error) {
	var v int
	err := db.reader.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v)
	return v, err
}

// Migrate applies every pending embedded migration (design §10.3). Before
// the first pending migration on a database that already has a schema, it
// writes a snapshot into snapshotDir with VACUUM INTO and keeps the newest
// five. If the database is ahead of the binary it returns ErrSchemaAhead
// and changes nothing.
func (db *DB) Migrate(ctx context.Context, snapshotDir string) (MigrateResult, error) {
	ms, err := loadMigrations(migrationFiles)
	if err != nil {
		return MigrateResult{}, err
	}
	return db.migrate(ctx, snapshotDir, ms, time.Now)
}

func (db *DB) migrate(ctx context.Context, snapshotDir string, ms []migration, now func() time.Time) (MigrateResult, error) {
	conn, err := db.writer.Conn(ctx)
	if err != nil {
		return MigrateResult{}, err
	}
	defer func() { _ = conn.Close() }()

	var from, tables int
	if err := conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&from); err != nil {
		return MigrateResult{}, err
	}
	res := MigrateResult{From: from, To: from}
	latest := len(ms)
	if from > latest {
		return res, fmt.Errorf("%w: database at version %d, binary knows %d", ErrSchemaAhead, from, latest)
	}
	if from == latest {
		return res, nil
	}

	if err := conn.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema").Scan(&tables); err != nil {
		return res, err
	}
	if tables > 0 {
		res.Snapshot, err = snapshot(ctx, conn, snapshotDir, from, latest, now().UTC())
		if err != nil {
			return res, fmt.Errorf("pre-migration snapshot: %w", err)
		}
	}

	for _, m := range ms[from:] {
		if err := applyMigration(ctx, conn, m); err != nil {
			return res, fmt.Errorf("migration %04d_%s: %w", m.version, m.name, err)
		}
		res.To = m.version
	}
	if _, err := conn.ExecContext(ctx, "PRAGMA optimize"); err != nil {
		return res, fmt.Errorf("optimize: %w", err)
	}
	return res, nil
}

// applyMigration runs one migration in its own BEGIN IMMEDIATE transaction
// and refuses to commit if it leaves a foreign-key violation behind.
func applyMigration(ctx context.Context, conn *sql.Conn, m migration) (err error) {
	if m.foreignOff {
		if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys=OFF"); err != nil {
			return err
		}
		defer func() {
			if _, onErr := conn.ExecContext(ctx, "PRAGMA foreign_keys=ON"); onErr != nil && err == nil {
				err = onErr
			}
		}()
	}
	tx, err := conn.BeginTx(ctx, nil) // the writer's DSN makes this BEGIN IMMEDIATE
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var current int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&current); err != nil {
		return err
	}
	if current >= m.version {
		return nil // another process got here first
	}
	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	violations := 0
	for rows.Next() {
		violations++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if violations > 0 {
		return fmt.Errorf("foreign_key_check found %d violation(s); rolled back", violations)
	}
	// PRAGMA does not take bound parameters; the version is an int we parsed.
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = "+strconv.Itoa(m.version)); err != nil {
		return err
	}
	return tx.Commit()
}

// snapshot writes VACUUM INTO <dir>/pre-migrate-<from>-to-<to>-<UTC>.db and
// prunes all but the newest keepSnapshots.
func snapshot(ctx context.Context, conn *sql.Conn, dir string, from, to int, now time.Time) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, fmt.Sprintf("pre-migrate-%d-to-%d-%s.db", from, to, now.Format("20060102T150405.000000000Z")))
	if _, err := conn.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		return "", err
	}
	return path, pruneSnapshots(dir)
}

func pruneSnapshots(dir string) error {
	matches, err := filepath.Glob(filepath.Join(dir, "pre-migrate-*.db"))
	if err != nil {
		return err
	}
	stamp := func(p string) string { return p[strings.LastIndexByte(p, '-')+1:] }
	slices.SortFunc(matches, func(a, b string) int { return strings.Compare(stamp(b), stamp(a)) }) // newest first
	var errs []error
	for _, old := range matches[min(len(matches), keepSnapshots):] {
		errs = append(errs, os.Remove(old))
	}
	return errors.Join(errs...)
}

// loadMigrations reads migrations/NNNN_name.sql in order and checks the
// numbers run 1..N with no gaps.
func loadMigrations(fsys fs.FS) ([]migration, error) {
	entries, err := fs.Glob(fsys, "migrations/*.sql")
	if err != nil {
		return nil, err
	}
	slices.Sort(entries)
	ms := make([]migration, 0, len(entries))
	for i, path := range entries {
		base := strings.TrimSuffix(filepath.Base(path), ".sql")
		num, name, ok := strings.Cut(base, "_")
		v, err := strconv.Atoi(num)
		if !ok || err != nil || len(num) != 4 || name == "" {
			return nil, fmt.Errorf("migration file %s is not named NNNN_name.sql", path)
		}
		if v != i+1 {
			return nil, fmt.Errorf("migration %s: expected number %04d", path, i+1)
		}
		b, err := fs.ReadFile(fsys, path)
		if err != nil {
			return nil, err
		}
		first, _, _ := strings.Cut(string(b), "\n")
		ms = append(ms, migration{
			version:    v,
			name:       name,
			sql:        string(b),
			foreignOff: strings.TrimSpace(first) == "-- hewn:foreign_keys=off",
		})
	}
	return ms, nil
}
