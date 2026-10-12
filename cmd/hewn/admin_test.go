package main

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/sqlite/sqlitetest"
	"github.com/thompson-ad/hewn/internal/training"
)

// hewn runs the CLI in-process against getenv and returns stdout.
func hewn(t *testing.T, getenv func(string) string, args ...string) (string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	err := run(t.Context(), args, getenv, &stdout, &stderr)
	return stdout.String(), err
}

func TestMigrateCommand(t *testing.T) {
	t.Parallel()
	getenv := env("HEWN_DB_PATH", filepath.Join(t.TempDir(), "hewn.db"))

	out, err := hewn(t, getenv, "migrate")
	if err != nil {
		t.Fatalf("first migrate: %v", err)
	}
	if !strings.Contains(out, fmt.Sprintf("migrated schema from version 0 to %d", sqlite.Latest())) {
		t.Errorf("first migrate printed %q", out)
	}
	out, err = hewn(t, getenv, "migrate")
	if err != nil || !strings.Contains(out, fmt.Sprintf("schema already at version %d", sqlite.Latest())) {
		t.Errorf("second migrate = %q, %v; want a no-op", out, err)
	}
}

func TestMigrateCommandRefusesADatabaseAhead(t *testing.T) {
	t.Parallel()
	path := sqlitetest.Path(t)
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), "PRAGMA user_version = 42"); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	if _, err := hewn(t, env("HEWN_DB_PATH", path), "migrate"); !errors.Is(err, sqlite.ErrSchemaAhead) {
		t.Errorf("migrate on a database ahead = %v, want ErrSchemaAhead", err)
	}
}

func TestUserCommands(t *testing.T) {
	t.Parallel()
	getenv := env("HEWN_DB_PATH", sqlitetest.Path(t))

	out, err := hewn(t, getenv, "user", "add", "--subject", "user_01ABC", "--name", "Aaron")
	if err != nil {
		t.Fatalf("user add: %v", err)
	}
	id := strings.TrimSpace(out[strings.LastIndex(out, " as ")+4:])
	if !strings.HasPrefix(out, "enabled Aaron (subject user_01ABC) as usr_") || training.CheckID(training.KindUser, id) != nil {
		t.Errorf("user add printed %q", out)
	}

	if _, err := hewn(t, getenv, "user", "add", "--subject", "user_01ABC", "--name", "Again"); err == nil ||
		!strings.Contains(err.Error(), "already enabled") {
		t.Errorf("adding the same subject again = %v, want a conflict", err)
	}

	out, err = hewn(t, getenv, "user", "list")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "ID") || !strings.Contains(lines[1], "user_01ABC") || !strings.Contains(lines[1], "Aaron") {
		t.Errorf("user list printed:\n%s", out)
	}

	if out, err := hewn(t, getenv, "user", "remove", "--subject", "user_01ABC"); err != nil || !strings.Contains(out, "removed") {
		t.Errorf("user remove = %q, %v", out, err)
	}
	out, _ = hewn(t, getenv, "user", "list")
	if strings.Contains(out, "user_01ABC") {
		t.Errorf("user still listed after remove:\n%s", out)
	}
}

func TestUserCommandsNeedAMigratedDatabase(t *testing.T) {
	t.Parallel()
	getenv := env("HEWN_DB_PATH", filepath.Join(t.TempDir(), "hewn.db"))
	_, err := hewn(t, getenv, "user", "list")
	if err == nil || !strings.Contains(err.Error(), "run hewn migrate") {
		t.Errorf("user list on an empty database = %v, want a pointer to hewn migrate", err)
	}
}

func TestUserCommandUsage(t *testing.T) {
	t.Parallel()
	getenv := env("HEWN_DB_PATH", sqlitetest.Path(t))
	for _, args := range [][]string{
		{"user"},
		{"user", "add", "--subject", "x"},
		{"user", "add", "--name", "x"},
		{"user", "remove"},
		{"user", "list", "extra"},
		{"user", "frob"},
		{"migrate", "extra"},
	} {
		if _, err := hewn(t, getenv, args...); err == nil || !strings.Contains(err.Error(), "usage") {
			t.Errorf("hewn %v = %v, want a usage error", args, err)
		}
	}
}
