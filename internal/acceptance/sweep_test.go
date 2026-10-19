package acceptance

// The sweep: rules that hold for every tool, checked over the list the
// server actually serves, so a tool added later without a case here fails
// the build instead of slipping past.

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/hewntest"
)

const writeSentence = "Commits a write. preview_write takes the same name and arguments and returns the normalised record " +
	"and effects without writing, so the user can confirm first. The result echoes what was stored."

// servedTool is a tool as tools/list serves it.
type servedTool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Annotations struct {
		ReadOnlyHint bool `json:"readOnlyHint"`
	} `json:"annotations"`
	InputSchema  map[string]any `json:"inputSchema"`
	OutputSchema map[string]any `json:"outputSchema"`
}

func servedTools(t *testing.T, u *hewntest.User) map[string]servedTool {
	t.Helper()
	out := map[string]servedTool{}
	for _, raw := range u.Tools(t) {
		var tool servedTool
		if err := json.Unmarshal(raw, &tool); err != nil {
			t.Fatal(err)
		}
		out[tool.Name] = tool
	}
	return out
}

// writeTools are the tools preview_write can preview, from its schema.
func writeTools(t *testing.T, tools map[string]servedTool) []string {
	t.Helper()
	props, _ := tools["preview_write"].InputSchema["properties"].(map[string]any)
	tool, _ := props["tool"].(map[string]any)
	var names []string
	for _, v := range tool["enum"].([]any) {
		names = append(names, v.(string))
	}
	return names
}

// everything is a user with the reference program, two recorded workouts
// (the second with a bodyweight), and the ids a sweep needs.
type everything struct {
	user                            *hewntest.User
	program, workout, secondWorkout string
	pullUp, unlinked                string
}

func withEverything(t *testing.T, srv *hewntest.Server, name string) everything {
	t.Helper()
	u := srv.User(t, name)
	imp := u.ImportFixtureProgram(t)
	first := u.RecordWorkout(t, hewntest.Week1Day1().On("2026-10-01").Build())
	second := u.RecordWorkout(t, hewntest.Week1Day2().Bodyweight(82).On("2026-10-02").
		Added(hewntest.Movement().Create("Sled Push").RepUnit("reps").Laterality("bilateral"), "other", hewntest.Sets(2, 20, 100)).Build())
	return everything{user: u, program: imp.ProgramID, workout: first.ID, secondWorkout: second.ID,
		pullUp: movementNamed(t, u, "Pull Up").ID, unlinked: movementNamed(t, u, "Sled Push").ID}
}

// writeOrder is an order in which writeArgs can all be committed, one after
// another: the import, which replaces the program, comes last.
var writeOrder = []string{"update_workout", "link_movement", "update_profile", "skip_session", "record_workout", "delete_workout", "import_program"}

// writeArgs are arguments each write tool would accept for e's user.
func writeArgs(e everything) map[string]map[string]any {
	update := hewntest.Week1Day1().Done(3, hewntest.Reps(80, 8, 8, 7)).On("2026-10-01").Build()
	update["workout_id"] = e.workout
	return map[string]map[string]any{
		"import_program": {"markdown": hewntest.Program().Week(1).Day(1, "New").Slot("Pull Up", "3 × 5").Slot("Mystery Lift", "3 × 8").Markdown()},
		"skip_session":   {"session": map[string]any{"week": 1, "day": 3}, "reason": "travel"},
		"record_workout": hewntest.Week1Day3().Bodyweight(81).
			Added(hewntest.Movement().Create("Sled Pull").RepUnit("reps").Laterality("bilateral"), "other", hewntest.Sets(1, 20, 60)).Build(),
		"update_workout": update,
		"delete_workout": {"workout_id": e.secondWorkout},
		"link_movement":  {"movement_id": e.unlinked, "library_id": "barbell-floor-press"},
		"update_profile": {"mode": "append", "body": "Home gym: rack, barbell, dumbbells.", "units": "lb", "timezone": "Europe/London"},
	}
}

func TestA24_PreviewWritesNothingForEveryWriteTool(t *testing.T) {
	t.Parallel()
	// Given a user with a program, workouts, a bodyweight and an unlinked movement
	srv := hewntest.Start(t)
	e := withEverything(t, srv, "Aaron")
	tools := servedTools(t, e.user)
	args := writeArgs(e)
	if diff := cmp.Diff(slices.Sorted(maps.Keys(args)), writeTools(t, tools)); diff != "" {
		t.Fatalf("the sweep's write tools differ from preview_write's (-sweep +served):\n%s", diff)
	}

	for _, tool := range writeTools(t, tools) {
		// When they preview a write that would change something
		before := srv.RowCounts(t)
		res := e.user.Preview(t, tool, args[tool])

		// Then the preview succeeds, says what it would do, and no row anywhere changed
		var p struct {
			Mode    string   `json:"mode"`
			Tool    string   `json:"tool"`
			Effects []string `json:"effects"`
		}
		decode(t, res, &p)
		if p.Mode != "preview" || p.Tool != tool || len(p.Effects) == 0 {
			t.Errorf("%s: preview = %+v", tool, p)
		}
		if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
			t.Errorf("%s: preview_write changed row counts (-before +after):\n%s", tool, diff)
		}
	}

	// And each write, committed with the same arguments, succeeds; those that add or remove rows change the counts
	// (link, profile and update rewrite rows in place), so the previews above had something to not do
	for _, tool := range writeOrder {
		before := srv.RowCounts(t)
		var c struct {
			Mode string `json:"mode"`
		}
		decode(t, e.user.Call(t, tool, args[tool]), &c)
		if c.Mode != "committed" {
			t.Errorf("%s: mode %q", tool, c.Mode)
		}
		if !slices.Contains([]string{"link_movement", "update_profile", "update_workout"}, tool) && cmp.Equal(before, srv.RowCounts(t)) {
			t.Errorf("%s: the commit changed no row counts", tool)
		}
	}
}

func TestA37_AnotherUsersDataIsInvisibleToEveryTool(t *testing.T) {
	t.Parallel()
	// Given Aaron with a program, workouts and movements, and Bea, who has nothing
	srv := hewntest.Start(t)
	a := withEverything(t, srv, "Aaron")
	bea := srv.User(t, "Bea")
	notFound := func(tool string, args map[string]any, field string) {
		t.Helper()
		r := bea.Call(t, tool, args)
		if !r.IsError || !strings.HasPrefix(r.Text, "not_found: "+field+":") {
			t.Errorf("%s(%v) as Bea = %+v, want not_found on %s", tool, args, r, field)
		}
		if pr := bea.Preview(t, tool, args); tool != "get_workout" && tool != "get_progression" && (!pr.IsError || !strings.HasPrefix(pr.Text, "not_found: "+field+":")) {
			t.Errorf("preview %s(%v) as Bea = %+v, want not_found on %s", tool, args, pr, field)
		}
	}
	update := hewntest.Week1Day1().Build()
	update["workout_id"] = a.workout

	cases := map[string]func(){
		// By id, Aaron's things do not exist for Bea.
		"get_workout":    func() { notFound("get_workout", map[string]any{"workout_id": a.workout}, "workout_id") },
		"update_workout": func() { notFound("update_workout", update, "workout_id") },
		"delete_workout": func() { notFound("delete_workout", map[string]any{"workout_id": a.workout}, "workout_id") },
		"link_movement": func() {
			notFound("link_movement", map[string]any{"movement_id": a.pullUp, "library_id": nil}, "movement_id")
		},
		"get_progression": func() { notFound("get_progression", map[string]any{"movement_id": a.pullUp}, "movement_id") },
		"preview_write": func() {
			if r := bea.Preview(t, "delete_workout", map[string]any{"workout_id": a.workout}); !r.IsError || !strings.HasPrefix(r.Text, "not_found:") {
				t.Errorf("preview_write as Bea = %+v", r)
			}
		},
		// Without ids, Bea sees only her own (empty) world.
		"get_profile": func() {
			var p profileOut
			bea.Decode(t, "get_profile", nil, &p)
			if p.Body != "" || p.Units != "kg" {
				t.Errorf("Bea's profile = %+v", p)
			}
		},
		"get_program": func() {
			var v programView
			bea.Decode(t, "get_program", nil, &v)
			if v.Status != "no_active_program" || len(v.PreviousPrograms) != 0 {
				t.Errorf("Bea's program = %+v", v)
			}
		},
		"get_next_session": func() {
			var r sessionRead
			bea.Decode(t, "get_next_session", nil, &r)
			if r.Status != "no_active_program" || r.Bodyweight != nil {
				t.Errorf("Bea's session read = %+v", r)
			}
		},
		"list_recent_workouts": func() {
			var l struct {
				Total int `json:"total"`
			}
			bea.Decode(t, "list_recent_workouts", nil, &l)
			if l.Total != 0 {
				t.Errorf("Bea's recent workouts = %+v", l)
			}
		},
		"list_movements": func() {
			var l movementList
			bea.Decode(t, "list_movements", nil, &l)
			if l.Total != 0 || len(l.Movements) != 0 {
				t.Errorf("Bea's movements = %+v", l)
			}
		},
		"search_library": func() {
			var s librarySearch
			bea.Decode(t, "search_library", map[string]any{"query": "pull up"}, &s)
			for _, r := range s.Results {
				if len(r.UserMovements) != 0 {
					t.Errorf("Bea sees %s linked to %+v", r.ID, r.UserMovements)
				}
			}
		},
		"skip_session": func() {
			if r := bea.Call(t, "skip_session", map[string]any{"session": map[string]any{"ordinal": 3}}); !r.IsError || !strings.HasPrefix(r.Text, "no_active_program:") {
				t.Errorf("Bea skipping = %+v", r)
			}
		},
		"record_workout": func() {
			if r := bea.Call(t, "record_workout", hewntest.Week1Day3().Build()); !r.IsError || !strings.HasPrefix(r.Text, "no_active_program:") {
				t.Errorf("Bea recording = %+v", r)
			}
		},
		"import_program": func() {
			// Bea's import resolves against her own movements and the library, never Aaron's.
			var p importPreview
			decode(t, bea.Preview(t, "import_program", map[string]any{"markdown": hewntest.FixtureProgram(t)}), &p)
			if p.Record.Resolved.LibraryNew != 105 || p.Record.Resolved.Alias != 0 || p.Record.Replaces != nil {
				t.Errorf("Bea's import plan = %+v", p.Record)
			}
			bea.ImportProgram(t, map[string]any{"markdown": hewntest.Program().Week(1).Day(1, "").Slot("Pull Up", "3 × 5").Markdown()})
			// And a recap of hers cannot name Aaron's movement
			r := bea.Call(t, "record_workout", hewntest.Workout().Session(1, 1).
				Swapped(1, hewntest.Movement().ID(a.unlinked), "preference", hewntest.Sets(1, 5, 0)).Build())
			if !r.IsError || !strings.HasPrefix(r.Text, "not_found: performances[0].movement.id:") {
				t.Errorf("Bea naming Aaron's movement = %+v", r)
			}
		},
		"update_profile": func() {
			bea.Call(t, "update_profile", map[string]any{"mode": "replace", "body": "Bea's gym"})
			var p profileOut
			a.user.Decode(t, "get_profile", nil, &p)
			if p.Body != "" {
				t.Errorf("Bea's update reached Aaron: %+v", p)
			}
		},
	}
	tools := servedTools(t, bea)
	if diff := cmp.Diff(slices.Sorted(maps.Keys(tools)), slices.Sorted(maps.Keys(cases))); diff != "" {
		t.Fatalf("the sweep's tools differ from the served ones (-served +sweep):\n%s", diff)
	}
	// Bea's own import comes last: until then she has nothing at all.
	for _, name := range slices.Sorted(maps.Keys(cases)) {
		if name != "import_program" {
			cases[name]()
		}
	}
	cases["import_program"]()

	// And Aaron's data is as it was
	var recent struct {
		Total int `json:"total"`
	}
	a.user.Decode(t, "list_recent_workouts", nil, &recent)
	if recent.Total != 2 {
		t.Errorf("Aaron's workouts = %d, want 2", recent.Total)
	}
}

func TestA40_EveryWriteToolCarriesTheWriteSentence(t *testing.T) {
	t.Parallel()
	// Given the tools a client sees
	aaron := hewntest.Start(t).User(t, "Aaron")
	tools := servedTools(t, aaron)

	// Then the seven write tools are exactly the ones preview_write lists, and every one ends with the WRITE sentence
	var writes []string
	for _, tool := range tools {
		if !tool.Annotations.ReadOnlyHint {
			writes = append(writes, tool.Name)
			if !strings.HasSuffix(tool.Description, " "+writeSentence) {
				t.Errorf("%s does not end with the WRITE sentence: %q", tool.Name, tool.Description)
			}
		} else if strings.Contains(tool.Description, "Commits a write") {
			t.Errorf("read tool %s carries the WRITE sentence", tool.Name)
		}
	}
	slices.Sort(writes)
	want := []string{"delete_workout", "import_program", "link_movement", "record_workout", "skip_session", "update_profile", "update_workout"}
	if diff := cmp.Diff(want, writes); diff != "" {
		t.Errorf("write tools (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(want, writeTools(t, tools)); diff != "" {
		t.Errorf("preview_write's tools (-want +got):\n%s", diff)
	}
	if len(tools) != 16 {
		t.Errorf("%d tools, want 16", len(tools))
	}
}

func TestA41_EveryToolsTextIsItsStructuredContent(t *testing.T) {
	t.Parallel()
	// Given a user with everything, and a successful call of every tool
	srv := hewntest.Start(t)
	e := withEverything(t, srv, "Aaron")
	reads := map[string]map[string]any{
		"get_profile":          nil,
		"get_program":          {"week": 1, "include_source_document": true},
		"get_next_session":     {"history": 5},
		"get_workout":          {"workout_id": e.workout},
		"list_recent_workouts": nil,
		"get_progression":      {"family": "pull_up"},
		"list_movements":       nil,
		"search_library":       {"query": "split squat"},
		"preview_write":        {"tool": "skip_session", "arguments": map[string]any{"session": map[string]any{"ordinal": 3}}},
	}
	calls := maps.Clone(reads)
	maps.Copy(calls, writeArgs(e))
	tools := servedTools(t, e.user)
	if diff := cmp.Diff(slices.Sorted(maps.Keys(tools)), slices.Sorted(maps.Keys(calls))); diff != "" {
		t.Fatalf("the sweep's tools differ from the served ones (-served +sweep):\n%s", diff)
	}

	// (reads first, then the writes in an order that lets each succeed)
	for _, name := range append(slices.Sorted(maps.Keys(reads)), writeOrder...) {
		// When it is called
		res := e.user.Call(t, name, calls[name])
		if res.IsError {
			t.Errorf("%s: %s", name, res.Text)
			continue
		}
		// Then content[0].text decodes to exactly the structured content (which passed the output schema)
		var fromText, structured any
		if err := json.Unmarshal([]byte(res.Text), &fromText); err != nil {
			t.Errorf("%s: content[0].text is not JSON: %v", name, err)
			continue
		}
		if err := json.Unmarshal(res.Structured, &structured); err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(structured, fromText); diff != "" {
			t.Errorf("%s: text and structuredContent differ (-structured +text):\n%s", name, diff)
		}
	}
}

func TestA12_NoReadReturnsATargetOrASuggestion(t *testing.T) {
	t.Parallel()
	// Given a user with history
	srv := hewntest.Start(t)
	e := withEverything(t, srv, "Aaron")
	tools := servedTools(t, e.user)

	// Then no tool's output schema has a field that sounds like advice
	for name, tool := range tools {
		b, err := json.Marshal(tool.OutputSchema)
		if err != nil {
			t.Fatal(err)
		}
		if bad := adviceKeys(t, propertyNames(t, b)); len(bad) > 0 {
			t.Errorf("%s output schema has advice-like fields: %v", name, bad)
		}
	}
	// And no read, made with history in place, returns one
	for _, call := range []struct {
		tool string
		args map[string]any
	}{
		{"get_next_session", map[string]any{"session": map[string]any{"week": 2, "day": 1}, "history": 5}},
		{"get_progression", map[string]any{"movement_id": e.pullUp}},
		{"get_program", map[string]any{"week": 2}},
		{"get_workout", map[string]any{"workout_id": e.workout}},
		{"list_recent_workouts", nil},
		{"list_movements", nil},
		{"search_library", map[string]any{"family": "pull_up"}},
		{"get_profile", nil},
	} {
		r := e.user.Call(t, call.tool, call.args)
		if r.IsError {
			t.Fatalf("%s: %s", call.tool, r.Text)
		}
		if bad := adviceKeys(t, r.Structured); len(bad) > 0 {
			t.Errorf("%s returned advice-like keys: %v", call.tool, bad)
		}
	}
}

// propertyNames turns a JSON schema into an object whose keys are every
// property name in it, at any depth, so adviceKeys can read them.
func propertyNames(t *testing.T, schema []byte) json.RawMessage {
	t.Helper()
	var s any
	if err := json.Unmarshal(schema, &s); err != nil {
		t.Fatal(err)
	}
	names := map[string]any{}
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			if props, ok := v["properties"].(map[string]any); ok {
				for k := range props {
					names[k] = true
				}
			}
			for _, e := range v {
				walk(e)
			}
		case []any:
			for _, e := range v {
				walk(e)
			}
		}
	}
	walk(s)
	b, err := json.Marshal(names)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestA46_EveryToolNamesAnUnknownFieldAndTheFieldsItHas(t *testing.T) {
	t.Parallel()
	// Given an enabled user
	aaron := hewntest.Start(t).User(t, "Aaron")
	tools := servedTools(t, aaron)
	writes := writeTools(t, tools)

	for name, tool := range tools {
		// When they call the tool with a field it does not have
		args := map[string]any{"colour": "red"}
		res := aaron.Call(t, name, args)

		// Then it is invalid_input on that field, naming the tool and every field it does have
		props, _ := tool.InputSchema["properties"].(map[string]any)
		if !res.IsError || !strings.HasPrefix(res.Text, "invalid_input: colour: is not a field of "+name+" Next: ") ||
			!containsAll(res.Text, slices.Collect(maps.Keys(props))...) {
			t.Errorf("%s: %+v, want invalid_input on colour listing %v", name, res, slices.Sorted(maps.Keys(props)))
		}
		// And previewing a write with the same arguments says the same
		if slices.Contains(writes, name) {
			if pr := aaron.Preview(t, name, args); !pr.IsError || pr.Text != res.Text {
				t.Errorf("%s: preview_write = %+v\nwant the direct call's %q", name, pr, res.Text)
			}
		}
	}
}
