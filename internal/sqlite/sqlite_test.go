package sqlite_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/sqlite/sqlitetest"
	"github.com/thompson-ad/hewn/internal/training"
)

var update = os.Getenv("HEWN_UPDATE_GOLDEN") == "1"

// raw opens a second, plain handle on the same file, for assertions the
// production API deliberately cannot make (schema, pragmas, raw rows).
func raw(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(10000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestFreshMigrate(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	db, err := sqlite.Open(t.Context(), filepath.Join(dir, "hewn.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	res, err := db.Migrate(t.Context(), filepath.Join(dir, "snapshots"))
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	want := sqlite.MigrateResult{From: 0, To: sqlite.Latest()}
	if res != want {
		t.Errorf("Migrate = %+v, want %+v (an empty database gets no snapshot)", res, want)
	}
	if v, err := db.SchemaVersion(t.Context()); err != nil || v != sqlite.Latest() {
		t.Errorf("user_version = %d, %v; want %d", v, err, sqlite.Latest())
	}
	if _, err := os.Stat(filepath.Join(dir, "snapshots")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("snapshot dir exists after migrating an empty database: %v", err)
	}
}

func TestMigrateAgainIsANoOp(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	snapshots := filepath.Join(t.TempDir(), "snapshots")
	res, err := db.Migrate(t.Context(), snapshots)
	if err != nil {
		t.Fatal(err)
	}
	if want := (sqlite.MigrateResult{From: sqlite.Latest(), To: sqlite.Latest()}); res != want {
		t.Errorf("second Migrate = %+v, want %+v", res, want)
	}
	if _, err := os.Stat(snapshots); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a no-op migrate took a snapshot: %v", err)
	}
}

func TestMigrateRefusesADatabaseAhead(t *testing.T) {
	t.Parallel()
	path := sqlitetest.Path(t)
	if _, err := raw(t, path).ExecContext(t.Context(), "PRAGMA user_version = 99"); err != nil {
		t.Fatal(err)
	}
	db, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Migrate(t.Context(), t.TempDir())
	if !errors.Is(err, sqlite.ErrSchemaAhead) {
		t.Fatalf("Migrate on a database at 99 = %v, want ErrSchemaAhead", err)
	}
	if v, _ := db.SchemaVersion(t.Context()); v != 99 {
		t.Errorf("user_version = %d after refusing, want 99 untouched", v)
	}
}

// TestSchemaGolden pins the whole schema. Regenerate with make golden and
// review the diff: a change here must come from a new migration.
func TestSchemaGolden(t *testing.T) {
	t.Parallel()
	path := sqlitetest.Path(t)
	rows, err := raw(t, path).QueryContext(t.Context(),
		`SELECT type, name, tbl_name, coalesce(sql, '') FROM sqlite_schema ORDER BY type DESC, name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var typ, name, tbl, ddl string
		if err := rows.Scan(&typ, &name, &tbl, &ddl); err != nil {
			t.Fatal(err)
		}
		b.WriteString("-- " + typ + " " + name + " on " + tbl + "\n" + ddl + "\n\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	golden := filepath.Join("testdata", "schema.golden")
	if update {
		if err := os.WriteFile(golden, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (run make golden)", err)
	}
	if diff := cmp.Diff(string(want), b.String()); diff != "" {
		t.Errorf("schema differs from %s (-golden +actual):\n%s", golden, diff)
	}
}

// TestNullableColumns pins the columns roadmap steps 3 and 6 rely on being
// nullable already (design §4): relaxing NOT NULL later means rebuilding a
// STRICT table.
func TestNullableColumns(t *testing.T) {
	t.Parallel()
	db := raw(t, sqlitetest.Path(t))
	nullable := map[string][]string{
		"workouts":     {"program_id", "ordinal", "notes"},
		"sessions":     {"week", "day", "title", "notes"},
		"performances": {"slot_position", "movement_id", "prescribed_movement_id", "reason", "notes"},
		"sets":         {"load", "load_unit", "distance", "distance_unit", "notes"},
		"movements":    {"library_id", "merged_into"},
	}
	for table, cols := range nullable {
		notNull := columnsNotNull(t, db, table)
		for _, c := range cols {
			if nn, ok := notNull[c]; !ok || nn {
				t.Errorf("%s.%s: present=%v notnull=%v, want a nullable column", table, c, ok, nn)
			}
		}
	}
}

func columnsNotNull(t *testing.T, db *sql.DB, table string) map[string]bool {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), "SELECT name, \"notnull\" FROM pragma_table_info(?)", table)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	notNull := map[string]bool{}
	for rows.Next() {
		var name string
		var nn bool
		if err := rows.Scan(&name, &nn); err != nil {
			t.Fatal(err)
		}
		notNull[name] = nn
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return notNull
}

func TestForeignKeyCheckAfterSeeding(t *testing.T) {
	t.Parallel()
	path := sqlitetest.Path(t)
	db, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	sqlitetest.SeedUser(t, db, "user_a", "A")
	sqlitetest.SeedUser(t, db, "user_b", "B")
	rows, err := raw(t, path).QueryContext(t.Context(), "PRAGMA foreign_key_check")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if rows.Next() {
		t.Error("foreign_key_check reports a violation after seeding")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestWriteCommitsOnNil(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	sqlitetest.SeedUser(t, db, "user_a", "A")
	var users []sqlite.User
	if err := db.Read(t.Context(), func(tx *sqlite.Tx) (err error) { users, err = tx.ListUsers(); return }); err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0].Subject != "user_a" {
		t.Errorf("after a committed write, users = %+v", users)
	}
}

func TestWriteRollsBackOnError(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	boom := errors.New("boom")
	err := db.Write(t.Context(), func(tx *sqlite.Tx) error {
		if _, err := tx.AddUser("user_a", "A", sqlitetest.SeedTime); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("Write = %v, want the function's error", err)
	}
	assertNoUsers(t, db)
}

func TestWriteRollsBackOnPanicAndRepanics(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	func() {
		defer func() {
			if r := recover(); r != "boom" {
				t.Errorf("recovered %v, want the original panic", r)
			}
		}()
		_ = db.Write(t.Context(), func(tx *sqlite.Tx) error {
			if _, err := tx.AddUser("user_a", "A", sqlitetest.SeedTime); err != nil {
				return err
			}
			panic("boom")
		})
	}()
	assertNoUsers(t, db)
	// The writer connection is usable again.
	sqlitetest.SeedUser(t, db, "user_b", "B")
}

func TestWriteRefusesToNest(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	err := db.Write(t.Context(), func(tx *sqlite.Tx) error {
		return db.Write(tx.Context(), func(*sqlite.Tx) error { return nil })
	})
	if !errors.Is(err, sqlite.ErrNestedWrite) {
		t.Errorf("nested Write = %v, want ErrNestedWrite", err)
	}
}

// holdWriter takes the writer until the returned function is called.
func holdWriter(t *testing.T, db *sqlite.DB) (release func()) {
	t.Helper()
	held, done := make(chan struct{}), make(chan struct{})
	finished := make(chan error, 1)
	go func() {
		finished <- db.Write(context.Background(), func(*sqlite.Tx) error {
			close(held)
			<-done
			return nil
		})
	}()
	<-held
	return func() {
		close(done)
		if err := <-finished; err != nil {
			t.Errorf("the holding write: %v", err)
		}
	}
}

func TestWriteWithinIsBusyWhileTheWriterIsTaken(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	release := holdWriter(t, db)

	// A write that can't have the writer within its wait is busy, and never runs.
	ran := false
	err := db.WriteWithin(t.Context(), 20*time.Millisecond, func(*sqlite.Tx) error { ran = true; return nil })
	if e, ok := errors.AsType[*training.Error](err); !ok || e.Code != training.CodeBusy || ran {
		t.Errorf("WriteWithin while the writer is taken = %v (ran %v), want busy", err, ran)
	}
	// A request cancelled while it waits is cancelled, not busy.
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(10*time.Millisecond, cancel)
	err = db.WriteWithin(ctx, time.Minute, func(*sqlite.Tx) error { ran = true; return nil })
	if !errors.Is(err, context.Canceled) || ran {
		t.Errorf("WriteWithin cancelled while waiting = %v (ran %v), want context.Canceled", err, ran)
	}

	// Once the writer is free, the same write runs.
	release()
	if err := db.WriteWithin(t.Context(), 20*time.Millisecond, func(tx *sqlite.Tx) error {
		_, err := tx.AddUser("user_a", "A", sqlitetest.SeedTime)
		return err
	}); err != nil {
		t.Errorf("WriteWithin with the writer free = %v", err)
	}
}

func TestWriteWithinBoundsOnlyTheWait(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	// The transaction runs under the caller's context, so it may take longer than the wait.
	err := db.WriteWithin(t.Context(), 10*time.Millisecond, func(tx *sqlite.Tx) error {
		time.Sleep(50 * time.Millisecond)
		_, err := tx.AddUser("user_a", "A", sqlitetest.SeedTime)
		return err
	})
	if err != nil {
		t.Fatalf("a write longer than its wait = %v", err)
	}
	var users []sqlite.User
	if err := db.Read(t.Context(), func(tx *sqlite.Tx) (err error) { users, err = tx.ListUsers(); return }); err != nil || len(users) != 1 {
		t.Errorf("users = %+v, %v", users, err)
	}
}

func TestReadCannotWrite(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	err := db.Read(t.Context(), func(tx *sqlite.Tx) error {
		_, err := tx.AddUser("user_a", "A", sqlitetest.SeedTime)
		return err
	})
	if err == nil {
		t.Fatal("AddUser inside Read succeeded")
	}
	assertNoUsers(t, db)
}

func TestAddUserCreatesTheDefaultProfile(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	u := sqlitetest.SeedUser(t, db, "user_a", "Aaron")
	if err := training.CheckID(training.KindUser, u.ID); err != nil {
		t.Errorf("user id %q: %v", u.ID, err)
	}
	var p training.Profile
	if err := db.Read(t.Context(), func(tx *sqlite.Tx) (err error) { p, err = tx.Profile(u.ID); return }); err != nil {
		t.Fatal(err)
	}
	want := training.Profile{Units: "kg", Timezone: "UTC", Body: "", UpdatedAt: sqlitetest.SeedTime}
	if diff := cmp.Diff(want, p); diff != "" {
		t.Errorf("profile (-want +got):\n%s", diff)
	}
}

func TestAddUserTwiceIsAConflict(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	sqlitetest.SeedUser(t, db, "user_a", "A")
	err := db.Write(t.Context(), func(tx *sqlite.Tx) error {
		_, err := tx.AddUser("user_a", "Again", sqlitetest.SeedTime)
		return err
	})
	if e, ok := errors.AsType[*training.Error](err); !ok || e.Code != training.CodeConflict {
		t.Errorf("second AddUser = %v, want conflict", err)
	}
}

func TestUserBySubject(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	a := sqlitetest.SeedUser(t, db, "user_a", "A")
	err := db.Read(t.Context(), func(tx *sqlite.Tx) error {
		got, ok, err := tx.UserBySubject("user_a")
		if err != nil || !ok || got != a {
			t.Errorf("UserBySubject(user_a) = %+v, %v, %v; want %+v", got, ok, err, a)
		}
		if _, ok, err := tx.UserBySubject("nobody"); ok || err != nil {
			t.Errorf("UserBySubject(nobody) = %v, %v; want not found, no error", ok, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRemoveUser(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	sqlitetest.SeedUser(t, db, "user_a", "A")
	if err := db.Write(t.Context(), func(tx *sqlite.Tx) error { return tx.RemoveUser("user_a") }); err != nil {
		t.Fatalf("RemoveUser: %v", err)
	}
	assertNoUsers(t, db)

	err := db.Write(t.Context(), func(tx *sqlite.Tx) error { return tx.RemoveUser("user_a") })
	if e, ok := errors.AsType[*training.Error](err); !ok || e.Code != training.CodeNotFound {
		t.Errorf("removing a missing user = %v, want not_found", err)
	}
}

func TestRemoveUserWithDataIsRefused(t *testing.T) {
	t.Parallel()
	path := sqlitetest.Path(t)
	db, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	u := sqlitetest.SeedUser(t, db, "user_a", "A")
	// A raw row stands in for history: the tools that create movements arrive later.
	if _, err := raw(t, path).ExecContext(t.Context(),
		`INSERT INTO movements (id, user_id, name, rep_unit, laterality, created_at) VALUES (?, ?, 'Pull Up', 'reps', 'bilateral', ?)`,
		training.NewID(training.KindMovement), u.ID, sqlitetest.SeedTime); err != nil {
		t.Fatal(err)
	}
	err = db.Write(t.Context(), func(tx *sqlite.Tx) error { return tx.RemoveUser("user_a") })
	if e, ok := errors.AsType[*training.Error](err); !ok || e.Code != training.CodeConflict {
		t.Errorf("removing a user with data = %v, want conflict", err)
	}
}

func TestProfileOfUnknownUserIsNotFound(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	err := db.Read(t.Context(), func(tx *sqlite.Tx) error {
		_, err := tx.Profile(training.NewID(training.KindUser))
		return err
	})
	if e, ok := errors.AsType[*training.Error](err); !ok || e.Code != training.CodeNotFound {
		t.Errorf("Profile(unknown) = %v, want not_found", err)
	}
}

func TestPing(t *testing.T) {
	t.Parallel()
	if err := sqlitetest.Open(t).Ping(t.Context()); err != nil {
		t.Errorf("Ping: %v", err)
	}
}

func assertNoUsers(t *testing.T, db *sqlite.DB) {
	t.Helper()
	var users []sqlite.User
	if err := db.Read(t.Context(), func(tx *sqlite.Tx) (err error) { users, err = tx.ListUsers(); return }); err != nil {
		t.Fatal(err)
	}
	if len(users) != 0 {
		t.Errorf("users = %+v, want none", users)
	}
}

func TestSaveProfile(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	a := sqlitetest.SeedUser(t, db, "sub_a", "A")
	b := sqlitetest.SeedUser(t, db, "sub_b", "B")
	want := training.Profile{Units: training.LB, Timezone: "Pacific/Auckland", Body: "Home gym.", UpdatedAt: "2026-10-02T09:00:00Z"}
	err := db.Write(t.Context(), func(tx *sqlite.Tx) error {
		if err := tx.SaveProfile(a.ID, want); err != nil {
			return err
		}
		if err := tx.SaveProfile("usr_nobody", want); err == nil {
			t.Error("saved a profile for no user")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	err = db.Read(t.Context(), func(tx *sqlite.Tx) error {
		if got, err := tx.Profile(a.ID); err != nil || got != want {
			t.Errorf("A's profile = %+v, %v", got, err)
		}
		if got, err := tx.Profile(b.ID); err != nil || got.Body != "" || got.Units != training.KG {
			t.Errorf("B's profile = %+v, %v", got, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
