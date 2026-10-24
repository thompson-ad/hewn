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
// that resolves by alias or library, or a movement to create.
type MovementRef struct {
	ID     string          `json:"id,omitzero" jsonschema:"one of the user's movement ids (mov_…)"`
	Name   string          `json:"name,omitzero" jsonschema:"a name: matched against the user's aliases, then the library"`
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
)

// Resolution is the outcome of resolving a MovementRef.
type Resolution struct {
	Status     ResolveStatus
	Movement   Movement   // the existing movement, or the planned one (no ID)
	Candidates []Movement // when ambiguous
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
// error here: the import plans an unlinked movement, a recap refuses.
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
		return resolveName(ref.Name, ms, lib)
	default:
		return resolveCreate(*ref.Create, ms, lib, defaults)
	}
}

func resolveName(name string, ms Movements, lib *Library) (Resolution, *Error) {
	key := Key(name)
	if key == "" {
		return Resolution{}, Invalid("name", "the name is empty").WithHint("give the movement's name as the user says it, or its {id}")
	}
	if id, ok := ms.Aliases[key]; ok {
		if m, ok := ms.byID(id); ok {
			return Resolution{Status: ResolvedAlias, Movement: m}, nil
		}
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
	var r Resolution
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
		r = Resolution{Status: ResolvedLibraryNew, Movement: planLinked(entry, c.Name)}
	} else {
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
		r = Resolution{Status: ResolvedUnlinkedNew, Movement: m}
	}
	if id, taken := ms.Aliases[Key(r.Movement.Name)]; taken {
		owner, _ := ms.byID(id)
		return Resolution{}, Conflict("create.name", fmt.Sprintf("%q already names your movement %s (%s)", r.Movement.Name, owner.Name, id)).
			WithHint(fmt.Sprintf("pass {id: %q} to use it, or choose another name", id))
	}
	return r, nil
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
