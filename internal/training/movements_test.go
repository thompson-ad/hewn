package training

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestMatchesQuery(t *testing.T) {
	t.Parallel()
	tests := []struct {
		query string
		names []string
		want  bool
	}{
		{"", []string{"Pull Up"}, true},
		{"pull", []string{"Pull Up"}, true},
		{"pull up", []string{"Pull Up"}, true},
		{"UP pull", []string{"Pull Up"}, true},
		{"split squat", []string{"RFE DB Split Squat"}, true},
		{"db split", []string{"RFE DB Split Squat"}, true},
		{"chin", []string{"Smith Machine Press"}, false}, // words, not substrings
		{"arm", []string{"Machine Lat Pulldown Single-Arm"}, true},
		{"pull-ups", []string{"Pull Up", "Pull-ups (bodyweight)"}, true},
		{"pull bodyweight", []string{"Pull Up", "Pull-ups (bodyweight)"}, true},
		{"pull squat", []string{"Pull Up", "Squat"}, false}, // every word in one name
		{"bench", []string{}, false},
	}
	for _, tt := range tests {
		if got := MatchesQuery(tt.query, tt.names...); got != tt.want {
			t.Errorf("MatchesQuery(%q, %q) = %v, want %v", tt.query, tt.names, got, tt.want)
		}
	}
}

func TestLimit(t *testing.T) {
	t.Parallel()
	tests := []struct {
		n, want int
		err     string
	}{
		{0, 10, ""},
		{1, 1, ""},
		{100, 100, ""},
		{101, 0, "invalid_input: limit: must be from 1 to 100, not 101"},
		{-3, 0, "invalid_input: limit: must be from 1 to 100, not -3"},
	}
	for _, tt := range tests {
		got, err := Limit("limit", tt.n, 10, 100)
		if tt.err != "" {
			if err == nil || err.Error() != tt.err {
				t.Errorf("Limit(%d) = %d, %v; want %s", tt.n, got, err, tt.err)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("Limit(%d) = %d, %v; want %d", tt.n, got, err, tt.want)
		}
	}
}

func TestLibrarySearch(t *testing.T) {
	t.Parallel()
	lib, _ := LoadLibrary()
	ids := func(ms []LibraryMovement) []string {
		var out []string
		for _, m := range ms {
			out = append(out, m.ID)
		}
		return out
	}
	tests := []struct {
		name  string
		f     LibraryFilter
		check func(LibraryMovement) bool
		want  []string // when the whole result is known
	}{
		{name: "family", f: LibraryFilter{Family: "pull_up"}, want: []string{"chin-up", "d-handle-pull-up", "pull-up"}},
		{name: "an exact name comes first", f: LibraryFilter{Query: "pull up"}, check: func(m LibraryMovement) bool { return MatchesQuery("pull up", m.Name, m.SourceName) }},
		{name: "uses kettlebell", f: LibraryFilter{UsesEquipment: "kettlebell"},
			want: []string{"kettlebell-swing", "kettlebell-swing-alt-arm", "kettlebell-swing-partner-spiked", "kettlebell-swing-single-arm"}},
		{name: "pattern", f: LibraryFilter{MovementPattern: "vertical_pull"}, check: func(m LibraryMovement) bool { return m.MovementPattern == "vertical_pull" }},
		{name: "a home gym", f: LibraryFilter{AvailableEquipment: []Equipment{"dumbbell"}, MovementPattern: "split_squat"},
			check: func(m LibraryMovement) bool {
				return UsableWith(m, []Equipment{"dumbbell"}) && m.MovementPattern == "split_squat"
			}},
		{name: "nothing", f: LibraryFilter{Query: "zercher carry of doom"}, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := lib.Search(tt.f)
			if err != nil {
				t.Fatal(err)
			}
			if tt.check == nil {
				if diff := cmp.Diff(tt.want, ids(got)); diff != "" {
					t.Errorf("Search (-want +got):\n%s", diff)
				}
				return
			}
			if len(got) == 0 {
				t.Fatal("Search found nothing")
			}
			for _, m := range got {
				if !tt.check(m) {
					t.Errorf("Search returned %s", m.ID)
				}
			}
		})
	}
	got, _ := lib.Search(LibraryFilter{Query: "pull up"})
	if got[0].ID != "pull-up" {
		t.Errorf("pull up: first result %s, want the exact name first", got[0].ID)
	}
	all, _ := lib.Search(LibraryFilter{})
	if len(all) != lib.Len() {
		t.Errorf("no filter: %d entries, want all %d", len(all), lib.Len())
	}
	for _, f := range []struct {
		f    LibraryFilter
		want string
	}{
		{LibraryFilter{Family: "chest"}, `invalid_input: family: "chest" is not a library family: use one of `},
		{LibraryFilter{MovementPattern: "pushing"}, `invalid_input: movement_pattern: "pushing" is not a library movement pattern: use one of `},
	} {
		if _, err := lib.Search(f.f); err == nil || !strings.HasPrefix(err.Error(), f.want) {
			t.Errorf("Search(%+v) = %v, want %s…", f.f, err, f.want)
		}
	}
}

func TestPlanProgression(t *testing.T) {
	t.Parallel()
	lib, _ := LoadLibrary()
	bench, db, odd := NewID(KindMovement), NewID(KindMovement), NewID(KindMovement)
	ms := Movements{List: []Movement{
		{ID: bench, Name: "Flat BB Bench Press", LibraryID: "flat-bb-bench-press", RepUnit: Reps, Laterality: Bilateral},
		{ID: db, Name: "Flat DB Press", LibraryID: "flat-db-press", RepUnit: Reps, Laterality: Bilateral},
		{ID: odd, Name: "Bench With Chains", RepUnit: Reps, Laterality: Bilateral},
	}, Aliases: map[string]string{"flat bb bench press": bench, "bench": bench, "flat db press": db, "bench with chains": odd}}

	tests := []struct {
		name string
		q    ProgressionQuery
		want Progression
	}{
		{"by id", ProgressionQuery{MovementID: bench}, Progression{Scope: ScopeMovement, Family: new("chest_press_flat"), Movements: ms.List[:1], Limit: 10}},
		{"by alias", ProgressionQuery{Name: "  BENCH ", Limit: 3}, Progression{Scope: ScopeMovement, Family: new("chest_press_flat"), Movements: ms.List[:1], Limit: 3}},
		{"an unlinked movement has no family", ProgressionQuery{MovementID: odd, Since: "2026-10-01"},
			Progression{Scope: ScopeMovement, Movements: ms.List[2:], Limit: 10, Since: "2026-10-01"}},
		{"a family is its linked movements", ProgressionQuery{Family: "chest_press_flat"}, Progression{Scope: ScopeFamily, Family: new("chest_press_flat"), Movements: ms.List[:2], Limit: 10}},
		{"a family the user has nothing in", ProgressionQuery{Family: "pull_up"}, Progression{Scope: ScopeFamily, Family: new("pull_up"), Movements: []Movement{}, Limit: 10}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := PlanProgression(tt.q, ms, lib)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("PlanProgression (-want +got):\n%s", diff)
			}
		})
	}

	errs := []struct {
		name string
		q    ProgressionQuery
		want string
	}{
		{"none", ProgressionQuery{}, "invalid_input: give exactly one of movement_id, name or family"},
		{"two", ProgressionQuery{Name: "bench", Family: "chest_press_flat"}, "invalid_input: give exactly one of movement_id, name or family"},
		{"wrong kind", ProgressionQuery{MovementID: NewID(KindWorkout)}, "invalid_input: movement_id: expected a movement id (mov_…), got wo_…"},
		{"not the user's", ProgressionQuery{MovementID: NewID(KindMovement)}, "not_found: movement_id: you have no movement with that id Next: list_movements shows your movements and their ids"},
		{"unknown name", ProgressionQuery{Name: "Flat DB Bench"}, `not_found: name: "Flat DB Bench" is not a name of any of your movements Next: list_movements shows your movements and their aliases`},
		{"unknown family", ProgressionQuery{Family: "bench"}, `invalid_input: family: "bench" is not a library family Next: search_library shows each entry's family`},
		{"limit", ProgressionQuery{Family: "pull_up", Limit: 101}, "invalid_input: limit: must be from 1 to 100, not 101"},
		{"since", ProgressionQuery{Family: "pull_up", Since: "2026-13-01"}, `invalid_input: since: "2026-13-01" is not a date in the form YYYY-MM-DD`},
	}
	for _, tt := range errs {
		if _, err := PlanProgression(tt.q, ms, lib); err == nil || err.Error() != tt.want {
			t.Errorf("%s: PlanProgression = %v, want %s", tt.name, err, tt.want)
		}
	}
}

func TestListMovements(t *testing.T) {
	t.Parallel()
	rows := []MovementSummary{
		{ID: "mov_2", Name: "pull up", Aliases: []string{"Pull Up", "Pull-ups (bodyweight)"}, PerformanceCount: 2, LastPerformedOn: "2026-10-03"},
		{ID: "mov_1", Name: "Deadlift", Aliases: []string{"Deadlift"}},
		{ID: "mov_3", Name: "Bench", Aliases: []string{"Bench", "flat bench"}},
	}
	names := func(rs []MovementSummary) []string {
		out := []string{}
		for _, r := range rs {
			out = append(out, r.Name+" "+strings.Join(r.Aliases, "|"))
		}
		return out
	}
	// Sorted by name, case aside; a movement's own name is not one of its aliases.
	if diff := cmp.Diff([]string{"Bench flat bench", "Deadlift ", "pull up Pull-ups (bodyweight)"}, names(ListMovements(rows, ""))); diff != "" {
		t.Errorf("all (-want +got):\n%s", diff)
	}
	// A query matches a name or an alias.
	if diff := cmp.Diff([]string{"pull up Pull-ups (bodyweight)"}, names(ListMovements(rows, "bodyweight"))); diff != "" {
		t.Errorf("by alias (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"Bench flat bench"}, names(ListMovements(rows, "flat"))); diff != "" {
		t.Errorf("by alias (-want +got):\n%s", diff)
	}
	if got := ListMovements(rows, "squat"); got == nil || len(got) != 0 {
		t.Errorf("no match = %#v, want empty", got)
	}
	if rows[0].Aliases[0] != "Pull Up" {
		t.Error("ListMovements changed its input")
	}
}

func TestPlanLink(t *testing.T) {
	t.Parallel()
	lib, _ := LoadLibrary()
	hold := Movement{ID: NewID(KindMovement), Name: "Zercher Hold", RepUnit: Seconds, Laterality: Bilateral}
	pullUp := Movement{ID: NewID(KindMovement), Name: "Pull Up", LibraryID: "pull-up", RepUnit: Reps, Laterality: Bilateral}
	rows := func(holdPerformances int, h Movement) []MovementSummary {
		return []MovementSummary{
			{Movement: pullUp, PerformanceCount: 4},
			{Movement: h, Aliases: []string{"Zercher Hold", "ZH"}, PerformanceCount: holdPerformances},
		}
	}
	linkedTo := func(m Movement, id string, rep MeasureUnit, lat Laterality) Movement {
		m.LibraryID, m.RepUnit, m.Laterality = id, rep, lat
		return m
	}
	tests := []struct {
		name     string
		rows     []MovementSummary
		library  *string
		want     Movement
		effects  []string
		warnings []string
	}{
		{"link with no history adopts the entry", rows(0, hold), new("side-plank"), linkedTo(hold, "side-plank", Seconds, Unilateral),
			[]string{"Links Zercher Hold to library side-plank", "Takes laterality unilateral from side-plank (was bilateral)"}, nil},
		{"adopting a rep unit, sharing an entry", rows(0, hold), new("pull-up"), linkedTo(hold, "pull-up", Reps, Bilateral),
			[]string{"Links Zercher Hold to library pull-up", "Takes rep unit reps from pull-up (was seconds)"},
			[]string{"Pull Up (" + pullUp.ID + ") also links to pull-up: two movements now share the entry, so names matching it will be ambiguous"}},
		{"link with history keeps its own", rows(3, hold), new("side-plank"), linkedTo(hold, "side-plank", Seconds, Bilateral),
			[]string{"Links Zercher Hold to library side-plank"},
			[]string{"Zercher Hold has history, so it stays bilateral and counting seconds; side-plank is unilateral and counts seconds"}},
		{"relink", rows(3, linkedTo(hold, "side-plank", Seconds, Unilateral)), new("plank"), linkedTo(hold, "plank", Seconds, Unilateral),
			[]string{"Relinks Zercher Hold from library side-plank to plank"},
			[]string{"Zercher Hold has history, so it stays unilateral and counting seconds; plank is bilateral and counts seconds"}},
		{"the same entry again", rows(0, linkedTo(hold, "side-plank", Seconds, Unilateral)), new("side-plank"), linkedTo(hold, "side-plank", Seconds, Unilateral),
			[]string{"Keeps Zercher Hold linked to library side-plank"}, nil},
		{"unlink", rows(3, linkedTo(hold, "side-plank", Seconds, Unilateral)), nil, linkedTo(hold, "", Seconds, Unilateral),
			[]string{"Unlinks Zercher Hold from library side-plank"}, nil},
		{"unlink an unlinked movement", rows(0, hold), nil, hold, []string{"Leaves Zercher Hold unlinked"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := PlanLink(hold.ID, tt.library, tt.rows, lib)
			if err != nil {
				t.Fatal(err)
			}
			want := LinkPlan{Movement: tt.want, Record: LinkedMovement{MovementBrief: tt.want.Brief(lib), Aliases: []string{"ZH"}},
				Effects: tt.effects, Warnings: tt.warnings}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("PlanLink (-want +got):\n%s", diff)
			}
		})
	}

	errs := []struct {
		name    string
		id      string
		library *string
		want    string
	}{
		{"unknown entry", hold.ID, new("no-such-entry"), `invalid_input: library_id: there is no library entry "no-such-entry" Next: search_library finds entries and their ids`},
		{"empty entry", hold.ID, new(""), "invalid_input: library_id: give a library entry id, or null to unlink"},
		{"wrong kind", NewID(KindWorkout), nil, "invalid_input: movement_id: expected a movement id (mov_…), got wo_…"},
		{"not the user's", NewID(KindMovement), nil, "not_found: movement_id: you have no movement with that id Next: list_movements shows your movements and their ids"},
	}
	for _, tt := range errs {
		if _, err := PlanLink(tt.id, tt.library, rows(0, hold), lib); err == nil || err.Error() != tt.want {
			t.Errorf("%s: PlanLink = %v, want %s", tt.name, err, tt.want)
		}
	}
}
