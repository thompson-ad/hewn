package mcpserver

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/training"
)

func TestAnnotationsByKind(t *testing.T) {
	t.Parallel()
	type ann struct {
		ReadOnly, Idempotent   bool
		Destructive, OpenWorld *bool
	}
	tests := []struct {
		kind kind
		want ann
	}{
		{kindRead, ann{ReadOnly: true, OpenWorld: new(false)}},
		{kindWrite, ann{Destructive: new(false), OpenWorld: new(false)}},
		{kindWriteDestructive, ann{Destructive: new(true), OpenWorld: new(false)}},
	}
	for _, tt := range tests {
		a := annotations(tt.kind)
		got := ann{a.ReadOnlyHint, a.IdempotentHint, a.DestructiveHint, a.OpenWorldHint}
		if diff := cmp.Diff(tt.want, got); diff != "" {
			t.Errorf("kind %d (-want +got):\n%s", tt.kind, diff)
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

// The version get_next_session reports is the one the manual's title gives.
func TestManualVersionMatchesItsTitle(t *testing.T) {
	t.Parallel()
	title, _, _ := strings.Cut(manualText, "\n")
	if !strings.HasSuffix(title, "("+manualVersion+")") {
		t.Errorf("manual title %q does not end with (%s)", title, manualVersion)
	}
}
