package training

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
)

// words splits a name into its lowercase words: runs of letters and digits.
func words(s string) []string {
	return strings.FieldsFunc(Key(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// CheckQuery refuses a query that has no letters or digits, such as "💪",
// which MatchesQuery would let match every name. An empty query is no query.
func CheckQuery(query string) *Error {
	if query != "" && len(words(query)) == 0 {
		return Invalid("query", quoteShort(query)+" has no letters or digits to match").
			WithHint("give a word from the name, or omit query")
	}
	return nil
}

// MatchesQuery reports whether every word of query begins a word of one of
// names: "db split" matches "RFE DB Split Squat", and "chin" does not match
// "Machine". Words are compared as matchWords reads them, and two words of
// either may read as one ("pull down" matches "Lat Pulldown"), so a
// novice's "squats", "dumbbell curl" or "lat pull down" finds the library's
// name (decision 0063). The query is tried as typed and in the library's words
// for it (readings), so another reading only adds matches. A query with no
// words (CheckQuery) matches anything.
func MatchesQuery(query string, names ...string) bool {
	qs := readings(query)
	if len(qs[0]) == 0 {
		return true
	}
	for _, name := range names {
		w := nameWords(name)
		if len(w) > 0 && slices.ContainsFunc(qs, func(q []string) bool { return allBegin(q, w) }) {
			return true
		}
	}
	return false
}

// allBegin reports whether each of q, alone or joined to the next, begins
// one of w.
func allBegin(q, w []string) bool {
	if len(q) == 0 {
		return true
	}
	begins := func(s string) bool {
		return slices.ContainsFunc(w, func(nw string) bool { return strings.HasPrefix(nw, s) })
	}
	return begins(q[0]) && allBegin(q[1:], w) || len(q) > 1 && begins(q[0]+q[1]) && allBegin(q[2:], w)
}

// spellings are words the library spells another way, and queryPhrases are
// a query's whole phrases it names another way.
var (
	spellings    = map[string]string{"dumbbell": "db", "barbell": "bb", "lateral": "lat", "kb": "kettlebell", "flye": "fly"}
	queryPhrases = strings.NewReplacer("romanian deadlift", "rdl", "overhead press", "shoulder press", "military press", "shoulder press",
		"dumbbell bench press", "db press", "db bench press", "db press", "dumbbell bench", "db press", "db bench", "db press")
)

// everydayWords are the everyday words for cardio that begin no word of the
// entry they mean, and that entry's own words (decision 0071). Unlike
// queryPhrases they match whole words, so "cycle" leaves "bicycle" alone. Keys
// are one or two words as matchWords gives them: singular, so "lengths" is here
// as "length".
var everydayWords = map[string][]string{
	"spin bike":     {"stationary", "bike"},
	"exercise bike": {"stationary", "bike"},
	"cycle":         {"stationary", "bike"},
	"assault bike":  {"air", "bike"},
	"fan bike":      {"air", "bike"},
	"airdyne":       {"air", "bike"},
	"bike ride":     {"outdoor", "ride"},
	"cycling":       {"outdoor", "ride"},
	"rower":         {"rowing", "machine"},
	"erg":           {"rowing", "machine"}, // as typed it begins Ski Erg's
	"ski machine":   {"ski", "erg"},
	"jog":           {"run"},
	"road run":      {"outdoor", "run"},
	"uphill walk":   {"incline", "walk"},
	"hike":          {"outdoor", "walk"},
	"stairmaster":   {"stair", "climber"},
	"stepper":       {"stair", "climber"},
	"cross trainer": {"elliptical"},
	"swimming":      {"swim"},
	"length":        {"swim"},
	"skipping":      {"jump", "rope"},
	"skip rope":     {"jump", "rope"},
}

// readings are the ways to read a query, each as its matchWords: as typed
// first, then with queryPhrases renamed, then with everydayWords renamed.
func readings(query string) [][]string {
	typed := matchWords(query)
	qs := [][]string{typed}
	if p := queryPhrases.Replace(Key(query)); p != Key(query) {
		qs = append(qs, matchWords(p))
	}
	if e := inLibraryWords(typed); !slices.Equal(e, typed) {
		qs = append(qs, e)
	}
	return qs
}

// inLibraryWords is w with its everydayWords renamed, two words before one.
func inLibraryWords(w []string) []string {
	var out []string
	for i := 0; i < len(w); i++ {
		if i+1 < len(w) {
			if named, ok := everydayWords[w[i]+" "+w[i+1]]; ok {
				out = append(out, named...)
				i++
				continue
			}
		}
		if named, ok := everydayWords[w[i]]; ok {
			out = append(out, named...)
			continue
		}
		out = append(out, w[i])
	}
	return out
}

// nameWords is a name's words as a query word may begin them: as matching
// reads them, each with the next joined on, and as written, so "dumb" still
// begins Dumbbell and matches only widen.
func nameWords(name string) []string {
	w := matchWords(name)
	for i := range len(w) - 1 {
		w = append(w, w[i]+w[i+1])
	}
	return append(w, words(name)...)
}

// matchWords is s's words as matching reads them: singular, and spelled as
// the library spells them.
func matchWords(s string) []string {
	w := words(s)
	for i, x := range w {
		switch {
		case len(x) > 4 && (strings.HasSuffix(x, "ches") || strings.HasSuffix(x, "shes") || strings.HasSuffix(x, "sses") || strings.HasSuffix(x, "xes")):
			x = x[:len(x)-2]
		case len(x) > 2 && strings.HasSuffix(x, "s") && !strings.HasSuffix(x, "ss"):
			x = x[:len(x)-1]
		}
		if s, ok := spellings[x]; ok {
			x = s
		}
		w[i] = x
	}
	return w
}

// Limit checks a list's limit input: 1–max, and def when n is 0 (absent).
func Limit(field string, n, def, maxN int) (int, *Error) {
	if n == 0 {
		return def, nil
	}
	if n < 1 || n > maxN {
		return 0, Invalid(field, fmt.Sprintf("must be from 1 to %d, not %d", maxN, n)).
			WithHint(fmt.Sprintf("give a number from 1 to %d, or 0 or leave it out for %d", maxN, def))
	}
	return n, nil
}

// Page is the page of items that skips offset of them and holds at most
// limit (decisions 0060, 0065). An offset at or past the end is an empty
// page; a negative one is invalid_input.
func Page[T any](items []T, limit, offset int) ([]T, *Error) {
	if offset < 0 {
		return nil, Invalid("offset", fmt.Sprintf("must be 0 or more, not %d", offset)).
			WithHint("give how many matches to skip: 0 for the first page, then how many have been shown")
	}
	from := min(offset, len(items))
	return items[from:min(from+limit, len(items))], nil
}

// ProgressionQuery is what get_progression asks for (design §7.4): one
// movement by id or name, or a library family.
type ProgressionQuery struct {
	MovementID string
	Name       string
	Family     string
	Limit      int    // 0 means the default
	Since      string // a local date; "" means from the start
}

// Scope says whether a progression covers one movement or a family.
type Scope string

// The progression scopes.
const (
	ScopeMovement Scope = "movement"
	ScopeFamily   Scope = "family"
)

// Scopes lists every Scope, in the order schemas show them.
var Scopes = []Scope{ScopeMovement, ScopeFamily}

// Progression is a checked progression query: the movements whose
// performances it covers.
type Progression struct {
	Scope     Scope
	Family    *string    // the family asked for, or the movement's; nil for an unlinked movement
	Movements []Movement // in the user's order
	Limit     int
	Since     string
}

// Bounds on a progression's length.
const (
	DefaultProgression = 10
	MaxProgression     = 100
)

// PlanProgression checks a progression query and finds the movements it
// covers (UX §5.5): a movement by id, or by any of its names; or a family,
// which is every live movement linked to a library entry in it. Unlinked
// movements belong to no family.
func PlanProgression(q ProgressionQuery, ms Movements, lib *Library) (Progression, *Error) {
	given := 0
	for _, s := range []string{q.MovementID, q.Name, q.Family} {
		if s != "" {
			given++
		}
	}
	if given != 1 {
		return Progression{}, Invalid("", "give exactly one of movement_id, name or family").
			WithHint("movement_id or name for one of your movements, as list_movements shows them, " +
				"or family for a library family, as search_library shows them")
	}
	limit, err := Limit("limit", q.Limit, DefaultProgression, MaxProgression)
	if err != nil {
		return Progression{}, err
	}
	if q.Since != "" {
		if d, perr := time.Parse(time.DateOnly, q.Since); perr != nil || d.Format(time.DateOnly) != q.Since {
			return Progression{}, Invalid("since", fmt.Sprintf("%s is not a date in the form YYYY-MM-DD", quoteShort(q.Since))).
				WithHint("write it as YYYY-MM-DD, such as 2026-10-01")
		}
	}
	p := Progression{Scope: ScopeMovement, Limit: limit, Since: q.Since}
	switch {
	case q.MovementID != "":
		if err := CheckID(KindMovement, q.MovementID); err != nil {
			return Progression{}, err.At("movement_id")
		}
		m, ok := ms.byID(q.MovementID)
		if !ok {
			return Progression{}, NotFound("movement_id", "you have no movement with that id").
				WithHint("list_movements shows your movements and their ids")
		}
		p.Movements = []Movement{m}
	case q.Name != "":
		m, ok := ms.byID(ms.Aliases[Key(q.Name)])
		if !ok {
			return Progression{}, NotFound("name", fmt.Sprintf("%s is not a name of any of your movements", quoteShort(strings.TrimSpace(q.Name)))).
				WithHint("list_movements shows your movements and their aliases")
		}
		p.Movements = []Movement{m}
	default:
		if !slices.Contains(lib.Families(), q.Family) {
			return Progression{}, Invalid("family", fmt.Sprintf("%s is not a library family", quoteShort(q.Family))).
				WithHint("search_library shows each entry's family")
		}
		p.Scope, p.Family, p.Movements = ScopeFamily, new(q.Family), []Movement{}
		for _, m := range ms.List {
			if e, ok := lib.ByID(m.LibraryID); ok && m.LibraryID != "" && e.Family == q.Family {
				p.Movements = append(p.Movements, m)
			}
		}
		return p, nil
	}
	if e, ok := lib.ByID(p.Movements[0].LibraryID); ok && p.Movements[0].LibraryID != "" {
		p.Family = new(e.Family)
	}
	return p, nil
}

// MovementSummary is one of the user's movements with every alias it has
// and how much it has been done.
type MovementSummary struct {
	Movement
	Aliases          []string // every name that resolves to it, its own included, as written
	PerformanceCount int
	LastPerformedOn  string // "" when never
}

// Bounds on a list of the user's movements (design §7.4 list_movements).
const (
	DefaultMovementList = 50
	MaxMovementList     = 100
)

// ListMovements filters the user's movements by query, which matches a
// name or an alias (MatchesQuery), sorts them by name, and returns the
// first limit of them (0: DefaultMovementList) with how many match in all.
// A movement's own name is not listed among its aliases. A query with no
// words, or a limit outside 1–MaxMovementList, is invalid_input.
func ListMovements(rows []MovementSummary, query string, limit, offset int) (page []MovementSummary, total int, err *Error) {
	if err := CheckQuery(query); err != nil {
		return nil, 0, err
	}
	limit, err = Limit("limit", limit, DefaultMovementList, MaxMovementList)
	if err != nil {
		return nil, 0, err
	}
	out := []MovementSummary{}
	for _, r := range rows {
		if !MatchesQuery(query, append([]string{r.Name}, r.Aliases...)...) {
			continue
		}
		r.Aliases = otherNames(r.Name, r.Aliases)
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b MovementSummary) int { return cmp.Compare(Key(a.Name), Key(b.Name)) })
	page, err = Page(out, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	return page, len(out), nil
}

// otherNames is aliases without the ones that are name itself.
func otherNames(name string, aliases []string) []string {
	out := []string{}
	for _, a := range aliases {
		if Key(a) != Key(name) {
			out = append(out, a)
		}
	}
	return out
}

// LinkedMovement is what link_movement stores and echoes: the movement as
// reads return it, with its other names.
type LinkedMovement struct {
	MovementBrief
	Aliases []string `json:"aliases" jsonschema:"the movement's other names, which resolve to it like its name"`
}

// Linked is the movement as link_movement echoes it.
func (s MovementSummary) Linked(lib *Library) LinkedMovement {
	return LinkedMovement{MovementBrief: s.Brief(lib), Aliases: otherNames(s.Name, s.Aliases)}
}

// LinkPlan is a planned link_movement.
type LinkPlan struct {
	Movement Movement // after the change
	Record   LinkedMovement
	Effects  []string
	Warnings []string
}

// PlanLink decides a link_movement (design §5.6): libraryID nil unlinks. A
// movement with no performances takes the entry's rep unit and laterality,
// which is how an import-created unlinked movement is corrected; one with
// history keeps its own and is warned about any difference. Sharing an
// entry with another of the user's movements is allowed, with a warning.
// rows are all the user's movements. Error fields are the tool's input names.
func PlanLink(movementID string, libraryID *string, rows []MovementSummary, lib *Library) (LinkPlan, *Error) {
	if err := CheckID(KindMovement, movementID); err != nil {
		return LinkPlan{}, err.At("movement_id")
	}
	i := slices.IndexFunc(rows, func(r MovementSummary) bool { return r.ID == movementID })
	if i < 0 {
		return LinkPlan{}, NotFound("movement_id", "you have no movement with that id").
			WithHint("list_movements shows your movements and their ids")
	}
	row := rows[i]
	before, m := row.Movement, row.Movement
	var p LinkPlan
	if libraryID == nil {
		m.LibraryID = ""
		if before.LibraryID == "" {
			p.Effects = []string{"Leaves " + m.Name + " unlinked"}
		} else {
			p.Effects = []string{fmt.Sprintf("Unlinks %s from library %s", m.Name, before.LibraryID)}
		}
	} else {
		if *libraryID == "" {
			return LinkPlan{}, Invalid("library_id", "give a library entry id, or null to unlink")
		}
		entry, ok := lib.ByID(*libraryID)
		if !ok {
			return LinkPlan{}, Invalid("library_id", fmt.Sprintf("there is no library entry %q", *libraryID)).
				WithHint("search_library finds entries and their ids")
		}
		m.LibraryID = entry.ID
		switch before.LibraryID {
		case "":
			p.Effects = []string{fmt.Sprintf("Links %s to library %s", m.Name, entry.ID)}
		case entry.ID:
			p.Effects = []string{fmt.Sprintf("Keeps %s linked to library %s", m.Name, entry.ID)}
		default:
			p.Effects = []string{fmt.Sprintf("Relinks %s from library %s to %s", m.Name, before.LibraryID, entry.ID)}
		}
		switch {
		case row.PerformanceCount == 0:
			m.RepUnit, m.Laterality = entry.RepUnit, entry.Laterality
			if m.Laterality != before.Laterality {
				p.Effects = append(p.Effects, fmt.Sprintf("Takes laterality %s from %s (was %s)", m.Laterality, entry.ID, before.Laterality))
			}
			if m.RepUnit != before.RepUnit {
				p.Effects = append(p.Effects, fmt.Sprintf("Takes rep unit %s from %s (was %s)", m.RepUnit, entry.ID, before.RepUnit))
			}
		case m.RepUnit != entry.RepUnit || m.Laterality != entry.Laterality:
			p.Warnings = append(p.Warnings, fmt.Sprintf("%s has history, so it stays %s and counting %s; %s is %s and counts %s",
				m.Name, m.Laterality, m.RepUnit, entry.ID, entry.Laterality, entry.RepUnit))
		}
		for _, other := range rows {
			if other.ID != m.ID && other.LibraryID == entry.ID {
				p.Warnings = append(p.Warnings, fmt.Sprintf("%s (%s) also links to %s: two movements now share the entry, so names matching it will be ambiguous",
					other.Name, other.ID, entry.ID))
			}
		}
	}
	p.Movement = m
	row.Movement = m
	p.Record = row.Linked(lib)
	return p, nil
}
