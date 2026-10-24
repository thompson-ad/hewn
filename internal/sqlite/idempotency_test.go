package sqlite_test

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/sqlite/sqlitetest"
	"github.com/thompson-ad/hewn/internal/training"
)

func TestIdempotencyKeysAreEachUsersOwnAndPurgeByAge(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	a := sqlitetest.SeedUser(t, db, "sub_a", "A")
	b := sqlitetest.SeedUser(t, db, "sub_b", "B")
	hash := strings.Repeat("0", 64)
	old := training.UsedKey{Tool: "record_workout", ArgsSHA256: hash, Result: []byte(`{"mode":"committed"}`), CreatedAt: "2026-10-05T17:59:59Z"}
	fresh := training.UsedKey{Tool: "update_profile", ArgsSHA256: hash, Result: []byte(`{"mode":"committed"}`), CreatedAt: "2026-10-05T18:00:00Z"}

	err := db.Write(t.Context(), func(tx *sqlite.Tx) error {
		for _, k := range []struct {
			user, key string
			used      training.UsedKey
		}{{a.ID, "old", old}, {a.ID, "fresh", fresh}, {b.ID, "old", old}} {
			if err := tx.SaveIdempotencyKey(k.user, k.key, k.used); err != nil {
				return err
			}
		}
		// A key is stored once per user.
		if err := tx.SaveIdempotencyKey(a.ID, "fresh", fresh); err == nil {
			t.Error("A's key was stored twice")
		}
		return tx.PurgeIdempotencyKeys(a.ID, "2026-10-05T18:00:00Z")
	})
	if err != nil {
		t.Fatal(err)
	}

	err = db.Read(t.Context(), func(tx *sqlite.Tx) error {
		for _, k := range []struct {
			user, key string
			want      *training.UsedKey
		}{
			{a.ID, "old", nil},      // purged: older than the cut-off
			{a.ID, "fresh", &fresh}, // kept: created at the cut-off
			{b.ID, "old", &old},     // another user's keys are not purged
			{b.ID, "fresh", nil},    // and A's are not B's
		} {
			got, ok, err := tx.IdempotencyKey(k.user, k.key)
			if err != nil {
				return err
			}
			if ok != (k.want != nil) || k.want != nil && !cmp.Equal(*k.want, got) {
				t.Errorf("IdempotencyKey(%s, %s) = %+v, %v; want %+v", k.user, k.key, got, ok, k.want)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
