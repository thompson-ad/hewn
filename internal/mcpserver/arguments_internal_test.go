package mcpserver

import (
	"encoding/json"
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

func mustSchema[T any](f *testing.F) *jsonschema.Schema {
	f.Helper()
	s, err := schemaFor[T]()
	if err != nil {
		f.Fatal(err)
	}
	return s
}
