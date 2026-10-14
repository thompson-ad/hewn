package mcpserver_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// TestToolContractsCompatible is roadmap §3 rule 2 as code (design §11.3):
// against the baseline frozen at the last tag (make baseline), every tool
// still exists, no property has been removed or retyped, no output that was
// always present has become optional, no input has become required, and no
// enum value has gone. Descriptions may change;
// TestToolSnapshots shows that diff for review. With an empty baseline
// (before v0.1.0) there is nothing to be compatible with.
func TestToolContractsCompatible(t *testing.T) {
	t.Parallel()
	baseline := loadSnapshots(t, filepath.Join("testdata", "tools-baseline"))
	if len(baseline) == 0 {
		t.Log("testdata/tools-baseline is empty: no contract is frozen yet")
		return
	}
	current := loadSnapshots(t, filepath.Join("testdata", "tools"))
	for _, p := range incompatibilities(baseline, current) {
		t.Error(p)
	}
}

// The guard itself, proven against a baseline in a temporary directory: an
// identical or widened contract passes, and each kind of break is caught.
func TestToolContractsCompatibleCatchesBreaks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	current := loadSnapshots(t, filepath.Join("testdata", "tools"))
	if len(current) != 16 {
		t.Fatalf("%d snapshots, want 16", len(current))
	}
	for name, s := range current {
		b, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	baseline := loadSnapshots(t, dir)
	if p := incompatibilities(baseline, current); len(p) != 0 {
		t.Fatalf("a contract is incompatible with itself: %v", p)
	}

	tests := []struct {
		name   string
		change func(map[string]map[string]any)
		want   string // "" means still compatible
	}{
		{"a description changes", func(c map[string]map[string]any) { c["get_profile"]["description"] = "Something else." }, ""},
		{"an optional input is added", func(c map[string]map[string]any) {
			props(c["list_movements"], "inputSchema")["verbose"] = map[string]any{"type": "boolean"}
		}, ""},
		{"an output field is added", func(c map[string]map[string]any) {
			props(c["get_profile"], "outputSchema")["locale"] = map[string]any{"type": "string"}
		}, ""},
		{"an enum value is added", func(c map[string]map[string]any) {
			units := props(c["get_profile"], "outputSchema")["units"].(map[string]any)
			units["enum"] = append(units["enum"].([]any), "st")
		}, ""},
		{"a field becomes nullable", func(c map[string]map[string]any) {
			props(c["get_profile"], "outputSchema")["body"].(map[string]any)["type"] = []any{"null", "string"}
		}, ""},
		{"a required input becomes optional", func(c map[string]map[string]any) {
			c["get_workout"]["inputSchema"].(map[string]any)["required"] = []any{}
		}, ""},

		{"a tool is removed", func(c map[string]map[string]any) { delete(c, "get_profile") }, "get_profile: the tool was removed"},
		{"an output field is removed", func(c map[string]map[string]any) { delete(props(c["get_profile"], "outputSchema"), "timezone") },
			"get_profile: outputSchema.timezone was removed"},
		{"a nested output field is removed", func(c map[string]map[string]any) {
			set := props(c["get_workout"], "outputSchema")["performances"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)["sets"]
			delete(set.(map[string]any)["items"].(map[string]any)["properties"].(map[string]any), "load")
		}, "get_workout: outputSchema.performances[].sets[].load was removed"},
		{"an input field is removed", func(c map[string]map[string]any) { delete(props(c["list_recent_workouts"], "inputSchema"), "limit") },
			"list_recent_workouts: inputSchema.limit was removed"},
		{"an optional input becomes required", func(c map[string]map[string]any) {
			c["list_recent_workouts"]["inputSchema"].(map[string]any)["required"] = []any{"limit"}
		}, "list_recent_workouts: inputSchema.limit became required"},
		{"a new required input", func(c map[string]map[string]any) {
			in := c["list_movements"]["inputSchema"].(map[string]any)
			in["properties"].(map[string]any)["who"] = map[string]any{"type": "string"}
			in["required"] = []any{"who"}
		}, "list_movements: inputSchema.who became required"},
		{"an enum value is removed", func(c map[string]map[string]any) {
			units := props(c["get_profile"], "outputSchema")["units"].(map[string]any)
			units["enum"] = []any{"kg"}
		}, `get_profile: outputSchema.units lost enum value "lb"`},
		{"a field is retyped", func(c map[string]map[string]any) {
			props(c["get_profile"], "outputSchema")["body"].(map[string]any)["type"] = "integer"
		}, `get_profile: outputSchema.body lost type "string"`},
		{"a field is no longer nullable", func(c map[string]map[string]any) {
			props(c["get_workout"], "outputSchema")["notes"].(map[string]any)["type"] = "string"
		}, `get_workout: outputSchema.notes lost type "null"`},
		{"an output field becomes optional", func(c map[string]map[string]any) {
			movement := props(c["get_workout"], "outputSchema")["performances"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)["movement"]
			movement.(map[string]any)["required"] = []any{"name", "laterality", "rep_unit", "library"}
		}, "get_workout: outputSchema.performances[].movement.id is no longer always present"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			changed := loadSnapshots(t, dir) // a fresh copy to break
			tt.change(changed)
			got := incompatibilities(baseline, changed)
			var want []string
			if tt.want != "" {
				want = []string{tt.want}
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("incompatibilities (-want +got):\n%s", diff)
			}
		})
	}
}

func props(snapshot map[string]any, schema string) map[string]any {
	return snapshot[schema].(map[string]any)["properties"].(map[string]any)
}

// loadSnapshots reads every <tool>.json in dir.
func loadSnapshots(t *testing.T, dir string) map[string]map[string]any {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var s map[string]any
		if err := json.Unmarshal(b, &s); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		out[strings.TrimSuffix(filepath.Base(f), ".json")] = s
	}
	return out
}

// incompatibilities lists every way current breaks a client of baseline.
func incompatibilities(baseline, current map[string]map[string]any) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(baseline)) {
		cur, ok := current[name]
		if !ok {
			out = append(out, name+": the tool was removed")
			continue
		}
		for _, schema := range []string{"inputSchema", "outputSchema"} {
			old, _ := baseline[name][schema].(map[string]any)
			now, _ := cur[schema].(map[string]any)
			compareSchema(name+": "+schema, old, now, schema == "inputSchema", &out)
		}
	}
	return out
}

// compareSchema walks old and now together. Properties may be added, types
// and enum values may be added, and inputs may become optional; nothing may
// be taken away, no output that was always present may become optional, and
// no input may become required.
func compareSchema(path string, old, now map[string]any, input bool, out *[]string) {
	if old == nil {
		return
	}
	if now == nil {
		*out = append(*out, path+" was removed")
		return
	}
	for _, typ := range stringsOf(old["type"]) {
		if !slices.Contains(stringsOf(now["type"]), typ) {
			*out = append(*out, fmt.Sprintf("%s lost type %q", path, typ))
		}
	}
	if oldEnum, ok := old["enum"].([]any); ok {
		nowEnum, _ := now["enum"].([]any)
		for _, v := range oldEnum {
			if !slices.ContainsFunc(nowEnum, func(w any) bool { return fmt.Sprint(w) == fmt.Sprint(v) }) {
				*out = append(*out, fmt.Sprintf("%s lost enum value %q", path, fmt.Sprint(v)))
			}
		}
	}
	oldProps, _ := old["properties"].(map[string]any)
	nowProps, _ := now["properties"].(map[string]any)
	for _, k := range slices.Sorted(maps.Keys(oldProps)) {
		o, _ := oldProps[k].(map[string]any)
		n, ok := nowProps[k].(map[string]any)
		if !ok {
			*out = append(*out, path+"."+k+" was removed")
			continue
		}
		compareSchema(path+"."+k, o, n, input, out)
	}
	oldRequired, nowRequired := stringsOf(old["required"]), stringsOf(now["required"])
	if input {
		for _, k := range nowRequired {
			if !slices.Contains(oldRequired, k) {
				*out = append(*out, path+"."+k+" became required")
			}
		}
	} else {
		for _, k := range oldRequired {
			if _, kept := nowProps[k]; kept && !slices.Contains(nowRequired, k) {
				*out = append(*out, path+"."+k+" is no longer always present")
			}
		}
	}
	if o, ok := old["items"].(map[string]any); ok {
		n, _ := now["items"].(map[string]any)
		compareSchema(path+"[]", o, n, input, out)
	}
	if o, ok := old["additionalProperties"].(map[string]any); ok {
		n, _ := now["additionalProperties"].(map[string]any)
		compareSchema(path+"{}", o, n, input, out)
	}
}

// stringsOf reads a schema's "type" or "required": a string or a list of them.
func stringsOf(v any) []string {
	switch v := v.(type) {
	case string:
		return []string{v}
	case []any:
		var out []string
		for _, e := range v {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
