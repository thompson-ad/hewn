package sqlite_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/sqlite/sqlitetest"
	"github.com/thompson-ad/hewn/internal/training"
)

func TestSaveWorkoutAndReadItBack(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	a := sqlitetest.SeedUser(t, db, "sub_a", "A")
	b := sqlitetest.SeedUser(t, db, "sub_b", "B")

	var (
		saved sqlite.SavedImport
		id    string
	)
	err := db.Write(t.Context(), func(tx *sqlite.Tx) (err error) {
		if saved, err = tx.SaveImport(a.ID, oneSlotImport("First"), sqlitetest.SeedTime); err != nil {
			return err
		}
		pullUp := training.Movement{ID: saved.Created[0], Name: "Pull Up", LibraryID: "pull-up", RepUnit: training.Reps, Laterality: training.Bilateral}
		sled := training.Movement{Name: "Sled Push", RepUnit: training.Reps, Laterality: training.Bilateral}
		kg := training.KG
		plan := training.WorkoutPlan{
			Workout: training.StoredWorkout{ProgramID: saved.ProgramID, Session: &training.SessionOut{Ordinal: 1}, PerformedOn: "2026-10-01",
				Gym: "Home", Notes: "solid", Bodyweight: &training.Bodyweight{Value: 82.5, Unit: training.KG},
				Performances: []training.StoredPerformance{
					{Slot: 1, Status: training.Done, Movement: &pullUp, Prescribed: &pullUp, Sets: []training.SetOut{
						{Position: 1, Side: training.None, Value: 8, Unit: training.Reps, Load: new(-10.0), LoadUnit: &kg},
						{Position: 2, Side: training.None, Value: 7, Unit: training.Reps, Notes: new("no idea")},
					}},
					{Status: training.Added, Movement: &sled, Reason: training.Preference, Notes: "heavy", Sets: []training.SetOut{
						{Position: 1, Side: training.None, Value: 20, Unit: training.Reps, Load: new(100.0), LoadUnit: &kg},
					}},
				}},
			Create:  []training.Movement{sled},
			Targets: []training.MovementTarget{{ID: pullUp.ID, New: -1}, {New: 0}},
		}
		id, err = tx.SaveWorkout(a.ID, plan, sqlitetest.SeedTime)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	err = db.Read(t.Context(), func(tx *sqlite.Tx) error {
		w, err := tx.Workout(a.ID, id)
		if err != nil {
			t.Fatal(err)
		}
		if w.ID != id || w.ProgramID != saved.ProgramID || w.Session == nil || w.Session.Ordinal != 1 || *w.Session.Week != 1 ||
			w.PerformedOn != "2026-10-01" || w.Gym != "Home" || w.Notes != "solid" || w.CreatedAt != sqlitetest.SeedTime ||
			w.UpdatedAt != sqlitetest.SeedTime || *w.Bodyweight != (training.Bodyweight{Value: 82.5, Unit: training.KG}) {
			t.Errorf("workout = %+v", w)
		}
		if len(w.Performances) != 2 {
			t.Fatalf("performances = %+v", w.Performances)
		}
		done, added := w.Performances[0], w.Performances[1]
		if done.Slot != 1 || done.Status != training.Done || done.Movement.ID != saved.Created[0] || done.Prescribed.ID != saved.Created[0] || done.Reason != "" {
			t.Errorf("done = %+v", done)
		}
		kg := training.KG
		wantSets := []training.SetOut{
			{Position: 1, Side: training.None, Value: 8, Unit: training.Reps, Load: new(-10.0), LoadUnit: &kg},
			{Position: 2, Side: training.None, Value: 7, Unit: training.Reps, Notes: new("no idea")},
		}
		if diff := cmp.Diff(wantSets, done.Sets); diff != "" {
			t.Errorf("sets (-want +got):\n%s", diff)
		}
		if added.Slot != 0 || added.Prescribed != nil || added.Movement.Name != "Sled Push" || added.Movement.ID == "" || added.Reason != training.Preference || added.Notes != "heavy" {
			t.Errorf("added = %+v", added)
		}
		// The created movement has its own name as an alias.
		ms, err := tx.UserMovements(a.ID)
		if err != nil || ms.Aliases["sled push"] != added.Movement.ID {
			t.Errorf("aliases = %+v, %v", ms.Aliases, err)
		}
		refs, err := tx.ProgramWorkouts(a.ID, saved.ProgramID)
		if diff := cmp.Diff([]training.WorkoutRef{{ID: id, Ordinal: 1, PerformedOn: "2026-10-01"}}, refs); diff != "" || err != nil {
			t.Errorf("program workouts (-want +got):\n%s %v", diff, err)
		}
		ids, total, err := tx.RecentWorkouts(a.ID, 5)
		if err != nil || total != 1 || len(ids) != 1 || ids[0] != id {
			t.Errorf("recent = %v, %d, %v", ids, total, err)
		}
		slots, err := tx.ProgramSlots(a.ID, saved.ProgramID)
		if err != nil || len(slots[1]) != 1 || slots[1][0].Movement.ID != saved.Created[0] || slots[1][0].DocumentName != "Chin Up" {
			t.Errorf("slots = %+v, %v", slots, err)
		}

		// Nothing of A's is visible to B.
		if _, err := tx.Workout(b.ID, id); err == nil {
			t.Error("B reads A's workout")
		}
		if refs, _ := tx.ProgramWorkouts(b.ID, saved.ProgramID); len(refs) != 0 {
			t.Errorf("B sees A's workouts: %+v", refs)
		}
		if ids, total, _ := tx.RecentWorkouts(b.ID, 5); len(ids) != 0 || total != 0 {
			t.Errorf("B lists A's workouts: %v, %d", ids, total)
		}
		if sl, _ := tx.ProgramSlots(b.ID, saved.ProgramID); len(sl) != 0 {
			t.Errorf("B sees A's slots: %+v", sl)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := raw(t, db.Path()).QueryContext(t.Context(), "PRAGMA foreign_key_check")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if rows.Next() {
		t.Error("foreign_key_check reports a violation")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestOneOffWorkouts(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	a := sqlitetest.SeedUser(t, db, "sub_a", "A")
	b := sqlitetest.SeedUser(t, db, "sub_b", "B")

	var oneOff, pullUpID string
	err := db.Write(t.Context(), func(tx *sqlite.Tx) (err error) {
		saved, err := tx.SaveImport(a.ID, oneSlotImport("First"), sqlitetest.SeedTime)
		if err != nil {
			return err
		}
		pullUp := training.Movement{ID: saved.Created[0], Name: "Pull Up", LibraryID: "pull-up", RepUnit: training.Reps, Laterality: training.Bilateral}
		pullUpID = pullUp.ID
		sets := []training.SetOut{{Position: 1, Side: training.None, Value: 8, Unit: training.Reps}}
		if _, err = tx.SaveWorkout(a.ID, training.WorkoutPlan{
			Workout: training.StoredWorkout{ProgramID: saved.ProgramID, Session: &training.SessionOut{Ordinal: 1}, PerformedOn: "2026-10-01", Gym: "Home",
				Performances: []training.StoredPerformance{{Slot: 1, Status: training.Done, Movement: &pullUp, Prescribed: &pullUp, Sets: sets}}},
			Targets: []training.MovementTarget{{ID: pullUp.ID, New: -1}},
		}, sqlitetest.SeedTime); err != nil {
			return err
		}
		oneOff, err = tx.SaveWorkout(a.ID, training.WorkoutPlan{
			Workout: training.StoredWorkout{PerformedOn: "2026-10-02", Gym: "Home",
				Performances: []training.StoredPerformance{{Status: training.Added, Movement: &pullUp, Sets: sets}}},
			Targets: []training.MovementTarget{{ID: pullUp.ID, New: -1}},
		}, sqlitetest.SeedTime)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	err = db.Read(t.Context(), func(tx *sqlite.Tx) error {
		// A one-off reads back with no program or session, its work added with no reason.
		w, err := tx.Workout(a.ID, oneOff)
		if err != nil || w.ProgramID != "" || w.Session != nil || len(w.Performances) != 1 ||
			w.Performances[0].Status != training.Added || w.Performances[0].Reason != "" {
			t.Errorf("one-off = %+v, %v", w, err)
		}
		// Only one-offs are listed, and only the user's own, each with the movements it performed.
		refs, err := tx.OneOffWorkouts(a.ID)
		if diff := cmp.Diff([]training.WorkoutRef{{ID: oneOff, PerformedOn: "2026-10-02", MovementIDs: []string{pullUpID}}}, refs); diff != "" || err != nil {
			t.Errorf("one-offs (-want +got):\n%s %v", diff, err)
		}
		if refs, _ := tx.OneOffWorkouts(b.ID); len(refs) != 0 {
			t.Errorf("B sees A's one-offs: %+v", refs)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestReplaceAndDeleteWorkout(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	a := sqlitetest.SeedUser(t, db, "sub_a", "A")
	b := sqlitetest.SeedUser(t, db, "sub_b", "B")
	const later = "2026-10-02T09:00:00Z"

	var (
		saved sqlite.SavedImport
		id    string
	)
	plan := func(pullUp training.Movement, value float64, bw *training.Bodyweight) training.WorkoutPlan {
		return training.WorkoutPlan{
			Workout: training.StoredWorkout{ProgramID: saved.ProgramID, Session: &training.SessionOut{Ordinal: 1}, PerformedOn: "2026-10-01", Gym: "Home",
				Bodyweight: bw, Performances: []training.StoredPerformance{{Slot: 1, Status: training.Done, Movement: &pullUp, Prescribed: &pullUp,
					Sets: []training.SetOut{{Position: 1, Side: training.None, Value: value, Unit: training.Reps}}}}},
			Targets: []training.MovementTarget{{ID: pullUp.ID, New: -1}},
		}
	}
	err := db.Write(t.Context(), func(tx *sqlite.Tx) (err error) {
		if saved, err = tx.SaveImport(a.ID, oneSlotImport("First"), sqlitetest.SeedTime); err != nil {
			return err
		}
		pullUp := training.Movement{ID: saved.Created[0], Name: "Pull Up", RepUnit: training.Reps, Laterality: training.Bilateral}
		if id, err = tx.SaveWorkout(a.ID, plan(pullUp, 8, &training.Bodyweight{Value: 80, Unit: training.KG}), sqlitetest.SeedTime); err != nil {
			return err
		}
		// B can neither replace nor delete it.
		if err := tx.ReplaceWorkout(b.ID, id, plan(pullUp, 1, nil), later); err == nil {
			t.Error("B replaced A's workout")
		}
		if err := tx.DeleteWorkout(b.ID, id); err == nil {
			t.Error("B deleted A's workout")
		}
		if err := tx.ReplaceWorkout(a.ID, id, plan(pullUp, 7, nil), later); err != nil {
			return err
		}
		w, err := tx.Workout(a.ID, id)
		if err != nil {
			return err
		}
		if w.CreatedAt != sqlitetest.SeedTime || w.UpdatedAt != later || w.Bodyweight != nil || len(w.Performances) != 1 || w.Performances[0].Sets[0].Value != 7 {
			t.Errorf("replaced workout = %+v", w)
		}
		p, err := tx.Program(a.ID, saved.ProgramID)
		if err != nil || !p.Active || p.Title != "First" {
			t.Errorf("program = %+v, %v", p, err)
		}
		if _, err := tx.Program(b.ID, saved.ProgramID); err == nil {
			t.Error("B loads A's program")
		}
		return tx.DeleteWorkout(a.ID, id)
	})
	if err != nil {
		t.Fatal(err)
	}
	counts, err := db.RowCounts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"workouts", "performances", "sets", "bodyweight_entries"} {
		if counts[table] != 0 {
			t.Errorf("%s has %d rows after the delete", table, counts[table])
		}
	}
}

func TestHeaviestLoads(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	a := sqlitetest.SeedUser(t, db, "sub_a", "A")
	b := sqlitetest.SeedUser(t, db, "sub_b", "B")

	kg, lb := training.KG, training.LB
	set := func(load float64, unit *training.LoadUnit) training.SetOut {
		return training.SetOut{Position: 1, Side: training.None, Value: 5, Unit: training.Reps, Load: new(load), LoadUnit: unit}
	}
	var pullUp, other training.Movement
	var heavy string // a's workout holding the heaviest kg load
	err := db.Write(t.Context(), func(tx *sqlite.Tx) error {
		for _, u := range []sqlite.User{a, b} {
			saved, err := tx.SaveImport(u.ID, oneSlotImport("First"), sqlitetest.SeedTime)
			if err != nil {
				return err
			}
			m := training.Movement{ID: saved.Created[0], Name: "Pull Up", RepUnit: training.Reps, Laterality: training.Bilateral}
			if u.ID == a.ID {
				pullUp = m
			} else {
				other = m
			}
		}
		save := func(userID string, m training.Movement, sets ...training.SetOut) (string, error) {
			for i := range sets {
				sets[i].Position = i + 1
			}
			w := training.StoredWorkout{PerformedOn: "2026-10-01", Gym: "Home",
				Performances: []training.StoredPerformance{{Status: training.Added, Movement: &m, Sets: sets}}}
			return tx.SaveWorkout(userID, training.WorkoutPlan{Workout: w, Targets: []training.MovementTarget{{ID: m.ID, New: -1}}}, sqlitetest.SeedTime)
		}
		var err error
		if _, err = save(a.ID, pullUp, set(20, &kg), set(-10, &kg), set(0, &kg), training.SetOut{Side: training.None, Value: 5, Unit: training.Reps}); err != nil {
			return err
		}
		if heavy, err = save(a.ID, pullUp, set(40, &kg), set(90, &lb)); err != nil {
			return err
		}
		_, err = save(b.ID, other, set(500, &kg))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	err = db.Read(t.Context(), func(tx *sqlite.Tx) error {
		for name, tc := range map[string]struct {
			userID, except string
			ids            []string
			want           map[string][]training.Load
		}{
			"the heaviest per unit, loads above 0 only": {a.ID, "", []string{pullUp.ID, other.ID},
				map[string][]training.Load{pullUp.ID: {{Value: 40, Unit: kg}, {Value: 90, Unit: lb}}}},
			"leaving out a correction's own workout": {a.ID, heavy, []string{pullUp.ID},
				map[string][]training.Load{pullUp.ID: {{Value: 20, Unit: kg}}}},
			"another user's": {b.ID, "", []string{pullUp.ID, other.ID},
				map[string][]training.Load{other.ID: {{Value: 500, Unit: kg}}}},
			"no movements": {a.ID, "", nil, map[string][]training.Load{}},
		} {
			got, err := tx.HeaviestLoads(tc.userID, tc.ids, tc.except)
			if err != nil {
				return err
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("%s (-want +got):\n%s", name, diff)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
