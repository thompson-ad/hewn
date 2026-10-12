package training

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestEmbeddedLibraryLoads(t *testing.T) {
	t.Parallel()
	lib, err := LoadLibrary()
	if err != nil {
		t.Fatal(err)
	}
	if lib.Len() != 588 {
		t.Errorf("Len = %d, want 588", lib.Len())
	}
	if got := len(lib.Families()); got != 71 {
		t.Errorf("families = %d, want 71", got)
	}
	used := map[Equipment]bool{}
	for _, m := range lib.All() {
		for _, e := range m.Equipment {
			used[e] = true
		}
	}
	if len(used) != 17 || len(EquipmentValues) != 17 {
		t.Errorf("equipment used = %d, vocabulary = %d, want 17 and 17", len(used), len(EquipmentValues))
	}
	for _, e := range EquipmentValues {
		if !used[e] {
			t.Errorf("equipment %s is in the vocabulary but no movement uses it", e)
		}
	}
	if lib.Version() != "1.0.0+2026-07-04" {
		t.Errorf("Version = %q", lib.Version())
	}
	again, _ := LoadLibrary()
	if again != lib {
		t.Error("LoadLibrary loaded twice")
	}
}

func TestLibraryLookups(t *testing.T) {
	t.Parallel()
	lib, err := LoadLibrary()
	if err != nil {
		t.Fatal(err)
	}
	pullUp, ok := lib.ByID("pull-up")
	if !ok || pullUp.Name != "Pull Up" || pullUp.Family != "pull_up" {
		t.Fatalf("ByID(pull-up) = %+v, %v", pullUp, ok)
	}
	if _, ok := lib.ByID("no-such-thing"); ok {
		t.Error("ByID found an unknown id")
	}

	tests := []struct{ name, wantID string }{
		{"Pull Up", "pull-up"},
		{"  pull   UP ", "pull-up"},
		{"Side Plank", "side-plank"},
		{"Copenhagen Plank Hold – Short Lever", "copenhagen-plank-hold-short-lever"},                                                             // en dash keys as a hyphen
		{"Cable D-Handle Gym Pin Style icep Curl (Cable Infront) - Option 2", "cable-d-handle-gym-pin-style-bicep-curl-cable-in-front-option-2"}, // source_name
		{"Not A Lift", ""},
	}
	for _, tt := range tests {
		m, ok := lib.Match(tt.name)
		if tt.wantID == "" {
			if ok {
				t.Errorf("Match(%q) = %s, want no match", tt.name, m.ID)
			}
			continue
		}
		if !ok || m.ID != tt.wantID {
			t.Errorf("Match(%q) = %q, %v, want %q", tt.name, m.ID, ok, tt.wantID)
		}
	}
}

func TestLibraryBrief(t *testing.T) {
	t.Parallel()
	lib, _ := LoadLibrary()
	m, _ := lib.ByID("side-plank")
	want := LibraryBrief{ID: "side-plank", Name: "Side Plank", Family: "side_plank", Equipment: m.Equipment,
		DemoURL: m.ClientDemo, LoadProgression: m.LoadProgression, CautionTags: m.CautionTags}
	if diff := cmp.Diff(want, m.Brief()); diff != "" {
		t.Errorf("Brief (-want +got):\n%s", diff)
	}
	if m.Brief().CautionTags == nil || m.Brief().Equipment == nil {
		t.Error("a brief's lists must be empty, not null")
	}
}

func TestUsableWith(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		equipment []Equipment
		available []Equipment
		want      bool
	}{
		{"bodyweight only, nothing available", []Equipment{"bodyweight"}, nil, true},
		{"all available", []Equipment{"barbell", "box"}, []Equipment{"box", "barbell", "cable"}, true},
		{"one missing", []Equipment{"barbell", "box"}, []Equipment{"barbell"}, false},
		{"bodyweight is always there", []Equipment{"pull_up_bar", "bodyweight"}, []Equipment{"pull_up_bar"}, true},
	}
	for _, tt := range tests {
		if got := UsableWith(LibraryMovement{Equipment: tt.equipment}, tt.available); got != tt.want {
			t.Errorf("%s: UsableWith = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestParseLibraryRefusesBadData(t *testing.T) {
	t.Parallel()
	entry := func(id, name, extra string) string {
		return `{"id":"` + id + `","name":"` + name + `","family":"f","equipment":["barbell"],"laterality":"bilateral","rep_unit":"reps"` + extra + `}`
	}
	doc := func(version string, entries ...string) string {
		return `{"schema_version":"` + version + `","generated":"2026-07-04","movements":[` + strings.Join(entries, ",") + `]}`
	}
	tests := []struct{ name, data, want string }{
		{"not json", "{", "library: "},
		{"schema 2", doc("2.0.0", entry("a", "A", "")), `library: schema_version "2.0.0" is not 1.x`},
		{"duplicate id", doc("1.0.0", entry("a", "A", ""), entry("a", "B", "")), `library: id "a" appears twice`},
		{"names share a key", doc("1.0.0", entry("a", "Pull Up", ""), entry("b", "pull  up", "")), `library: "pull  up" (b) and "Pull Up" (a) share the key "pull up"`},
		{"source name shares a key", doc("1.0.0", entry("a", "A", ""), entry("b", "B", `,"source_name":"a"`)), `library: "a" (b) and "A" (a) share the key "a"`},
		{"unknown equipment", doc("1.0.0", `{"id":"a","name":"A","family":"f","equipment":["spaceship"],"laterality":"bilateral","rep_unit":"reps"}`), `library: a: unknown equipment "spaceship"`},
		{"unknown laterality", doc("1.0.0", `{"id":"a","name":"A","family":"f","equipment":["barbell"],"laterality":"sideways","rep_unit":"reps"}`), `library: a: unknown laterality "sideways"`},
		{"unknown rep unit", doc("1.0.0", `{"id":"a","name":"A","family":"f","equipment":["barbell"],"laterality":"bilateral","rep_unit":"metres"}`), `library: a: unknown rep_unit "metres"`},
		{"empty id", doc("1.0.0", entry("", "A", "")), `library: an entry has no id`},
		{"count disagrees", `{"schema_version":"1.0.0","generated":"x","movement_count":2,"movements":[` + entry("a", "A", "") + `]}`, `library: movement_count is 2 but there are 1 movements`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseLibrary([]byte(tt.data))
			if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
				t.Errorf("ParseLibrary error = %v, want prefix %q", err, tt.want)
			}
		})
	}

	lib, err := ParseLibrary([]byte(doc("1.4.2", entry("a", "A", ""), entry("b", "B", `,"source_name":"B "`))))
	if err != nil {
		t.Fatalf("a valid 1.x library: %v", err)
	}
	if lib.Version() != "1.4.2+2026-07-04" || !slices.Equal(lib.Families(), []string{"f"}) {
		t.Errorf("Version %q, families %v", lib.Version(), lib.Families())
	}
}
