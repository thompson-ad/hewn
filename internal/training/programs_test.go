package training

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// draft builds a one-week program: one day per slot list.
func draft(days ...[]DraftSlot) DraftProgram {
	d := DraftProgram{Title: "Test Program", Weeks: []DraftWeek{{Number: 1, Title: "Week 1"}}}
	for i, slots := range days {
		for j := range slots {
			slots[j].Position = j + 1
			slots[j].Line = 10*(i+1) + j
		}
		d.Sessions = append(d.Sessions, DraftSession{Ordinal: i + 1, Week: 1, Day: i + 1, Slots: slots})
	}
	return d
}

func reps(name string, sets, lo, hi int) DraftSlot {
	return DraftSlot{Name: name, Prescription: Prescription{Sets: sets, Min: lo, Max: hi, Unit: Reps}}
}

func secs(name string, sets, lo, hi int) DraftSlot {
	return DraftSlot{Name: name, Prescription: Prescription{Sets: sets, Min: lo, Max: hi, Unit: Seconds}}
}

func plan(t *testing.T, req ImportRequest, ms Movements, active *ActiveProgram) ProgramImport {
	t.Helper()
	lib, err := LoadLibrary()
	if err != nil {
		t.Fatal(err)
	}
	imp, perr := PlanImport(req, ms, active, lib)
	if perr != nil {
		t.Fatalf("PlanImport = %v", perr)
	}
	return imp
}

func planErr(t *testing.T, req ImportRequest, ms Movements) string {
	t.Helper()
	lib, _ := LoadLibrary()
	_, err := PlanImport(req, ms, nil, lib)
	if err == nil {
		t.Fatal("PlanImport succeeded, want an error")
	}
	return err.Error()
}

func TestPlanImportFreshUser(t *testing.T) {
	t.Parallel()
	d := draft([]DraftSlot{reps("Pull Up", 3, 5, 8), secs("Side Plank", 2, 30, 45)}, []DraftSlot{reps("pull  up", 3, 6, 10)})
	imp := plan(t, ImportRequest{Draft: d, Source: "src"}, Movements{}, nil)

	want := ImportPlan{
		Title: "Test Program", Weeks: 1, Sessions: 2, Slots: 3, UniqueNames: 2,
		Resolved:     ResolvedCounts{LibraryNew: 2},
		Unlinked:     []string{},
		Candidates:   []NameCandidates{},
		ResumeAt:     Labelled(1, 1, 1, ""),
		AliasesToAdd: 0,
	}
	if diff := cmp.Diff(want, imp.Plan); diff != "" {
		t.Errorf("plan (-want +got):\n%s", diff)
	}
	wantCreate := []Movement{
		{Name: "Pull Up", LibraryID: "pull-up", RepUnit: Reps, Laterality: Bilateral},
		{Name: "Side Plank", LibraryID: "side-plank", RepUnit: Seconds, Laterality: Unilateral},
	}
	if diff := cmp.Diff(wantCreate, imp.Create); diff != "" {
		t.Errorf("create (-want +got):\n%s", diff)
	}
	// The second day's "pull  up" is the same name and the same planned movement.
	if got := imp.Sessions[1].Slots[0]; got.Target != (MovementTarget{New: 0}) || got.DocumentName != "pull  up" {
		t.Errorf("day 2 slot = %+v", got)
	}
	if got := imp.Sessions[0].Slots[1].Target; got != (MovementTarget{New: 1}) {
		t.Errorf("side plank target = %+v", got)
	}
	if len(imp.Aliases) != 0 || imp.Replaces != "" || imp.ResumeOrdinal != 1 || imp.Source != "src" {
		t.Errorf("aliases %v, replaces %q, resume %d, source %q", imp.Aliases, imp.Replaces, imp.ResumeOrdinal, imp.Source)
	}
	wantEffects := []string{
		`Imports "Test Program": 1 week, 2 sessions, 3 slots`,
		"Creates 2 movements linked to the library: Pull Up → library pull-up, Side Plank → library side-plank",
		"Next session becomes Week 1 Day 1",
	}
	if diff := cmp.Diff(wantEffects, imp.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}
	if len(imp.Warnings) != 0 {
		t.Errorf("warnings = %q", imp.Warnings)
	}
}

// A draft without weeks is a rotation (design §5.3): the plan and the
// import say so, its sessions carry no week or day, and only an ordinal
// finds one.
func TestPlanImportRotation(t *testing.T) {
	t.Parallel()
	d := DraftProgram{Title: "Freestyle", Repeats: true, Sessions: []DraftSession{
		{Ordinal: 1, Day: 1, Title: "Push", Notes: "Slow lowering.", Slots: []DraftSlot{{Position: 1, Name: "Pull Up", Line: 3, Prescription: Prescription{Sets: 3, Min: 5, Max: 8, Unit: Reps}}}},
		{Ordinal: 2, Day: 3, Slots: []DraftSlot{{Position: 1, Name: "Side Plank", Line: 7, Prescription: Prescription{Sets: 2, Min: 30, Max: 45, Unit: Reps}}}},
	}}
	imp := plan(t, ImportRequest{Draft: d, Source: "src", ResumeAt: &SessionRef{Ordinal: 2}}, Movements{}, nil)

	want := ImportPlan{
		Title: "Freestyle", Repeats: true, Weeks: 0, Sessions: 2, Slots: 2, UniqueNames: 2,
		Resolved:               ResolvedCounts{LibraryNew: 2},
		Unlinked:               []string{},
		Candidates:             []NameCandidates{},
		ResumeAt:               Unlabelled(2, ""),
		SessionsMarkedComplete: 1,
	}
	if diff := cmp.Diff(want, imp.Plan); diff != "" {
		t.Errorf("plan (-want +got):\n%s", diff)
	}
	if !imp.Repeats {
		t.Error("the import does not repeat")
	}
	for _, s := range imp.Sessions {
		if s.Week != 0 || s.Day != 0 {
			t.Errorf("session %d is labelled Week %d Day %d", s.Ordinal, s.Week, s.Day)
		}
	}
	if imp.Sessions[0].Notes != "Slow lowering." || imp.Sessions[1].Notes != "" {
		t.Errorf("session notes = %q and %q, want the first's own and none", imp.Sessions[0].Notes, imp.Sessions[1].Notes)
	}
	if len(imp.Effects) == 0 || imp.Effects[0] != `Imports "Freestyle": a rotation of 2 sessions, 2 slots` {
		t.Errorf("effects = %q", imp.Effects)
	}
	wantWarnings := []string{"Side Plank is prescribed in reps (first at Session 2 slot 1), but its movement Side Plank counts seconds"}
	if diff := cmp.Diff(wantWarnings, imp.Warnings); diff != "" {
		t.Errorf("warnings (-want +got):\n%s", diff)
	}
	if next := imp.Position().Next; next == nil || *next != Unlabelled(2, "") {
		t.Errorf("next = %+v", next)
	}

	// A rotation's sessions go by ordinal: by week and day, the hint gives the
	// ordinal of the session with that day number, if there is one.
	for _, tt := range []struct {
		ref  SessionRef
		want string
	}{
		{SessionRef{Week: 1, Day: 1}, "invalid_input: resume_at: there is no Week 1 Day 1 in this document " +
			"Next: a rotation's sessions go by ordinal: pass {ordinal: 1}"},
		{SessionRef{Week: 2, Day: 3}, "invalid_input: resume_at: there is no Week 2 Day 3 in this document " +
			"Next: a rotation's sessions go by ordinal: pass {ordinal: 2}"},
		{SessionRef{Week: 1, Day: 2}, "invalid_input: resume_at: there is no Week 1 Day 2 in this document " +
			"Next: a rotation's sessions go by ordinal: pass {ordinal: N}, from 1 to 2"},
	} {
		got := planErr(t, ImportRequest{Draft: d, Source: "src", ResumeAt: &tt.ref}, Movements{})
		if got != tt.want {
			t.Errorf("resume_at %+v:\n got %s\nwant %s", tt.ref, got, tt.want)
		}
	}
}

func TestPlanImportResolvesAgainstTheUsersMovements(t *testing.T) {
	t.Parallel()
	ms := Movements{List: []Movement{
		{ID: "mov_a", Name: "Strict Pull Up", LibraryID: "pull-up", RepUnit: Reps, Laterality: Bilateral},
		{ID: "mov_b", Name: "Hip Thing", RepUnit: Reps, Laterality: Bilateral},
	}, Aliases: map[string]string{"strict pull up": "mov_a", "hip thing": "mov_b"}}
	d := draft([]DraftSlot{reps("Pull Up", 3, 5, 8), reps("Hip Thing", 3, 10, 12), reps("Deadlift", 3, 3, 5)})
	imp := plan(t, ImportRequest{Draft: d}, ms, nil)

	if diff := cmp.Diff(ResolvedCounts{Alias: 1, LibraryExisting: 1, LibraryNew: 1}, imp.Plan.Resolved); diff != "" {
		t.Errorf("resolved (-want +got):\n%s", diff)
	}
	targets := []MovementTarget{{ID: "mov_a", New: -1}, {ID: "mov_b", New: -1}, {New: 0}}
	for i, sl := range imp.Sessions[0].Slots {
		if sl.Target != targets[i] {
			t.Errorf("slot %d target = %+v, want %+v", i+1, sl.Target, targets[i])
		}
	}
	// "Pull Up" resolved to Strict Pull Up through the library, so it becomes an alias.
	wantAliases := []PlannedAlias{{Alias: "Pull Up", Target: MovementTarget{ID: "mov_a", New: -1}}}
	if diff := cmp.Diff(wantAliases, imp.Aliases); diff != "" {
		t.Errorf("aliases (-want +got):\n%s", diff)
	}
	if imp.Plan.AliasesToAdd != 1 || !strings.Contains(strings.Join(imp.Effects, "\n"), "Adds 1 alias: Pull Up → Strict Pull Up") {
		t.Errorf("aliases_to_add %d, effects %q", imp.Plan.AliasesToAdd, imp.Effects)
	}
}

func TestPlanImportUnresolvedNamesBecomeUnlinked(t *testing.T) {
	t.Parallel()
	d := draft([]DraftSlot{secs("Sled Hold", 3, 20, 30), reps("Banded Wobble", 2, 8, 8)}, []DraftSlot{secs("sled hold", 2, 30, 30)})
	imp := plan(t, ImportRequest{Draft: d}, Movements{}, nil)

	if diff := cmp.Diff([]string{"Sled Hold", "Banded Wobble"}, imp.Plan.Unlinked); diff != "" {
		t.Errorf("unlinked (-want +got):\n%s", diff)
	}
	wantCreate := []Movement{
		{Name: "Sled Hold", RepUnit: Seconds, Laterality: Bilateral},
		{Name: "Banded Wobble", RepUnit: Reps, Laterality: Bilateral},
	}
	if diff := cmp.Diff(wantCreate, imp.Create); diff != "" {
		t.Errorf("create (-want +got):\n%s", diff)
	}
	// Each unmatched name has its candidates, in the document's order, and here nothing is close.
	wantCandidates := []NameCandidates{
		{Name: "Sled Hold", Movements: []MovementName{}, Library: []LibraryCandidate{}},
		{Name: "Banded Wobble", Movements: []MovementName{}, Library: []LibraryCandidate{}},
	}
	if diff := cmp.Diff(wantCandidates, imp.Plan.Candidates); diff != "" {
		t.Errorf("candidates (-want +got):\n%s", diff)
	}
	wantWarning := "2 names match none of your movements and no library entry, so they will become unlinked movements (no demo, family or equipment): Sled Hold, Banded Wobble"
	if diff := cmp.Diff([]string{wantWarning}, imp.Warnings); diff != "" {
		t.Errorf("warnings (-want +got):\n%s", diff)
	}
	if !strings.Contains(strings.Join(imp.Effects, "\n"), "Creates 2 unlinked movements: Sled Hold (seconds), Banded Wobble") {
		t.Errorf("effects = %q", imp.Effects)
	}
}

func TestPlanImportResolutions(t *testing.T) {
	t.Parallel()
	ms := Movements{List: []Movement{
		{ID: NewID(KindMovement), Name: "Row", RepUnit: Reps, Laterality: Unilateral},
	}}
	rowID := ms.List[0].ID
	ms.Aliases = map[string]string{"row": rowID}
	d := draft([]DraftSlot{reps("One Arm Thing", 3, 8, 12), reps("Odd Hold", 3, 8, 8), reps("Mystery", 3, 5, 5), reps("Wobble", 2, 8, 8)})
	imp := plan(t, ImportRequest{Draft: d, Resolutions: []NameResolution{
		{Name: "one arm thing", Movement: MovementRef{ID: rowID}},
		{Name: "Odd Hold", Movement: MovementRef{Create: &MovementCreate{LibraryID: "side-plank", RepUnit: Seconds}}},
		{Name: "Mystery", Movement: MovementRef{Name: "Pull Up"}},
		{Name: "Wobble", Movement: MovementRef{Create: &MovementCreate{Laterality: Unilateral}}},
	}}, ms, nil)

	if diff := cmp.Diff(ResolvedCounts{Alias: 1, LibraryNew: 2, UnlinkedNew: 1}, imp.Plan.Resolved); diff != "" {
		t.Errorf("resolved (-want +got):\n%s", diff)
	}
	// Wobble becomes an unlinked movement on purpose: it is listed, but has no candidates and raises no warning (below).
	if diff := cmp.Diff([]string{"Wobble"}, imp.Plan.Unlinked); diff != "" {
		t.Errorf("unlinked (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]NameCandidates{}, imp.Plan.Candidates); diff != "" {
		t.Errorf("candidates (-want +got):\n%s", diff)
	}
	wantCreate := []Movement{
		{Name: "Side Plank", LibraryID: "side-plank", RepUnit: Seconds, Laterality: Unilateral},
		{Name: "Pull Up", LibraryID: "pull-up", RepUnit: Reps, Laterality: Bilateral},
		{Name: "Wobble", RepUnit: Reps, Laterality: Unilateral},
	}
	if diff := cmp.Diff(wantCreate, imp.Create); diff != "" {
		t.Errorf("create (-want +got):\n%s", diff)
	}
	wantAliases := []PlannedAlias{
		{Alias: "One Arm Thing", Target: MovementTarget{ID: rowID, New: -1}},
		{Alias: "Odd Hold", Target: MovementTarget{New: 0}},
		{Alias: "Mystery", Target: MovementTarget{New: 1}},
	}
	if diff := cmp.Diff(wantAliases, imp.Aliases); diff != "" {
		t.Errorf("aliases (-want +got):\n%s", diff)
	}
	// Odd Hold is prescribed in reps but its movement counts seconds.
	wantWarning := `Odd Hold is prescribed in reps (first at Week 1 Day 1 slot 2), but its movement Side Plank counts seconds`
	if diff := cmp.Diff([]string{wantWarning}, imp.Warnings); diff != "" {
		t.Errorf("warnings (-want +got):\n%s", diff)
	}
}

func TestPlanImportEffectsCountLargeLinkedCreations(t *testing.T) {
	t.Parallel()
	var slots []DraftSlot
	for _, n := range []string{"Pull Up", "BB Bent Over Row", "Flat BB Bench Press", "Standing BB Shoulder Press", "Cable Face Pulls",
		"EZ Bar Preacher Curl", "Single Leg Dumbbell RDL", "DB Split Squat (Opposite Hand)", "One-Arm DB Row", "Single Arm Press Around", "Side Plank"} {
		slots = append(slots, reps(n, 3, 8, 10))
	}
	imp := plan(t, ImportRequest{Draft: draft(slots)}, Movements{}, nil)
	n := len(imp.Create)
	if n <= 10 {
		t.Fatalf("created %d linked movements, want more than 10 for this case", n)
	}
	// More than ten linked creations are counted, not listed.
	want := fmt.Sprintf("Creates %d movements linked to the library", n)
	if !slices.Contains(imp.Effects, want) {
		t.Errorf("effects = %q, want %q", imp.Effects, want)
	}
}

func TestPlanImportSharesAPlannedMovement(t *testing.T) {
	t.Parallel()
	// The second name is the source_name of the first one's library entry.
	d := draft([]DraftSlot{
		reps("Cable D-Handle Gym Pin Style Bicep Curl (Cable In Front) - Option 2", 3, 10, 12),
		reps("Cable D-Handle Gym Pin Style icep Curl (Cable Infront) - Option 2", 3, 10, 12),
	})
	imp := plan(t, ImportRequest{Draft: d}, Movements{}, nil)
	if imp.Plan.UniqueNames != 2 || imp.Plan.Resolved.LibraryNew != 2 || len(imp.Create) != 1 || len(imp.Aliases) != 1 {
		t.Errorf("plan %+v, create %v, aliases %v: two names, one planned movement, one alias", imp.Plan, imp.Create, imp.Aliases)
	}

	d = draft([]DraftSlot{reps("Pull Up", 3, 5, 8), reps("Chin Thing", 3, 5, 8)})
	imp = plan(t, ImportRequest{Draft: d, Resolutions: []NameResolution{
		{Name: "Chin Thing", Movement: MovementRef{Create: &MovementCreate{LibraryID: "pull-up"}}},
	}}, Movements{}, nil)
	if len(imp.Create) != 1 || imp.Sessions[0].Slots[1].Target != (MovementTarget{New: 0}) || len(imp.Aliases) != 1 {
		t.Errorf("create %v, slot 2 %+v, aliases %v: both names share one planned Pull Up", imp.Create, imp.Sessions[0].Slots[1], imp.Aliases)
	}
}

func TestPlanImportResumeAndReplace(t *testing.T) {
	t.Parallel()
	d := draft([]DraftSlot{reps("Pull Up", 3, 5, 8)}, []DraftSlot{reps("Pull Up", 3, 5, 8)}, []DraftSlot{reps("Pull Up", 3, 5, 8)})
	active := &ActiveProgram{ID: "prg_old", Title: "Old", ResumeOrdinal: 2, Sessions: []SessionState{
		{SessionOut: Labelled(1, 1, 1, "")}, {SessionOut: Labelled(2, 1, 2, ""), Workouts: 1}, {SessionOut: Labelled(3, 1, 3, "")},
	}}
	imp := plan(t, ImportRequest{Draft: d, Title: "  New  ", ResumeAt: &SessionRef{Week: 1, Day: 3}}, Movements{}, active)

	if imp.ResumeOrdinal != 3 || imp.Plan.SessionsMarkedComplete != 2 || !cmp.Equal(imp.Plan.ResumeAt, Labelled(3, 1, 3, "")) {
		t.Errorf("resume %d, marked %d, at %+v", imp.ResumeOrdinal, imp.Plan.SessionsMarkedComplete, imp.Plan.ResumeAt)
	}
	if diff := cmp.Diff(&ReplacedProgram{ID: "prg_old", Title: "Old", CompletedSessions: 2}, imp.Plan.Replaces); diff != "" {
		t.Errorf("replaces (-want +got):\n%s", diff)
	}
	if imp.Replaces != "prg_old" || imp.Title != "New" || imp.Plan.Title != "New" {
		t.Errorf("replaces %q, title %q", imp.Replaces, imp.Title)
	}
	wantEffects := []string{
		`Imports "New": 1 week, 3 sessions, 3 slots`,
		"Creates 1 movement linked to the library: Pull Up → library pull-up",
		`Replaces the active program "Old" (2 sessions completed); its workouts stay in your history`,
		"Starts at Week 1 Day 3: marks the 2 sessions before it complete",
		"Next session becomes Week 1 Day 3",
	}
	if diff := cmp.Diff(wantEffects, imp.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}
}

func TestPlanImportTitle(t *testing.T) {
	t.Parallel()
	d := draft([]DraftSlot{reps("Pull Up", 3, 5, 8)})
	if got := plan(t, ImportRequest{Draft: d}, Movements{}, nil).Title; got != "Test Program" {
		t.Errorf("from the document: %q", got)
	}
	d.Title = ""
	if got := plan(t, ImportRequest{Draft: d}, Movements{}, nil).Title; got != "Untitled program" {
		t.Errorf("default: %q", got)
	}
}

func TestPlanImportParseWarningsComeFirst(t *testing.T) {
	t.Parallel()
	d := draft([]DraftSlot{reps("Mystery", 3, 5, 8)})
	imp := plan(t, ImportRequest{Draft: d, ParseWarnings: []string{"line 3: table ignored"}}, Movements{}, nil)
	if len(imp.Warnings) != 2 || imp.Warnings[0] != "line 3: table ignored" {
		t.Errorf("warnings = %q", imp.Warnings)
	}
}

func TestPlanImportErrors(t *testing.T) {
	t.Parallel()
	ms := Movements{List: []Movement{
		{ID: "mov_p", Name: "Paused Bench", LibraryID: "flat-bb-bench-press", RepUnit: Reps, Laterality: Bilateral},
		{ID: "mov_t", Name: "TnG Bench", LibraryID: "flat-bb-bench-press", RepUnit: Reps, Laterality: Bilateral},
		{ID: "mov_r", Name: "Row", RepUnit: Reps, Laterality: Bilateral},
	}, Aliases: map[string]string{"paused bench": "mov_p", "tng bench": "mov_t", "row": "mov_r"}}
	rowRef := MovementRef{ID: NewID(KindMovement)}
	ms.List[2].ID = rowRef.ID
	ms.Aliases["row"] = rowRef.ID
	otherID := NewID(KindMovement)
	ms.List = append(ms.List, Movement{ID: otherID, Name: "Other", RepUnit: Reps, Laterality: Bilateral})
	ms.Aliases["other"] = otherID
	longTitle := draft([]DraftSlot{reps("Row", 3, 5, 8)})
	longTitle.Title = strings.Repeat("x", 201)

	tests := []struct {
		name string
		req  ImportRequest
		want string
	}{
		{"ambiguous name", ImportRequest{Draft: draft([]DraftSlot{reps("Flat BB Bench Press", 3, 5, 8)})},
			`invalid_input: markdown: "Flat BB Bench Press" matches library entry flat-bb-bench-press, which 2 of your movements link to: Paused Bench (mov_p), TnG Bench (mov_t) Next: pass resolutions: [{name: "Flat BB Bench Press", movement: {id: …}}] with the one this name means`},
		{"units disagree", ImportRequest{Draft: draft([]DraftSlot{reps("Sled Thing", 3, 5, 8)}, []DraftSlot{secs("sled thing", 2, 30, 30)})},
			`invalid_input: markdown: "Sled Thing" is prescribed in reps and in seconds, so its movement's unit can't be inferred Next: pass resolutions: [{name: "Sled Thing", movement: {create: {rep_unit: …}}}], or a movement id`},
		{"resolution for a name not in the document", ImportRequest{Draft: draft([]DraftSlot{reps("Row", 3, 5, 8)}), Resolutions: []NameResolution{
			{Name: "Squat", Movement: MovementRef{ID: rowRef.ID}}}},
			`invalid_input: resolutions[0].name: "Squat" is not an exercise name in the document Next: name it as the document writes it; the import preview lists the names that would become unlinked movements`},
		{"two resolutions for one name", ImportRequest{Draft: draft([]DraftSlot{reps("Lift", 3, 5, 8)}), Resolutions: []NameResolution{
			{Name: "Lift", Movement: MovementRef{ID: rowRef.ID}}, {Name: "lift", Movement: MovementRef{ID: rowRef.ID}}}},
			`invalid_input: resolutions[1].name: "lift" is already resolved by resolutions[0] Next: give each name one resolution`},
		{"a bad movement ref", ImportRequest{Draft: draft([]DraftSlot{reps("Lift", 3, 5, 8)}), Resolutions: []NameResolution{
			{Name: "Lift", Movement: MovementRef{Create: &MovementCreate{LibraryID: "nope"}}}}},
			`invalid_input: resolutions[0].movement.create.library_id: there is no library entry "nope" Next: search_library finds entries and their ids`},
		{"a resolution name that matches nothing", ImportRequest{Draft: draft([]DraftSlot{reps("Lift", 3, 5, 8)}), Resolutions: []NameResolution{
			{Name: "Lift", Movement: MovementRef{Name: "Nothing Like It"}}}},
			`invalid_input: resolutions[0].movement.name: "Nothing Like It" matches none of your movements and no library entry Next: search_library may know it by another name; or use {create: …} or a movement id`},
		{"a resolution that contradicts an alias", ImportRequest{Draft: draft([]DraftSlot{reps("Row", 3, 5, 8)}), Resolutions: []NameResolution{
			{Name: "Row", Movement: MovementRef{ID: otherID}}}},
			`conflict: resolutions[0]: "Row" already means your movement Row (` + rowRef.ID + `) Next: pass {id: "` + rowRef.ID + `"} or omit the resolution`},
		{"resume_at not in the document", ImportRequest{Draft: draft([]DraftSlot{reps("Row", 3, 5, 8)}), ResumeAt: &SessionRef{Ordinal: 4}},
			`invalid_input: resume_at: there is no session 4 in this document (it has 1) Next: give a session the document has, from Week 1 Day 1 to Week 1 Day 1`},
		{"resume_at malformed", ImportRequest{Draft: draft([]DraftSlot{reps("Row", 3, 5, 8)}), ResumeAt: &SessionRef{}},
			`invalid_input: resume_at: give ordinal, or week and day`},
		{"title too long", ImportRequest{Draft: draft([]DraftSlot{reps("Row", 3, 5, 8)}), Title: strings.Repeat("x", 201)},
			`invalid_input: title: the title is 201 characters; the limit is 200 Next: shorten it to 200 characters or fewer`},
		{"document title too long", ImportRequest{Draft: longTitle},
			`invalid_input: markdown: the document's title is 201 characters; the limit is 200 Next: shorten it, or pass title`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := planErr(t, tt.req, ms); got != tt.want {
				t.Errorf("error\n got %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestPlanImportAResolutionMayRepeatAnAlias(t *testing.T) {
	t.Parallel()
	id := NewID(KindMovement)
	ms := Movements{List: []Movement{{ID: id, Name: "Row", RepUnit: Reps, Laterality: Bilateral}}, Aliases: map[string]string{"row": id}}
	imp := plan(t, ImportRequest{Draft: draft([]DraftSlot{reps("Row", 3, 5, 8)}), Resolutions: []NameResolution{
		{Name: "Row", Movement: MovementRef{ID: id}}}}, ms, nil)
	if imp.Plan.Resolved.Alias != 1 || len(imp.Aliases) != 0 {
		t.Errorf("resolved %+v, aliases %v", imp.Plan.Resolved, imp.Aliases)
	}
}

// skipProgram is six sessions resumed at ordinal 2: ordinal 1 before the
// resume point, 3 with a workout, 4 skipped.
func skipProgram() *ActiveProgram {
	a := &ActiveProgram{ID: "prg_x", Title: "X", ResumeOrdinal: 2, Sessions: program()}
	a.Sessions[2].Workouts = 1
	a.Sessions[3].Skipped = true
	return a
}

func TestPlanSkip(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		ref     SessionRef
		skipped bool
		reason  string
		want    SkipPlan
	}{
		{"skip the next session", SessionRef{Ordinal: 2}, true, "  travelling  ", SkipPlan{
			ProgramID: "prg_x", Ordinal: 2, Skip: true, Reason: "travelling",
			Record:   SkipRecord{Session: Labelled(2, 1, 2, ""), Status: StatusSkipped},
			Effects:  []string{"Skips Week 1 Day 2 (travelling)", "Next session becomes Week 3 Day 1"},
			Position: Position{Next: new(Labelled(5, 3, 1, "")), CompletedSessions: 4, TotalSessions: 6},
		}},
		{"skip a later session, no reason", SessionRef{Week: 3, Day: 2}, true, "", SkipPlan{
			ProgramID: "prg_x", Ordinal: 6, Skip: true,
			Record:   SkipRecord{Session: Labelled(6, 3, 2, ""), Status: StatusSkipped},
			Effects:  []string{"Skips Week 3 Day 2"},
			Position: Position{Next: new(Labelled(2, 1, 2, "")), CompletedSessions: 4, TotalSessions: 6},
		}},
		{"unskip", SessionRef{Ordinal: 4}, false, "", SkipPlan{
			ProgramID: "prg_x", Ordinal: 4, Skip: false,
			Record:   SkipRecord{Session: Labelled(4, 2, 2, ""), Status: StatusPending},
			Effects:  []string{"Unskips Week 2 Day 2"},
			Position: Position{Next: new(Labelled(2, 1, 2, "")), CompletedSessions: 2, TotalSessions: 6},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := PlanSkip(skipProgram(), tt.ref, tt.skipped, tt.reason, recapTime, "UTC")
			if err != nil {
				t.Fatalf("PlanSkip = %v", err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("PlanSkip (-want +got):\n%s", diff)
			}
		})
	}
}

// Unskipping a session before the next one makes it next again, and says so.
func TestPlanSkipUnskipBeforeTheNextSession(t *testing.T) {
	t.Parallel()
	a := &ActiveProgram{ID: "prg_y", ResumeOrdinal: 1, Sessions: program()}
	a.Sessions[0].Workouts = 1
	a.Sessions[1].Skipped = true
	got, err := PlanSkip(a, SessionRef{Ordinal: 2}, false, "", recapTime, "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([]string{"Unskips Week 1 Day 2", "Next session becomes Week 1 Day 2"}, got.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}
}

func TestPlanSkipCompletesTheProgram(t *testing.T) {
	t.Parallel()
	a := &ActiveProgram{ID: "prg_y", ResumeOrdinal: 2, Sessions: program()[:2]}
	got, err := PlanSkip(a, SessionRef{Ordinal: 2}, true, "", recapTime, "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Position.ProgramComplete || got.Effects[1] != "The program becomes complete" {
		t.Errorf("position %+v, effects %q", got.Position, got.Effects)
	}
}

func TestPlanSkipErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		active  *ActiveProgram
		ref     SessionRef
		skipped bool
		reason  string
		want    string
	}{
		{"no program", nil, SessionRef{Ordinal: 1}, true, "",
			"no_active_program: there is no active program to skip a session in Next: import a program first"},
		{"bad ref", skipProgram(), SessionRef{Ordinal: 1, Week: 1, Day: 1}, true, "",
			"invalid_input: session: give ordinal, or week and day, not both"},
		{"no such session", skipProgram(), SessionRef{Ordinal: 9}, true, "",
			"not_found: session: there is no session 9 in this program (it has 6) Next: get_program lists the sessions"},
		{"has a workout", skipProgram(), SessionRef{Ordinal: 3}, true, "",
			"conflict: session: Week 2 Day 1 has a workout, so it is already complete Next: if that workout was recorded against the wrong session, correct or delete it"},
		{"before the resume point", skipProgram(), SessionRef{Ordinal: 1}, true, "",
			"conflict: session: Week 1 Day 1 is before the resume point (Week 1 Day 2), so it already counts as complete Next: nothing needs skipping: the position has moved past it"},
		{"already skipped", skipProgram(), SessionRef{Ordinal: 4}, true, "",
			"conflict: session: Week 2 Day 2 is already skipped Next: pass skipped: false to unskip it"},
		{"unskip what isn't skipped", skipProgram(), SessionRef{Week: 1, Day: 2}, false, "",
			"not_found: session: Week 1 Day 2 is not skipped Next: only a skipped session can be unskipped; get_program shows each session's status"},
		{"reason too long", skipProgram(), SessionRef{Ordinal: 2}, true, strings.Repeat("x", 501),
			"invalid_input: reason: the reason is 501 characters; the limit is 500 Next: shorten it to 500 characters or fewer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := PlanSkip(tt.active, tt.ref, tt.skipped, tt.reason, recapTime, "UTC")
			if err == nil || err.Error() != tt.want {
				t.Errorf("error\n got %v\nwant %s", err, tt.want)
			}
		})
	}
}

// In a rotation a skip counts for the current pass (design §5.6): it is
// dated today in the profile's timezone, or as the rotation's latest event
// when that is later (decision 0070), refused for a session done or skipped
// this pass, and an unskip removes the current pass's skip only.
func TestPlanSkipRotation(t *testing.T) {
	t.Parallel()
	ev := func(ordinal int, id string, skip bool, hour int) RotationEvent {
		return RotationEvent{Ordinal: ordinal, Date: "2026-10-11", CreatedAt: fmt.Sprintf("2026-10-11T%02d:00:00Z", hour), ID: id, Skip: skip}
	}
	rotation := func(resume int, events ...RotationEvent) *ActiveProgram {
		return &ActiveProgram{ID: "prg_rot", ResumeOrdinal: resume, Repeats: true, Events: events,
			Sessions: []SessionState{{SessionOut: Unlabelled(1, "Push")}, {SessionOut: Unlabelled(2, "Pull")}, {SessionOut: Unlabelled(3, "Legs")}}}
	}
	push, legs := ev(1, "wo_1", false, 10), ev(3, "wo_3", false, 12)
	oldSkip, newSkip := ev(2, "rsk_old", true, 11), ev(2, "rsk_new", true, 13)
	finishing := ev(2, "rsk_end", true, 13)
	skipA, skipB := ev(2, "rsk_a", true, 11), ev(2, "rsk_b", true, 12)
	// A 13 October event, made before the timezone moved west: in Los Angeles
	// recapTime is still 12 October.
	ahead := func(e RotationEvent) RotationEvent {
		e.Date = "2026-10-13"
		return e
	}

	tests := []struct {
		name        string
		active      *ActiveProgram
		skipped     bool
		reason      string
		timezone    string
		wantEffects []string
		wantStatus  SessionStatus
		wantNext    int
		wantPass    int
		wantOn      string // the skip's date
		wantIDs     string // the skips an unskip removes, comma-separated
	}{
		{"Pull after Push, dated today in Auckland", rotation(1, push), true, "busy", "Pacific/Auckland",
			[]string{"Skips Session 2 (busy)", "Next session becomes Session 3"}, StatusSkipped, 3, 1, "2026-10-13", ""},
		{"Pull after Push and Legs finishes the pass, and still says skipped", rotation(1, push, legs), true, "", "UTC",
			[]string{"Skips Session 2", "Starts pass 2: next session becomes Session 1"}, StatusSkipped, 1, 2, "2026-10-12", ""},
		{"unskipping removes this pass's skip, not pass 1's", rotation(1, push, oldSkip, legs, newSkip), false, "", "UTC",
			[]string{"Unskips Session 2"}, StatusPending, 1, 2, "", "rsk_new"},
		{"unskipping the skip that just finished a pass returns to it", rotation(1, push, legs, finishing), false, "", "UTC",
			[]string{"Unskips Session 2", "Returns to pass 1: next session becomes Session 2"}, StatusPending, 2, 1, "", "rsk_end"},
		{"unskipping removes every skip of the session in this pass", rotation(1, push, skipA, skipB), false, "", "UTC",
			[]string{"Unskips Session 2", "Next session becomes Session 2"}, StatusPending, 2, 1, "", "rsk_a,rsk_b"},
		// Legs and the skip were made in the same second, Legs first: by their
		// time-ordered ids the skip finished the pass, though "rsk_" sorts before "wo_".
		{"a skip made just after a workout in the same second still finished the pass", rotation(1,
			RotationEvent{Ordinal: 1, Date: "2026-10-11", CreatedAt: "2026-10-11T10:00:00Z", ID: "wo_0001"},
			RotationEvent{Ordinal: 3, Date: "2026-10-11", CreatedAt: "2026-10-11T12:00:00Z", ID: "wo_0002"},
			RotationEvent{Ordinal: 2, Date: "2026-10-11", CreatedAt: "2026-10-11T12:00:00Z", ID: "rsk_0003", Skip: true}), false, "", "UTC",
			[]string{"Unskips Session 2", "Returns to pass 1: next session becomes Session 2"}, StatusPending, 2, 1, "", "rsk_0003"},
		{"after the timezone moves west, dated as the latest workout, so it counts for this pass", rotation(1,
			ahead(push), ahead(ev(2, "wo_2", false, 11)), ahead(legs), ahead(ev(1, "wo_4", false, 13))), true, "", "America/Los_Angeles",
			[]string{"Skips Session 2", "Next session becomes Session 3"}, StatusSkipped, 3, 2, "2026-10-13", ""},
		{"dated as the latest skip, when that is the latest event", rotation(1, ahead(ev(1, "rsk_1", true, 10))), true, "", "America/Los_Angeles",
			[]string{"Skips Session 2", "Next session becomes Session 3"}, StatusSkipped, 3, 1, "2026-10-13", ""},
		{"dated as the latest event by date, not the last made", rotation(1, ahead(push), legs), true, "", "America/Los_Angeles",
			[]string{"Skips Session 2", "Starts pass 2: next session becomes Session 1"}, StatusSkipped, 1, 2, "2026-10-13", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p, err := PlanSkip(tt.active, SessionRef{Ordinal: 2}, tt.skipped, tt.reason, recapTime, tt.timezone)
			if err != nil {
				t.Fatalf("PlanSkip = %v", err)
			}
			if diff := cmp.Diff(tt.wantEffects, p.Effects); diff != "" {
				t.Errorf("effects (-want +got):\n%s", diff)
			}
			if !p.Repeats || p.Record.Status != tt.wantStatus || p.SkippedOn != tt.wantOn || strings.Join(p.SkipIDs, ",") != tt.wantIDs {
				t.Errorf("plan = %+v", p)
			}
			if pos := p.Position; pos.Next == nil || pos.Next.Ordinal != tt.wantNext || pos.Pass == nil || *pos.Pass != tt.wantPass {
				t.Errorf("position = %+v, want next %d in pass %d", pos, tt.wantNext, tt.wantPass)
			}
		})
	}

	errs := []struct {
		name    string
		active  *ActiveProgram
		ordinal int
		skipped bool
		want    string
	}{
		{"a session done this pass", rotation(1, push), 1, true,
			"conflict: session: Session 1 is already done this pass Next: if that workout was recorded against the wrong session, correct or delete it"},
		{"a session skipped this pass", rotation(1, push, oldSkip), 2, true,
			"conflict: session: Session 2 is already skipped this pass Next: pass skipped: false to unskip it"},
		{"before the resume point in pass 1", rotation(3), 1, true,
			"conflict: session: Session 1 is before the resume point (Session 3), so it already counts as complete Next: nothing needs skipping: the position has moved past it"},
		{"unskipping a skip from an earlier pass once something happened since", rotation(1, push, oldSkip, legs, ev(1, "wo_4", false, 14)), 2, false,
			"not_found: session: Session 2 is not skipped this pass Next: a skip counts for the pass it falls in: only this pass's, or one that just finished the last pass, can be removed"},
	}
	for _, tt := range errs {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := PlanSkip(tt.active, SessionRef{Ordinal: tt.ordinal}, tt.skipped, "", recapTime, "UTC")
			if err == nil || err.Error() != tt.want {
				t.Errorf("PlanSkip = %v, want %s", err, tt.want)
			}
		})
	}
}
