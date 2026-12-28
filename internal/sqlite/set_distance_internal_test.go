package sqlite

import (
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/training"
)

// TestSetsFromBeforeDistance: a set stored before migration 0005, and one the
// previous binary inserts after it, with the column list it had, both read
// back with no distance (roadmap §3 rule 1).
func TestSetsFromBeforeDistance(t *testing.T) {
	t.Parallel()
	const before = 4 // the schema version before sets had a distance
	db, dir := openFresh(t)
	snapshots, now := filepath.Join(dir, "snapshots"), fixedNow("2026-10-01T06:00:00Z")
	ms := embedded(t)
	if _, err := db.migrate(t.Context(), snapshots, ms[:before], now); err != nil {
		t.Fatal(err)
	}
	const insertSet = `INSERT INTO sets (id, performance_id, position, side, value, unit, load, load_unit, notes)
		VALUES (?, 'prf_x', ?, 'none', ?, 'seconds', NULL, NULL, NULL)`

	// Given a set stored before the migration
	db.exec(t, `INSERT INTO users (id, auth_subject, display_name, created_at) VALUES ('usr_x', 'sub', 'A', '2026-10-01T06:00:00Z')`)
	db.exec(t, `INSERT INTO movements (id, user_id, name, rep_unit, laterality, created_at)
		VALUES ('mov_x', 'usr_x', 'Outdoor Ride', 'seconds', 'bilateral', '2026-10-01T06:00:00Z')`)
	db.exec(t, `INSERT INTO workouts (id, user_id, performed_on, gym, created_at, updated_at)
		VALUES ('wo_x', 'usr_x', '2026-10-01', 'Home', '2026-10-01T06:00:00Z', '2026-10-01T06:00:00Z')`)
	db.exec(t, `INSERT INTO performances (id, workout_id, position, status, movement_id) VALUES ('prf_x', 'wo_x', 1, 'added', 'mov_x')`)
	db.exec(t, insertSet, "set_1", 1, 2700)

	// When the database is migrated, and the previous binary inserts another
	if _, err := db.migrate(t.Context(), snapshots, ms, now); err != nil {
		t.Fatal(err)
	}
	db.exec(t, insertSet, "set_2", 2, 1800)

	// Then both read back whole, with no distance, in the workout and in the history
	want := []training.SetOut{
		{Position: 1, Side: training.None, Value: 2700, Unit: training.Seconds},
		{Position: 2, Side: training.None, Value: 1800, Unit: training.Seconds},
	}
	err := db.Read(t.Context(), func(tx *Tx) error {
		w, err := tx.Workout("usr_x", "wo_x")
		if err != nil {
			return err
		}
		if diff := cmp.Diff(want, w.Performances[0].Sets); diff != "" {
			t.Errorf("workout (-want +got):\n%s", diff)
		}
		past, _, err := tx.PastPerformances("usr_x", []string{"mov_x"}, "", 5)
		if err != nil {
			return err
		}
		if len(past) != 1 {
			t.Fatalf("history = %+v, want one performance", past)
		}
		if diff := cmp.Diff(want, past[0].Sets); diff != "" {
			t.Errorf("history (-want +got):\n%s", diff)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
