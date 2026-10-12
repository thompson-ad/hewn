package sqlite_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/sqlite/sqlitetest"
	"github.com/thompson-ad/hewn/internal/training"
)

func TestMovementSummariesAndLinkMovement(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	a := sqlitetest.SeedUser(t, db, "sub_a", "A")
	b := sqlitetest.SeedUser(t, db, "sub_b", "B")

	var saved sqlite.SavedImport
	err := db.Write(t.Context(), func(tx *sqlite.Tx) (err error) {
		if saved, err = tx.SaveImport(a.ID, oneSlotImport("First"), sqlitetest.SeedTime); err != nil {
			return err
		}
		pullUp := training.Movement{ID: saved.Created[0], Name: "Pull Up", LibraryID: "pull-up", RepUnit: training.Reps, Laterality: training.Bilateral}
		_, err = tx.SaveWorkout(a.ID, training.WorkoutPlan{
			Workout: training.StoredWorkout{ProgramID: saved.ProgramID, Session: &training.SessionOut{Ordinal: 1}, PerformedOn: "2026-10-04", Gym: "Home",
				Performances: []training.StoredPerformance{{Slot: 1, Status: training.Done, Movement: &pullUp, Prescribed: &pullUp,
					Sets: []training.SetOut{{Position: 1, Side: training.None, Value: 8, Unit: training.Reps}}}}},
			Targets: []training.MovementTarget{{ID: pullUp.ID, New: -1}},
		}, sqlitetest.SeedTime)
		if err != nil {
			return err
		}
		// B cannot relink A's movement.
		if err := tx.LinkMovement(b.ID, training.Movement{ID: pullUp.ID, RepUnit: training.Seconds, Laterality: training.Unilateral}); err == nil {
			t.Error("B relinked A's movement")
		}
		return tx.LinkMovement(a.ID, training.Movement{ID: pullUp.ID, RepUnit: training.Seconds, Laterality: training.Unilateral})
	})
	if err != nil {
		t.Fatal(err)
	}
	err = db.Read(t.Context(), func(tx *sqlite.Tx) error {
		got, err := tx.MovementSummaries(a.ID)
		if err != nil {
			return err
		}
		want := []training.MovementSummary{{
			ID: saved.Created[0], Name: "Pull Up", RepUnit: training.Seconds, Laterality: training.Unilateral,
			Aliases:          []string{"Chin Up", "Pull Up"},
			PerformanceCount: 1, LastPerformedOn: "2026-10-04",
		}}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("summaries (-want +got):\n%s", diff)
		}
		if other, _ := tx.MovementSummaries(b.ID); len(other) != 0 {
			t.Errorf("B sees A's movements: %+v", other)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
