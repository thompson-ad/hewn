package sqlite_test

import (
	"testing"
	"time"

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

// LastPerformances leaves out work done without its numbers, which would push
// out a performance with some; PastPerformances has it, with no sets.
func TestLastPerformancesLeaveOutThoseWithNoSets(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	a := sqlitetest.SeedUser(t, db, "sub_a", "A")
	b := sqlitetest.SeedUser(t, db, "sub_b", "B")
	var movement string
	err := db.Write(t.Context(), func(tx *sqlite.Tx) error {
		saved, err := tx.SaveImport(a.ID, oneSlotImport("First"), sqlitetest.SeedTime)
		if err != nil {
			return err
		}
		movement = saved.Created[0]
		m := training.Movement{ID: movement, Name: "Pull Up", RepUnit: training.Reps, Laterality: training.Bilateral}
		for on, sets := range map[string][]training.SetOut{
			"2026-10-01": {{Position: 1, Side: training.None, Value: 8, Unit: training.Reps}},
			"2026-10-02": nil,
			"2026-10-03": {{Position: 1, Side: training.None, Value: 9, Unit: training.Reps}},
			"2026-10-04": nil,
		} {
			w := training.StoredWorkout{PerformedOn: on, Gym: "Home",
				Performances: []training.StoredPerformance{{Status: training.Added, Movement: &m, Sets: sets}}}
			if _, err := tx.SaveWorkout(a.ID, training.WorkoutPlan{Workout: w, Targets: []training.MovementTarget{{ID: movement, New: -1}}}, sqlitetest.SeedTime); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	dates := func(ps []training.PastPerformance) []string {
		out := []string{}
		for _, p := range ps {
			out = append(out, p.PerformedOn)
		}
		return out
	}
	err = db.Read(t.Context(), func(tx *sqlite.Tx) error {
		for limit, want := range map[int][]string{1: {"2026-10-03"}, 5: {"2026-10-03", "2026-10-01"}} {
			last, err := tx.LastPerformances(a.ID, movement, limit)
			if err != nil {
				return err
			}
			if diff := cmp.Diff(want, dates(last)); diff != "" {
				t.Errorf("last performances, limit %d (-want +got):\n%s", limit, diff)
			}
		}
		past, total, err := tx.PastPerformances(a.ID, []string{movement}, "", 2)
		if err != nil {
			return err
		}
		if diff := cmp.Diff([]string{"2026-10-04", "2026-10-03"}, dates(past)); diff != "" || total != 4 || past[0].Sets == nil {
			t.Errorf("past performances: total %d (-want +got):\n%s", total, diff)
		}
		if last, err := tx.LastPerformances(b.ID, movement, 5); len(last) != 0 || err != nil {
			t.Errorf("B sees A's performances: %+v, %v", last, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// longHistory is the shape the stress test grew (docs/stress-test-2026-10-24.md,
// finding 12): a 90-session program of six slots each, and 600 one-off
// workouts of Pull Up, one of the slots' movements, on 600 days. It returns
// the user, the program and the six movements, Pull Up first.
func longHistory(tb testing.TB) (db *sqlite.DB, userID, programID string, movements []string) {
	tb.Helper()
	db = sqlitetest.Open(tb)
	u := sqlitetest.SeedUser(tb, db, "sub_long", "Long")
	names := []string{"Pull Up", "Flat BB Bench Press", "Back Squat", "Romanian Deadlift", "Dumbbell Row", "Plank"}
	imp := training.ProgramImport{Title: "Long", Source: "# Week 1\n", ResumeOrdinal: 1, LibraryVersion: "1.0.0+test"}
	for _, n := range names {
		imp.Create = append(imp.Create, training.Movement{Name: n, RepUnit: training.Reps, Laterality: training.Bilateral})
	}
	for w := 1; w <= 30; w++ {
		imp.Weeks = append(imp.Weeks, training.DraftWeek{Number: w})
	}
	for o := 1; o <= 90; o++ {
		s := training.PlannedSession{Ordinal: o, Week: (o-1)/3 + 1, Day: (o-1)%3 + 1}
		for i, n := range names {
			s.Slots = append(s.Slots, training.PlannedSlot{Position: i + 1, DocumentName: n,
				Prescription: training.Prescription{Sets: 3, Min: 5, Max: 8, Unit: training.Reps}, Target: training.MovementTarget{New: i}})
		}
		imp.Sessions = append(imp.Sessions, s)
	}
	err := db.Write(tb.Context(), func(tx *sqlite.Tx) error {
		saved, err := tx.SaveImport(u.ID, imp, sqlitetest.SeedTime)
		if err != nil {
			return err
		}
		programID, movements = saved.ProgramID, saved.Created
		m := training.Movement{ID: movements[0], Name: "Pull Up", RepUnit: training.Reps, Laterality: training.Bilateral}
		day := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
		for i := range 600 {
			w := training.StoredWorkout{PerformedOn: day.AddDate(0, 0, i).Format(time.DateOnly), Gym: "Home",
				Performances: []training.StoredPerformance{{Status: training.Added, Movement: &m,
					Sets: []training.SetOut{{Position: 1, Side: training.None, Value: 5, Unit: training.Reps, Load: new(0.0), LoadUnit: new(training.KG)}}}}}
			if _, err := tx.SaveWorkout(u.ID, training.WorkoutPlan{Workout: w, Targets: []training.MovementTarget{{ID: m.ID, New: -1}}}, sqlitetest.SeedTime); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		tb.Fatal(err)
	}
	return db, u.ID, programID, movements
}

// BenchmarkPastPerformances reads a movement's newest two performances, as
// get_next_session does for each slot: Pull Up's out of its 600, and Back
// Squat's, which has none of its own among the user's 600 workouts.
func BenchmarkPastPerformances(b *testing.B) {
	db, userID, _, movements := longHistory(b)
	for _, bm := range []struct {
		name     string
		movement string
		want     int
	}{{"600 of its own", movements[0], 600}, {"none of its own", movements[2], 0}} {
		b.Run(bm.name, func(b *testing.B) {
			err := db.Read(b.Context(), func(tx *sqlite.Tx) error {
				for b.Loop() {
					if past, total, err := tx.PastPerformances(userID, []string{bm.movement}, "", 2); err != nil || len(past) != min(2, bm.want) || total != bm.want {
						b.Fatalf("past performances = %d of %d, %v", len(past), total, err)
					}
				}
				return nil
			})
			if err != nil {
				b.Fatal(err)
			}
		})
	}
}

// BenchmarkProgramSessions reads the 90 sessions' states with 600 one-offs
// recorded, as every session read and every recap does.
func BenchmarkProgramSessions(b *testing.B) {
	db, userID, programID, _ := longHistory(b)
	err := db.Read(b.Context(), func(tx *sqlite.Tx) error {
		for b.Loop() {
			if sessions, err := tx.ProgramSessions(userID, programID); err != nil || len(sessions) != 90 {
				b.Fatalf("program sessions = %d, %v", len(sessions), err)
			}
		}
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
}
