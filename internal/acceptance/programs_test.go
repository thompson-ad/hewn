package acceptance

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/hewntest"
)

// session is a SessionOut as the scenarios read it.
type session struct {
	Ordinal int     `json:"ordinal"`
	Week    *int    `json:"week"`
	Day     *int    `json:"day"`
	Title   *string `json:"title"`
}

type position struct {
	Next              *session `json:"next"`
	CompletedSessions int      `json:"completed_sessions"`
	TotalSessions     int      `json:"total_sessions"`
	ProgramComplete   bool     `json:"program_complete"`
	Pass              *int     `json:"pass"`
}

type importPlan struct {
	Title       string `json:"title"`
	Repeats     bool   `json:"repeats"`
	Weeks       int    `json:"weeks"`
	Sessions    int    `json:"sessions"`
	Slots       int    `json:"slots"`
	UniqueNames int    `json:"unique_names"`
	Resolved    struct {
		Alias           int `json:"alias"`
		LibraryExisting int `json:"library_existing"`
		LibraryNew      int `json:"library_new"`
		UnlinkedNew     int `json:"unlinked_new"`
	} `json:"resolved"`
	Unlinked               []string         `json:"unlinked"`
	Candidates             []nameCandidates `json:"candidates"`
	AliasesToAdd           int              `json:"aliases_to_add"`
	ResumeAt               session          `json:"resume_at"`
	SessionsMarkedComplete int              `json:"sessions_marked_complete"`
	Replaces               *struct {
		ID                string `json:"id"`
		Title             string `json:"title"`
		CompletedSessions int    `json:"completed_sessions"`
	} `json:"replaces"`
}

// nameCandidates is what an import plan says an unmatched name may mean.
type nameCandidates struct {
	Name      string             `json:"name"`
	Movements []movementName     `json:"movements"`
	Library   []libraryCandidate `json:"library"`
}

type movementName struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type libraryCandidate struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Equipment  []string `json:"equipment"`
	Laterality string   `json:"laterality"`
}

type importPreview struct {
	Mode     string     `json:"mode"`
	Tool     string     `json:"tool"`
	Record   importPlan `json:"record"`
	Effects  []string   `json:"effects"`
	Warnings []string   `json:"warnings"`
}

type importCommitted struct {
	Mode   string `json:"mode"`
	Record struct {
		importPlan
		Program struct {
			ID             string `json:"id"`
			Title          string `json:"title"`
			LibraryVersion string `json:"library_version"`
		} `json:"program"`
		MovementsCreated struct {
			Linked   int `json:"linked"`
			Unlinked int `json:"unlinked"`
		} `json:"movements_created"`
		AliasesAdded int `json:"aliases_added"`
	} `json:"record"`
	Effects  []string `json:"effects"`
	Warnings []string `json:"warnings"`
	Position position `json:"position"`
}

type movementBrief struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Laterality string `json:"laterality"`
	RepUnit    string `json:"rep_unit"`
	Library    *struct {
		ID     string `json:"id"`
		Family string `json:"family"`
	} `json:"library"`
}

type programView struct {
	Status  string `json:"status"`
	Program *struct {
		ID             string  `json:"id"`
		Title          string  `json:"title"`
		LibraryVersion string  `json:"library_version"`
		ResumeAt       session `json:"resume_at"`
		Repeats        bool    `json:"repeats"`
	} `json:"program"`
	Position *position `json:"position"`
	Weeks    []struct {
		Week     *int    `json:"week"`
		Title    *string `json:"title"`
		Notes    *string `json:"notes"`
		Sessions []struct {
			Ordinal         int     `json:"ordinal"`
			Day             *int    `json:"day"`
			Title           *string `json:"title"`
			SlotCount       int     `json:"slot_count"`
			Status          string  `json:"status"`
			WorkoutCount    int     `json:"workout_count"`
			LastPerformedOn *string `json:"last_performed_on"`
		} `json:"sessions"`
	} `json:"weeks"`
	WeekDetail *struct {
		Week     int `json:"week"`
		Sessions []struct {
			Ordinal int     `json:"ordinal"`
			Notes   *string `json:"notes"`
			Status  string  `json:"status"`
			Slots   []struct {
				Position     int           `json:"position"`
				DocumentName string        `json:"document_name"`
				Movement     movementBrief `json:"movement"`
				Prescription struct {
					Sets int    `json:"sets"`
					Min  int    `json:"min"`
					Max  int    `json:"max"`
					Unit string `json:"unit"`
				} `json:"prescription"`
			} `json:"slots"`
		} `json:"sessions"`
	} `json:"week_detail"`
	PreviousPrograms []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	} `json:"previous_programs"`
	SourceDocument *string `json:"source_document"`
}

func labelled(ordinal, week, day int, title string) session {
	s := session{Ordinal: ordinal, Week: &week, Day: &day}
	if title != "" {
		s.Title = &title
	}
	return s
}

func TestA01_ImportingTheFixtureCreatesLinkedMovementsAndStartsAtWeek1Day1(t *testing.T) {
	t.Parallel()
	// Given a fresh user and the reference 30-week program
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	markdown := hewntest.FixtureProgram(t)

	// When they preview the import
	var preview importPreview
	res := aaron.Preview(t, "import_program", map[string]any{"markdown": markdown})
	decode(t, res, &preview)

	// Then the plan is 30 weeks, 90 sessions, 540 slots, and 105 names that all
	// match the library and become new linked movements; nothing is ambiguous or unlinked
	p := preview.Record
	if preview.Mode != "preview" || preview.Tool != "import_program" {
		t.Errorf("mode %q tool %q", preview.Mode, preview.Tool)
	}
	if p.Weeks != 30 || p.Sessions != 90 || p.Slots != 540 || p.UniqueNames != 105 {
		t.Errorf("counts = %d weeks, %d sessions, %d slots, %d names", p.Weeks, p.Sessions, p.Slots, p.UniqueNames)
	}
	if r := p.Resolved; r.Alias != 0 || r.LibraryExisting != 0 || r.LibraryNew != 105 || r.UnlinkedNew != 0 {
		t.Errorf("resolved = %+v, want 105 library_new", r)
	}
	if len(p.Unlinked) != 0 || p.AliasesToAdd != 0 || p.Replaces != nil || p.SessionsMarkedComplete != 0 {
		t.Errorf("unlinked %v, aliases %d, replaces %v, marked %d", p.Unlinked, p.AliasesToAdd, p.Replaces, p.SessionsMarkedComplete)
	}
	wantResume := labelled(1, 1, 1, "Push / Pull · Barbell bench & overhead press")
	if diff := cmp.Diff(wantResume, p.ResumeAt); diff != "" {
		t.Errorf("resume_at (-want +got):\n%s", diff)
	}
	// And the only warning is the ignored index table
	if len(preview.Warnings) != 1 || !strings.Contains(preview.Warnings[0], "line 3: table ignored") {
		t.Errorf("warnings = %q", preview.Warnings)
	}

	// When they commit it
	var committed importCommitted
	decode(t, aaron.Call(t, "import_program", map[string]any{"markdown": markdown}), &committed)

	// Then 105 linked movements are created and Week 1 Day 1 is next
	if committed.Mode != "committed" || committed.Record.MovementsCreated.Linked != 105 || committed.Record.MovementsCreated.Unlinked != 0 {
		t.Errorf("committed %q, created %+v", committed.Mode, committed.Record.MovementsCreated)
	}
	if !strings.HasPrefix(committed.Record.Program.ID, "prg_") || committed.Record.Program.LibraryVersion != "1.3.0+2026-12-28" {
		t.Errorf("program = %+v", committed.Record.Program)
	}
	wantPos := position{Next: &wantResume, CompletedSessions: 0, TotalSessions: 90}
	if diff := cmp.Diff(wantPos, committed.Position); diff != "" {
		t.Errorf("position (-want +got):\n%s", diff)
	}

	// And the program reads back: 30 weeks of three six-slot sessions, every one pending, next is ordinal 1
	var view programView
	aaron.Decode(t, "get_program", nil, &view)
	if view.Status != "ok" || view.Program.ID != committed.Record.Program.ID || len(view.Weeks) != 30 {
		t.Fatalf("get_program = %s, program %+v, %d weeks", view.Status, view.Program, len(view.Weeks))
	}
	for _, w := range view.Weeks {
		if len(w.Sessions) != 3 {
			t.Errorf("week %d has %d sessions", *w.Week, len(w.Sessions))
		}
		for _, s := range w.Sessions {
			if s.SlotCount != 6 || s.Status != "pending" || s.WorkoutCount != 0 || s.LastPerformedOn != nil {
				t.Errorf("week %d session %+v", *w.Week, s)
			}
		}
	}
	if diff := cmp.Diff(&wantPos, view.Position); diff != "" {
		t.Errorf("get_program position (-want +got):\n%s", diff)
	}
}

func TestA02_PreviewAndCommitAreASummaryWithoutSlots(t *testing.T) {
	t.Parallel()
	// Given a user and the reference program
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	args := map[string]any{"markdown": hewntest.FixtureProgram(t)}

	// When they preview and commit the import
	pre := aaron.Preview(t, "import_program", args)
	com := aaron.Call(t, "import_program", args)

	for name, res := range map[string]hewntest.Result{"preview": pre, "commit": com} {
		if res.IsError {
			t.Fatalf("%s: %s", name, res.Text)
		}
		// Then neither lists slots or exercise names: it is a structural summary
		var out struct {
			Record map[string]json.RawMessage `json:"record"`
		}
		decode(t, res, &out)
		for _, key := range []string{"slots", "sessions", "weeks"} {
			var n int
			if err := json.Unmarshal(out.Record[key], &n); err != nil {
				t.Errorf("%s: record.%s is %s, want a count", name, key, out.Record[key])
			}
		}
		for _, exercise := range []string{"Pull Up", "Deadlift", "Side Plank"} {
			if strings.Contains(string(res.Structured), exercise) {
				t.Errorf("%s mentions %q: it lists slots", name, exercise)
			}
		}
		if len(res.Structured) > 2500 {
			t.Errorf("%s is %d bytes; a summary should be small", name, len(res.Structured))
		}
	}
}

func TestA03_ResumeAtWeek3Day1MarksEarlierSessionsBeforeResume(t *testing.T) {
	t.Parallel()
	// Given a user part-way through the reference program
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	args := map[string]any{"markdown": hewntest.FixtureProgram(t), "resume_at": map[string]any{"week": 3, "day": 1}}

	// When they import it resuming at Week 3 Day 1
	var preview importPreview
	decode(t, aaron.Preview(t, "import_program", args), &preview)
	var committed importCommitted
	decode(t, aaron.Call(t, "import_program", args), &committed)

	// Then the plan marks the six sessions before ordinal 7 complete
	if preview.Record.ResumeAt.Ordinal != 7 || preview.Record.SessionsMarkedComplete != 6 {
		t.Errorf("resume_at %+v, marked %d; want ordinal 7 and 6", preview.Record.ResumeAt, preview.Record.SessionsMarkedComplete)
	}
	// And Week 3 Day 1 is next
	if n := committed.Position.Next; n == nil || n.Ordinal != 7 || *n.Week != 3 || *n.Day != 1 || committed.Position.CompletedSessions != 6 {
		t.Errorf("position = %+v", committed.Position)
	}
	// And the overview shows ordinals 1–6 before_resume and the rest pending
	var view programView
	aaron.Decode(t, "get_program", nil, &view)
	for _, w := range view.Weeks {
		for _, s := range w.Sessions {
			want := "pending"
			if s.Ordinal < 7 {
				want = "before_resume"
			}
			if s.Status != want {
				t.Errorf("ordinal %d status %q, want %q", s.Ordinal, s.Status, want)
			}
		}
	}
	if view.Program.ResumeAt.Ordinal != 7 {
		t.Errorf("program.resume_at = %+v", view.Program.ResumeAt)
	}
}

func TestA04_AnUnresolvedNameBecomesAnUnlinkedMovement(t *testing.T) {
	t.Parallel()
	// Given a program with a name that is neither the user's nor in the library
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	md := hewntest.Program().Week(1).Day(1, "Odd").
		Slot("Pull Up", "3 × 5–8").
		Slot("Zercher Carry Of Doom", "3 × 30–40 s").
		Slot("Long Side Hold", "2 × 30 s").
		Slot("Single Leg Wobble", "2 × 8").
		Markdown()

	// When they preview it with no resolutions
	var preview importPreview
	decode(t, aaron.Preview(t, "import_program", map[string]any{"markdown": md}), &preview)

	// Then the three unknown names are planned as unlinked movements, with a warning
	if diff := cmp.Diff([]string{"Zercher Carry Of Doom", "Long Side Hold", "Single Leg Wobble"}, preview.Record.Unlinked); diff != "" {
		t.Errorf("unlinked (-want +got):\n%s", diff)
	}
	if preview.Record.Resolved.UnlinkedNew != 3 || preview.Record.Resolved.LibraryNew != 1 {
		t.Errorf("resolved = %+v", preview.Record.Resolved)
	}
	if !containsAll(strings.Join(preview.Warnings, "\n"), "unlinked", "Zercher Carry Of Doom") {
		t.Errorf("warnings = %q, want one naming the unlinked movements", preview.Warnings)
	}

	// When they preview again, linking one name with {create:{library_id}} and making another unilateral
	resolutions := []any{
		map[string]any{"name": "Long Side Hold", "movement": map[string]any{"create": map[string]any{"library_id": "side-plank"}}},
		map[string]any{"name": "single leg wobble", "movement": map[string]any{"create": map[string]any{"laterality": "unilateral"}}},
	}
	var resolved importPreview
	decode(t, aaron.Preview(t, "import_program", map[string]any{"markdown": md, "resolutions": resolutions}), &resolved)

	// Then every name that will become an unlinked movement is listed, the one created on purpose included,
	// and the warning names only the one nobody resolved
	if diff := cmp.Diff([]string{"Zercher Carry Of Doom", "Single Leg Wobble"}, resolved.Record.Unlinked); diff != "" {
		t.Errorf("unlinked with resolutions (-want +got):\n%s", diff)
	}
	if resolved.Record.Resolved.UnlinkedNew != 2 {
		t.Errorf("resolved with resolutions = %+v", resolved.Record.Resolved)
	}
	if w := strings.Join(resolved.Warnings, "\n"); !strings.Contains(w, "Zercher Carry Of Doom") || strings.Contains(w, "Single Leg Wobble") {
		t.Errorf("warnings with resolutions = %q, want only the unresolved name", resolved.Warnings)
	}
	// And the effects show each choice the user is confirming: what is linked to which entry,
	// and which unlinked movements are per side or count seconds
	if !containsAll(strings.Join(resolved.Effects, "\n"),
		"Creates 2 movements linked to the library: Pull Up → library pull-up, Side Plank → library side-plank",
		"Creates 2 unlinked movements: Zercher Carry Of Doom (seconds), Single Leg Wobble (unilateral)") {
		t.Errorf("effects with resolutions = %q", resolved.Effects)
	}

	// When they commit those resolutions
	imp := aaron.ImportProgram(t, map[string]any{"markdown": md, "resolutions": resolutions})
	var committed importCommitted
	if err := json.Unmarshal(imp.Output, &committed); err != nil {
		t.Fatal(err)
	}
	if c := committed.Record.MovementsCreated; c.Linked != 2 || c.Unlinked != 2 {
		t.Errorf("movements_created = %+v, want 2 linked and 2 unlinked", c)
	}

	// Then the slots show: an unlinked movement counting seconds, bilateral, from its slot;
	// the linked one with the library's metadata; the unilateral one as asked
	var view programView
	aaron.Decode(t, "get_program", map[string]any{"week": 1}, &view)
	got := map[string]movementBrief{}
	for _, sl := range view.WeekDetail.Sessions[0].Slots {
		m := sl.Movement
		m.ID = ""
		got[sl.DocumentName] = m
	}
	if m := got["Zercher Carry Of Doom"]; m.Name != "Zercher Carry Of Doom" || m.RepUnit != "seconds" || m.Laterality != "bilateral" || m.Library != nil {
		t.Errorf("Zercher Carry Of Doom = %+v", m)
	}
	if m := got["Long Side Hold"]; m.Name != "Side Plank" || m.Library == nil || m.Library.ID != "side-plank" || m.RepUnit != "seconds" {
		t.Errorf("Long Side Hold = %+v, want the linked Side Plank", m)
	}
	if m := got["Single Leg Wobble"]; m.Laterality != "unilateral" || m.RepUnit != "reps" || m.Library != nil {
		t.Errorf("Single Leg Wobble = %+v", m)
	}

	// When they later link the unlinked carry to a library entry, before doing it
	var linked struct {
		Record movementBrief `json:"record"`
	}
	decode(t, aaron.LinkMovement(t, view.WeekDetail.Sessions[0].Slots[1].Movement.ID, new("copenhagen-plank-hold-long-lever")), &linked)

	// Then it takes the entry's laterality, because it has no history
	if m := linked.Record; m.Library == nil || m.Library.ID != "copenhagen-plank-hold-long-lever" || m.Name != "Zercher Carry Of Doom" ||
		m.Laterality != "unilateral" || m.RepUnit != "seconds" {
		t.Errorf("linked carry = %+v", m)
	}
}

func TestA05_ANameIsAmbiguousWhenTwoMovementsShareItsLibraryEntry(t *testing.T) {
	t.Parallel()
	// Given a user who tracks paused and touch-and-go bench as two movements linked to one library entry
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportProgram(t, map[string]any{
		"markdown": hewntest.Program().Week(1).Day(1, "").Slot("Bench (paused)", "3 × 5").Slot("Bench (touch and go)", "3 × 8").Markdown(),
		"resolutions": []any{
			map[string]any{"name": "Bench (paused)", "movement": map[string]any{"create": map[string]any{"name": "Paused Bench", "library_id": "flat-bb-bench-press"}}},
			map[string]any{"name": "Bench (touch and go)", "movement": map[string]any{"create": map[string]any{"name": "TnG Bench", "library_id": "flat-bb-bench-press"}}},
		},
	})
	var view programView
	aaron.Decode(t, "get_program", map[string]any{"week": 1}, &view)
	paused := view.WeekDetail.Sessions[0].Slots[0].Movement
	if paused.Name != "Paused Bench" || paused.Library == nil || paused.Library.ID != "flat-bb-bench-press" {
		t.Fatalf("setup: %+v", paused)
	}
	next := hewntest.Program().Week(1).Day(1, "").Slot("Flat BB Bench Press", "3 × 5–8").Markdown()

	// When they import a program that names the library entry itself
	res := aaron.Preview(t, "import_program", map[string]any{"markdown": next})

	// Then the name is ambiguous: invalid_input naming both movements
	if !res.IsError || !containsAll(res.Text, "invalid_input", "Flat BB Bench Press", "Paused Bench", "TnG Bench", "{id: …}") {
		t.Fatalf("preview = %+v, want invalid_input naming both candidates", res)
	}

	// When they resolve it with {id}
	args := map[string]any{"markdown": next, "resolutions": []any{
		map[string]any{"name": "Flat BB Bench Press", "movement": map[string]any{"id": paused.ID}},
	}}
	var preview importPreview
	decode(t, aaron.Preview(t, "import_program", args), &preview)
	aaron.ImportProgram(t, args)

	// Then it resolves, and the name becomes an alias
	if preview.Record.Resolved.Alias != 1 || preview.Record.AliasesToAdd != 1 {
		t.Errorf("resolved %+v, aliases_to_add %d", preview.Record.Resolved, preview.Record.AliasesToAdd)
	}
	// And re-importing resolves it as an alias with no resolutions
	decode(t, aaron.Preview(t, "import_program", map[string]any{"markdown": next}), &preview)
	if preview.Record.Resolved.Alias != 1 || preview.Record.AliasesToAdd != 0 {
		t.Errorf("re-import: resolved %+v, aliases_to_add %d", preview.Record.Resolved, preview.Record.AliasesToAdd)
	}
	aaron.Decode(t, "get_program", map[string]any{"week": 1}, &view)
	if got := view.WeekDetail.Sessions[0].Slots[0].Movement.ID; got != paused.ID {
		t.Errorf("the slot resolved to %s, want %s", got, paused.ID)
	}
}

func TestA07_ReuploadingMidwayReplacesTheActiveProgram(t *testing.T) {
	t.Parallel()
	// Given a user with the reference program active
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	first := aaron.ImportFixtureProgram(t)
	// And a workout recorded against it
	done := aaron.RecordWorkout(t, hewntest.Week1Day1().Build())

	// When they upload it again, resuming at Week 10 Day 1
	args := map[string]any{"markdown": hewntest.FixtureProgram(t), "title": "30 Weeks, again", "resume_at": map[string]any{"week": 10, "day": 1}}
	var preview importPreview
	decode(t, aaron.Preview(t, "import_program", args), &preview)
	second := aaron.ImportProgram(t, args)

	// Then the plan replaces the first program, and every name is already the user's
	if r := preview.Record.Replaces; r == nil || r.ID != first.ProgramID || r.CompletedSessions != 1 {
		t.Errorf("replaces = %+v, want %s", r, first.ProgramID)
	}
	if preview.Record.Resolved.Alias != 105 || preview.Record.Resolved.LibraryNew != 0 {
		t.Errorf("resolved = %+v, want 105 aliases", preview.Record.Resolved)
	}
	// And the earlier sessions are complete, Week 10 Day 1 is next
	var view programView
	aaron.Decode(t, "get_program", nil, &view)
	if view.Program.ID != second.ProgramID || view.Program.Title != "30 Weeks, again" {
		t.Errorf("active program = %+v", view.Program)
	}
	if n := view.Position.Next; n == nil || n.Ordinal != 28 || *n.Week != 10 || *n.Day != 1 || view.Position.CompletedSessions != 27 {
		t.Errorf("position = %+v", view.Position)
	}
	// And the old program is inactive but still listed
	if len(view.PreviousPrograms) != 1 || view.PreviousPrograms[0].ID != first.ProgramID {
		t.Errorf("previous_programs = %+v", view.PreviousPrograms)
	}
	// And its workout stays visible, still answering the old program's session
	var w struct {
		ID        string   `json:"id"`
		ProgramID *string  `json:"program_id"`
		Session   *session `json:"session"`
	}
	aaron.Decode(t, "get_workout", map[string]any{"workout_id": done.ID}, &w)
	if w.ProgramID == nil || *w.ProgramID != first.ProgramID || w.Session == nil || w.Session.Ordinal != 1 {
		t.Errorf("old workout = %+v", w)
	}
	var recent struct {
		Workouts []struct {
			ID string `json:"id"`
		} `json:"workouts"`
	}
	aaron.Decode(t, "list_recent_workouts", nil, &recent)
	if len(recent.Workouts) != 1 || recent.Workouts[0].ID != done.ID {
		t.Errorf("recent workouts = %+v", recent)
	}
}

func TestA08_TheSourceDocumentIsKeptByteForByte(t *testing.T) {
	t.Parallel()
	// Given a document with odd whitespace, CRLF line ends, notes and unicode
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	md := "# Mi Programa  \r\n\r\n# Week 1\r\n_Descanso ~90 s._\r\n\r\n## Day 1 — Empuje\r\n| # | Exercise | Sets × Reps |\r\n|---|---|---|\r\n| 1 | Pull Up | 3 × 5–8 |\r\n\r\nSuperset with face pulls; tempo 3–1–1.   \r\n"
	aaron.ImportProgram(t, map[string]any{"markdown": md})

	// When they ask for the program with its source document
	var view programView
	aaron.Decode(t, "get_program", map[string]any{"include_source_document": true}, &view)

	// Then it is exactly what was submitted
	if view.SourceDocument == nil || *view.SourceDocument != md {
		t.Errorf("source_document = %q\nwant %q", deref(view.SourceDocument), md)
	}
	// And without the flag it is absent
	var plain programView
	aaron.Decode(t, "get_program", nil, &plain)
	if plain.SourceDocument != nil {
		t.Error("source_document returned without include_source_document")
	}
}

func TestA09_ABadPrescriptionIsInvalidWithItsLineAndStoresNothing(t *testing.T) {
	t.Parallel()
	// Given a user and a document whose fourth slot has an unparseable prescription
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	md := hewntest.Program().Week(1).Day(1, "").Slot("Pull Up", "3 × 5–8").Slot("Deadlift", "3 sets of five").Markdown()
	line := lineOf(md, "3 sets of five")
	before := srv.RowCounts(t)

	for _, call := range []func() hewntest.Result{
		func() hewntest.Result { return aaron.Preview(t, "import_program", map[string]any{"markdown": md}) },
		func() hewntest.Result { return aaron.Call(t, "import_program", map[string]any{"markdown": md}) },
	} {
		// When they preview or commit it
		res := call()
		// Then it is invalid_input naming the line
		if !res.IsError || !containsAll(res.Text, "invalid_input: markdown:", "line "+itoa(line)+": Deadlift: unparseable prescription") {
			t.Errorf("result = %+v, want invalid_input at line %d", res, line)
		}
	}
	// And nothing was stored
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("row counts changed (-before +after):\n%s", diff)
	}
}

func TestA09_ADocumentOverTheSizeLimitSaysHowToGetUnderIt(t *testing.T) {
	t.Parallel()
	// Given a user and a valid program padded past the 1,000,000-byte limit (a long coach's note)
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	md := hewntest.Program().Week(1).Day(1, "").Slot("Pull Up", "3 × 5–8").Markdown() + "\n" + strings.Repeat("Coach's note. ", 80_000)
	before := srv.RowCounts(t)

	for _, call := range []func() hewntest.Result{
		func() hewntest.Result { return aaron.Preview(t, "import_program", map[string]any{"markdown": md}) },
		func() hewntest.Result { return aaron.Call(t, "import_program", map[string]any{"markdown": md}) },
	} {
		// When they preview or commit it
		res := call()
		// Then it is a tool error naming the size and the limit, with the two ways to get under it
		if !res.IsError || !containsAll(res.Text, "invalid_input: markdown:", "bytes; the limit is 1000000",
			"Next:", "link-only columns", "block of weeks", "resume_at") {
			t.Errorf("result = %+v, want invalid_input on the size with a way out", res)
		}
	}
	// And nothing was stored
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("row counts changed (-before +after):\n%s", diff)
	}
}

func TestA09_ANameOrLabelOver200CharactersIsInvalidAndStoresNothing(t *testing.T) {
	t.Parallel()
	// Given a user
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	long := strings.Repeat("x", 201)
	ok := hewntest.Program().Title("Block").Week(1).Day(1, "Push").Slot("Pull Up", "3 × 5–8").Markdown()
	before := srv.RowCounts(t)

	for name, tc := range map[string]struct {
		args map[string]any
		want []string
	}{
		"an exercise name": {map[string]any{"markdown": strings.Replace(ok, "Pull Up", long, 1)},
			[]string{"invalid_input: markdown:", "line " + itoa(lineOf(ok, "Pull Up")) + ": the exercise name is 201 characters; the limit is 200"}},
		"a week title": {map[string]any{"markdown": strings.Replace(ok, "# Week 1", "# Week 1 — "+long, 1)},
			[]string{"invalid_input: markdown:", "line " + itoa(lineOf(ok, "# Week 1")) + ": the Week 1 title is 201 characters; the limit is 200"}},
		"a day title": {map[string]any{"markdown": strings.Replace(ok, "Push", long, 1)},
			[]string{"invalid_input: markdown:", "line " + itoa(lineOf(ok, "## Day 1")) + ": the Week 1 Day 1 title is 201 characters; the limit is 200"}},
		"the document's title": {map[string]any{"markdown": strings.Replace(ok, "# Block", "# "+long, 1)},
			[]string{"invalid_input: markdown: the document's title is 201 characters; the limit is 200"}},
		"a created movement's name": {map[string]any{"markdown": ok, "resolutions": []any{map[string]any{"name": "Pull Up",
			"movement": hewntest.Movement().Create(long).RepUnit("reps").Laterality("bilateral").Ref()}}},
			[]string{"invalid_input: resolutions[0].movement.create.name: the name is 201 characters; the limit is 200"}},
	} {
		// When they preview or commit an import with one name or label over 200 characters
		for _, res := range []hewntest.Result{aaron.Preview(t, "import_program", tc.args), aaron.Call(t, "import_program", tc.args)} {
			// Then it is invalid_input naming the field (and the line, for the document)
			if !res.IsError || !containsAll(res.Text, tc.want...) {
				t.Errorf("%s: %+v, want %q", name, res, tc.want)
			}
		}
	}
	// And nothing was stored
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("row counts changed (-before +after):\n%s", diff)
	}
}

func TestA14_GetProgramBeforeAnyImportIsNoActiveProgram(t *testing.T) {
	t.Parallel()
	// Given a user who has imported nothing
	aaron := hewntest.Start(t).User(t, "Aaron")

	// When they ask for their program
	res := aaron.Call(t, "get_program", nil)

	// Then the status says there is none, and nothing else is invented
	var view programView
	decode(t, res, &view)
	if view.Status != "no_active_program" || view.Program != nil || view.Position != nil || len(view.Weeks) != 0 || len(view.PreviousPrograms) != 0 {
		t.Errorf("get_program = %s", res.Structured)
	}
}

func TestA14_RecordingTheLastSessionCompletesTheProgram(t *testing.T) {
	t.Parallel()
	// Given a user with a two-session program, the first already done
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportProgram(t, map[string]any{"markdown": hewntest.Program().Week(1).
		Day(1, "").Slot("Pull Up", "3 × 5–8").
		Day(2, "").Slot("Deadlift", "3 × 3–5").Markdown()})
	aaron.RecordWorkout(t, hewntest.Workout().Session(1, 1).Done(1, hewntest.Sets(3, 6, 0)).Build())

	// When they record the last session
	rec := aaron.RecordWorkout(t, hewntest.Workout().Session(1, 2).Done(1, hewntest.Sets(3, 5, 140)).Build())

	// Then the effects say the program is complete
	var c struct {
		Effects  []string `json:"effects"`
		Position position `json:"position"`
	}
	if err := json.Unmarshal(rec.Output, &c); err != nil {
		t.Fatal(err)
	}
	if got := c.Effects[len(c.Effects)-1]; got != "The program becomes complete" {
		t.Errorf("last effect = %q", got)
	}
	// And the position has no next session and says the program is complete
	var view programView
	aaron.Decode(t, "get_program", nil, &view)
	for _, p := range []*position{&c.Position, view.Position} {
		if p == nil || p.Next != nil || !p.ProgramComplete || p.CompletedSessions != 2 || p.TotalSessions != 2 {
			t.Errorf("position = %+v", p)
		}
	}
}

func TestA24_PreviewingAnImportWritesNothing(t *testing.T) {
	t.Parallel()
	// Given a user with a program, and a second document that would create movements, add aliases and replace it
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportProgram(t, map[string]any{"markdown": hewntest.Program().Week(1).Day(1, "").Slot("Pull Up", "3 × 5").Markdown()})
	md := hewntest.Program().Week(1).Day(1, "").Slot("Chin Up Bar", "3 × 5").Slot("Mystery Lift", "3 × 5").Slot("Side Plank", "2 × 30 s").Markdown()
	pullUp := firstSlotMovement(t, aaron)
	args := map[string]any{"markdown": md, "resolutions": []any{
		map[string]any{"name": "Chin Up Bar", "movement": map[string]any{"id": pullUp}},
	}}
	before := srv.RowCounts(t)

	// When they preview it
	var preview importPreview
	decode(t, aaron.Preview(t, "import_program", args), &preview)

	// Then the preview describes all of that
	if preview.Record.Replaces == nil || preview.Record.AliasesToAdd != 1 || preview.Record.Resolved.UnlinkedNew != 1 || preview.Record.Resolved.LibraryNew != 1 {
		t.Errorf("plan = %+v", preview.Record)
	}
	// And no row anywhere changed
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("preview_write changed row counts (-before +after):\n%s", diff)
	}
}

func TestA44_SessionRefAcceptsOrdinalOrWeekAndDay(t *testing.T) {
	t.Parallel()
	// Given a user and the reference program
	aaron := hewntest.Start(t).User(t, "Aaron")
	md := hewntest.FixtureProgram(t)

	// When they preview resuming at {ordinal: 7} and at {week: 3, day: 1}
	var byOrdinal, byLabel importPreview
	decode(t, aaron.Preview(t, "import_program", map[string]any{"markdown": md, "resume_at": map[string]any{"ordinal": 7}}), &byOrdinal)
	decode(t, aaron.Preview(t, "import_program", map[string]any{"markdown": md, "resume_at": map[string]any{"week": 3, "day": 1}}), &byLabel)

	// Then both name the same session, and the output carries ordinal, week and day
	want := labelled(7, 3, 1, "Push / Pull · Barbell bench & overhead press")
	for name, got := range map[string]session{"ordinal": byOrdinal.Record.ResumeAt, "week and day": byLabel.Record.ResumeAt} {
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("by %s (-want +got):\n%s", name, diff)
		}
	}

	// And both forms together, or neither, or half of one, is invalid_input
	for name, ref := range map[string]map[string]any{
		"both":      {"ordinal": 7, "week": 3, "day": 1},
		"neither":   {},
		"week only": {"week": 3},
	} {
		res := aaron.Preview(t, "import_program", map[string]any{"markdown": md, "resume_at": ref})
		if !res.IsError || !strings.HasPrefix(res.Text, "invalid_input: resume_at") {
			t.Errorf("%s: %+v, want invalid_input at resume_at", name, res)
		}
	}
	// And a session that isn't in the document is invalid_input too
	if res := aaron.Preview(t, "import_program", map[string]any{"markdown": md, "resume_at": map[string]any{"ordinal": 91}}); !res.IsError ||
		!strings.Contains(res.Text, "invalid_input: resume_at: there is no session 91") {
		t.Errorf("ordinal 91: %+v", res)
	}
}

// decode unmarshals a successful result's structured content.
func decode(t *testing.T, res hewntest.Result, out any) {
	t.Helper()
	if res.IsError {
		t.Fatalf("tool error: %s", res.Text)
	}
	if err := json.Unmarshal(res.Structured, out); err != nil {
		t.Fatalf("decode: %v\n%s", err, res.Structured)
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}

// lineOf is the 1-based line of the first line containing sub.
func lineOf(doc, sub string) int {
	for i, l := range strings.Split(doc, "\n") {
		if strings.Contains(l, sub) {
			return i + 1
		}
	}
	return 0
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

// firstSlotMovement is the movement id of Week 1's first slot.
func firstSlotMovement(t *testing.T, u *hewntest.User) string {
	t.Helper()
	var view programView
	u.Decode(t, "get_program", map[string]any{"week": 1}, &view)
	return view.WeekDetail.Sessions[0].Slots[0].Movement.ID
}

type skipCommitted struct {
	Mode   string `json:"mode"`
	Record struct {
		Session session `json:"session"`
		Status  string  `json:"status"`
	} `json:"record"`
	Effects  []string `json:"effects"`
	Warnings []string `json:"warnings"`
	Position position `json:"position"`
}

func TestA32_SkipAndUnskipASession(t *testing.T) {
	t.Parallel()
	// Given a user at the start of the reference program
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	skip := map[string]any{"session": map[string]any{"week": 1, "day": 1}, "reason": "travelling"}

	// When they preview skipping Week 1 Day 1
	var preview struct {
		Mode   string `json:"mode"`
		Record struct {
			Session session `json:"session"`
			Status  string  `json:"status"`
		} `json:"record"`
		Effects []string `json:"effects"`
	}
	decode(t, aaron.Preview(t, "skip_session", skip), &preview)

	// Then the preview says what the skip will do
	w1d1 := labelled(1, 1, 1, "Push / Pull · Barbell bench & overhead press")
	if diff := cmp.Diff(w1d1, preview.Record.Session); diff != "" || preview.Record.Status != "skipped" {
		t.Errorf("preview record: status %q, session (-want +got):\n%s", preview.Record.Status, diff)
	}
	if diff := cmp.Diff([]string{"Skips Week 1 Day 1 (travelling)", "Next session becomes Week 1 Day 2"}, preview.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}

	// When they skip it
	var committed skipCommitted
	decode(t, aaron.Call(t, "skip_session", skip), &committed)

	// Then it is skipped, and Week 1 Day 2 is next
	if committed.Mode != "committed" || committed.Record.Status != "skipped" || committed.Record.Session.Ordinal != 1 {
		t.Errorf("committed = %+v", committed)
	}
	if n := committed.Position.Next; n == nil || n.Ordinal != 2 || committed.Position.CompletedSessions != 1 {
		t.Errorf("position = %+v", committed.Position)
	}
	var view programView
	aaron.Decode(t, "get_program", nil, &view)
	if got := view.Weeks[0].Sessions[0].Status; got != "skipped" {
		t.Errorf("get_program status = %q", got)
	}

	// When they skip it again
	res := aaron.Call(t, "skip_session", skip)
	// Then it is a conflict
	if !res.IsError || !strings.HasPrefix(res.Text, "conflict: session: Week 1 Day 1 is already skipped") {
		t.Errorf("second skip = %+v", res)
	}

	// When they unskip it, naming it by ordinal
	unskip := map[string]any{"session": map[string]any{"ordinal": 1}, "skipped": false}
	decode(t, aaron.Call(t, "skip_session", unskip), &committed)

	// Then it is pending again, and next again
	if committed.Record.Status != "pending" || committed.Position.Next == nil || committed.Position.Next.Ordinal != 1 {
		t.Errorf("unskip = %+v", committed)
	}
	if diff := cmp.Diff([]string{"Unskips Week 1 Day 1", "Next session becomes Week 1 Day 1"}, committed.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}
	// And unskipping a session that isn't skipped is not_found
	if res := aaron.Call(t, "skip_session", unskip); !res.IsError || !strings.HasPrefix(res.Text, "not_found: session: Week 1 Day 1 is not skipped") {
		t.Errorf("second unskip = %+v", res)
	}
}

func TestA32_SkipEffectsNameTheNextSessionOnlyWhenItChanges(t *testing.T) {
	t.Parallel()
	// Given a user at the start of the reference program
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	later := map[string]any{"session": map[string]any{"week": 2, "day": 1}}

	// When they skip a later session, and then unskip it
	var skip, unskip skipCommitted
	decode(t, aaron.Call(t, "skip_session", later), &skip)
	later["skipped"] = false
	decode(t, aaron.Call(t, "skip_session", later), &unskip)

	// Then neither names the next session, which stays Week 1 Day 1, as a recap or a delete would not
	if diff := cmp.Diff([]string{"Skips Week 2 Day 1"}, skip.Effects); diff != "" {
		t.Errorf("skip effects (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"Unskips Week 2 Day 1"}, unskip.Effects); diff != "" {
		t.Errorf("unskip effects (-want +got):\n%s", diff)
	}
	if n := unskip.Position.Next; n == nil || n.Ordinal != 1 {
		t.Errorf("position = %+v", unskip.Position)
	}
}

func TestA32_SkippingBeforeTheResumePointIsAConflict(t *testing.T) {
	t.Parallel()
	// Given a user who imported the reference program resuming at Week 2 Day 1
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportProgram(t, map[string]any{"markdown": hewntest.FixtureProgram(t), "resume_at": map[string]any{"week": 2, "day": 1}})

	// When they skip Week 1 Day 2, which already counts as complete
	res := aaron.Call(t, "skip_session", map[string]any{"session": map[string]any{"ordinal": 2}})

	// Then it is a conflict that says why
	if !res.IsError || !strings.HasPrefix(res.Text, "conflict: session: Week 1 Day 2 is before the resume point (Week 2 Day 1)") {
		t.Errorf("skip = %+v", res)
	}
}

func TestA32_SkippingASessionWithAWorkoutIsAConflict(t *testing.T) {
	t.Parallel()
	// Given a user who has recorded Week 1 Day 1
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	aaron.RecordWorkout(t, hewntest.Week1Day1().Build())

	// When they preview or commit skipping it
	for _, res := range []hewntest.Result{
		aaron.Preview(t, "skip_session", map[string]any{"session": map[string]any{"week": 1, "day": 1}}),
		aaron.Call(t, "skip_session", map[string]any{"session": map[string]any{"week": 1, "day": 1}}),
	} {
		// Then it is a conflict: the session is already complete
		if !res.IsError || !strings.HasPrefix(res.Text, "conflict: session: Week 1 Day 1 has a workout, so it is already complete") {
			t.Errorf("skip = %+v", res)
		}
	}
}

func TestA32_SkipWithoutAProgramIsNoActiveProgram(t *testing.T) {
	t.Parallel()
	// Given a user who has imported nothing
	aaron := hewntest.Start(t).User(t, "Aaron")

	// When they preview or commit a skip
	for _, res := range []hewntest.Result{
		aaron.Preview(t, "skip_session", map[string]any{"session": map[string]any{"ordinal": 1}}),
		aaron.Call(t, "skip_session", map[string]any{"session": map[string]any{"ordinal": 1}}),
	} {
		// Then there is no active program to skip in
		if !res.IsError || !strings.HasPrefix(res.Text, "no_active_program:") {
			t.Errorf("skip = %+v", res)
		}
	}
}

func TestA24_PreviewingASkipOrUnskipWritesNothing(t *testing.T) {
	t.Parallel()
	// Given a user with the reference program and Week 1 Day 2 skipped
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	decode(t, aaron.Call(t, "skip_session", map[string]any{"session": map[string]any{"week": 1, "day": 2}}), &skipCommitted{})
	before := srv.RowCounts(t)

	// When they preview skipping another session and unskipping that one
	for _, args := range []map[string]any{
		{"session": map[string]any{"ordinal": 3}, "reason": "time"},
		{"session": map[string]any{"week": 1, "day": 2}, "skipped": false},
	} {
		if res := aaron.Preview(t, "skip_session", args); res.IsError {
			t.Fatalf("preview %v: %s", args, res.Text)
		}
	}

	// Then no row changed
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("preview_write changed row counts (-before +after):\n%s", diff)
	}
}

func TestA49_ADocumentWithoutWeeksImportsAsARotation(t *testing.T) {
	t.Parallel()
	// Given a user and a document with two days and no weeks, written Pull first
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	md := hewntest.Program().Title("Freestyle").
		Day(2, "Pull").Slot("Pull Up", "3 × 5–8").Slot("BB Bent Over Row", "3 × 8–10").
		Day(1, "Push").Slot("Flat BB Bench Press", "3 × 7–8").
		Markdown()
	push, pull := "Push", "Pull"
	session1, session2 := session{Ordinal: 1, Title: &push}, session{Ordinal: 2, Title: &pull}

	// When they preview it
	var pre importPreview
	decode(t, aaron.Preview(t, "import_program", map[string]any{"markdown": md}), &pre)

	// Then the plan is a rotation with no weeks: two sessions in day order, resuming at Session 1, Push
	if r := pre.Record; !r.Repeats || r.Weeks != 0 || r.Sessions != 2 || r.Slots != 3 || r.SessionsMarkedComplete != 0 {
		t.Errorf("plan = %+v", r)
	}
	if diff := cmp.Diff(session1, pre.Record.ResumeAt); diff != "" {
		t.Errorf("resume_at (-want +got):\n%s", diff)
	}
	if len(pre.Effects) == 0 || pre.Effects[0] != `Imports "Freestyle": a rotation of 2 sessions, 3 slots` {
		t.Errorf("effects = %q", pre.Effects)
	}

	// When they import it
	var com importCommitted
	decode(t, aaron.Call(t, "import_program", map[string]any{"markdown": md}), &com)

	// Then it is stored as a rotation, with Session 1 next
	if !com.Record.Repeats || com.Position.Next == nil {
		t.Fatalf("committed = %+v", com)
	}
	if diff := cmp.Diff(session1, *com.Position.Next); diff != "" {
		t.Errorf("next (-want +got):\n%s", diff)
	}

	// And get_program shows a rotation, its sessions under week: null in day order, with no day labels
	var view programView
	aaron.Decode(t, "get_program", nil, &view)
	if view.Program == nil || !view.Program.Repeats || len(view.Weeks) != 1 || view.Weeks[0].Week != nil {
		t.Fatalf("program = %+v, weeks %+v", view.Program, view.Weeks)
	}
	type row struct {
		Ordinal int
		Day     *int
		Title   string
		Slots   int
	}
	var got []row
	for _, s := range view.Weeks[0].Sessions {
		got = append(got, row{s.Ordinal, s.Day, *s.Title, s.SlotCount})
	}
	if diff := cmp.Diff([]row{{1, nil, "Push", 1}, {2, nil, "Pull", 2}}, got); diff != "" {
		t.Errorf("sessions (-want +got):\n%s", diff)
	}

	// And the session read names Session 1 with no week or day
	var read sessionRead
	aaron.Decode(t, "get_next_session", nil, &read)
	if read.Session == nil || read.Session.Ordinal != 1 || read.Session.Week != nil || read.Session.Day != nil || read.Session.WeekTitle != nil {
		t.Errorf("session read = %+v", read.Session)
	}

	// And a rotation's resume point is an ordinal: its sessions have no week and day
	var resumed importPreview
	decode(t, aaron.Preview(t, "import_program", map[string]any{"markdown": md, "resume_at": map[string]any{"ordinal": 2}}), &resumed)
	if diff := cmp.Diff(session2, resumed.Record.ResumeAt); diff != "" || resumed.Record.SessionsMarkedComplete != 1 {
		t.Errorf("resume_at (-want +got):\n%s\nmarked complete %d", diff, resumed.Record.SessionsMarkedComplete)
	}
	res := aaron.Preview(t, "import_program", map[string]any{"markdown": md, "resume_at": map[string]any{"week": 1, "day": 2}})
	if !res.IsError || !strings.HasPrefix(res.Text, "invalid_input: resume_at: there is no Week 1 Day 2 in this document") {
		t.Errorf("resume_at by week and day = %+v", res)
	}

	// When a document has weeks but a day comes before the first one
	mixed := hewntest.Program().Day(1, "Push").Slot("Flat BB Bench Press", "3 × 7–8").
		Week(1).Day(1, "").Slot("Pull Up", "3 × 5–8").Markdown()
	before := srv.RowCounts(t)
	res = aaron.Call(t, "import_program", map[string]any{"markdown": mixed})

	// Then it is invalid naming the line, and nothing is stored
	want := "line " + itoa(lineOf(mixed, "## Day 1 — Push")) + `: Day 1 comes before any "# Week N" header; a program has weeks throughout or none`
	if !res.IsError || !containsAll(res.Text, "invalid_input: markdown:", want) {
		t.Errorf("mixed document = %+v, want %s", res, want)
	}
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("row counts changed (-before +after):\n%s", diff)
	}
}

func TestA59_AnImportWithMissingWeeksOrDaysWarnsAndStillImports(t *testing.T) {
	t.Parallel()
	// Given a user and a document that jumps from Week 1 to Week 5, where each
	// week has a day the other lacks: what an agent's cut-off reply looks like
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	md := hewntest.Program().Week(1).Day(1, "").Slot("Pull Up", "3 × 5–8").
		Week(5).Day(3, "").Slot("Deadlift", "3 × 3–6").Markdown()
	week1 := "line " + itoa(lineOf(md, "# Week 1")) + ": "
	week5 := "line " + itoa(lineOf(md, "# Week 5")) + ": "
	day3 := "line " + itoa(lineOf(md, "## Day 3")) + ": "
	want := []string{week1 + "Week 1 has no Day 3", week5 + "weeks 2–4 are missing", week5 + "Week 5 has no Day 1",
		day3 + "no week has Day 2 (days number a week's sessions from 1; a rest day isn't one)"}

	// When they preview it
	var pre importPreview
	decode(t, aaron.Preview(t, "import_program", map[string]any{"markdown": md}), &pre)
	// Then it warns that weeks 2–4 are missing and of the day each week lacks,
	// and once of Day 2, which neither has
	if diff := cmp.Diff(want, pre.Warnings); diff != "" {
		t.Errorf("preview warnings (-want +got):\n%s", diff)
	}

	// When they import it
	var com importCommitted
	decode(t, aaron.Call(t, "import_program", map[string]any{"markdown": md}), &com)
	// Then it is stored as written, with the same warnings: a warning, not a refusal
	if com.Record.Weeks != 2 || com.Record.Sessions != 2 {
		t.Errorf("committed %d weeks and %d sessions, want 2 and 2", com.Record.Weeks, com.Record.Sessions)
	}
	if diff := cmp.Diff(want, com.Warnings); diff != "" {
		t.Errorf("commit warnings (-want +got):\n%s", diff)
	}
}

func TestA59_ADayWhoseOnlyTableWasIgnoredSaysWhy(t *testing.T) {
	t.Parallel()
	// Given a user and a document whose one day has a table with no Sets column
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	md := "# Week 1\n\n## Day 1\n\n| # | Exercise | Load |\n|---|---|---|\n| 1 | Pull Up | 3 × 5–8 |\n"
	want := "line 3: Week 1 Day 1 has no exercises: the table at line 5 was ignored because it has no prescription column " +
		"(a header containing sets, reps, prescription or dose)"
	before := srv.RowCounts(t)

	for _, res := range []hewntest.Result{
		// When they preview or commit it
		aaron.Preview(t, "import_program", map[string]any{"markdown": md}),
		aaron.Call(t, "import_program", map[string]any{"markdown": md}),
	} {
		// Then the error says the day's table was ignored, and why
		if !res.IsError || !containsAll(res.Text, "invalid_input: markdown:", want) {
			t.Errorf("result = %+v, want %q", res, want)
		}
	}
	// And nothing was stored
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("row counts changed (-before +after):\n%s", diff)
	}
}

func TestA59_ARotationsResumePointGoesByOrdinal(t *testing.T) {
	t.Parallel()
	// Given a user and a rotation of two days
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	md := hewntest.Program().Title("Freestyle").
		Day(1, "Push").Slot("Flat BB Bench Press", "3 × 7–8").
		Day(2, "Pull").Slot("Pull Up", "3 × 5–8").Markdown()
	args := map[string]any{"markdown": md, "resume_at": map[string]any{"week": 1, "day": 2}}

	for _, res := range []hewntest.Result{
		// When they preview or commit it with resume_at by week and day
		aaron.Preview(t, "import_program", args),
		aaron.Call(t, "import_program", args),
	} {
		// Then it is invalid, and the hint gives the session's ordinal
		want := "invalid_input: resume_at: there is no Week 1 Day 2 in this document. Nothing was changed. " +
			"Next: a rotation's sessions go by ordinal: pass {ordinal: 2}"
		if !res.IsError || res.Text != want {
			t.Errorf("result = %+v, want %q", res, want)
		}
	}
}

func TestA60_ImportCellsAreReadAsWritten(t *testing.T) {
	t.Parallel()
	// Given a user and a document that starts with a byte-order mark, wraps
	// names in HTML tags in either case, escapes a pipe inside a name, and
	// writes a note in angle brackets that is not a tag
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	md := "\uFEFF# Arms\n\n## Day 1\n\n| Exercise | Sets × Reps |\n|---|---|\n" +
		"| <b>Pull Up</b> | 3 × 5–8 |\n| Curl \\| Hammer | 3 × 10–12 |\n" +
		"| <STRONG>Deadlift</STRONG><br/> | 3 × 5 |\n| DB Row <bench supported> | 3 × 10 |\n"

	// When they preview it
	var pre importPreview
	decode(t, aaron.Preview(t, "import_program", map[string]any{"markdown": md}), &pre)

	// Then the title is the document's, the tags are gone, the escaped pipe is part of the name,
	// and the bracketed note stays in its name as written, so it doesn't become a DB Row
	if pre.Record.Title != "Arms" {
		t.Errorf("title = %q, want Arms", pre.Record.Title)
	}
	if pre.Record.Slots != 4 || pre.Record.Resolved.LibraryNew != 2 {
		t.Errorf("plan = %+v, want 4 slots, and Pull Up and Deadlift from the library", pre.Record)
	}
	if diff := cmp.Diff([]string{"Curl | Hammer", "DB Row <bench supported>"}, pre.Record.Unlinked); diff != "" {
		t.Errorf("unlinked (-want +got):\n%s", diff)
	}

	// When they import it
	aaron.ImportProgram(t, map[string]any{"markdown": md})
	// Then the source is still kept byte for byte, mark and all
	var view programView
	aaron.Decode(t, "get_program", map[string]any{"include_source_document": true}, &view)
	if view.SourceDocument == nil || *view.SourceDocument != md {
		t.Errorf("source_document = %q, want %q", deref(view.SourceDocument), md)
	}
}

func TestA81_AnImportsUnlinkedNamesComeWithTheClosestEntries(t *testing.T) {
	t.Parallel()
	// Given a user new to the gym with a plan in their own words
	aaron := hewntest.Start(t).User(t, "Aaron")
	md := hewntest.Program().Day(1, "Legs").Slot("Squats", "4 × 8").Slot("Leg Press", "3 × 12").Slot("Mystery Lift", "3 × 5").Markdown()

	// When they preview its import
	res := aaron.Preview(t, "import_program", map[string]any{"markdown": md})
	var out struct {
		Warnings []string `json:"warnings"`
	}
	decode(t, res, &out)

	// Then the unlinked warning names, after each name, the library entries it most likely means,
	// and a name that shares no word with any entry stands alone
	var unlinked string
	for _, w := range out.Warnings {
		if strings.Contains(w, "unlinked movements") {
			unlinked = w
		}
	}
	for _, want := range []string{"Squats (maybe Goblet Squat, Hack Squat, ", "Leg Press (maybe ", "Pin Loaded Leg Press", ", Mystery Lift"} {
		if !strings.Contains(unlinked, want) {
			t.Errorf("warnings %q lack %q", out.Warnings, want)
		}
	}
	if strings.Contains(unlinked, "Mystery Lift (") {
		t.Errorf("Mystery Lift has candidates: %q", unlinked)
	}
}

func TestA83_AnImportsUnmatchedNamesCarryTheirCandidatesWithIds(t *testing.T) {
	t.Parallel()
	// Given a user new to the gym who has pressed dumbbells before, as Flat DB Press,
	// and a plan in their own words
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.RecordWorkout(t, hewntest.Workout().Gym("Home").Did(hewntest.Movement().Name("Flat DB Press"), hewntest.Sets(3, 8, 20)).Build())
	press := movementNamed(t, aaron, "Flat DB Press")
	md := hewntest.Program().Day(1, "Full Body").Slot("Squats", "4 × 8").Slot("Dumbbell Bench Press", "3 × 10").Slot("Mystery Lift", "3 × 5").Markdown()

	// When they preview its import
	var pre importPreview
	decode(t, aaron.Preview(t, "import_program", map[string]any{"markdown": md}), &pre)

	// Then the plan says, for each name that matches nothing and in the document's order, what it most likely
	// means: their own movements with ids, then library entries with ids, equipment and laterality.
	// A name with nothing close has empty lists
	bench := []string{"barbell", "bench", "rack"}
	want := []nameCandidates{
		{Name: "Squats", Movements: []movementName{}, Library: []libraryCandidate{
			{ID: "goblet-squat", Name: "Goblet Squat", Equipment: []string{"dumbbell"}, Laterality: "bilateral"},
			{ID: "hack-squat", Name: "Hack Squat", Equipment: []string{"machine"}, Laterality: "bilateral"},
			{ID: "barbell-back-squat", Name: "Barbell Back Squat", Equipment: []string{"barbell", "rack"}, Laterality: "bilateral"},
		}},
		{Name: "Dumbbell Bench Press", Movements: []movementName{{ID: press.ID, Name: "Flat DB Press"}}, Library: []libraryCandidate{
			{ID: "decline-db-press", Name: "Decline DB Press", Equipment: []string{"bench", "dumbbell"}, Laterality: "bilateral"},
			{ID: "decline-bb-bench-press", Name: "Decline BB Bench Press", Equipment: bench, Laterality: "bilateral"},
			{ID: "flat-bb-bench-press", Name: "Flat BB Bench Press", Equipment: bench, Laterality: "bilateral"},
		}},
		{Name: "Mystery Lift", Movements: []movementName{}, Library: []libraryCandidate{}},
	}
	if diff := cmp.Diff(want, pre.Record.Candidates); diff != "" {
		t.Fatalf("candidates (-want +got):\n%s", diff)
	}

	// When they preview again, resolving names with ids taken from the candidates alone,
	// and making Mystery Lift a new movement on purpose
	resolutions := []map[string]any{
		{"name": "Squats", "movement": map[string]any{"create": map[string]any{"library_id": pre.Record.Candidates[0].Library[0].ID}}},
		{"name": "Dumbbell Bench Press", "movement": map[string]any{"id": pre.Record.Candidates[1].Movements[0].ID}},
		{"name": "Mystery Lift", "movement": map[string]any{"create": map[string]any{}}},
	}
	decode(t, aaron.Preview(t, "import_program", map[string]any{"markdown": md, "resolutions": resolutions}), &pre)

	// Then the squats link to Goblet Squat and the press is theirs; a name made unlinked on purpose
	// has no candidates, so the list is empty, and no warning lists unmatched names
	if r := pre.Record.Resolved; r.Alias != 1 || r.LibraryNew != 1 || r.UnlinkedNew != 1 {
		t.Errorf("resolved = %+v, want 1 by id, 1 from the library, 1 unlinked", r)
	}
	if pre.Record.Candidates == nil || len(pre.Record.Candidates) != 0 {
		t.Errorf("candidates = %#v, want an empty list", pre.Record.Candidates)
	}
	if slices.ContainsFunc(pre.Warnings, func(w string) bool { return strings.Contains(w, "match none") }) {
		t.Errorf("warnings = %q, want none about unmatched names", pre.Warnings)
	}
}

func TestA86_AnImportsResolutionNamesAMovementTheImportCreates(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		first, second string
	}{
		{"the created name comes first", "Sled Push", "Prowler"},
		{"the created name comes last", "Prowler", "Sled Push"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Given a document with two new names for one movement
			aaron := hewntest.Start(t).User(t, "Aaron")
			md := hewntest.Program().Week(1).Day(1, "Legs").Slot(tt.first, "3 × 10").Slot(tt.second, "2 × 8").Markdown()

			// When they import it, resolving Prowler to the other's name
			imp := aaron.ImportProgram(t, map[string]any{"markdown": md, "resolutions": []map[string]any{
				{"name": "Prowler", "movement": hewntest.Movement().Name("Sled Push").Ref()},
			}})

			// Then it makes one movement, with Prowler as its alias, and the plan counts and lists both names
			var out importCommitted
			if err := json.Unmarshal(imp.Output, &out); err != nil {
				t.Fatal(err)
			}
			r := out.Record
			if r.MovementsCreated.Unlinked != 1 || r.MovementsCreated.Linked != 0 || r.AliasesAdded != 1 || r.Resolved.UnlinkedNew != 2 {
				t.Errorf("record = %+v, want one unlinked movement, one alias and two unlinked names", r)
			}
			if diff := cmp.Diff([]string{tt.first, tt.second}, r.Unlinked); diff != "" {
				t.Errorf("unlinked (-want +got):\n%s", diff)
			}
			sled := movementNamed(t, aaron, "Sled Push")
			if diff := cmp.Diff([]string{"Prowler"}, sled.Aliases); diff != "" {
				t.Errorf("aliases (-want +got):\n%s", diff)
			}

			// And importing the same document again, without resolutions, finds both names
			var again importPreview
			decode(t, aaron.Preview(t, "import_program", map[string]any{"markdown": md}), &again)
			if again.Record.Resolved.Alias != 2 || len(again.Record.Unlinked) != 0 || again.Record.AliasesToAdd != 0 {
				t.Errorf("second import = %+v, want both names already aliases", again.Record)
			}
		})
	}
}

func TestA88_AProgramPrescribesTimeInMinutes(t *testing.T) {
	t.Parallel()
	// Given a user with a program whose cardio is written in minutes and in seconds
	aaron := hewntest.Start(t).User(t, "Aaron")

	// When they import it
	aaron.ImportProgram(t, map[string]any{"markdown": hewntest.Program().Week(1).
		Day(1, "Easy").Slot("Outdoor Ride", "1 × 45 min").Slot("Rowing", "1 × 30–45 min").
		Day(2, "Long").Slot("Outdoor Ride", "1 × 90 min").Slot("Rowing", "10 × 30 s").Markdown()})

	// Then each prescription reads back as sets of seconds
	var view programView
	aaron.Decode(t, "get_program", map[string]any{"week": 1}, &view)
	if view.WeekDetail == nil {
		t.Fatalf("get_program = %+v, want Week 1 in detail", view)
	}
	got := []string{}
	for _, s := range view.WeekDetail.Sessions {
		for _, sl := range s.Slots {
			p := sl.Prescription
			got = append(got, fmt.Sprintf("%s: %d × %d–%d %s", sl.DocumentName, p.Sets, p.Min, p.Max, p.Unit))
		}
	}
	want := []string{
		"Outdoor Ride: 1 × 2700–2700 seconds", "Rowing: 1 × 1800–2700 seconds",
		"Outdoor Ride: 1 × 5400–5400 seconds", "Rowing: 10 × 30–30 seconds",
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("prescriptions (-want +got):\n%s", diff)
	}
}

func TestA88_APrescriptionThatIsNotMinutesOrIsOver12HoursIsRefused(t *testing.T) {
	t.Parallel()
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	before := srv.RowCounts(t)

	for prescription, want := range map[string]string{
		"1 × 800 min": "Outdoor Ride: seconds must be between 1 and 43200 (720 min), got 800 min",
		"1 × 45 m":    `Outdoor Ride: unparseable prescription "1 × 45 m" (write it like "3 × 8–10", "2 × 30–45 s" or "1 × 30–45 min")`,
	} {
		// Given a program with a ride over 12 hours, or in a bare m, which could mean metres
		md := hewntest.Program().Week(1).Day(1, "").Slot("Pull Up", "3 × 5").Slot("Outdoor Ride", prescription).Markdown()
		args := map[string]any{"markdown": md}

		// When they preview or commit it
		for step, res := range map[string]hewntest.Result{
			"preview": aaron.Preview(t, "import_program", args),
			"commit":  aaron.Call(t, "import_program", args),
		} {
			// Then it is refused at its line, saying what will work
			if !res.IsError || !containsAll(res.Text, "invalid_input: markdown:", "line "+itoa(lineOf(md, prescription))+": "+want) {
				t.Errorf("%s of %s = %+v, want %q at its line", step, prescription, res, want)
			}
		}
	}
	// And nothing was stored
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("row counts changed (-before +after):\n%s", diff)
	}
}

func TestA89_TextUnderADayHeaderIsTheSessionsNotes(t *testing.T) {
	t.Parallel()
	// Given a program with text before and after a day's table, and a day with none
	aaron := hewntest.Start(t).User(t, "Aaron")
	md := `# Week 1
_Two easy days._

## Day 1 — Easy ride
_Conversational pace. 5 min easy first._

| Exercise | Sets × Reps |
|---|---|
| Outdoor Ride | 1 × 45 min |

### Mobility
Hips and ankles, 10 min.

---

## Day 2 — Pull
| Exercise | Sets × Reps |
|---|---|
| Pull Up | 3 × 5–8 |
`

	// When they import it
	aaron.ImportProgram(t, map[string]any{"markdown": md})

	// Then the session read returns both parts beside the week's notes
	const notes = "Conversational pace. 5 min easy first.\n### Mobility\nHips and ankles, 10 min."
	var ride sessionRead
	aaron.Decode(t, "get_next_session", nil, &ride)
	if ride.Session == nil || deref(ride.Session.Notes) != notes || deref(ride.Session.WeekNotes) != "Two easy days." {
		t.Errorf("Day 1 = %+v, want notes %q beside the week's", ride.Session, notes)
	}
	// And a session without text has null notes
	var pull sessionRead
	aaron.Decode(t, "get_next_session", map[string]any{"session": map[string]any{"week": 1, "day": 2}}, &pull)
	if pull.Session == nil || pull.Session.Notes != nil || deref(pull.Session.WeekNotes) != "Two easy days." {
		t.Errorf("Day 2 = %+v, want null notes beside the week's", pull.Session)
	}
	// And the week view returns the same, and the document is byte for byte what was submitted
	var view programView
	aaron.Decode(t, "get_program", map[string]any{"week": 1, "include_source_document": true}, &view)
	if view.WeekDetail == nil || len(view.WeekDetail.Sessions) != 2 {
		t.Fatalf("get_program = %+v, want Week 1's two sessions in detail", view)
	}
	if ss := view.WeekDetail.Sessions; deref(ss[0].Notes) != notes || ss[1].Notes != nil {
		t.Errorf("week view notes = %s and %s, want %q and null", deref(ss[0].Notes), deref(ss[1].Notes), notes)
	}
	if view.SourceDocument == nil || *view.SourceDocument != md {
		t.Errorf("source_document = %q, want %q", deref(view.SourceDocument), md)
	}
}

func TestA89_ARotationsSessionHasNotes(t *testing.T) {
	t.Parallel()
	// Given a rotation whose first day has text under its header
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportProgram(t, map[string]any{"markdown": `# Freestyle
## Day 1 — Rounds
Near all-out. Easy pedalling between rounds.
| Exercise | Sets × Reps |
|---|---|
| Outdoor Ride | 10 × 30 s |
## Day 2 — Pull
| Exercise | Sets × Reps |
|---|---|
| Pull Up | 3 × 5–8 |
`})

	// When they read each session
	var rounds, pull sessionRead
	aaron.Decode(t, "get_next_session", nil, &rounds)
	aaron.Decode(t, "get_next_session", map[string]any{"session": map[string]any{"ordinal": 2}}, &pull)

	// Then the first has its notes, and the second has none
	if s := rounds.Session; s == nil || deref(s.Notes) != "Near all-out. Easy pedalling between rounds." || s.WeekNotes != nil {
		t.Errorf("session 1 = %+v, want its notes and no week notes", s)
	}
	if s := pull.Session; s == nil || s.Notes != nil {
		t.Errorf("session 2 = %+v, want null notes", s)
	}
}

func TestA90_ADayNoWeekHasWarnsOnceAndADayOneWeekLacksWarnsForThatWeek(t *testing.T) {
	t.Parallel()
	aaron := hewntest.Start(t).User(t, "Aaron")
	// program is six weeks of the days given, without Day 2 in Week lacksDay2;
	// 0 leaves every week whole
	program := func(lacksDay2 int, days ...int) string {
		b := hewntest.Program()
		for week := 1; week <= 6; week++ {
			b.Week(week)
			for _, day := range days {
				if week != lacksDay2 || day != 2 {
					b.Day(day, "").Slot("Pull Up", "3 × 5–8")
				}
			}
		}
		return b.Markdown()
	}
	const noDay3 = "no week has Day 3 (days number a week's sessions from 1; a rest day isn't one)"

	for _, tt := range []struct {
		name     string
		md       string
		sessions int
		// want are the warnings, each with the header whose line it names
		want [][2]string
	}{
		{"six sessions a week, numbered 1 to 6", program(0, 1, 2, 3, 4, 5, 6), 36, nil},
		{"a rest day counted as Day 3 in every week", program(0, 1, 2, 4, 5, 6, 7), 36, [][2]string{
			{"## Day 4", noDay3}}},
		{"one week cut short", program(5, 1, 2, 3, 4, 5, 6), 35, [][2]string{
			{"# Week 5", "Week 5 has no Day 2"}}},
		{"both", program(5, 1, 2, 4, 5, 6, 7), 35, [][2]string{
			{"## Day 4", noDay3}, {"# Week 5", "Week 5 has no Day 2"}}},
	} {
		// When they preview it
		var got importPreview
		decode(t, aaron.Preview(t, "import_program", map[string]any{"markdown": tt.md}), &got)
		// Then all its sessions are there, and each gap is named once
		want := []string{}
		for _, w := range tt.want {
			want = append(want, "line "+itoa(lineOf(tt.md, w[0]))+": "+w[1])
		}
		if got.Record.Sessions != tt.sessions {
			t.Errorf("%s: %d sessions, want %d", tt.name, got.Record.Sessions, tt.sessions)
		}
		if diff := cmp.Diff(want, got.Warnings); diff != "" {
			t.Errorf("%s: warnings (-want +got):\n%s", tt.name, diff)
		}
	}
}
