package sqlite

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// These tests drive the migrator with synthetic migration lists, because the
// behaviours they pin (snapshots, foreign-key checks, pruning) only show up
// when a second migration is pending.

func openFresh(t *testing.T) (*DB, string) {
	t.Helper()
	dir := t.TempDir()
	db, err := Open(t.Context(), filepath.Join(dir, "hewn.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db, dir
}

func embedded(t *testing.T) []migration {
	t.Helper()
	ms, err := loadMigrations(migrationFiles)
	if err != nil {
		t.Fatal(err)
	}
	return ms
}

func fixedNow(s string) func() time.Time {
	return func() time.Time {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			panic(err)
		}
		return t
	}
}

func (db *DB) exec(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := db.writer.ExecContext(t.Context(), q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func (db *DB) count(t *testing.T, q string) int {
	t.Helper()
	var n int
	if err := db.reader.QueryRowContext(t.Context(), q).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

func TestSnapshotBeforeAPendingMigration(t *testing.T) {
	t.Parallel()
	db, dir := openFresh(t)
	snapshots := filepath.Join(dir, "snapshots")
	ms := embedded(t)
	if _, err := db.migrate(t.Context(), snapshots, ms, fixedNow("2026-10-01T06:00:00Z")); err != nil {
		t.Fatal(err)
	}
	db.exec(t, `INSERT INTO users (id, auth_subject, display_name, created_at) VALUES ('usr_x', 'sub', 'A', '2026-10-01T06:00:00Z')`)

	next := migration{version: len(ms) + 1, name: "add_widgets", sql: "CREATE TABLE widgets (id TEXT PRIMARY KEY) STRICT;"}
	res, err := db.migrate(t.Context(), snapshots, append(slices.Clone(ms), next), fixedNow("2026-10-02T07:08:09Z"))
	if err != nil {
		t.Fatal(err)
	}
	wantPath := filepath.Join(snapshots, fmt.Sprintf("pre-migrate-%d-to-%d-20261002T070809.000000000Z.db", len(ms), len(ms)+1))
	if res.From != len(ms) || res.To != len(ms)+1 || res.Snapshot != wantPath {
		t.Errorf("migrate = %+v, want %d → %d with snapshot %s", res, len(ms), len(ms)+1, wantPath)
	}
	snap, err := Open(t.Context(), wantPath)
	if err != nil {
		t.Fatal(err)
	}
	defer snap.Close()
	if n := snap.count(t, "SELECT count(*) FROM users"); n != 1 {
		t.Errorf("snapshot holds %d users, want the 1 from before the migration", n)
	}
	if n := snap.count(t, "SELECT count(*) FROM sqlite_schema WHERE name = 'widgets'"); n != 0 {
		t.Error("snapshot already has the new table; it must be taken before migrating")
	}
	if n := db.count(t, "SELECT count(*) FROM sqlite_schema WHERE name = 'widgets'"); n != 1 {
		t.Error("the pending migration did not run")
	}
}

func TestForeignKeyViolationRollsBackTheMigration(t *testing.T) {
	t.Parallel()
	db, dir := openFresh(t)
	ms := embedded(t)
	if _, err := db.migrate(t.Context(), dir, ms, fixedNow("2026-10-01T06:00:00Z")); err != nil {
		t.Fatal(err)
	}
	bad := migration{version: len(ms) + 1, name: "dangling", foreignOff: true,
		sql: `INSERT INTO profiles (user_id, updated_at) VALUES ('usr_ghost', '2026-10-01T06:00:00Z');`}
	_, err := db.migrate(t.Context(), dir, append(slices.Clone(ms), bad), fixedNow("2026-10-01T06:00:01Z"))
	if err == nil || !strings.Contains(err.Error(), "foreign_key_check") {
		t.Fatalf("migrate = %v, want a foreign_key_check failure", err)
	}
	if v, _ := db.SchemaVersion(t.Context()); v != len(ms) {
		t.Errorf("user_version = %d, want %d (rolled back)", v, len(ms))
	}
	if n := db.count(t, "SELECT count(*) FROM profiles"); n != 0 {
		t.Errorf("profiles = %d, want the dangling row rolled back", n)
	}
	// foreign_keys is back on for the writer after a foreign_keys=off migration.
	var on int
	if err := db.writer.QueryRowContext(t.Context(), "PRAGMA foreign_keys").Scan(&on); err != nil || on != 1 {
		t.Errorf("PRAGMA foreign_keys = %d, %v; want 1", on, err)
	}
}

func TestSnapshotsKeepTheNewestFive(t *testing.T) {
	t.Parallel()
	db, dir := openFresh(t)
	snapshots := filepath.Join(dir, "snapshots")
	ms := embedded(t)
	if _, err := db.migrate(t.Context(), snapshots, ms, fixedNow("2026-10-01T06:00:00Z")); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 7; i++ {
		ms = append(ms, migration{version: len(ms) + 1, name: fmt.Sprintf("t%d", i), sql: fmt.Sprintf("CREATE TABLE t%d (id TEXT) STRICT;", i)})
		if _, err := db.migrate(t.Context(), snapshots, ms, fixedNow(fmt.Sprintf("2026-10-01T06:00:%02dZ", i))); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := filepath.Glob(filepath.Join(snapshots, "pre-migrate-*.db"))
	if len(got) != 5 {
		t.Fatalf("kept %d snapshots, want 5: %v", len(got), got)
	}
	var stamps []string
	for _, p := range got {
		stamps = append(stamps, p[strings.LastIndexByte(p, '-')+1:])
	}
	slices.Sort(stamps)
	want := []string{"20261001T060003.000000000Z.db", "20261001T060004.000000000Z.db", "20261001T060005.000000000Z.db",
		"20261001T060006.000000000Z.db", "20261001T060007.000000000Z.db"}
	if !slices.Equal(stamps, want) {
		t.Errorf("kept %v, want the newest five %v", stamps, want)
	}
}

func TestLoadMigrationsChecksNames(t *testing.T) {
	t.Parallel()
	tests := map[string]fstest.MapFS{
		"gap":       {"migrations/0001_a.sql": {}, "migrations/0003_c.sql": {}},
		"no name":   {"migrations/0001.sql": {}},
		"short num": {"migrations/1_a.sql": {}},
	}
	for name, fsys := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := loadMigrations(fsys); err == nil {
				t.Error("loadMigrations accepted it")
			}
		})
	}
	ms, err := loadMigrations(fstest.MapFS{
		"migrations/0001_a.sql": {Data: []byte("CREATE TABLE a (x) STRICT;")},
		"migrations/0002_b.sql": {Data: []byte("-- hewn:foreign_keys=off\nCREATE TABLE b (x) STRICT;")},
	})
	if err != nil || len(ms) != 2 || ms[0].foreignOff || !ms[1].foreignOff || ms[1].name != "b" {
		t.Errorf("loadMigrations = %+v, %v", ms, err)
	}
}

// TestMigrationsImmutable is roadmap rule 1 as code (design §11.3): every
// committed migration's SHA-256 is listed in migrations/CHECKSUMS and may
// never change. New files are appended with HEWN_UPDATE_GOLDEN=1 (make
// golden); an existing entry is never rewritten, even with the flag.
func TestMigrationsImmutable(t *testing.T) {
	t.Parallel()
	const sums = "migrations/CHECKSUMS"
	listed := map[string]string{}
	var order []string
	data, err := os.ReadFile(sums)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(data)) {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		hash, file, ok := strings.Cut(line, "  ")
		if !ok {
			t.Fatalf("%s: malformed line %q", sums, line)
		}
		listed[file] = hash
		order = append(order, file)
	}

	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	var added []string
	for _, path := range files {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(b)
		got := hex.EncodeToString(sum[:])
		name := filepath.Base(path)
		want, ok := listed[name]
		switch {
		case ok && want != got:
			t.Errorf("%s changed after it was committed (sha256 %s, CHECKSUMS says %s). Migrations are immutable: revert it and add a new migration.", name, got, want)
		case !ok && os.Getenv("HEWN_UPDATE_GOLDEN") == "1":
			added = append(added, got+"  "+name+"\n")
		case !ok:
			t.Errorf("%s is not in %s; run make golden to record it", name, sums)
		}
		delete(listed, name)
	}
	for name := range listed {
		t.Errorf("%s lists %s, which no longer exists. Migrations are never deleted.", sums, name)
	}
	if len(added) > 0 {
		f, err := os.OpenFile(sums, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if len(order) == 0 {
			added = append([]string{"# SHA-256 of every committed migration. Append-only: see TestMigrationsImmutable.\n"}, added...)
		}
		for _, line := range added {
			if _, err := f.WriteString(line); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestMigrateTakesTheContext(t *testing.T) {
	t.Parallel()
	db, dir := openFresh(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := db.Migrate(ctx, dir); err == nil {
		t.Error("Migrate with a cancelled context succeeded")
	}
}
