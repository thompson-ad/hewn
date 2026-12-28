package training

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

var keyReplacer = strings.NewReplacer("–", "-", "—", "-", "‐", "-", "−", "-", "×", "x")

// Key normalises a name for matching (design §5.1): dashes become "-" and
// "×" becomes "x"; the result is lowercased, trimmed, and its whitespace
// runs collapsed to one space. Aliases are unique per user by key.
func Key(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(keyReplacer.Replace(s))), " ")
}

// Movement is one of the user's live movements: the identity history
// attaches to (UX §3). A planned movement has no ID yet.
type Movement struct {
	ID         string
	Name       string
	LibraryID  string // "" when unlinked
	RepUnit    MeasureUnit
	Laterality Laterality
}

// Movements is a snapshot of the user's live movements and their aliases.
type Movements struct {
	List    []Movement
	Aliases map[string]string // Key(alias) → movement id
}

func (ms Movements) byID(id string) (Movement, bool) {
	i := slices.IndexFunc(ms.List, func(m Movement) bool { return m.ID == id })
	if i < 0 {
		return Movement{}, false
	}
	return ms.List[i], true
}

// named is the movement name already means: its own name or an alias.
func (ms Movements) named(name string) (Movement, bool) {
	id, ok := ms.Aliases[Key(name)]
	if !ok {
		return Movement{}, false
	}
	return ms.byID(id)
}

func (ms Movements) linkedTo(libraryID string) []Movement {
	var out []Movement
	for _, m := range ms.List {
		if m.LibraryID == libraryID {
			out = append(out, m)
		}
	}
	return out
}

// Brief is the movement as reads return it, with its library entry's brief
// when it is linked.
func (m Movement) Brief(lib *Library) MovementBrief {
	b := MovementBrief{ID: m.ID, Name: m.Name, Laterality: m.Laterality, RepUnit: m.RepUnit}
	if l, ok := lib.ByID(m.LibraryID); ok && m.LibraryID != "" {
		b.Library = new(l.Brief())
	}
	return b
}

// MovementRef names a movement in an input: exactly one of an id, a name
// that resolves by alias, by a movement the write creates or by library, or a
// movement to create.
type MovementRef struct {
	ID     string          `json:"id,omitzero" jsonschema:"one of the user's movement ids (mov_…)"`
	Name   string          `json:"name,omitzero" jsonschema:"a name: matched against the user's aliases, then the movements this write creates, then the library"`
	Create *MovementCreate `json:"create,omitzero" jsonschema:"a new movement, created only when the write commits"`
}

// MaxName is the longest name a {create} may give a movement, in characters.
const MaxName = 200

// MovementCreate describes a movement to create.
type MovementCreate struct {
	Name       string      `json:"name,omitzero" jsonschema:"defaults to the library entry's name"`
	LibraryID  string      `json:"library_id,omitzero" jsonschema:"library entry to link; rep_unit and laterality then come from it"`
	RepUnit    MeasureUnit `json:"rep_unit,omitzero" jsonschema:"what its sets count; required without library_id unless it can be inferred"`
	Laterality Laterality  `json:"laterality,omitzero" jsonschema:"required without library_id unless it can be inferred"`
}

// ResolveStatus says how a MovementRef resolved (design §5.1).
type ResolveStatus string

// The resolution statuses.
const (
	ResolvedID              ResolveStatus = "id"               // {id}: an existing movement
	ResolvedAlias           ResolveStatus = "alias"            // {name}: an alias of an existing movement
	ResolvedLibraryExisting ResolveStatus = "library_existing" // the one existing movement linked to the matching library entry
	ResolvedLibraryNew      ResolveStatus = "library_new"      // a planned movement linked to a library entry
	ResolvedUnlinkedNew     ResolveStatus = "unlinked_new"     // a planned movement linked to nothing
	ResolvedAmbiguous       ResolveStatus = "ambiguous"        // several existing movements link to the matching entry
	ResolvedUnresolved      ResolveStatus = "unresolved"       // {name} matched nothing; the caller decides
	ResolvedNameUsed        ResolveStatus = "name_used"        // {name}: the library entry it would create has a name the user's Owner has; the caller refuses
	ResolvedClash           ResolveStatus = "clash"            // another reference in the write creates a different movement of the name; the caller refuses
)

// Resolution is the outcome of resolving a MovementRef.
type Resolution struct {
	Status     ResolveStatus
	Movement   Movement   // the existing movement, or the planned one (no ID)
	Candidates []Movement // when ambiguous
	Owner      Movement   // when name_used: the user's movement that has the name
}

// Planned reports whether the resolution creates a movement on commit.
func (r Resolution) Planned() bool {
	return r.Status == ResolvedLibraryNew || r.Status == ResolvedUnlinkedNew
}

// CreateDefaults are what a {create} may leave out because the caller can
// infer it: the import infers the name from the document and the rep unit
// from the slots.
type CreateDefaults struct {
	Name       string
	RepUnit    MeasureUnit
	Laterality Laterality
}

// Resolve resolves ref for the user whose movements are ms (design §5.1).
// Error fields are relative to ref ("id", "create.library_id"); callers put
// them under their own path with Error.Under. An unresolved name is not an
// error here: the import plans an unlinked movement, a recap refuses. Resolve
// knows only the user's movements and the library; a write's references go
// through plannedMovements, which also knows what the write creates.
func Resolve(ref MovementRef, ms Movements, lib *Library, defaults CreateDefaults) (Resolution, *Error) {
	given := 0
	for _, set := range []bool{ref.ID != "", ref.Name != "", ref.Create != nil} {
		if set {
			given++
		}
	}
	if given != 1 {
		return Resolution{}, Invalid("", "give exactly one of id, name or create").
			WithHint("{id} for one of your movements, {name} as the user says it, or {create: {…}} for a new one")
	}
	var (
		r   Resolution
		err *Error
	)
	switch {
	case ref.ID != "":
		if err := CheckID(KindMovement, ref.ID); err != nil {
			return Resolution{}, err.At("id")
		}
		m, ok := ms.byID(ref.ID)
		if !ok {
			return Resolution{}, NotFound("id", "you have no movement with that id").
				WithHint("list_movements shows your movements and their ids")
		}
		return Resolution{Status: ResolvedID, Movement: m}, nil
	case ref.Name != "":
		r, err = resolveName(ref.Name, ms, lib)
	default:
		r, err = resolveCreate(*ref.Create, ms, lib, defaults)
	}
	if err != nil || !r.Planned() {
		return r, err
	}
	// A new movement can't take a name the user already has.
	owner, used := ms.named(r.Movement.Name)
	switch {
	case !used:
		return r, nil
	case ref.Create == nil:
		return Resolution{Status: ResolvedNameUsed, Movement: r.Movement, Owner: owner}, nil
	default:
		return Resolution{}, Conflict("create.name", fmt.Sprintf("%q already names your movement %s (%s)", r.Movement.Name, owner.Name, owner.ID)).
			WithHint(fmt.Sprintf("pass {id: %q} to use it, or choose another name", owner.ID))
	}
}

func resolveName(name string, ms Movements, lib *Library) (Resolution, *Error) {
	if Key(name) == "" {
		return Resolution{}, Invalid("name", "the name is empty").WithHint("give the movement's name as the user says it, or its {id}")
	}
	if m, ok := ms.named(name); ok {
		return Resolution{Status: ResolvedAlias, Movement: m}, nil
	}
	entry, ok := lib.Match(name)
	if !ok {
		return Resolution{Status: ResolvedUnresolved}, nil
	}
	switch linked := ms.linkedTo(entry.ID); len(linked) {
	case 0:
		return Resolution{Status: ResolvedLibraryNew, Movement: planLinked(entry, "")}, nil
	case 1:
		return Resolution{Status: ResolvedLibraryExisting, Movement: linked[0]}, nil
	default:
		return Resolution{Status: ResolvedAmbiguous, Candidates: linked},
			Invalid("name", fmt.Sprintf("%s matches library entry %s, which %d of your movements link to: %s",
				strconv.Quote(name), entry.ID, len(linked), listMovements(linked))).
				WithHint("pass {id: …} with the one this name means")
	}
}

func resolveCreate(c MovementCreate, ms Movements, lib *Library, defaults CreateDefaults) (Resolution, *Error) {
	if n := utf8.RuneCountInString(strings.TrimSpace(c.Name)); n > MaxName {
		return Resolution{}, Invalid("create.name", fmt.Sprintf("the name is %d characters; the limit is %d", n, MaxName)).
			WithHint(fmt.Sprintf("shorten it to %d characters or fewer", MaxName))
	}
	if c.LibraryID != "" {
		entry, ok := lib.ByID(c.LibraryID)
		if !ok {
			return Resolution{}, Invalid("create.library_id", fmt.Sprintf("there is no library entry %q", c.LibraryID)).
				WithHint("search_library finds entries and their ids")
		}
		if c.RepUnit != "" && c.RepUnit != entry.RepUnit {
			return Resolution{}, Invalid("create.rep_unit", fmt.Sprintf("library entry %s counts %s, not %s", entry.ID, entry.RepUnit, c.RepUnit)).
				WithHint("omit rep_unit to take it from the entry")
		}
		if c.Laterality != "" && c.Laterality != entry.Laterality {
			return Resolution{}, Invalid("create.laterality", fmt.Sprintf("library entry %s is %s, not %s", entry.ID, entry.Laterality, c.Laterality)).
				WithHint("omit laterality to take it from the entry")
		}
		switch linked := ms.linkedTo(entry.ID); len(linked) {
		case 0:
		case 1:
			return Resolution{Status: ResolvedLibraryExisting, Movement: linked[0]}, nil
		default:
			return Resolution{}, Invalid("create.library_id", fmt.Sprintf("%d of your movements already link to %s: %s",
				len(linked), entry.ID, listMovements(linked))).WithHint("pass {id: …} with the one you mean")
		}
		return Resolution{Status: ResolvedLibraryNew, Movement: planLinked(entry, c.Name)}, nil
	}
	m := Movement{Name: cmp.Or(strings.TrimSpace(c.Name), defaults.Name), RepUnit: cmp.Or(c.RepUnit, defaults.RepUnit),
		Laterality: cmp.Or(c.Laterality, defaults.Laterality)}
	switch {
	case m.Name == "":
		return Resolution{}, Invalid("create.name", "a name is required when there is no library_id")
	case m.RepUnit == "":
		return Resolution{}, Invalid("create.rep_unit", "rep_unit (reps or seconds) is required when there is no library_id")
	case !slices.Contains(MeasureUnits, m.RepUnit):
		return Resolution{}, Invalid("create.rep_unit", fmt.Sprintf("%q is not reps or seconds", m.RepUnit))
	case m.Laterality == "":
		return Resolution{}, Invalid("create.laterality", "laterality (bilateral, unilateral or alternating) is required when there is no library_id")
	case !slices.Contains(Lateralities, m.Laterality):
		return Resolution{}, Invalid("create.laterality", fmt.Sprintf("%q is not bilateral, unilateral or alternating", m.Laterality))
	}
	return Resolution{Status: ResolvedUnlinkedNew, Movement: m}, nil
}

// planLinked is a movement to create, linked to entry, named name or the
// entry's name.
func planLinked(entry LibraryMovement, name string) Movement {
	return Movement{Name: cmp.Or(strings.TrimSpace(name), entry.Name), LibraryID: entry.ID, RepUnit: entry.RepUnit, Laterality: entry.Laterality}
}

func listMovements(ms []Movement) string {
	parts := make([]string, len(ms))
	for i, m := range ms {
		parts[i] = m.Name + " (" + m.ID + ")"
	}
	return strings.Join(parts, ", ")
}

// Closest is what a name that matches nothing most likely means (decision
// 0063): up to three of the user's movements, by name or alias, then up to
// three library entries, each sharing more than half the words of the name, or
// of another of its readings, as MatchesQuery reads them. Each list is ranked by the words shared, then the
// fewest words, then by name. A library entry one of the listed movements
// links to is that movement, so it isn't listed again.
func Closest(name string, ms Movements, lib *Library) (mine []Movement, entries []LibraryMovement) {
	qs := readings(name)
	if len(qs[0]) == 0 {
		return nil, nil
	}
	// shared is the most words n shares with a reading, 0 when no reading
	// shares more than half of its own.
	shared := func(n string) int {
		w := nameWords(n)
		best := 0
		for _, q := range qs {
			c := 0
			for _, qw := range q {
				if slices.ContainsFunc(w, func(nw string) bool { return strings.HasPrefix(nw, qw) }) {
					c++
				}
			}
			if c > len(q)/2 {
				best = max(best, c)
			}
		}
		return best
	}
	type scored struct {
		name   string
		shared int
	}
	rank := func(a, b scored) int {
		return cmp.Or(cmp.Compare(b.shared, a.shared), cmp.Compare(len(words(a.name)), len(words(b.name))), strings.Compare(Key(a.name), Key(b.name)))
	}

	byID := map[string]scored{}
	for _, m := range ms.List {
		byID[m.ID] = scored{m.Name, shared(m.Name)}
	}
	for alias, id := range ms.Aliases {
		if s, ok := byID[id]; ok {
			byID[id] = scored{s.name, max(s.shared, shared(alias))}
		}
	}
	for _, m := range ms.List {
		if byID[m.ID].shared > 0 {
			mine = append(mine, m)
		}
	}
	slices.SortFunc(mine, func(a, b Movement) int { return rank(byID[a.ID], byID[b.ID]) })
	mine = mine[:min(3, len(mine))]

	var found []LibraryMovement
	for _, e := range lib.movements {
		if s := shared(e.Name); s > 0 && !slices.ContainsFunc(mine, func(m Movement) bool { return m.LibraryID == e.ID }) {
			found = append(found, e)
		}
	}
	slices.SortFunc(found, func(a, b LibraryMovement) int {
		return rank(scored{a.Name, shared(a.Name)}, scored{b.Name, shared(b.Name)})
	})
	return mine, found[:min(3, len(found))]
}

// unmatchedHint is the hint for a name that matches nothing: what Closest
// finds, or the library search when nothing is close.
func unmatchedHint(name string, ms Movements, lib *Library) string {
	mine, entries := Closest(name, ms, lib)
	if len(mine)+len(entries) == 0 {
		return "search_library may know it by another name; or use {create: …} or a movement id"
	}
	var parts []string
	if len(mine) > 0 {
		var s []string
		for _, m := range mine {
			s = append(s, fmt.Sprintf("%s (%s)", m.Name, m.ID))
		}
		parts = append(parts, "your "+strings.Join(s, ", "))
	}
	if len(entries) > 0 {
		var s []string
		for _, e := range entries {
			s = append(s, e.Name)
		}
		parts = append(parts, "the library's "+strings.Join(s, ", "))
	}
	return "maybe " + strings.Join(parts, ", or ") + ": pass the one meant as {id} or its exact {name}, or {create: …} for a new movement"
}

// NameCandidates is what one name that matches nothing most likely means,
// as Closest finds it (decision 0064).
type NameCandidates struct {
	Name      string             `json:"name" jsonschema:"the name as the document writes it"`
	Movements []MovementName     `json:"movements" jsonschema:"the user's movements it may mean, by name or alias, closest first; empty when none is close"`
	Library   []LibraryCandidate `json:"library" jsonschema:"library entries it may mean, closest first, apart from any a listed movement links to; empty when none is close"`
}

// LibraryCandidate is a library entry as a candidate lists it: what tells
// one entry from the next.
type LibraryCandidate struct {
	ID         string      `json:"id" jsonschema:"the library entry's id"`
	Name       string      `json:"name" jsonschema:"the library entry's name"`
	Equipment  []Equipment `json:"equipment" jsonschema:"everything the movement needs"`
	Laterality Laterality  `json:"laterality" jsonschema:"unilateral movements are recorded per side"`
}

// closestCandidates is what Closest finds for name, as an import plan
// lists it.
func closestCandidates(name string, ms Movements, lib *Library) NameCandidates {
	mine, entries := Closest(name, ms, lib)
	c := NameCandidates{Name: name, Movements: []MovementName{}, Library: []LibraryCandidate{}}
	for _, m := range mine {
		c.Movements = append(c.Movements, MovementName{ID: m.ID, Name: m.Name})
	}
	for _, e := range entries {
		c.Library = append(c.Library, LibraryCandidate{ID: e.ID, Name: e.Name, Equipment: nonNil(e.Equipment), Laterality: e.Laterality})
	}
	return c
}

// withClosest is an unmatched name as a warning lists it: followed by its
// candidates, as "Squats (maybe Goblet Squat, Hack Squat, Barbell Back
// Squat)", or alone when nothing is close.
func withClosest(c NameCandidates) string {
	var s []string
	for _, m := range c.Movements {
		s = append(s, "your "+m.Name)
	}
	for _, e := range c.Library {
		s = append(s, e.Name)
	}
	if len(s) == 0 {
		return c.Name
	}
	return c.Name + " (maybe " + strings.Join(s, ", ") + ")"
}
