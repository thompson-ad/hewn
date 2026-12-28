package training

import (
	"fmt"
	"slices"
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
		// A novice's words (decision 0063): plurals, words the library spells another way, and split words
		{"squats", []string{"Barbell Back Squat"}, true},
		{"pull ups", []string{"Pull Up"}, true},
		{"crunches", []string{"Ab Crunch"}, true},
		{"presses", []string{"Flat DB Press"}, true},
		{"press", []string{"Flat DB Presses"}, true},
		{"dumbbell curl", []string{"DB Standing Bicep Curl"}, true},
		{"db rdl", []string{"Dumbbell RDL"}, true},
		{"barbell row", []string{"BB Bent Over Row"}, true},
		{"lateral raises", []string{"Standing DB Lat Raise"}, true},
		{"kb swing", []string{"Kettlebell Swing"}, true},
		{"flyes", []string{"Flat DB Fly"}, true},
		{"lat pull down", []string{"Lat Pulldown"}, true},
		{"pushups", []string{"Push Up"}, true},
		{"romanian deadlift", []string{"Barbell RDL"}, true},
		{"romanian deadlift", []string{"Romanian Deadlift"}, true}, // a name as the user wrote it still matches itself
		{"romanian", []string{"Romanian Deadlift"}, true},
		{"overhead press", []string{"Seated DB Shoulder Press"}, true},
		{"db bench", []string{"Flat DB Press"}, true}, // the library names dumbbell presses without "bench"
		{"dumbbell bench press", []string{"Flat DB Press"}, true},
		{"bench press", []string{"Flat DB Press"}, false},
		{"dumbbell", []string{"Barbell Curl"}, false},
		{"pull downs", []string{"Pull Up"}, false},
		{"squats", []string{"Split Lunge"}, false},
		{"dumb", []string{"Dumbbell RDL"}, true}, // a name's words still match as written, so matches only widen
		{"bar", []string{"Barbell Back Squat"}, true},
		{"later", []string{"Lateral Lunge"}, true},
		// Everyday words for cardio (decision 0071) match whole words, in any query, and only add matches
		{"cycle", []string{"Stationary Bike"}, true},
		{"cycles", []string{"Stationary Bike"}, true},
		{"bicycle", []string{"Stationary Bike"}, false},
		{"bicycle crunch", []string{"Bicycle Crunch"}, true},
		{"cycl", []string{"Stationary Bike"}, false},
		{"treadmill jog", []string{"Treadmill Run"}, true},
		{"treadmill jog", []string{"Outdoor Run"}, false},
		{"skipping rope", []string{"Jump Rope"}, true},
		{"cross-trainer", []string{"Elliptical"}, true},
		{"cross", []string{"Elliptical"}, false}, // two words together, not either
		{"trainer", []string{"Elliptical"}, false},
		{"jog", []string{"Morning Jog"}, true}, // the user's own names still match as typed
		{"spin bike", []string{"Spin Bike at work"}, true},
		{"erg", []string{"Ski Erg"}, true},
		{"cycling", []string{"Indoor Cycling"}, true},
		{"lengths", []string{"Lengths, front crawl"}, true},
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
		{101, 0, "invalid_input: limit: must be from 1 to 100, not 101 Next: give a number from 1 to 100, or 0 or leave it out for 10"},
		{-3, 0, "invalid_input: limit: must be from 1 to 100, not -3 Next: give a number from 1 to 100, or 0 or leave it out for 10"},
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

func TestPage(t *testing.T) {
	t.Parallel()
	items := []int{1, 2, 3, 4, 5}
	tests := []struct {
		name          string
		limit, offset int
		want          []int
		err           string
	}{
		{"no offset is the first page", 2, 0, []int{1, 2}, ""},
		{"an offset skips that many", 2, 2, []int{3, 4}, ""},
		{"the last page holds what is left", 2, 4, []int{5}, ""},
		{"an offset at the end is an empty page", 2, 5, []int{}, ""},
		{"an offset past the end is an empty page", 2, 50, []int{}, ""},
		{"a negative offset is refused", 2, -1, nil,
			"invalid_input: offset: must be 0 or more, not -1 Next: give how many matches to skip: 0 for the first page, then how many have been shown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := Page(items, tt.limit, tt.offset)
			if tt.err != "" {
				if err == nil || err.Error() != tt.err {
					t.Errorf("Page(%d, %d) = %v, %v; want %s", tt.limit, tt.offset, got, err, tt.err)
				}
				return
			}
			if diff := cmp.Diff(tt.want, got); diff != "" || err != nil {
				t.Errorf("Page(%d, %d) (-want +got):\n%s, err %v", tt.limit, tt.offset, diff, err)
			}
		})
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
		{name: "family, the fewest words first", f: LibraryFilter{Family: "pull_up"}, want: []string{"chin-up", "pull-up", "d-handle-pull-up", "machine-assisted-pull-up"}},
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
	for _, tt := range []struct{ query, first string }{
		{"pull up", "pull-up"},
		{"pull ups", "pull-up"},    // exact once a plural is read as singular
		{"squats", "goblet-squat"}, // no exact name: the fewest words, then by name
		{"bench press", "decline-bb-bench-press"},
	} {
		if got, _ := lib.Search(LibraryFilter{Query: tt.query}); len(got) == 0 || got[0].ID != tt.first {
			t.Errorf("%s: first result %v, want %s", tt.query, ids(got)[:min(3, len(got))], tt.first)
		}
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
		{LibraryFilter{Query: "?!"}, `invalid_input: query: "?!" has no letters or digits to match Next: give a word from the name, or omit query`},
	} {
		if _, err := lib.Search(f.f); err == nil || !strings.HasPrefix(err.Error(), f.want) {
			t.Errorf("Search(%+v) = %v, want %s…", f.f, err, f.want)
		}
	}
}

// The spec's table (issue #61, behaviour 7): each cardio entry leads the
// results for its own name, and is among those for each of its everyday words.
func TestLibrarySearchFindsCardio(t *testing.T) {
	t.Parallel()
	lib, _ := LoadLibrary()
	tests := []struct {
		id, name string
		words    []string
	}{
		{"stationary-bike", "Stationary Bike", []string{"bike", "spin bike", "exercise bike", "cycle"}},
		{"air-bike", "Air Bike", []string{"assault bike", "airdyne", "fan bike"}},
		{"outdoor-ride", "Outdoor Ride", []string{"ride", "cycling", "bike ride"}},
		{"rowing-machine", "Rowing Machine", []string{"rower", "rowing", "erg"}},
		{"ski-erg", "Ski Erg", []string{"skierg", "ski machine"}},
		{"treadmill-run", "Treadmill Run", []string{"run", "jog", "treadmill"}},
		{"treadmill-walk", "Treadmill Walk", []string{"walk", "treadmill walk"}},
		{"incline-treadmill-walk", "Incline Treadmill Walk", []string{"incline walk", "uphill walk"}},
		{"outdoor-run", "Outdoor Run", []string{"run", "jog", "road run"}},
		{"outdoor-walk", "Outdoor Walk", []string{"walk", "hike"}},
		{"stair-climber", "Stair Climber", []string{"stairmaster", "stepper", "stairs"}},
		{"elliptical", "Elliptical", []string{"cross trainer"}},
		{"swim", "Swim", []string{"swimming", "lengths"}},
		{"jump-rope", "Jump Rope", []string{"skipping", "skip rope"}},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			t.Parallel()
			if got, err := lib.Search(LibraryFilter{Query: tt.name}); err != nil || len(got) == 0 || got[0].ID != tt.id {
				t.Errorf("%q: %d results, %v; want %s first", tt.name, len(got), err, tt.id)
			}
			for _, w := range tt.words {
				got, err := lib.Search(LibraryFilter{Query: w})
				if err != nil || !slices.ContainsFunc(got, func(m LibraryMovement) bool { return m.ID == tt.id }) {
					t.Errorf("%q: %d results, %v; want %s among them", w, len(got), err, tt.id)
				}
			}
		})
	}
	if got, _ := lib.Search(LibraryFilter{Family: "cardio"}); len(got) != len(tests) {
		t.Errorf("the cardio family has %d entries, the table %d", len(got), len(tests))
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
		{"none", ProgressionQuery{}, "invalid_input: give exactly one of movement_id, name or family Next: movement_id or name for one of your movements, as list_movements shows them, or family for a library family, as search_library shows them"},
		{"two", ProgressionQuery{Name: "bench", Family: "chest_press_flat"}, "invalid_input: give exactly one of movement_id, name or family Next: movement_id or name for one of your movements, as list_movements shows them, or family for a library family, as search_library shows them"},
		{"wrong kind", ProgressionQuery{MovementID: NewID(KindWorkout)}, "invalid_input: movement_id: expected a movement id (mov_…), got wo_… Next: list_movements shows your movements and their ids"},
		{"not the user's", ProgressionQuery{MovementID: NewID(KindMovement)}, "not_found: movement_id: you have no movement with that id Next: list_movements shows your movements and their ids"},
		{"unknown name", ProgressionQuery{Name: "Flat DB Bench"}, `not_found: name: "Flat DB Bench" is not a name of any of your movements Next: list_movements shows your movements and their aliases`},
		{"unknown family", ProgressionQuery{Family: "bench"}, `invalid_input: family: "bench" is not a library family Next: search_library shows each entry's family`},
		{"limit", ProgressionQuery{Family: "pull_up", Limit: 101}, "invalid_input: limit: must be from 1 to 100, not 101 Next: give a number from 1 to 100, or 0 or leave it out for 10"},
		{"since", ProgressionQuery{Family: "pull_up", Since: "2026-13-01"}, `invalid_input: since: "2026-13-01" is not a date in the form YYYY-MM-DD Next: write it as YYYY-MM-DD, such as 2026-10-01`},
	}
	for _, tt := range errs {
		if _, err := PlanProgression(tt.q, ms, lib); err == nil || err.Error() != tt.want {
			t.Errorf("%s: PlanProgression = %v, want %s", tt.name, err, tt.want)
		}
	}
}

func TestCheckQuery(t *testing.T) {
	t.Parallel()
	tests := []struct {
		query string
		want  string
	}{
		{"", ""}, // no query
		{"pull", ""},
		{"3/4 squat", ""},
		{"жим", ""}, // letters in any script
		{"💪", `invalid_input: query: "💪" has no letters or digits to match Next: give a word from the name, or omit query`},
		{"?!", `invalid_input: query: "?!" has no letters or digits to match Next: give a word from the name, or omit query`},
		{"  ", `invalid_input: query: "  " has no letters or digits to match Next: give a word from the name, or omit query`},
		{strings.Repeat("-", 50), `invalid_input: query: "` + strings.Repeat("-", 40) + `…" has no letters or digits to match Next: give a word from the name, or omit query`},
	}
	for _, tt := range tests {
		err := CheckQuery(tt.query)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != tt.want {
			t.Errorf("CheckQuery(%q) = %q, want %q", tt.query, got, tt.want)
		}
	}
}

func TestListMovements(t *testing.T) {
	t.Parallel()
	rows := []MovementSummary{
		{ID: "mov_2", Name: "pull up", Aliases: []string{"Pull Up", "Pull-ups (bodyweight)"}, PerformanceCount: 2, LastPerformedOn: "2026-10-03"},
		{ID: "mov_1", Name: "Deadlift", Aliases: []string{"Deadlift"}},
		{ID: "mov_3", Name: "Bench", Aliases: []string{"Bench", "flat bench"}},
		{ID: "mov_4", Name: "Bench Dip", Aliases: []string{"Bench Dip"}},
	}
	tests := []struct {
		name   string
		query  string
		limit  int
		offset int
		want   []string // name and other names
		total  int
		err    string
	}{
		// Sorted by name, case aside; a movement's own name is not one of its aliases.
		{name: "all", want: []string{"Bench flat bench", "Bench Dip ", "Deadlift ", "pull up Pull-ups (bodyweight)"}, total: 4},
		{name: "a query matches a name", query: "dip", want: []string{"Bench Dip "}, total: 1},
		{name: "or an alias", query: "bodyweight", want: []string{"pull up Pull-ups (bodyweight)"}, total: 1},
		{name: "no match", query: "squat", want: []string{}, total: 0},
		{name: "a limit takes the first in name order", limit: 2, want: []string{"Bench flat bench", "Bench Dip "}, total: 4},
		{name: "and the total counts every match", query: "bench", limit: 1, want: []string{"Bench flat bench"}, total: 2},
		{name: "a limit over the matches", limit: 100, want: []string{"Bench flat bench", "Bench Dip ", "Deadlift ", "pull up Pull-ups (bodyweight)"}, total: 4},
		{name: "a limit over 100", limit: 101, err: "invalid_input: limit: must be from 1 to 100, not 101 Next: give a number from 1 to 100, or 0 or leave it out for 50"},
		{name: "a query with no words", query: "💪", err: `invalid_input: query: "💪" has no letters or digits to match Next: give a word from the name, or omit query`},
		{name: "an offset skips that many matches", limit: 2, offset: 2, want: []string{"Deadlift ", "pull up Pull-ups (bodyweight)"}, total: 4},
		{name: "an offset past the matches is an empty page", offset: 9, want: []string{}, total: 4},
		{name: "a negative offset", offset: -1, err: "invalid_input: offset: must be 0 or more, not -1 Next: give how many matches to skip: 0 for the first page, then how many have been shown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			page, total, err := ListMovements(rows, tt.query, tt.limit, tt.offset)
			if tt.err != "" {
				if err == nil || err.Error() != tt.err {
					t.Errorf("ListMovements = %v, want %s", err, tt.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, r := range page {
				got = append(got, r.Name+" "+strings.Join(r.Aliases, "|"))
			}
			if diff := cmp.Diff(tt.want, got); diff != "" || total != tt.total {
				t.Errorf("ListMovements total %d, want %d (-want +got):\n%s", total, tt.total, diff)
			}
		})
	}
	if rows[0].Aliases[0] != "Pull Up" {
		t.Error("ListMovements changed its input")
	}
	// Without a limit, it is DefaultMovementList long.
	many := make([]MovementSummary, 120)
	for i := range many {
		many[i] = MovementSummary{ID: fmt.Sprint("mov_", i), Name: fmt.Sprintf("Movement %03d", i)}
	}
	if page, total, _ := ListMovements(many, "", 0, 0); len(page) != DefaultMovementList || total != 120 || page[0].Name != "Movement 000" {
		t.Errorf("no limit: %d of %d, first %s", len(page), total, page[0].Name)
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
		{"wrong kind", NewID(KindWorkout), nil, "invalid_input: movement_id: expected a movement id (mov_…), got wo_… Next: list_movements shows your movements and their ids"},
		{"not the user's", NewID(KindMovement), nil, "not_found: movement_id: you have no movement with that id Next: list_movements shows your movements and their ids"},
	}
	for _, tt := range errs {
		if _, err := PlanLink(tt.id, tt.library, rows(0, hold), lib); err == nil || err.Error() != tt.want {
			t.Errorf("%s: PlanLink = %v, want %s", tt.name, err, tt.want)
		}
	}
}
