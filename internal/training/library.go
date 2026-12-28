package training

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
)

// LibraryMovement is one entry of the shared, read-only movement library
// (docs/movement-schema.md). It supplies metadata; it never owns history.
type LibraryMovement struct {
	ID                string      `json:"id" jsonschema:"stable slug; link_movement and create.library_id take it"`
	Name              string      `json:"name" jsonschema:"display name"`
	SourceName        string      `json:"source_name,omitzero" jsonschema:"the original name, when the name was cleaned; names match it too"`
	BodyRegion        string      `json:"body_region" jsonschema:"coarse grouping: arms, back, cardio, chest, core, legs or shoulders"`
	PrimaryMuscles    []string    `json:"primary_muscles" jsonschema:"muscles the movement is chosen for"`
	SecondaryMuscles  []string    `json:"secondary_muscles" jsonschema:"muscles that meaningfully assist"`
	MovementPattern   string      `json:"movement_pattern" jsonschema:"biomechanical category, such as hinge, squat or vertical_pull"`
	Family            string      `json:"family" jsonschema:"substitution group: movements in one family fill the same slot"`
	Equipment         []Equipment `json:"equipment" jsonschema:"everything the movement needs; bodyweight alone when nothing is needed"`
	Mechanic          string      `json:"mechanic" jsonschema:"compound or isolation"`
	Laterality        Laterality  `json:"laterality" jsonschema:"unilateral movements are recorded per side"`
	ResistanceProfile string      `json:"resistance_profile" jsonschema:"where in the range tension is highest: lengthened, mid, shortened or even"`
	FatigueCost       string      `json:"fatigue_cost" jsonschema:"systemic cost: low, medium or high"`
	SkillDemand       string      `json:"skill_demand" jsonschema:"technical barrier: low, medium or high"`
	RepRangeFit       []int       `json:"rep_range_fit" jsonschema:"a sensible dosing window, inclusive: [low, high]"`
	RepUnit           MeasureUnit `json:"rep_unit" jsonschema:"what its sets count"`
	LoadProgression   string      `json:"load_progression" jsonschema:"how load advances: microloadable, fixed_increments, loadable_bodyweight or bodyweight_only"`
	CautionTags       []string    `json:"caution_tags" jsonschema:"screening flags for injuries and constraints; empty when none"`
	ClientDemo        string      `json:"client_demo" jsonschema:"demo video URL; empty when the entry has none"`
}

// Brief is the part of the entry a read returns with a movement.
func (m LibraryMovement) Brief() LibraryBrief {
	return LibraryBrief{
		ID:              m.ID,
		Name:            m.Name,
		Family:          m.Family,
		Equipment:       nonNil(m.Equipment),
		DemoURL:         m.ClientDemo,
		LoadProgression: m.LoadProgression,
		CautionTags:     nonNil(m.CautionTags),
	}
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// UsableWith reports whether every piece of equipment m needs is available;
// bodyweight always is.
func UsableWith(m LibraryMovement, available []Equipment) bool {
	for _, e := range m.Equipment {
		if e != "bodyweight" && !slices.Contains(available, e) {
			return false
		}
	}
	return true
}

// Library is the loaded movement library with its indexes.
type Library struct {
	version   string
	movements []LibraryMovement
	byID      map[string]int
	byKey     map[string]int // Key(name) and Key(source_name) → index
	families  []string
	patterns  []string
}

//go:embed library.json
var libraryJSON []byte

// LoadLibrary parses the embedded library once per process.
var LoadLibrary = sync.OnceValues(func() (*Library, error) { return ParseLibrary(libraryJSON) })

// ParseLibrary parses and validates a library document (design §5.8): the
// schema version is 1.x; ids are unique; no two entries share a Key of their
// name or source name; equipment, laterality and rep_unit are known values.
func ParseLibrary(data []byte) (*Library, error) {
	var doc struct {
		SchemaVersion string            `json:"schema_version"`
		Generated     string            `json:"generated"`
		MovementCount *int              `json:"movement_count"`
		Movements     []LibraryMovement `json:"movements"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("library: %w", err)
	}
	if !strings.HasPrefix(doc.SchemaVersion, "1.") {
		return nil, fmt.Errorf("library: schema_version %q is not 1.x", doc.SchemaVersion)
	}
	if doc.MovementCount != nil && *doc.MovementCount != len(doc.Movements) {
		return nil, fmt.Errorf("library: movement_count is %d but there are %d movements", *doc.MovementCount, len(doc.Movements))
	}
	lib := &Library{
		version:   doc.SchemaVersion + "+" + doc.Generated,
		movements: doc.Movements,
		byID:      map[string]int{},
		byKey:     map[string]int{},
	}
	families, patterns := map[string]bool{}, map[string]bool{}
	for i, m := range doc.Movements {
		if m.ID == "" {
			return nil, fmt.Errorf("library: an entry has no id (entry %d)", i)
		}
		if _, dup := lib.byID[m.ID]; dup {
			return nil, fmt.Errorf("library: id %q appears twice", m.ID)
		}
		lib.byID[m.ID] = i
		for _, e := range m.Equipment {
			if !slices.Contains(EquipmentValues, e) {
				return nil, fmt.Errorf("library: %s: unknown equipment %q", m.ID, e)
			}
		}
		if !slices.Contains(Lateralities, m.Laterality) {
			return nil, fmt.Errorf("library: %s: unknown laterality %q", m.ID, m.Laterality)
		}
		if !slices.Contains(MeasureUnits, m.RepUnit) {
			return nil, fmt.Errorf("library: %s: unknown rep_unit %q", m.ID, m.RepUnit)
		}
		for _, name := range []string{m.Name, m.SourceName} {
			if name == "" {
				continue
			}
			k := Key(name)
			if j, taken := lib.byKey[k]; taken && j != i {
				return nil, fmt.Errorf("library: %q (%s) and %q (%s) share the key %q", name, m.ID, doc.Movements[j].Name, doc.Movements[j].ID, k)
			}
			lib.byKey[k] = i
		}
		families[m.Family] = true
		patterns[m.MovementPattern] = true
	}
	lib.families = slices.Sorted(maps.Keys(families))
	lib.patterns = slices.Sorted(maps.Keys(patterns))
	return lib, nil
}

// Version is "<schema_version>+<generated>", e.g. 1.3.0+2026-12-28.
func (l *Library) Version() string { return l.version }

// Len is the number of entries.
func (l *Library) Len() int { return len(l.movements) }

// All is every entry, in file order. Callers must not modify it.
func (l *Library) All() []LibraryMovement { return l.movements }

// Families lists the family values, sorted.
func (l *Library) Families() []string { return l.families }

// ByID finds an entry by id.
func (l *Library) ByID(id string) (LibraryMovement, bool) {
	i, ok := l.byID[id]
	if !ok {
		return LibraryMovement{}, false
	}
	return l.movements[i], true
}

// Match finds the entry whose name or source name has the same Key as name.
func (l *Library) Match(name string) (LibraryMovement, bool) {
	i, ok := l.byKey[Key(name)]
	if !ok {
		return LibraryMovement{}, false
	}
	return l.movements[i], true
}

// MovementPatterns lists the movement_pattern values, sorted.
func (l *Library) MovementPatterns() []string { return l.patterns }

// LibraryFilter narrows a library search (design §7.4 search_library). Every
// field given must hold.
type LibraryFilter struct {
	Query              string      // every word begins a word of the name or source name
	Family             string      // exactly this family
	MovementPattern    string      // exactly this pattern
	UsesEquipment      Equipment   // needs this
	AvailableEquipment []Equipment // needs nothing else (UsableWith)
}

// Search returns the entries that pass every filter: an entry whose name is
// the query itself first (as MatchesQuery reads both), then the fewest words,
// then by name, so the plain entry leads its variants. An unknown family or movement
// pattern is invalid_input naming the known ones, and so is a query with no
// words (CheckQuery).
func (l *Library) Search(f LibraryFilter) ([]LibraryMovement, *Error) {
	if err := CheckQuery(f.Query); err != nil {
		return nil, err
	}
	if f.Family != "" && !slices.Contains(l.families, f.Family) {
		return nil, Invalid("family", fmt.Sprintf("%q is not a library family: use one of %s", f.Family, strings.Join(l.families, ", ")))
	}
	if f.MovementPattern != "" && !slices.Contains(l.patterns, f.MovementPattern) {
		return nil, Invalid("movement_pattern", fmt.Sprintf("%q is not a library movement pattern: use one of %s", f.MovementPattern, strings.Join(l.patterns, ", ")))
	}
	var out []LibraryMovement
	for _, m := range l.movements {
		switch {
		case f.Family != "" && m.Family != f.Family,
			f.MovementPattern != "" && m.MovementPattern != f.MovementPattern,
			f.UsesEquipment != "" && !slices.Contains(m.Equipment, f.UsesEquipment),
			f.AvailableEquipment != nil && !UsableWith(m, f.AvailableEquipment),
			!MatchesQuery(f.Query, m.Name, m.SourceName):
			continue
		}
		out = append(out, m)
	}
	exact := strings.Join(matchWords(f.Query), " ")
	slices.SortStableFunc(out, func(a, b LibraryMovement) int {
		ae, be := strings.Join(matchWords(a.Name), " ") == exact, strings.Join(matchWords(b.Name), " ") == exact
		switch {
		case ae && !be:
			return -1
		case be && !ae:
			return 1
		}
		return cmp.Or(cmp.Compare(len(words(a.Name)), len(words(b.Name))), strings.Compare(Key(a.Name), Key(b.Name)))
	})
	return out, nil
}
