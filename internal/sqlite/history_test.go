package sqlite_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/sqlite/sqlitetest"
	"github.com/thompson-ad/hewn/internal/training"
)

func TestPastPerformancesAndLatestBodyweight(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	a := sqlitetest.SeedUser(t, db, "sub_a", "A")
	b := sqlitetest.SeedUser(t, db, "sub_b", "B")

	var (
		saved sqlite.SavedImport
		ids   []string
	)
	record := func(tx *sqlite.Tx, pullUp training.Movement, on string, status training.PerformanceStatus, bw float64) error {
		p := training.StoredPerformance{Slot: 1, Status: status, Prescribed: &pullUp}
		target := training.MovementTarget{New: -1}
		if status != training.Dropped {
			p.Movement, target.ID = &pullUp, pullUp.ID
			p.Sets = []training.SetOut{{Position: 1, Side: training.Left, Value: 8, Unit: training.Reps}, {Position: 2, Side: training.Right, Value: 7, Unit: training.Reps}}
		} else {
			p.Reason = training.Time
		}
		w := training.StoredWorkout{ProgramID: saved.ProgramID, Session: &training.SessionOut{Ordinal: 1}, PerformedOn: on, Gym: "Home",
			Performances: []training.StoredPerformance{p}}
		if bw > 0 {
			w.Bodyweight = &training.Bodyweight{Value: bw, Unit: training.KG}
		}
		id, err := tx.SaveWorkout(a.ID, training.WorkoutPlan{Workout: w, Targets: []training.MovementTarget{target}}, sqlitetest.SeedTime)
		ids = append(ids, id)
		return err
	}
	err := db.Write(t.Context(), func(tx *sqlite.Tx) (err error) {
		if saved, err = tx.SaveImport(a.ID, oneSlotImport("First"), sqlitetest.SeedTime); err != nil {
			return err
		}
		pullUp := training.Movement{ID: saved.Created[0], Name: "Pull Up", RepUnit: training.Reps, Laterality: training.Bilateral}
		for _, w := range []struct {
			on     string
			status training.PerformanceStatus
			bw     float64
		}{{"2026-10-02", training.Done, 81}, {"2026-10-05", training.Dropped, 0}, {"2026-10-03", training.Done, 0}, {"2026-10-01", training.Done, 80}} {
			if err := record(tx, pullUp, w.on, w.status, w.bw); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	err = db.Read(t.Context(), func(tx *sqlite.Tx) error {
		movement := []string{saved.Created[0]}
		// Newest first, the drop left out, at most the limit.
		past, total, err := tx.PastPerformances(a.ID, movement, "", 2)
		if err != nil {
			return err
		}
		if total != 3 {
			t.Errorf("total = %d, want 3", total)
		}
		var got []string
		for _, p := range past {
			got = append(got, p.WorkoutID+" "+p.PerformedOn)
		}
		if diff := cmp.Diff([]string{ids[2] + " 2026-10-03", ids[0] + " 2026-10-02"}, got); diff != "" {
			t.Errorf("past performances (-want +got):\n%s", diff)
		}
		first := past[0]
		if first.Status != training.Done || first.Movement != (training.MovementName{ID: saved.Created[0], Name: "Pull Up"}) ||
			first.ProgramID == nil || *first.ProgramID != saved.ProgramID || first.Session == nil || *first.Session.Week != 1 || first.Notes != nil ||
			first.Prescribed != nil || first.Reason != nil {
			t.Errorf("first = %+v", first)
		}
		wantSets := []training.SetOut{{Position: 1, Side: training.Left, Value: 8, Unit: training.Reps}, {Position: 2, Side: training.Right, Value: 7, Unit: training.Reps}}
		if diff := cmp.Diff(wantSets, first.Sets); diff != "" {
			t.Errorf("sets (-want +got):\n%s", diff)
		}
		if all, _, _ := tx.PastPerformances(a.ID, movement, "", 10); len(all) != 3 {
			t.Errorf("all = %d performances, want 3", len(all))
		}
		if since, total, _ := tx.PastPerformances(a.ID, movement, "2026-10-02", 1); len(since) != 1 || total != 2 || since[0].PerformedOn != "2026-10-03" {
			t.Errorf("since = %+v, total %d", since, total)
		}
		if none, total, err := tx.PastPerformances(a.ID, nil, "", 10); len(none) != 0 || total != 0 || err != nil {
			t.Errorf("no movements = %+v, %d, %v", none, total, err)
		}
		bw, err := tx.LatestBodyweight(a.ID)
		if err != nil || bw == nil || *bw != (training.BodyweightEntry{Value: 81, Unit: training.KG, MeasuredOn: "2026-10-02"}) {
			t.Errorf("latest bodyweight = %+v, %v", bw, err)
		}

		// Nothing of A's is visible to B.
		if past, _, _ := tx.PastPerformances(b.ID, movement, "", 10); len(past) != 0 {
			t.Errorf("B sees A's performances: %+v", past)
		}
		if bw, _ := tx.LatestBodyweight(b.ID); bw != nil {
			t.Errorf("B sees A's bodyweight: %+v", bw)
		}
		if sl, _ := tx.SessionSlots(b.ID, saved.ProgramID, 1); len(sl) != 0 {
			t.Errorf("B sees A's slots: %+v", sl)
		}
		sl, err := tx.SessionSlots(a.ID, saved.ProgramID, 1)
		if err != nil || len(sl) != 1 || sl[0].DocumentName != "Chin Up" || sl[0].Movement.ID != saved.Created[0] {
			t.Errorf("session slots = %+v, %v", sl, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
