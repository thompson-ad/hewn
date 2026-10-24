package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/thompson-ad/hewn/internal/training"
)

// explain agrees with the validator: it names a field for every argument
// object the validator refuses, so the check never falls back to the
// validator's words, and it refuses nothing the validator accepts.
func FuzzExplainAgreesWithTheValidator(f *testing.F) {
	schemas := []*jsonschema.Schema{
		mustSchema[training.WorkoutIn](f),
		mustSchema[updateWorkoutIn](f),
		mustSchema[getNextSessionIn](f),
		mustSchema[training.ProfileUpdate](f),
		mustSchema[searchLibraryIn](f),
		mustSchema[linkMovementIn](f),
		mustSchema[previewWriteIn](f),
	}
	resolved := make([]*jsonschema.Resolved, len(schemas))
	for i, s := range schemas {
		r, err := s.Resolve(nil)
		if err != nil {
			f.Fatal(err)
		}
		resolved[i] = r
	}
	for _, seed := range []string{
		`{"session":{"ordinal":1},"gym":"Home","performances":[{"slot":1,"status":"done","sets":[{"value":6,"load":60,"side":"left"}]}]}`,
		`{"session":{"week":1,"day":1},"gym":"Home","performances":[{"slot":1,"sets":[{"value":6}]}]}`,
		`{"session":{"week":"three","day":1},"gym":"Home","performances":null,"bodyweight":{"value":80,"unit":"st"}}`,
		`{"workout_id":"wo_x","session":{"ordinal":2},"gym":"Gym","performances":[{"status":"added","movement":{"create":{"name":"Plank","rep_unit":"seconds"}},"reason":"other","sets":[{"value":30}]}]}`,
		`{"history":"two","session":{"month":1}}`,
		`{"history":null}`,
		`{"mode":"overwrite","units":"lb","body":null}`,
		`{"query":"split squat","available_equipment":["barbell","sofa"],"limit":2.5}`,
		`{"movement_id":"mov_x"}`,
		`{"tool":"record_workout","arguments":{"colour":"red"}}`,
		`{"colour":"red"}`,
		`{}`,
	} {
		for i := range schemas {
			f.Add(uint8(i), []byte(seed))
		}
	}
	f.Fuzz(func(t *testing.T, which uint8, data []byte) {
		var args map[string]any
		if json.Unmarshal(data, &args) != nil || args == nil {
			return
		}
		i := int(which) % len(schemas)
		err := resolved[i].Validate(args)
		e := explain(schemas[i], args, at{owner: "the_tool"})
		switch {
		case err != nil && e == nil:
			t.Errorf("the validator refuses %s (%v), and explain finds nothing", data, err)
		case err == nil && e != nil:
			t.Errorf("the validator accepts %s, and explain refuses it: %v", data, e)
		}
	})
}

func mustSchema[T any](tb testing.TB) *jsonschema.Schema {
	tb.Helper()
	s, err := schemaFor[T]()
	if err != nil {
		tb.Fatal(err)
	}
	return s
}

// An explicit 0 in a field numbered from 1 is refused for what it is, after
// the validator has accepted the arguments; a 0 that means the default, and
// a field left out, pass (A62).
func TestCheckRefusesAZeroWhereNumberingStartsAt1(t *testing.T) {
	t.Parallel()
	input := func(s *jsonschema.Schema, tool string) inputSchema {
		r, err := s.Resolve(nil)
		if err != nil {
			t.Fatal(err)
		}
		return inputSchema{tool: tool, resolved: r}
	}
	var (
		workout = input(mustSchema[training.WorkoutIn](t), "record_workout")
		next    = input(mustSchema[getNextSessionIn](t), "get_next_session")
		program = input(mustSchema[getProgramIn](t), "get_program")
		imports = input(mustSchema[importProgramIn](t), "import_program")
	)
	const (
		ordinalHint = " Next: give the session's ordinal as get_program lists it, or its week and day"
		weekDayHint = " Next: give the session's week and day as get_program lists them, or its ordinal"
		slotHint    = " Next: give the slot's position as get_next_session lists it; an added performance has no slot"
	)
	tests := []struct {
		name string
		in   inputSchema
		args string
		want string // "" means accepted
	}{
		{"a session's ordinal", workout, `{"session":{"ordinal":0},"gym":"Home","performances":[]}`,
			"invalid_input: session.ordinal: ordinals start at 1, not 0" + ordinalHint},
		{"a slot", workout, `{"session":{"ordinal":1},"gym":"Home","performances":[{"slot":1,"status":"done"},{"slot":0,"status":"done"}]}`,
			"invalid_input: performances[1].slot: slots start at 1, not 0" + slotHint},
		{"an added performance's slot", workout, `{"gym":"Home","performances":[{"slot":0,"status":"added"}]}`,
			"invalid_input: performances[0].slot: slots start at 1, not 0" + slotHint},
		{"a session's week", next, `{"session":{"week":0,"day":1}}`,
			"invalid_input: session.week: weeks start at 1, not 0" + weekDayHint},
		{"a session's day", next, `{"session":{"week":1,"day":0}}`,
			"invalid_input: session.day: days start at 1, not 0" + weekDayHint},
		{"a resume point", imports, `{"markdown":"x","resume_at":{"ordinal":0}}`,
			"invalid_input: resume_at.ordinal: ordinals start at 1, not 0" + ordinalHint},
		{"a zero written as 0.0", next, `{"session":{"ordinal":0.0}}`,
			"invalid_input: session.ordinal: ordinals start at 1, not 0" + ordinalHint},
		{"the schema's refusal comes first", workout, `{"session":{"ordinal":0},"gym":5,"performances":[]}`,
			"invalid_input: gym: must be a string, not 5"},

		{"numbers from 1", workout, `{"session":{"week":1,"day":1},"gym":"Home","performances":[{"slot":1,"status":"done"}]}`, ""},
		{"fields left out", workout, `{"gym":"Home","performances":[{"status":"added"}]}`, ""},
		{"history 0 is the default", next, `{"history":0}`, ""},
		{"week 0 is the overview", program, `{"week":0}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var args map[string]any
			if err := json.Unmarshal([]byte(tt.args), &args); err != nil {
				t.Fatal(err)
			}
			e := tt.in.check(args)
			switch {
			case tt.want == "" && e != nil:
				t.Errorf("check(%s) = %v, want it accepted", tt.args, e)
			case tt.want != "" && (e == nil || !strings.HasPrefix(e.Error(), tt.want)):
				t.Errorf("check(%s)\n got %v\nwant %s", tt.args, e, tt.want)
			}
		})
	}
}
