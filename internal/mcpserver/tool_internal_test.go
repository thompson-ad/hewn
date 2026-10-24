package mcpserver

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/thompson-ad/hewn/internal/training"
)

func TestAnnotationsByKind(t *testing.T) {
	t.Parallel()
	type ann struct {
		ReadOnly, Idempotent   bool
		Destructive, OpenWorld *bool
	}
	tests := []struct {
		kind       kind
		idempotent bool
		want       ann
	}{
		{kindRead, false, ann{ReadOnly: true, OpenWorld: new(false)}},
		{kindWrite, false, ann{Destructive: new(false), OpenWorld: new(false)}},
		{kindWrite, true, ann{Idempotent: true, Destructive: new(false), OpenWorld: new(false)}},
		{kindWriteDestructive, false, ann{Destructive: new(true), OpenWorld: new(false)}},
		{kindWriteDestructive, true, ann{Idempotent: true, Destructive: new(true), OpenWorld: new(false)}},
	}
	for _, tt := range tests {
		a := annotations(tool{kind: tt.kind, idempotent: tt.idempotent})
		got := ann{a.ReadOnlyHint, a.IdempotentHint, a.DestructiveHint, a.OpenWorldHint}
		if diff := cmp.Diff(tt.want, got); diff != "" {
			t.Errorf("kind %d, idempotent %t (-want +got):\n%s", tt.kind, tt.idempotent, diff)
		}
	}
}

// A nullable enum must list null among its values, or the SDK rejects a
// null output against its own schema (A43).
func TestSchemaForMakesNullableEnumsAcceptNull(t *testing.T) {
	t.Parallel()
	type out struct {
		Unit     training.LoadUnit    `json:"unit"`
		MaybeOne *training.LoadUnit   `json:"maybe_one"`
		Many     []*training.LoadUnit `json:"many"`
	}
	s, err := schemaFor[out]()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Properties["unit"].Enum; !slices.Equal(got, []any{"kg", "lb"}) {
		t.Errorf("unit enum = %v", got)
	}
	for _, sub := range []string{"maybe_one", "many"} {
		p := s.Properties[sub]
		if sub == "many" {
			p = p.Items
		}
		if !slices.Equal(p.Enum, []any{"kg", "lb", nil}) || !slices.Contains(p.Types, "null") {
			t.Errorf("%s: types %v enum %v, want null in both", sub, p.Types, p.Enum)
		}
	}
	resolved, err := s.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(`{"unit":"kg","maybe_one":null,"many":[null,"lb"]}`), &v); err != nil {
		t.Fatal(err)
	}
	if err := resolved.Validate(v); err != nil {
		t.Errorf("null in a nullable enum failed validation: %v", err)
	}
}

// The version get_next_session reports starts with the edition the manual's
// title gives, and changes whenever the text does (decision 0053).
func TestManualVersionMatchesItsTitle(t *testing.T) {
	t.Parallel()
	title, _, _ := strings.Cut(manualText, "\n")
	edition, _, _ := strings.Cut(manualVersion, ".")
	if !strings.HasSuffix(title, "("+edition+")") {
		t.Errorf("manual title %q does not end with (%s)", title, edition)
	}
	if manualVersion != versionOf(manualText) {
		t.Errorf("manualVersion = %s, want %s", manualVersion, versionOf(manualText))
	}
}

func TestManualVersionChangesWithItsText(t *testing.T) {
	t.Parallel()
	tests := []struct {
		text, want string
	}{
		{"# Manual (v2)\n\nRules.\n", "v2.ffc24fb4"},
		{"# Manual (v2)\n\nRules!\n", "v2.4ba5cd48"}, // one character
		{"# Manual (v3)\n\nRules.\n", "v3.cdef2609"}, // the edition
	}
	for _, tt := range tests {
		if got := versionOf(tt.text); got != tt.want {
			t.Errorf("versionOf(%q) = %s, want %s", tt.text, got, tt.want)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("a title without an edition did not panic")
		}
	}()
	versionOf("# Manual\n\nRules.\n")
}

// The unknown-subject log forgets a subject once its hour is up, so the map
// does not grow with every subject ever seen (R8).
func TestSubjectLogForgetsSubjectsAfterAnHour(t *testing.T) {
	t.Parallel()
	l := &subjectLog{last: map[string]time.Time{}}
	t0 := time.Date(2026, 10, 15, 9, 0, 0, 0, time.UTC)
	steps := []struct {
		subject string
		at      time.Duration
		want    bool
		kept    []string
	}{
		{"a", 0, true, []string{"a"}},
		{"b", 30 * time.Minute, true, []string{"a", "b"}},
		{"a", 59 * time.Minute, false, []string{"a", "b"}},
		{"c", 61 * time.Minute, true, []string{"b", "c"}},
		{"d", 3 * time.Hour, true, []string{"d"}},
		{"d", 3*time.Hour + time.Minute, false, []string{"d"}},
	}
	for _, s := range steps {
		if got := l.due(s.subject, t0.Add(s.at)); got != s.want {
			t.Errorf("due(%s, +%s) = %t, want %t", s.subject, s.at, got, s.want)
		}
		kept := slices.Sorted(maps.Keys(l.last))
		if diff := cmp.Diff(s.kept, kept); diff != "" {
			t.Errorf("after %s at +%s, kept (-want +got):\n%s", s.subject, s.at, diff)
		}
	}
}

// A tool error's _meta says what the text says: its code and field, whether
// the same call may be sent again, and changed: false exactly when the
// message says nothing was changed (decision 0055).
func TestErrorMeta(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		err  *training.Error
		want map[string]any
	}{
		{"a read's error", training.NotFound("workout_id", "you have no workout with that id"),
			map[string]any{"code": "not_found", "field": "workout_id", "retryable": false}},
		{"a write's error", nothingChanged(training.Invalid("performed_on", "2999-01-01 is in the future")),
			map[string]any{"code": "invalid_input", "field": "performed_on", "retryable": false, "changed": false}},
		{"no field", nothingChanged(training.Invalid("", "give exactly one of id, name or create")),
			map[string]any{"code": "invalid_input", "retryable": false, "changed": false}},
		{"busy", nothingChanged(training.Busy()), map[string]any{"code": "busy", "retryable": true, "changed": false}},
		{"rate_limited, on a read", training.RateLimited(60, 10), map[string]any{"code": "rate_limited", "retryable": true}},
		{"a panic's internal", training.Internal("req_1"), map[string]any{"code": "internal", "retryable": true}},
		{"a message that only mentions it", training.Invalid("notes", "Nothing was changed. is not a field"),
			map[string]any{"code": "invalid_input", "field": "notes", "retryable": false}},
	}
	for _, tt := range tests {
		got := errorMeta(tt.err)
		if diff := cmp.Diff(mcp.Meta{errorMetaKey: tt.want}, got); diff != "" {
			t.Errorf("%s: errorMeta (-want +got):\n%s", tt.name, diff)
		}
	}
	// And a result built from an error carries the error, its text and its _meta
	e := training.NotFound("workout_id", "no such workout")
	r := toolError(e)
	if got, _ := errors.AsType[*training.Error](r.GetError()); !r.IsError || got != e || r.Content[0].(*mcp.TextContent).Text != e.Error() || r.Meta[errorMetaKey] == nil {
		t.Errorf("toolError = %+v", r)
	}
}
