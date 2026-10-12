// Package sqlitetest gives each test its own real, migrated SQLite file.
//
// The schema is migrated once per test binary into a template; each test
// gets a VACUUM INTO copy in its own tb.TempDir(), opened with the production
// sqlite.Open. The seeders here are for the sqlite package's own tests only:
// every other layer reaches a state through the real tools (design §11.1).
package sqlitetest

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/thompson-ad/hewn/internal/sqlite"
)

// SeedTime is the timestamp seeders write.
const SeedTime = "2026-10-01T06:00:00Z"

var template = sync.OnceValues(func() (*sqlite.DB, error) {
	ctx := context.Background()
	dir, err := os.MkdirTemp("", "hewn-sqlitetest-")
	if err != nil {
		return nil, err
	}
	db, err := sqlite.Open(ctx, filepath.Join(dir, "template.db"))
	if err != nil {
		return nil, err
	}
	if _, err := db.Migrate(ctx, filepath.Join(dir, "snapshots")); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil // kept open for the life of the test binary
})

// Path copies the migrated template into a fresh file under tb.TempDir() and
// returns its path, for tests that open the database themselves (the CLI).
func Path(tb testing.TB) string {
	tb.Helper()
	tmpl, err := template()
	if err != nil {
		tb.Fatalf("sqlitetest: migrate template: %v", err)
	}
	path := filepath.Join(tb.TempDir(), "hewn.db")
	if err := tmpl.VacuumInto(tb.Context(), path); err != nil {
		tb.Fatalf("sqlitetest: copy template: %v", err)
	}
	return path
}

// Open returns a migrated database of the test's own, closed at cleanup.
func Open(tb testing.TB) *sqlite.DB {
	tb.Helper()
	db, err := sqlite.Open(tb.Context(), Path(tb))
	if err != nil {
		tb.Fatalf("sqlitetest: open: %v", err)
	}
	tb.Cleanup(func() {
		if err := db.Close(); err != nil {
			tb.Errorf("sqlitetest: close: %v", err)
		}
	})
	return db
}

// SeedUser enables a user with the default profile and returns it.
func SeedUser(tb testing.TB, db *sqlite.DB, subject, name string) sqlite.User {
	tb.Helper()
	var u sqlite.User
	err := db.Write(tb.Context(), func(tx *sqlite.Tx) error {
		var err error
		u, err = tx.AddUser(subject, name, SeedTime)
		return err
	})
	if err != nil {
		tb.Fatalf("sqlitetest: seed user %s: %v", subject, err)
	}
	return u
}
