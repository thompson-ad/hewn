package training

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestKey(t *testing.T) {
	t.Parallel()
	tests := []struct{ in, want string }{
		{"Pull Up", "pull up"},
		{"  Pull   Up\t", "pull up"},
		{"Copenhagen Plank Hold – Short Lever", "copenhagen plank hold - short lever"},
		{"A—B‐C−D", "a-b-c-d"},
		{"3×8", "3x8"},
		{"ÉCARTÉ Fly", "écarté fly"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := Key(tt.in); got != tt.want {
			t.Errorf("Key(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// movementSet is a user with: an unlinked "Paused Squat"; one movement
// linked to pull-up, with an extra alias; two movements both linked to
// flat-bb-bench-press.
func movementSet(t *testing.T) Movements {
	t.Helper()
	ms := Movements{List: []Movement{
		{ID: "mov_squat", Name: "Paused Squat", RepUnit: Reps, Laterality: Bilateral},
		{ID: "mov_pullup", Name: "Pull Up", LibraryID: "pull-up", RepUnit: Reps, Laterality: Bilateral},
		{ID: "mov_bench_paused", Name: "Paused Bench", LibraryID: "flat-bb-bench-press", RepUnit: Reps, Laterality: Bilateral},
		{ID: "mov_bench_tng", Name: "TnG Bench", LibraryID: "flat-bb-bench-press", RepUnit: Reps, Laterality: Bilateral},
	}, Aliases: map[string]string{
		"paused squat": "mov_squat",
		"pull up":      "mov_pullup",
		"chin up bar":  "mov_pullup",
		"paused bench": "mov_bench_paused",
		"tng bench":    "mov_bench_tng",
	}}
	return ms
}

func TestResolveName(t *testing.T) {
	t.Parallel()
	lib, err := LoadLibrary()
	if err != nil {
		t.Fatal(err)
	}
	ms := movementSet(t)
	sidePlank, _ := lib.ByID("side-plank")
	tests := []struct {
		name string
		ref  MovementRef
		want Resolution
	}{
		{"own name is an alias", MovementRef{Name: "paused  squat"},
			Resolution{Status: ResolvedAlias, Movement: ms.List[0]}},
		{"another alias", MovementRef{Name: "Chin Up Bar"},
			Resolution{Status: ResolvedAlias, Movement: ms.List[1]}},
		{"a hyphen is not a space", MovementRef{Name: "Pull-Up"},
			Resolution{Status: ResolvedUnresolved}},
		{"library entry with no linked movement plans one", MovementRef{Name: "side plank"},
			Resolution{Status: ResolvedLibraryNew, Movement: Movement{Name: "Side Plank", LibraryID: "side-plank", RepUnit: sidePlank.RepUnit, Laterality: sidePlank.Laterality}}},
		{"nothing matches", MovementRef{Name: "Zercher Carry Of Doom"},
			Resolution{Status: ResolvedUnresolved}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := Resolve(tt.ref, ms, lib, CreateDefaults{})
			if err != nil {
				t.Fatalf("Resolve = %v", err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("Resolve (-want +got):\n%s", diff)
			}
		})
	}
}

func TestResolveLibraryExisting(t *testing.T) {
	t.Parallel()
	lib, _ := LoadLibrary()
	// A user whose pull-up movement is named differently, so only the library matches.
	ms := Movements{List: []Movement{{ID: "mov_p", Name: "Strict Pull", LibraryID: "pull-up", RepUnit: Reps, Laterality: Bilateral}},
		Aliases: map[string]string{"strict pull": "mov_p"}}
	got, err := Resolve(MovementRef{Name: "Pull Up"}, ms, lib, CreateDefaults{})
	if err != nil {
		t.Fatal(err)
	}
	want := Resolution{Status: ResolvedLibraryExisting, Movement: ms.List[0]}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Resolve (-want +got):\n%s", diff)
	}
}

func TestResolveAmbiguous(t *testing.T) {
	t.Parallel()
	lib, _ := LoadLibrary()
	ms := movementSet(t)
	got, err := Resolve(MovementRef{Name: "Flat BB Bench Press"}, ms, lib, CreateDefaults{})
	if got.Status != ResolvedAmbiguous || len(got.Candidates) != 2 {
		t.Errorf("resolution = %+v, want ambiguous with two candidates", got)
	}
	want := `invalid_input: name: "Flat BB Bench Press" matches library entry flat-bb-bench-press, which 2 of your movements link to: ` +
		`Paused Bench (mov_bench_paused), TnG Bench (mov_bench_tng) Next: pass {id: …} with the one this name means`
	if err == nil || err.Error() != want {
		t.Errorf("error = %v\nwant %s", err, want)
	}
}

func TestResolveID(t *testing.T) {
	t.Parallel()
	lib, _ := LoadLibrary()
	id := NewID(KindMovement)
	ms := Movements{List: []Movement{{ID: id, Name: "Row", RepUnit: Reps, Laterality: Unilateral}}, Aliases: map[string]string{"row": id}}
	got, err := Resolve(MovementRef{ID: id}, ms, lib, CreateDefaults{})
	if err != nil || got.Status != ResolvedID || got.Movement.ID != id {
		t.Errorf("Resolve({id}) = %+v, %v", got, err)
	}
	const oneOfHint = " Next: {id} for one of your movements, {name} as the user says it, or {create: {…}} for a new one"
	tests := []struct {
		name string
		ref  MovementRef
		want string
	}{
		{"another user's or unknown", MovementRef{ID: NewID(KindMovement)}, "not_found: id: you have no movement with that id Next: list_movements shows your movements and their ids"},
		{"wrong kind", MovementRef{ID: NewID(KindWorkout)}, "invalid_input: id: expected a movement id (mov_…), got wo_… Next: list_movements shows your movements and their ids"},
		{"none of the three", MovementRef{}, "invalid_input: give exactly one of id, name or create" + oneOfHint},
		{"two of the three", MovementRef{ID: id, Name: "Row"}, "invalid_input: give exactly one of id, name or create" + oneOfHint},
		{"blank name", MovementRef{Name: "  "}, "invalid_input: name: the name is empty Next: give the movement's name as the user says it, or its {id}"},
	}
	for _, tt := range tests {
		if _, err := Resolve(tt.ref, ms, lib, CreateDefaults{}); err == nil || err.Error() != tt.want {
			t.Errorf("%s: error = %v\nwant %s", tt.name, err, tt.want)
		}
	}
}

func TestResolveCreate(t *testing.T) {
	t.Parallel()
	lib, _ := LoadLibrary()
	ms := movementSet(t)
	sidePlank, _ := lib.ByID("side-plank")
	defaults := CreateDefaults{Name: "Banded Thing", RepUnit: Seconds, Laterality: Bilateral}
	tests := []struct {
		name     string
		create   MovementCreate
		defaults CreateDefaults
		want     Resolution
	}{
		{"linked: name and metadata from the entry", MovementCreate{LibraryID: "side-plank"}, defaults,
			Resolution{Status: ResolvedLibraryNew, Movement: Movement{Name: "Side Plank", LibraryID: "side-plank", RepUnit: sidePlank.RepUnit, Laterality: sidePlank.Laterality}}},
		{"linked with its own name", MovementCreate{LibraryID: "side-plank", Name: "Long Side Plank", RepUnit: Seconds}, defaults,
			Resolution{Status: ResolvedLibraryNew, Movement: Movement{Name: "Long Side Plank", LibraryID: "side-plank", RepUnit: Seconds, Laterality: sidePlank.Laterality}}},
		{"linked when the user already has exactly one", MovementCreate{LibraryID: "pull-up"}, defaults,
			Resolution{Status: ResolvedLibraryExisting, Movement: ms.List[1]}},
		{"unlinked from the caller's defaults", MovementCreate{}, defaults,
			Resolution{Status: ResolvedUnlinkedNew, Movement: Movement{Name: "Banded Thing", RepUnit: Seconds, Laterality: Bilateral}}},
		{"unlinked with laterality given", MovementCreate{Laterality: Unilateral}, defaults,
			Resolution{Status: ResolvedUnlinkedNew, Movement: Movement{Name: "Banded Thing", RepUnit: Seconds, Laterality: Unilateral}}},
		{"unlinked, all given", MovementCreate{Name: "Sled Push", RepUnit: Reps, Laterality: Alternating}, CreateDefaults{},
			Resolution{Status: ResolvedUnlinkedNew, Movement: Movement{Name: "Sled Push", RepUnit: Reps, Laterality: Alternating}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := Resolve(MovementRef{Create: &tt.create}, ms, lib, tt.defaults)
			if err != nil {
				t.Fatalf("Resolve = %v", err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("Resolve (-want +got):\n%s", diff)
			}
		})
	}
}

func TestResolveCreateErrors(t *testing.T) {
	t.Parallel()
	lib, _ := LoadLibrary()
	ms := movementSet(t)
	tests := []struct {
		name     string
		create   MovementCreate
		defaults CreateDefaults
		want     string
	}{
		{"unknown library entry", MovementCreate{LibraryID: "nope"}, CreateDefaults{},
			`invalid_input: create.library_id: there is no library entry "nope" Next: search_library finds entries and their ids`},
		{"rep unit contradicts the entry", MovementCreate{LibraryID: "pull-up", RepUnit: Seconds}, CreateDefaults{},
			`invalid_input: create.rep_unit: library entry pull-up counts reps, not seconds Next: omit rep_unit to take it from the entry`},
		{"laterality contradicts the entry", MovementCreate{LibraryID: "side-plank", Laterality: Alternating}, CreateDefaults{},
			`invalid_input: create.laterality: library entry side-plank is unilateral, not alternating Next: omit laterality to take it from the entry`},
		{"several already linked", MovementCreate{LibraryID: "flat-bb-bench-press"}, CreateDefaults{},
			`invalid_input: create.library_id: 2 of your movements already link to flat-bb-bench-press: Paused Bench (mov_bench_paused), TnG Bench (mov_bench_tng) Next: pass {id: …} with the one you mean`},
		{"no name", MovementCreate{RepUnit: Reps, Laterality: Bilateral}, CreateDefaults{},
			`invalid_input: create.name: a name is required when there is no library_id`},
		{"no rep unit", MovementCreate{Name: "X", Laterality: Bilateral}, CreateDefaults{},
			`invalid_input: create.rep_unit: rep_unit (reps or seconds) is required when there is no library_id`},
		{"no laterality", MovementCreate{Name: "X", RepUnit: Reps}, CreateDefaults{},
			`invalid_input: create.laterality: laterality (bilateral, unilateral or alternating) is required when there is no library_id`},
		{"bad rep unit", MovementCreate{Name: "X", RepUnit: "metres", Laterality: Bilateral}, CreateDefaults{},
			`invalid_input: create.rep_unit: "metres" is not reps or seconds`},
		{"bad laterality", MovementCreate{Name: "X", RepUnit: Reps, Laterality: "sideways"}, CreateDefaults{},
			`invalid_input: create.laterality: "sideways" is not bilateral, unilateral or alternating`},
		{"name too long", MovementCreate{Name: strings.Repeat("é", MaxName+1), RepUnit: Reps, Laterality: Bilateral}, CreateDefaults{},
			`invalid_input: create.name: the name is 201 characters; the limit is 200 Next: shorten it to 200 characters or fewer`},
		{"linked name too long", MovementCreate{LibraryID: "side-plank", Name: strings.Repeat("x", MaxName+1)}, CreateDefaults{},
			`invalid_input: create.name: the name is 201 characters; the limit is 200 Next: shorten it to 200 characters or fewer`},
		{"name already taken", MovementCreate{Name: "paused squat", RepUnit: Reps, Laterality: Bilateral}, CreateDefaults{},
			`conflict: create.name: "paused squat" already names your movement Paused Squat (mov_squat) Next: pass {id: "mov_squat"} to use it, or choose another name`},
		{"linked name already taken", MovementCreate{LibraryID: "side-plank", Name: "TnG Bench"}, CreateDefaults{},
			`conflict: create.name: "TnG Bench" already names your movement TnG Bench (mov_bench_tng) Next: pass {id: "mov_bench_tng"} to use it, or choose another name`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := Resolve(MovementRef{Create: &tt.create}, ms, lib, tt.defaults)
			if err == nil || err.Error() != tt.want {
				t.Errorf("error = %v\nwant %s", err, tt.want)
			}
		})
	}
}

func TestErrorUnder(t *testing.T) {
	t.Parallel()
	if got := Invalid("id", "bad").Under("resolutions[2].movement").Field; got != "resolutions[2].movement.id" {
		t.Errorf("Under = %q", got)
	}
	if got := Invalid("", "bad").Under("movement").Field; got != "movement" {
		t.Errorf("Under on an empty field = %q", got)
	}
	if !strings.Contains(Invalid("a", "b").Under("x").Error(), "x.a: b") {
		t.Error("Under did not reach the rendering")
	}
}

func TestClosest(t *testing.T) {
	t.Parallel()
	lib, _ := LoadLibrary()
	ms := Movements{
		List: []Movement{
			{ID: "mov_press", Name: "Flat DB Press", LibraryID: "flat-db-press", RepUnit: Reps, Laterality: Bilateral},
			{ID: "mov_bridge", Name: "Glute Bridge", RepUnit: Reps, Laterality: Bilateral},
		},
		Aliases: map[string]string{"flat db press": "mov_press", "glute bridge": "mov_bridge", "floor bridge": "mov_bridge"},
	}
	names := func(mine []Movement, entries []LibraryMovement) []string {
		var out []string
		for _, m := range mine {
			out = append(out, "your "+m.Name)
		}
		for _, e := range entries {
			out = append(out, e.Name)
		}
		return out
	}
	tests := []struct {
		name string
		want []string
	}{
		// the user's own first; a library entry they already link to is theirs, not listed again
		{"Dumbbell Bench Press", []string{"your Flat DB Press", "Decline DB Press", "Decline BB Bench Press", "Flat BB Bench Press"}},
		// an alias counts as the movement's name
		{"floor bridges", []string{"your Glute Bridge"}},
		// the most words shared, then the fewest words, then by name
		{"Leg Press", []string{"Leg Press Calf Raise", "Pin Loaded Leg Press", "Plate Loaded Leg Press"}},
		{"squats", []string{"Goblet Squat", "Hack Squat", "Barbell Back Squat"}},
		// an everyday word for cardio suggests the entry it means, though none of its words are the entry's (decision 0071)
		{"Cross Trainer", []string{"Elliptical"}},
		{"Skipping", []string{"Jump Rope"}},
		{"erg", []string{"Rowing Machine", "Ski Erg"}},
		// a reading is measured by its own length, so the one word RDL is enough (decision 0071)
		{"Romanian Deadlift", []string{"Barbell RDL", "Dumbbell RDL", "Cable Bar RDL"}},
		// more than half the words must be shared: Leg Press is not your Flat DB Press
		{"Mystery Lift", nil},
		{"the pink one", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.want, names(Closest(tt.name, ms, lib))); diff != "" {
				t.Errorf("Closest(%q) (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}

func TestClosestCandidates(t *testing.T) {
	t.Parallel()
	lib, _ := LoadLibrary()
	ms := Movements{
		List:    []Movement{{ID: "mov_press", Name: "Flat DB Press", LibraryID: "flat-db-press", RepUnit: Reps, Laterality: Bilateral}},
		Aliases: map[string]string{"flat db press": "mov_press"},
	}
	bench := []Equipment{"barbell", "bench", "rack"}
	tests := []struct {
		name string
		want NameCandidates
	}{
		// what Closest finds, the user's with ids, the library's with what tells them apart
		{"Dumbbell Bench Press", NameCandidates{Name: "Dumbbell Bench Press",
			Movements: []MovementName{{ID: "mov_press", Name: "Flat DB Press"}},
			Library: []LibraryCandidate{
				{ID: "decline-db-press", Name: "Decline DB Press", Equipment: []Equipment{"bench", "dumbbell"}, Laterality: Bilateral},
				{ID: "decline-bb-bench-press", Name: "Decline BB Bench Press", Equipment: bench, Laterality: Bilateral},
				{ID: "flat-bb-bench-press", Name: "Flat BB Bench Press", Equipment: bench, Laterality: Bilateral},
			}}},
		// a unilateral entry says so
		{"db rows", NameCandidates{Name: "db rows", Movements: []MovementName{}, Library: []LibraryCandidate{
			{ID: "3-point-db-row", Name: "3-Point DB Row", Equipment: []Equipment{"dumbbell"}, Laterality: Unilateral},
			{ID: "bent-over-db-row", Name: "Bent Over DB Row", Equipment: []Equipment{"dumbbell"}, Laterality: Bilateral},
			{ID: "incline-lying-db-row", Name: "Incline Lying DB Row", Equipment: []Equipment{"bench", "dumbbell"}, Laterality: Bilateral},
		}}},
		// nothing close: empty lists, never null
		{"Mystery Lift", NameCandidates{Name: "Mystery Lift", Movements: []MovementName{}, Library: []LibraryCandidate{}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.want, closestCandidates(tt.name, ms, lib)); diff != "" {
				t.Errorf("closestCandidates(%q) (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}
