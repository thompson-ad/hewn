package sqlite_test

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/sqlite/sqlitetest"
	"github.com/thompson-ad/hewn/internal/training"
)

// oneSlotImport is a planned import of one session with one slot, creating
// one linked movement.
func oneSlotImport(title string) training.ProgramImport {
	return training.ProgramImport{
		Title: title, Source: "# Week 1\n", ResumeOrdinal: 1, LibraryVersion: "1.0.0+test",
		Weeks:   []training.DraftWeek{{Number: 1, Title: "Week 1", Notes: "Rest well."}},
		Create:  []training.Movement{{Name: "Pull Up", LibraryID: "pull-up", RepUnit: training.Reps, Laterality: training.Bilateral}},
		Aliases: []training.PlannedAlias{{Alias: "Chin Up", Target: training.MovementTarget{New: 0}}},
		Sessions: []training.PlannedSession{{Ordinal: 1, Week: 1, Day: 1, Slots: []training.PlannedSlot{
			{Position: 1, DocumentName: "Chin Up", Prescription: training.Prescription{Sets: 3, Min: 5, Max: 8, Unit: training.Reps},
				Target: training.MovementTarget{New: 0}},
		}}},
	}
}

func TestSaveImportAndReadItBack(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	a := sqlitetest.SeedUser(t, db, "sub_a", "A")
	b := sqlitetest.SeedUser(t, db, "sub_b", "B")

	var first, second sqlite.SavedImport
	err := db.Write(t.Context(), func(tx *sqlite.Tx) (err error) {
		if first, err = tx.SaveImport(a.ID, oneSlotImport("First"), sqlitetest.SeedTime); err != nil {
			return err
		}
		// The second import reuses the movement the first created, and replaces it.
		imp := oneSlotImport("Second")
		imp.Create, imp.Aliases = nil, nil
		imp.Sessions[0].Slots[0].Target = training.MovementTarget{ID: first.Created[0], New: -1}
		second, err = tx.SaveImport(a.ID, imp, sqlitetest.SeedTime)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	err = db.Read(t.Context(), func(tx *sqlite.Tx) error {
		p, ok, err := tx.ActiveProgram(a.ID)
		if err != nil || !ok || p.ID != second.ProgramID || p.Title != "Second" {
			t.Errorf("active = %+v, %v, %v", p, ok, err)
		}
		prev, err := tx.PreviousPrograms(a.ID)
		if err != nil || len(prev) != 1 || prev[0].ID != first.ProgramID {
			t.Errorf("previous = %+v, %v", prev, err)
		}
		ms, err := tx.UserMovements(a.ID)
		if err != nil || len(ms.List) != 1 || ms.Aliases["pull up"] != first.Created[0] || ms.Aliases["chin up"] != first.Created[0] {
			t.Errorf("movements = %+v, %v", ms, err)
		}
		slots, err := tx.WeekSlots(a.ID, second.ProgramID, 1)
		if err != nil || len(slots) != 1 || slots[0].Movement.ID != first.Created[0] || slots[0].Movement.LibraryID != "pull-up" {
			t.Errorf("slots = %+v, %v", slots, err)
		}
		weeks, err := tx.ProgramWeeks(a.ID, second.ProgramID)
		if err != nil || len(weeks) != 1 || weeks[0].Notes != "Rest well." {
			t.Errorf("weeks = %+v, %v", weeks, err)
		}

		// Nothing of A's is visible to B.
		if _, ok, _ := tx.ActiveProgram(b.ID); ok {
			t.Error("B sees an active program")
		}
		if ss, _ := tx.ProgramSessions(b.ID, second.ProgramID); len(ss) != 0 {
			t.Errorf("B sees A's sessions: %+v", ss)
		}
		if sl, _ := tx.WeekSlots(b.ID, second.ProgramID, 1); len(sl) != 0 {
			t.Errorf("B sees A's slots: %+v", sl)
		}
		if w, _ := tx.ProgramWeeks(b.ID, second.ProgramID); len(w) != 0 {
			t.Errorf("B sees A's weeks: %+v", w)
		}
		if _, err := tx.SourceDocument(b.ID, second.ProgramID); err == nil {
			t.Error("B reads A's source document")
		}
		if ms, _ := tx.UserMovements(b.ID); len(ms.List) != 0 || len(ms.Aliases) != 0 {
			t.Errorf("B sees A's movements: %+v", ms)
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

// A rotation is stored with repeats set and its sessions without a week or
// day (design §4, §5.3).
func TestSaveImportOfARotation(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	a := sqlitetest.SeedUser(t, db, "sub_a", "A")
	imp := oneSlotImport("Freestyle")
	imp.Repeats, imp.Weeks = true, nil
	imp.Sessions[0].Week, imp.Sessions[0].Day, imp.Sessions[0].Title = 0, 0, "Push"
	var saved sqlite.SavedImport
	err := db.Write(t.Context(), func(tx *sqlite.Tx) (err error) {
		saved, err = tx.SaveImport(a.ID, imp, sqlitetest.SeedTime)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	err = db.Read(t.Context(), func(tx *sqlite.Tx) error {
		p, ok, err := tx.ActiveProgram(a.ID)
		if err != nil || !ok || p.ID != saved.ProgramID || !p.Repeats {
			t.Errorf("active program = %+v, %v, %v", p, ok, err)
		}
		sessions, err := tx.ProgramSessions(a.ID, saved.ProgramID)
		if err != nil || len(sessions) != 1 {
			t.Fatalf("sessions = %+v, %v", sessions, err)
		}
		if s := sessions[0]; s.Ordinal != 1 || s.Week != nil || s.Day != nil || s.Title == nil || *s.Title != "Push" {
			t.Errorf("session = %+v", s.SessionOut)
		}
		if weeks, err := tx.ProgramWeeks(a.ID, saved.ProgramID); err != nil || len(weeks) != 0 {
			t.Errorf("weeks = %+v, %v", weeks, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A rotation's events are the user's workouts against it and its skips, in
// walk order: date, then created_at, then id. A rotation skip is the user's
// own and only for a rotation.
func TestRotationEvents(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	a := sqlitetest.SeedUser(t, db, "sub_a", "A")
	b := sqlitetest.SeedUser(t, db, "sub_b", "B")
	var (
		saved    sqlite.SavedImport
		late, on string
	)
	err := db.Write(t.Context(), func(tx *sqlite.Tx) (err error) {
		imp := oneSlotImport("Freestyle")
		imp.Repeats, imp.Weeks, imp.Sessions[0].Week, imp.Sessions[0].Day = true, nil, 0, 0
		if saved, err = tx.SaveImport(a.ID, imp, sqlitetest.SeedTime); err != nil {
			return err
		}
		pullUp := training.Movement{ID: saved.Created[0], Name: "Pull Up", LibraryID: "pull-up", RepUnit: training.Reps, Laterality: training.Bilateral}
		workout := func(date string) (string, error) {
			return tx.SaveWorkout(a.ID, training.WorkoutPlan{
				Workout: training.StoredWorkout{ProgramID: saved.ProgramID, Session: &training.SessionOut{Ordinal: 1}, PerformedOn: date, Gym: "Home",
					Performances: []training.StoredPerformance{{Slot: 1, Status: training.Done, Movement: &pullUp, Prescribed: &pullUp,
						Sets: []training.SetOut{{Position: 1, Side: training.None, Value: 8, Unit: training.Reps}}}}},
				Targets: []training.MovementTarget{{ID: pullUp.ID, New: -1}},
			}, sqlitetest.SeedTime)
		}
		if late, err = workout("2026-10-02"); err != nil {
			return err
		}
		if on, err = workout("2026-10-01"); err != nil {
			return err
		}
		return tx.SaveSkip(a.ID, training.SkipPlan{ProgramID: saved.ProgramID, Ordinal: 1, Skip: true, Repeats: true, Reason: "busy", SkippedOn: "2026-10-01"}, "2026-10-01T09:00:00Z")
	})
	if err != nil {
		t.Fatal(err)
	}
	err = db.Read(t.Context(), func(tx *sqlite.Tx) error {
		events, err := tx.RotationEvents(a.ID, saved.ProgramID)
		if err != nil || len(events) != 3 || !events[1].Skip || !strings.HasPrefix(events[1].ID, "rsk_") {
			t.Fatalf("events = %+v, %v", events, err)
		}
		want := []training.RotationEvent{
			{Ordinal: 1, Date: "2026-10-01", CreatedAt: sqlitetest.SeedTime, ID: on},
			{Ordinal: 1, Date: "2026-10-01", CreatedAt: "2026-10-01T09:00:00Z", ID: events[1].ID, Skip: true},
			{Ordinal: 1, Date: "2026-10-02", CreatedAt: sqlitetest.SeedTime, ID: late},
		}
		if diff := cmp.Diff(want, events); diff != "" {
			t.Errorf("events (-want +got):\n%s", diff)
		}
		if events, _ := tx.RotationEvents(b.ID, saved.ProgramID); len(events) != 0 {
			t.Errorf("B sees A's events: %+v", events)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	err = db.Write(t.Context(), func(tx *sqlite.Tx) error {
		events, err := tx.RotationEvents(a.ID, saved.ProgramID)
		if err != nil {
			return err
		}
		unskip := training.SkipPlan{ProgramID: saved.ProgramID, Ordinal: 1, Repeats: true, SkipIDs: []string{events[1].ID}}
		if err := tx.SaveSkip(b.ID, unskip, sqlitetest.SeedTime); err == nil {
			t.Error("B removed A's skip")
		}
		if err := tx.SaveSkip(b.ID, training.SkipPlan{ProgramID: saved.ProgramID, Ordinal: 1, Skip: true, Repeats: true, SkippedOn: "2026-10-03"}, sqlitetest.SeedTime); err == nil {
			t.Error("B skipped a session of A's rotation")
		}
		weekly, err := tx.SaveImport(b.ID, oneSlotImport("Weekly"), sqlitetest.SeedTime)
		if err != nil {
			return err
		}
		if err := tx.SaveSkip(b.ID, training.SkipPlan{ProgramID: weekly.ProgramID, Ordinal: 1, Skip: true, Repeats: true, SkippedOn: "2026-10-03"}, sqlitetest.SeedTime); err == nil {
			t.Error("a rotation skip went into a weekly program")
		}
		if err := tx.SaveSkip(a.ID, unskip, sqlitetest.SeedTime); err != nil {
			t.Errorf("A's unskip = %v", err)
		}
		if events, _ := tx.RotationEvents(a.ID, saved.ProgramID); len(events) != 2 {
			t.Errorf("events after the unskip = %+v", events)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRowCountsSkipsInternalTables(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	sqlitetest.SeedUser(t, db, "sub_a", "A")
	counts, err := db.RowCounts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if counts["users"] != 1 || counts["profiles"] != 1 || len(counts) != 15 {
		t.Errorf("counts = %v, want 15 tables with one user and one profile", counts)
	}
}

func TestSkipIsUserScoped(t *testing.T) {
	t.Parallel()
	db := sqlitetest.Open(t)
	a := sqlitetest.SeedUser(t, db, "sub_a", "A")
	b := sqlitetest.SeedUser(t, db, "sub_b", "B")
	var saved sqlite.SavedImport
	write := func(f func(tx *sqlite.Tx) error) error { return db.Write(t.Context(), f) }
	if err := write(func(tx *sqlite.Tx) (err error) {
		saved, err = tx.SaveImport(a.ID, oneSlotImport("P"), sqlitetest.SeedTime)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	skip := training.SkipPlan{ProgramID: saved.ProgramID, Ordinal: 1, Skip: true, Reason: "travel"}
	unskip := training.SkipPlan{ProgramID: saved.ProgramID, Ordinal: 1}

	if err := write(func(tx *sqlite.Tx) error { return tx.SaveSkip(b.ID, skip, sqlitetest.SeedTime) }); err == nil {
		t.Error("B skipped a session of A's program")
	}
	if err := write(func(tx *sqlite.Tx) error { return tx.SaveSkip(a.ID, skip, sqlitetest.SeedTime) }); err != nil {
		t.Fatalf("A's skip: %v", err)
	}
	if err := write(func(tx *sqlite.Tx) error { return tx.SaveSkip(b.ID, unskip, sqlitetest.SeedTime) }); err == nil {
		t.Error("B unskipped a session of A's program")
	}
	_ = db.Read(t.Context(), func(tx *sqlite.Tx) error {
		ss, err := tx.ProgramSessions(a.ID, saved.ProgramID)
		if err != nil || len(ss) != 1 || !ss[0].Skipped {
			t.Errorf("sessions = %+v, %v; want the one session skipped", ss, err)
		}
		return nil
	})
	if err := write(func(tx *sqlite.Tx) error { return tx.SaveSkip(a.ID, unskip, sqlitetest.SeedTime) }); err != nil {
		t.Errorf("A's unskip: %v", err)
	}
}
