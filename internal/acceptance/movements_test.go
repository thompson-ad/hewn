package acceptance

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/hewntest"
)

type progression struct {
	Scope        string            `json:"scope"`
	Family       *string           `json:"family"`
	Movements    []movementBrief   `json:"movements"`
	Total        int               `json:"total"`
	Performances []pastPerformance `json:"performances"`
}

type listedMovement struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Aliases    []string `json:"aliases"`
	Laterality string   `json:"laterality"`
	RepUnit    string   `json:"rep_unit"`
	Library    *struct {
		ID     string `json:"id"`
		Family string `json:"family"`
	} `json:"library"`
	PerformanceCount int     `json:"performance_count"`
	LastPerformedOn  *string `json:"last_performed_on"`
}

type movementList struct {
	Total     int              `json:"total"`
	Movements []listedMovement `json:"movements"`
}

// movementNamed finds one of the user's movements by its name.
func movementNamed(t *testing.T, u *hewntest.User, name string) listedMovement {
	t.Helper()
	var list movementList
	u.Decode(t, "list_movements", map[string]any{"query": name}, &list)
	for _, m := range list.Movements {
		if m.Name == name {
			return m
		}
	}
	t.Fatalf("no movement named %q in %+v", name, list)
	return listedMovement{}
}

func performedOn(ps []pastPerformance) []string {
	out := []string{}
	for _, p := range ps {
		out = append(out, p.PerformedOn+" "+p.Gym)
	}
	return out
}

func TestA28_ProgressionOfAMovementSpansProgramsAndLeavesOutDrops(t *testing.T) {
	t.Parallel()
	// Given a user who did the single-leg RDL in Week 1 Day 3 twice, and dropped it once
	aaron := hewntest.Start(t).User(t, "Aaron")
	first := aaron.ImportFixtureProgram(t)
	aaron.RecordWorkout(t, hewntest.Week1Day3().On("2026-10-01").Build())
	aaron.RecordWorkout(t, hewntest.Week1Day3().Dropped(1, "time").Gym("City Gym").On("2026-10-02").Build())
	aaron.RecordWorkout(t, hewntest.Week1Day3().Done(1, hewntest.Reps(24, 8, 7).PerSide()).Gym("City Gym").On("2026-10-03").Build())
	// And again in a different program
	second := aaron.ImportProgram(t, map[string]any{"markdown": hewntest.Program().Week(1).Day(1, "Hinge").Slot("Single Leg Dumbbell RDL", "3 × 6").Markdown()})
	aaron.RecordWorkout(t, hewntest.Workout().Session(1, 1).Done(1, hewntest.Reps(26, 6).PerSide()).On("2026-10-04").Build())
	rdl := movementNamed(t, aaron, "Single Leg Dumbbell RDL")

	// When they ask for its progression, two at a time
	var got progression
	aaron.Decode(t, "get_progression", map[string]any{"movement_id": rdl.ID, "limit": 2}, &got)

	// Then they get the newest two of its three performances, across both programs, the drop left out
	if got.Scope != "movement" || deref(got.Family) != "single_leg_rdl" || got.Total != 3 || len(got.Movements) != 1 || got.Movements[0].ID != rdl.ID {
		t.Errorf("progression = scope %s family %s total %d movements %+v", got.Scope, deref(got.Family), got.Total, got.Movements)
	}
	if diff := cmp.Diff([]string{"2026-10-04 Home", "2026-10-03 City Gym"}, performedOn(got.Performances)); diff != "" {
		t.Errorf("performances (-want +got):\n%s", diff)
	}
	if p := got.Performances; *p[0].ProgramID != second.ProgramID || *p[1].ProgramID != first.ProgramID || p[1].Session.Ordinal != 3 {
		t.Errorf("programs and sessions = %+v", p)
	}
	// And each performance per side, with its loads
	if diff := cmp.Diff([]string{"left", "right", "left", "right"}, sides(got.Performances[1].Sets)); diff != "" {
		t.Errorf("sides (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]float64{8, 8, 7, 7}, values(got.Performances[1].Sets)); diff != "" || *got.Performances[1].Sets[0].Load != 24 {
		t.Errorf("values (-want +got):\n%s", diff)
	}

	// When they ask by a name instead, with the default limit
	aaron.Decode(t, "get_progression", map[string]any{"name": "single leg dumbbell rdl"}, &got)
	// Then they get all three
	if diff := cmp.Diff([]string{"2026-10-04 Home", "2026-10-03 City Gym", "2026-10-01 Home"}, performedOn(got.Performances)); diff != "" || got.Total != 3 {
		t.Errorf("by name (-want +got):\n%s", diff)
	}
	// And since a date, only what came on or after it
	aaron.Decode(t, "get_progression", map[string]any{"movement_id": rdl.ID, "since": "2026-10-03"}, &got)
	if got.Total != 2 || len(got.Performances) != 2 {
		t.Errorf("since = total %d, %s", got.Total, performedOn(got.Performances))
	}

	// And the input is checked
	for _, tc := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{}, "invalid_input: give exactly one of movement_id, name or family"},
		{map[string]any{"movement_id": rdl.ID, "family": "single_leg_rdl"}, "invalid_input: give exactly one of movement_id, name or family"},
		{map[string]any{"name": "Zercher Carry Of Doom"}, "not_found: name:"},
		{map[string]any{"movement_id": first.ProgramID}, "invalid_input: movement_id: expected a movement id (mov_…), got prg_…"},
		{map[string]any{"movement_id": rdl.ID, "limit": 101}, "invalid_input: limit:"},
		{map[string]any{"movement_id": rdl.ID, "since": "3 Oct"}, "invalid_input: since:"},
		{map[string]any{"family": "single leg rdl"}, "invalid_input: family:"},
	} {
		if r := aaron.Call(t, "get_progression", tc.args); !r.IsError || !strings.HasPrefix(r.Text, tc.want) {
			t.Errorf("get_progression(%v) = %+v, want %s", tc.args, r, tc.want)
		}
	}
}

func TestA29_FamilyProgressionAggregatesLinkedMovementsOnly(t *testing.T) {
	t.Parallel()
	// Given a user whose program has two flat presses from one library family and an unlinked bench variant
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportProgram(t, map[string]any{"markdown": hewntest.Program().Week(1).Day(1, "Press").
		Slot("Flat BB Bench Press", "3 × 5").Slot("Flat DB Press", "3 × 8").Slot("Bench Press With Chains", "3 × 5").Markdown()})
	aaron.RecordWorkout(t, hewntest.Workout().Session(1, 1).On("2026-10-01").
		Done(1, hewntest.Sets(3, 5, 100)).Done(2, hewntest.Sets(3, 8, 30)).Done(3, hewntest.Sets(3, 5, 90)).Build())
	// And a second workout where the barbell bench was swapped for a floor press, the same family
	aaron.RecordWorkout(t, hewntest.Workout().Session(1, 1).On("2026-10-02").
		Swapped(1, hewntest.Movement().Name("Barbell Floor Press"), "equipment_busy", hewntest.Sets(3, 6, 90)).
		Done(2, hewntest.Sets(3, 8, 32)).Done(3, hewntest.Sets(3, 5, 92)).Build())

	// When they ask for the family's progression
	var got progression
	aaron.Decode(t, "get_progression", map[string]any{"family": "chest_press_flat"}, &got)

	// Then it covers the three linked movements and their four performances, newest first
	var names []string
	for _, m := range got.Movements {
		names = append(names, m.Name)
	}
	slices.Sort(names)
	if diff := cmp.Diff([]string{"Barbell Floor Press", "Flat BB Bench Press", "Flat DB Press"}, names); diff != "" {
		t.Errorf("movements (-want +got):\n%s", diff)
	}
	if got.Scope != "family" || deref(got.Family) != "chest_press_flat" || got.Total != 4 || len(got.Performances) != 4 {
		t.Fatalf("progression = %+v", got)
	}
	var performed []string
	for _, p := range got.Performances {
		performed = append(performed, p.PerformedOn+" "+p.Movement.Name+" "+p.Status)
	}
	if !slices.IsSortedFunc(performed, func(a, b string) int { return strings.Compare(b[:10], a[:10]) }) {
		t.Errorf("not newest first: %v", performed)
	}
	if !slices.Contains(performed, "2026-10-02 Barbell Floor Press swapped") {
		t.Errorf("the swapped-in floor press is missing: %v", performed)
	}
	// And the unlinked variant is in none of it
	for _, p := range got.Performances {
		if p.Movement.Name == "Bench Press With Chains" {
			t.Errorf("unlinked movement included: %+v", p)
		}
	}
}

func TestA30_ListMovementsShowsAliasesLinksAndHistory(t *testing.T) {
	t.Parallel()
	// Given a user with the reference program who did Week 1 Day 1 on the 1st
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	aaron.RecordWorkout(t, hewntest.Week1Day1().On("2026-10-01").Build())

	// When they list their movements
	var list movementList
	aaron.Decode(t, "list_movements", nil, &list)

	// Then all 105 are counted, and the first 50 are there in name order, each with its link and history (A71)
	if list.Total != 105 || len(list.Movements) != 50 {
		t.Fatalf("total %d, %d movements", list.Total, len(list.Movements))
	}
	if !slices.IsSortedFunc(list.Movements, func(a, b listedMovement) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	}) {
		t.Error("movements are not in name order")
	}
	pullUp := movementNamed(t, aaron, "Pull Up")
	if pullUp.Library == nil || pullUp.Library.ID != "pull-up" || pullUp.PerformanceCount != 1 || deref(pullUp.LastPerformedOn) != "2026-10-01" ||
		pullUp.Aliases == nil || len(pullUp.Aliases) != 0 || pullUp.RepUnit != "reps" || pullUp.Laterality != "bilateral" {
		t.Errorf("Pull Up = %+v", pullUp)
	}
	if dl := movementNamed(t, aaron, "Deadlift"); dl.PerformanceCount != 0 || dl.LastPerformedOn != nil {
		t.Errorf("Deadlift = %+v", dl)
	}

	// When they filter by a word
	aaron.Decode(t, "list_movements", map[string]any{"query": "bench"}, &list)
	// Then only matching movements come back, with their count
	if list.Total == 0 || list.Total != len(list.Movements) {
		t.Fatalf("query bench: total %d, %d movements", list.Total, len(list.Movements))
	}
	for _, m := range list.Movements {
		if !strings.Contains(strings.ToLower(m.Name), "bench") {
			t.Errorf("query bench returned %s", m.Name)
		}
	}

	// When a later import names the pull-up differently and resolves it to the same movement
	aaron.ImportProgram(t, map[string]any{
		"markdown":    hewntest.Program().Week(1).Day(1, "").Slot("Pull-ups (bodyweight)", "3 × 5").Markdown(),
		"resolutions": []any{map[string]any{"name": "Pull-ups (bodyweight)", "movement": map[string]any{"id": pullUp.ID}}},
	})
	// Then the new name is one of its aliases, and the query finds it by a word only the alias has
	// ("pull-ups" alone also finds D Handle Pull Up since a plural reads as singular, A80)
	aaron.Decode(t, "list_movements", map[string]any{"query": "pull-ups bodyweight"}, &list)
	if len(list.Movements) != 1 || list.Movements[0].ID != pullUp.ID {
		t.Fatalf("query by alias = %+v", list)
	}
	if diff := cmp.Diff([]string{"Pull-ups (bodyweight)"}, list.Movements[0].Aliases); diff != "" {
		t.Errorf("aliases (-want +got):\n%s", diff)
	}
}

type libraryResult struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	SourceName      string   `json:"source_name"`
	MovementPattern string   `json:"movement_pattern"`
	Family          string   `json:"family"`
	Equipment       []string `json:"equipment"`
	Laterality      string   `json:"laterality"`
	RepUnit         string   `json:"rep_unit"`
	ClientDemo      string   `json:"client_demo"`
	CautionTags     []string `json:"caution_tags"`
	UserMovements   []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"user_movements"`
}

type librarySearch struct {
	LibraryVersion string          `json:"library_version"`
	Total          int             `json:"total"`
	Results        []libraryResult `json:"results"`
}

func TestA30_SearchLibraryFiltersAndReportsATotal(t *testing.T) {
	t.Parallel()
	// Given a user with the reference program
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	pullUp := movementNamed(t, aaron, "Pull Up")
	search := func(args map[string]any) librarySearch {
		t.Helper()
		var s librarySearch
		aaron.Decode(t, "search_library", args, &s)
		if s.LibraryVersion != "1.3.0+2026-12-28" || len(s.Results) > s.Total {
			t.Errorf("search %v: version %q, %d results of %d", args, s.LibraryVersion, len(s.Results), s.Total)
		}
		return s
	}

	// When they search by name, they get every entry whose name has those words, 20 at a time
	s := search(map[string]any{"query": "split squat"})
	if s.Total < 30 || len(s.Results) != 20 {
		t.Errorf("split squat: total %d, %d results", s.Total, len(s.Results))
	}
	for _, r := range s.Results {
		if n := strings.ToLower(r.Name + " " + r.SourceName); !strings.Contains(n, "split") || !strings.Contains(n, "squat") {
			t.Errorf("split squat found %s", r.Name)
		}
	}
	// And the full record comes back
	if r := s.Results[0]; r.ID == "" || r.Family == "" || r.MovementPattern == "" || r.ClientDemo == "" || r.CautionTags == nil || r.RepUnit == "" {
		t.Errorf("record = %+v", r)
	}
	// When they filter by family, by equipment used, by pattern, or by what a gym has
	if s := search(map[string]any{"family": "chest_press_flat", "limit": 50}); s.Total != 11 || len(s.Results) != 11 {
		t.Errorf("family: total %d", s.Total)
	} else {
		for _, r := range s.Results {
			if r.Family != "chest_press_flat" {
				t.Errorf("family filter returned %s (%s)", r.Name, r.Family)
			}
		}
	}
	for _, r := range search(map[string]any{"uses_equipment": "kettlebell"}).Results {
		if !slices.Contains(r.Equipment, "kettlebell") {
			t.Errorf("uses kettlebell returned %s %v", r.Name, r.Equipment)
		}
	}
	for _, r := range search(map[string]any{"movement_pattern": "vertical_pull", "limit": 50}).Results {
		if r.MovementPattern != "vertical_pull" {
			t.Errorf("pattern returned %s (%s)", r.Name, r.MovementPattern)
		}
	}
	usable := search(map[string]any{"movement_pattern": "split_squat", "available_equipment": []string{"dumbbell"}, "limit": 50})
	if usable.Total == 0 {
		t.Error("split squats with only dumbbells found nothing")
	}
	for _, r := range usable.Results {
		for _, e := range r.Equipment {
			if e != "dumbbell" && e != "bodyweight" {
				t.Errorf("available dumbbell returned %s %v", r.Name, r.Equipment)
			}
		}
	}
	// Then each entry names the user's movements linked to it: the fixture's, which carry the entries' own names
	pull := search(map[string]any{"family": "pull_up"})
	for _, r := range pull.Results {
		if len(r.UserMovements) > 1 || len(r.UserMovements) == 1 && r.UserMovements[0].Name != r.Name {
			t.Errorf("%s user movements = %+v", r.ID, r.UserMovements)
		}
		if r.ID == "pull-up" && (len(r.UserMovements) != 1 || r.UserMovements[0].ID != pullUp.ID) {
			t.Errorf("pull-up user movements = %+v, want %s", r.UserMovements, pullUp.ID)
		}
	}
	for _, r := range search(map[string]any{"family": "chest_press_flat", "limit": 50}).Results {
		if r.ID == "the-purvis-press" && (r.UserMovements == nil || len(r.UserMovements) != 0) {
			t.Errorf("an entry the user has no movement for: %+v", r.UserMovements)
		}
	}
	// And unknown filters and limits are invalid
	for _, tc := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"family": "chest"}, "invalid_input: family:"},
		{map[string]any{"movement_pattern": "pushing"}, "invalid_input: movement_pattern:"},
		{map[string]any{"limit": 51}, "invalid_input: limit:"},
	} {
		if r := aaron.Call(t, "search_library", tc.args); !r.IsError || !strings.HasPrefix(r.Text, tc.want) {
			t.Errorf("search_library(%v) = %+v, want %s", tc.args, r, tc.want)
		}
	}
}

func TestA54_SearchLibraryTellsAGymWithABenchOrARackFromOneWithout(t *testing.T) {
	t.Parallel()
	// Given a user whose Home gym has a rack, a barbell, a bench, dumbbells and a pull-up bar
	aaron := hewntest.Start(t).User(t, "Aaron")
	home := []string{"rack", "barbell", "bench", "dumbbell", "pull_up_bar"}
	without := func(e string) []string {
		return slices.DeleteFunc(slices.Clone(home), func(h string) bool { return h == e })
	}
	search := func(args map[string]any) librarySearch {
		t.Helper()
		var s librarySearch
		aaron.Decode(t, "search_library", args, &s)
		if s.LibraryVersion != "1.3.0+2026-12-28" || len(s.Results) != s.Total {
			t.Errorf("search %v: version %q, %d results of %d", args, s.LibraryVersion, len(s.Results), s.Total)
		}
		return s
	}
	names := func(args map[string]any) []string {
		t.Helper()
		out := []string{}
		for _, r := range search(args).Results {
			out = append(out, r.Name)
		}
		return out
	}

	// When they look for flat chest presses and hip thrusts Home supports
	// Then the bench presses and the hip thrusts are there
	if diff := cmp.Diff([]string{"Barbell Floor Press", "Flat DB Press", "Flat BB Bench Press"}, // the fewest words first (A80)
		names(map[string]any{"family": "chest_press_flat", "available_equipment": home, "limit": 50})); diff != "" {
		t.Errorf("flat presses at Home (-want +got):\n%s", diff)
	}
	if got := names(map[string]any{"family": "hip_thrust", "available_equipment": home, "limit": 50}); !slices.Contains(got, "Barbell Hip Thrust") {
		t.Errorf("hip thrusts at Home = %q, want Barbell Hip Thrust among them", got)
	}

	// When Home has no bench
	// Then every movement that needs one is gone: the floor press and the glute bridges stay
	if diff := cmp.Diff([]string{"Barbell Floor Press"},
		names(map[string]any{"family": "chest_press_flat", "available_equipment": without("bench"), "limit": 50})); diff != "" {
		t.Errorf("flat presses without a bench (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"Glute Bridge", "Barbell Glute Bridge", "Barbell B Stance Glute Bridge"},
		names(map[string]any{"family": "hip_thrust", "available_equipment": without("bench"), "limit": 50})); diff != "" {
		t.Errorf("hip thrusts without a bench (-want +got):\n%s", diff)
	}

	// When Home has no rack
	// Then no barbell squat is left, and the dumbbell press stays
	if got := names(map[string]any{"family": "squat_free_bar", "available_equipment": without("rack"), "limit": 50}); len(got) != 0 {
		t.Errorf("barbell squats without a rack = %q, want none", got)
	}
	if diff := cmp.Diff([]string{"Flat DB Press"},
		names(map[string]any{"family": "chest_press_flat", "available_equipment": without("rack"), "limit": 50})); diff != "" {
		t.Errorf("flat presses without a rack (-want +got):\n%s", diff)
	}

	// And an entry says what it needs: the bench press a bench and a rack, the goblet squat a dumbbell
	for _, tc := range []struct {
		uses, name string
		want       []string
	}{
		{"bench", "Flat BB Bench Press", []string{"barbell", "bench", "rack"}},
		{"rack", "Flat BB Bench Press", []string{"barbell", "bench", "rack"}},
		{"dumbbell", "Goblet Squat", []string{"dumbbell"}},
	} {
		s := search(map[string]any{"query": tc.name, "uses_equipment": tc.uses})
		if len(s.Results) == 0 || s.Results[0].Name != tc.name {
			t.Errorf("uses %s, query %q: %+v", tc.uses, tc.name, s.Results)
			continue
		}
		if diff := cmp.Diff(tc.want, s.Results[0].Equipment); diff != "" {
			t.Errorf("%s equipment (-want +got):\n%s", tc.name, diff)
		}
	}
}

func TestA71_ListMovementsReturnsAPageWithTheTotalAndAQueryNeedsAWord(t *testing.T) {
	t.Parallel()
	// Given a user with the reference program's 105 movements
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)

	// When they list their movements without a limit, or with 0
	var page, zero movementList
	aaron.Decode(t, "list_movements", nil, &page)
	aaron.Decode(t, "list_movements", map[string]any{"limit": 0}, &zero)

	// Then the first 50 come back in name order, and the total counts all 105
	if page.Total != 105 || len(page.Movements) != 50 {
		t.Fatalf("no limit: total %d, %d movements", page.Total, len(page.Movements))
	}
	if !slices.IsSortedFunc(page.Movements, func(a, b listedMovement) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	}) {
		t.Error("movements are not in name order")
	}
	if diff := cmp.Diff(page, zero); diff != "" {
		t.Errorf("limit 0 differs from no limit (-none +zero):\n%s", diff)
	}

	// When they ask for 100
	var hundred movementList
	aaron.Decode(t, "list_movements", map[string]any{"limit": 100}, &hundred)
	// Then 100 come back, starting with the same 50, and the total is the same
	if hundred.Total != 105 || len(hundred.Movements) != 100 {
		t.Fatalf("limit 100: total %d, %d movements", hundred.Total, len(hundred.Movements))
	}
	if diff := cmp.Diff(page.Movements, hundred.Movements[:50]); diff != "" {
		t.Errorf("the first 50 differ (-default +limit 100):\n%s", diff)
	}

	// When a query matches more than the limit
	var bench movementList
	aaron.Decode(t, "list_movements", map[string]any{"query": "bench", "limit": 1}, &bench)
	// Then the total counts every match, not the page
	if bench.Total < 2 || len(bench.Movements) != 1 {
		t.Errorf("query bench, limit 1: total %d, %d movements", bench.Total, len(bench.Movements))
	}

	// When the limit is outside 1–100
	for _, n := range []int{101, -1} {
		want := fmt.Sprintf("invalid_input: limit: must be from 1 to 100, not %d", n)
		if r := aaron.Call(t, "list_movements", map[string]any{"limit": n}); !r.IsError || !strings.HasPrefix(r.Text, want) {
			t.Errorf("list_movements(limit %d) = %+v, want %s", n, r, want)
		}
	}

	// When a query has no letters or digits, in either list
	for _, tool := range []string{"list_movements", "search_library"} {
		for _, q := range []string{"💪", "?!", "  "} {
			// Then it is refused, rather than matching everything
			want := "invalid_input: query: " + strconv.Quote(q) + " has no letters or digits to match Next: give a word from the name, or omit query"
			if r := aaron.Call(t, tool, map[string]any{"query": q}); !r.IsError || r.Text != want {
				t.Errorf("%s(query %q) = %+v, want %s", tool, q, r, want)
			}
		}
	}
	// And an empty query is the same as none
	var empty movementList
	aaron.Decode(t, "list_movements", map[string]any{"query": ""}, &empty)
	if empty.Total != 105 {
		t.Errorf(`query "": total %d, want 105`, empty.Total)
	}
	var lib librarySearch
	aaron.Decode(t, "search_library", map[string]any{"query": ""}, &lib)
	if lib.Total < 105 {
		t.Errorf(`search_library(query ""): total %d, want the whole library`, lib.Total)
	}
}

func TestA78_ListMovementsPagesPastItsLimitWithAnOffset(t *testing.T) {
	t.Parallel()
	// Given a user with the reference program's 105 movements
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	var all movementList
	aaron.Decode(t, "list_movements", map[string]any{"limit": 100}, &all)

	// When they ask for the next page, from offset 100
	var rest movementList
	aaron.Decode(t, "list_movements", map[string]any{"limit": 100, "offset": 100}, &rest)
	// Then the last 5 come back, in name order after the first 100, with the same total
	if rest.Total != 105 || len(rest.Movements) != 5 {
		t.Fatalf("offset 100: total %d, %d movements", rest.Total, len(rest.Movements))
	}
	seen := map[string]bool{}
	for _, m := range append(all.Movements, rest.Movements...) {
		if seen[m.ID] {
			t.Errorf("%s (%s) is on both pages", m.Name, m.ID)
		}
		seen[m.ID] = true
	}
	if len(seen) != 105 {
		t.Errorf("the two pages hold %d movements, want 105", len(seen))
	}

	// When the offset is 0, or past the end
	var first, past movementList
	aaron.Decode(t, "list_movements", map[string]any{"offset": 0}, &first)
	aaron.Decode(t, "list_movements", map[string]any{"offset": 500}, &past)
	// Then 0 is the first page, and past the end is an empty page that still says how many there are
	if len(first.Movements) != 50 || first.Movements[0].ID != all.Movements[0].ID {
		t.Errorf("offset 0: %d movements, first %+v", len(first.Movements), first.Movements[0])
	}
	if past.Total != 105 || len(past.Movements) != 0 {
		t.Errorf("offset 500: total %d, %d movements", past.Total, len(past.Movements))
	}

	// When the offset is negative
	r := aaron.Call(t, "list_movements", map[string]any{"offset": -1})
	// Then it is refused, saying what it takes
	if want := "invalid_input: offset: must be 0 or more, not -1 Next:"; !r.IsError || !strings.HasPrefix(r.Text, want) {
		t.Errorf("offset -1 = %+v, want %s…", r, want)
	}
}

func TestA78_SearchLibraryPagesPastItsLimitWithAnOffset(t *testing.T) {
	t.Parallel()
	// Given a user whose gym has only dumbbells, for which the library has more entries than one page holds
	aaron := hewntest.Start(t).User(t, "Aaron")
	dumbbells := func(more map[string]any) map[string]any {
		args := map[string]any{"available_equipment": []string{"dumbbell"}, "limit": 50}
		maps.Copy(args, more)
		return args
	}
	var all librarySearch
	aaron.Decode(t, "search_library", dumbbells(nil), &all)
	if all.Total <= 50 || len(all.Results) != 50 {
		t.Fatalf("dumbbell entries: total %d, %d results; this row is about more than a page", all.Total, len(all.Results))
	}

	// When they ask for the next page, from offset 50
	var rest librarySearch
	aaron.Decode(t, "search_library", dumbbells(map[string]any{"offset": 50}), &rest)
	// Then the rest come back, in result order after the first 50, with the same total
	if rest.Total != all.Total || len(rest.Results) != min(all.Total-50, 50) {
		t.Fatalf("offset 50: total %d, %d results, want %d and %d", rest.Total, len(rest.Results), all.Total, all.Total-50)
	}
	seen := map[string]bool{}
	for _, r := range append(all.Results, rest.Results...) {
		if seen[r.ID] {
			t.Errorf("%s is on both pages", r.ID)
		}
		seen[r.ID] = true
	}
	if len(seen) != all.Total {
		t.Errorf("the two pages hold %d entries, want %d", len(seen), all.Total)
	}

	// When the offset is 0, or past the end
	var first, past librarySearch
	aaron.Decode(t, "search_library", dumbbells(map[string]any{"offset": 0, "limit": 20}), &first)
	aaron.Decode(t, "search_library", dumbbells(map[string]any{"offset": 500}), &past)
	// Then 0 is the first page, and past the end is an empty page that still says how many there are
	if len(first.Results) != 20 || first.Results[0].ID != all.Results[0].ID {
		t.Errorf("offset 0: %d results, first %s", len(first.Results), first.Results[0].ID)
	}
	if past.Total != all.Total || len(past.Results) != 0 {
		t.Errorf("offset 500: total %d, %d results", past.Total, len(past.Results))
	}

	// When the offset is negative
	r := aaron.Call(t, "search_library", map[string]any{"query": "squat", "offset": -1})
	// Then it is refused, saying what it takes
	if want := "invalid_input: offset: must be 0 or more, not -1 Next:"; !r.IsError || !strings.HasPrefix(r.Text, want) {
		t.Errorf("offset -1 = %+v, want %s…", r, want)
	}
}

type linkCommitted struct {
	Mode   string `json:"mode"`
	Record struct {
		movementBrief
		Aliases []string `json:"aliases"`
	} `json:"record"`
	Effects  []string `json:"effects"`
	Warnings []string `json:"warnings"`
}

func TestA31_LinkRelinkAndUnlink(t *testing.T) {
	t.Parallel()
	// Given a user whose program made an unlinked timed hold, with no history yet
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportProgram(t, map[string]any{"markdown": hewntest.Program().Week(1).Day(1, "").
		Slot("Zercher Hold", "2 × 30 s").Slot("Pull Up", "3 × 5").Markdown()})
	hold := movementNamed(t, aaron, "Zercher Hold")
	if hold.Library != nil || hold.Laterality != "bilateral" {
		t.Fatalf("setup: %+v", hold)
	}

	// When they link it to the side plank
	var linked linkCommitted
	decode(t, aaron.LinkMovement(t, hold.ID, new("side-plank")), &linked)

	// Then it adopts the entry's laterality and rep unit, because it has no history
	if r := linked.Record; r.Library == nil || r.Library.ID != "side-plank" || r.Laterality != "unilateral" || r.RepUnit != "seconds" || r.Name != "Zercher Hold" {
		t.Errorf("linked = %+v", r)
	}
	if !containsAll(strings.Join(linked.Effects, "\n"), "Links Zercher Hold to library side-plank", "unilateral") || len(linked.Warnings) != 0 {
		t.Errorf("effects %q, warnings %q", linked.Effects, linked.Warnings)
	}

	// Given it now has history
	aaron.RecordWorkout(t, hewntest.Workout().Session(1, 1).Done(1, hewntest.Holds(2, 30).PerSide()).Done(2, hewntest.Sets(3, 5, 0)).Build())

	// When they relink it to the pull-up, which the user's Pull Up already links to
	decode(t, aaron.LinkMovement(t, hold.ID, new("pull-up")), &linked)

	// Then the link moves but its laterality and rep unit stay, with warnings for both
	if r := linked.Record; r.Library == nil || r.Library.ID != "pull-up" || r.Laterality != "unilateral" || r.RepUnit != "seconds" {
		t.Errorf("relinked = %+v", r)
	}
	if w := strings.Join(linked.Warnings, "\n"); !containsAll(w, "history", "seconds", "unilateral", "Pull Up", "ambiguous") {
		t.Errorf("warnings = %q", linked.Warnings)
	}
	if !containsAll(strings.Join(linked.Effects, "\n"), "Relinks Zercher Hold from library side-plank to pull-up") {
		t.Errorf("effects = %q", linked.Effects)
	}

	// When they unlink it
	decode(t, aaron.LinkMovement(t, hold.ID, nil), &linked)
	// Then it is linked to nothing, and keeps what it counts
	if r := linked.Record; r.Library != nil || r.RepUnit != "seconds" {
		t.Errorf("unlinked = %+v", r)
	}
	if !containsAll(strings.Join(linked.Effects, "\n"), "Unlinks Zercher Hold from library pull-up") {
		t.Errorf("effects = %q", linked.Effects)
	}

	// And the input is checked: an unknown entry, an id of another kind, another user's movement
	bea := srv.User(t, "Bea")
	for _, tc := range []struct {
		u    *hewntest.User
		args map[string]any
		want string
	}{
		{aaron, map[string]any{"movement_id": hold.ID, "library_id": "no-such-entry"}, "invalid_input: library_id: there is no library entry"},
		{aaron, map[string]any{"movement_id": "wo_01k6abcdefghjkmnpqrstvwxyz", "library_id": nil}, "invalid_input: movement_id:"},
		{bea, map[string]any{"movement_id": hold.ID, "library_id": "side-plank"}, "not_found: movement_id:"},
		{aaron, map[string]any{"movement_id": hold.ID}, "invalid_input: library_id: is required"}, // the schema's check: library_id is required, null or not
	} {
		if r := tc.u.Call(t, "link_movement", tc.args); !r.IsError || !strings.HasPrefix(r.Text, tc.want) {
			t.Errorf("link_movement(%v) as %s = %+v, want %s", tc.args, tc.u.Name, r, tc.want)
		}
	}
}

func TestA24_PreviewingALinkWritesNothing(t *testing.T) {
	t.Parallel()
	// Given a user with an unlinked movement
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportProgram(t, map[string]any{"markdown": hewntest.Program().Week(1).Day(1, "").Slot("Zercher Hold", "2 × 30 s").Markdown()})
	hold := movementNamed(t, aaron, "Zercher Hold")
	before := srv.RowCounts(t)

	// When they preview linking it
	var preview struct {
		Mode   string `json:"mode"`
		Record struct {
			Library *struct {
				ID string `json:"id"`
			} `json:"library"`
		} `json:"record"`
		Effects []string `json:"effects"`
	}
	decode(t, aaron.Preview(t, "link_movement", map[string]any{"movement_id": hold.ID, "library_id": "side-plank"}), &preview)

	// Then the preview shows the link, and nothing changed
	if preview.Mode != "preview" || preview.Record.Library == nil || preview.Record.Library.ID != "side-plank" || len(preview.Effects) == 0 {
		t.Errorf("preview = %+v", preview)
	}
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("row counts changed (-before +after):\n%s", diff)
	}
	if m := movementNamed(t, aaron, "Zercher Hold"); m.Library != nil {
		t.Errorf("after the preview the movement is linked: %+v", m)
	}
}

func TestA80_EverydayWordsFindTheLibrarysNames(t *testing.T) {
	t.Parallel()
	// Given a user new to the gym, with the reference program, whose words for a lift are plural, spelled out
	// or split where the library's are singular, abbreviated or joined
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	search := func(query string) librarySearch {
		t.Helper()
		var s librarySearch
		aaron.Decode(t, "search_library", map[string]any{"query": query, "limit": 50}, &s)
		return s
	}

	// When they search the library in their own words
	// Then each finds the entry they mean, the simplest first: an exact name, then the fewest words
	for _, tt := range []struct{ query, first string }{
		{"pull ups", "Pull Up"},
		{"goblet squats", "Goblet Squat"},
		{"leg extensions", "Leg Extension"},
		{"lat pull down", "Lat Pulldown"},
		{"squats", "Goblet Squat"},
		{"skull crushers", "Barbell Skull Crusher"},
	} {
		s := search(tt.query)
		if len(s.Results) == 0 || s.Results[0].Name != tt.first {
			t.Errorf("%q: %d results, first %v; want %s first", tt.query, s.Total, names(s.Results), tt.first)
		}
	}
	for _, tt := range []struct{ query, has string }{
		{"dumbbell curl", "DB Standing Bicep Curl"},
		{"lateral raises", "Standing DB Lat Raise (Single Arm)"},
		{"romanian deadlift", "Barbell RDL"},
		{"overhead press", "Seated DB Shoulder Press"},
		{"barbell row", "BB Bent Over Row"},
		{"crunches", "Ab Crunch (No Core Pad)"},
		{"db bench", "Flat DB Press"}, // found in agent QA: the library names dumbbell presses without "bench"
	} {
		if s := search(tt.query); !slices.Contains(names(s.Results), tt.has) {
			t.Errorf("%q: %d results %v; want %s among them", tt.query, s.Total, names(s.Results), tt.has)
		}
	}
	// And the library's own spelling still finds what it did
	if s := search("db split"); s.Total < 10 {
		t.Errorf("db split: total %d", s.Total)
	}

	// When they search for a commercial gym's first-week machines and floor moves
	// Then the library has them, under the names a gym uses (decision 0066)
	for _, tt := range []struct{ query, first string }{
		{"tricep pushdown", "Tricep Pushdown"},
		{"pushdown", "Tricep Pushdown"}, // found nothing in the novice stress test
		{"pec deck", "Pec Deck Fly"},
		{"assisted pull up", "Machine Assisted Pull Up"},
		{"glute bridge", "Glute Bridge"}, // on the floor, before the barbell ones
		{"walking lunge", "DB Walking Lunge"},
		{"dead bug", "Dead Bug"},
		{"bird dog", "Bird Dog"},
	} {
		s := search(tt.query)
		if len(s.Results) == 0 || s.Results[0].Name != tt.first {
			t.Errorf("%q: %d results, first %v; want %s first", tt.query, s.Total, names(s.Results), tt.first)
		}
	}
	// And an entry without a demo video has an empty link rather than a made-up one, and still names its family
	if s := search("glute bridge"); len(s.Results) == 0 || s.Results[0].ClientDemo != "" || s.Results[0].Family != "hip_thrust" {
		t.Errorf("glute bridge: %+v", s.Results)
	}

	// When they look for one of their own movements in the same words
	var mine movementList
	aaron.Decode(t, "list_movements", map[string]any{"query": "pull ups"}, &mine)
	// Then it is found too
	if !slices.ContainsFunc(mine.Movements, func(m listedMovement) bool { return m.Name == "Pull Up" }) {
		t.Errorf("list_movements pull ups: %+v", mine.Movements)
	}
}

func TestA91_SearchLibraryFindsTheCardioAGymSupports(t *testing.T) {
	t.Parallel()
	// Given a user whose gym has a treadmill, a rower and dumbbells
	aaron := hewntest.Start(t).User(t, "Aaron")
	search := func(args map[string]any) librarySearch {
		t.Helper()
		var s librarySearch
		aaron.Decode(t, "search_library", args, &s)
		return s
	}

	// When they look for cardio with no gym in mind
	// Then all fourteen entries are there, each counting seconds, with no demo
	all := search(map[string]any{"family": "cardio", "limit": 50})
	if all.Total != 14 || len(all.Results) != 14 {
		t.Errorf("cardio: %d results of %d, want 14: %q", len(all.Results), all.Total, names(all.Results))
	}
	for _, r := range all.Results {
		if r.RepUnit != "seconds" || r.MovementPattern != "cardio" || r.ClientDemo != "" {
			t.Errorf("%s = %+v, want pattern cardio, seconds and no demo", r.ID, r)
		}
	}

	// When they look for the cardio a gym supports
	// Then only that is there, and running and walking outdoors always are
	for _, tt := range []struct {
		gym  []string
		want []string
	}{
		{[]string{"treadmill", "rower", "dumbbell"},
			[]string{"Outdoor Run", "Outdoor Walk", "Rowing Machine", "Treadmill Run", "Treadmill Walk", "Incline Treadmill Walk"}},
		{[]string{"pool"}, []string{"Swim", "Outdoor Run", "Outdoor Walk"}},
		{[]string{"barbell", "rack"}, []string{"Outdoor Run", "Outdoor Walk"}},
	} {
		got := names(search(map[string]any{"family": "cardio", "available_equipment": tt.gym}).Results)
		if diff := cmp.Diff(tt.want, got); diff != "" {
			t.Errorf("cardio with %q (-want +got):\n%s", tt.gym, diff)
		}
	}

	// When they search in their own words, then the entries that share a word are all found
	for query, want := range map[string][]string{
		"run":        {"Outdoor Run", "Treadmill Run"},
		"jog":        {"Outdoor Run", "Treadmill Run"},
		"erg":        {"Rowing Machine", "Ski Erg"},
		"spin bike":  {"Stationary Bike"},
		"stepper":    {"Stair Climber"},
		"skip ropes": {"Jump Rope"},
	} {
		if got := names(search(map[string]any{"query": query, "family": "cardio"}).Results); !containsEach(got, want) {
			t.Errorf("%q found %q, want %q among them", query, got, want)
		}
	}
}

func TestA91_AMovementThatCountsSecondsLinksToACardioEntry(t *testing.T) {
	t.Parallel()
	// Given a user who has ridden "The bike at work", a movement linked to nothing
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.RecordWorkout(t, hewntest.Workout().
		Did(hewntest.Movement().Create("The bike at work").RepUnit("seconds").Laterality("bilateral"), hewntest.Holds(1, 1800)).Build())
	bike := movementNamed(t, aaron, "The bike at work")
	if bike.Library != nil {
		t.Fatalf("before: %+v, want it unlinked", bike)
	}

	// When they link it to the library's Stationary Bike
	var linked linkCommitted
	decode(t, aaron.LinkMovement(t, bike.ID, new("stationary-bike")), &linked)

	// Then it is linked without a warning, and its history is in the cardio family's
	if r := linked.Record; r.Library == nil || r.Library.ID != "stationary-bike" || r.RepUnit != "seconds" || len(linked.Warnings) != 0 {
		t.Errorf("linked = %+v, warnings %q", r, linked.Warnings)
	}
	var prog progression
	aaron.Decode(t, "get_progression", map[string]any{"family": "cardio"}, &prog)
	if len(prog.Performances) != 1 {
		t.Errorf("cardio progression = %+v, want the ride", prog.Performances)
	}
}

func TestA91_ARecapThatNamesACardioEntryCreatesAMovementLinkedToIt(t *testing.T) {
	t.Parallel()
	// Given a user with no movements
	aaron := hewntest.Start(t).User(t, "Aaron")

	// When a recap names an entry, in any case
	aaron.RecordWorkout(t, hewntest.Workout().Gym("The canal").
		Did(hewntest.Movement().Name("outdoor run"), hewntest.Holds(1, 1500).With("distance", 5).With("distance_unit", "km")).Build())

	// Then the movement it creates has the entry's name and link, and counts seconds
	run := movementNamed(t, aaron, "Outdoor Run")
	if run.Library == nil || run.Library.ID != "outdoor-run" || run.Library.Family != "cardio" || run.RepUnit != "seconds" {
		t.Errorf("movement = %+v, want it linked to outdoor-run", run)
	}
}

func TestA91_ARecapInEverydayWordsIsPointedAtTheCardioEntry(t *testing.T) {
	t.Parallel()
	// Given a user with no movements
	aaron := hewntest.Start(t).User(t, "Aaron")

	// When a recap names a machine in everyday words that share none with the library's name
	res := aaron.Call(t, "record_workout", hewntest.Workout().Gym("Home").
		Did(hewntest.Movement().Name("Cross Trainer"), hewntest.Holds(1, 1200)).Build())

	// Then nothing is written, and the hint names the entry they mean
	if want := "Nothing was changed. Next: maybe the library's Elliptical"; !res.IsError || !strings.Contains(res.Text, want) {
		t.Errorf("result = %+v\nwant it to contain %q", res, want)
	}
}

func containsEach(got, want []string) bool {
	return !slices.ContainsFunc(want, func(w string) bool { return !slices.Contains(got, w) })
}

func names(rs []libraryResult) []string {
	out := []string{}
	for _, r := range rs {
		out = append(out, r.Name)
	}
	return out
}
