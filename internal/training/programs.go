package training

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxTitle is the longest program title, in characters.
const MaxTitle = 200

// DraftProgram is a parsed program document in program order. The edge
// converts programdoc's output into it, because training imports nothing
// internal.
type DraftProgram struct {
	Title    string // the document's own title; "" if none
	Repeats  bool   // a rotation: the document has no weeks
	Weeks    []DraftWeek
	Sessions []DraftSession
}

// DraftWeek is a week's label metadata.
type DraftWeek struct {
	Number int
	Title  string
	Notes  string // "" if none
}

// DraftSession is a session as written: ordinal, labels and slots. A
// rotation's has week 0, and its day only orders it.
type DraftSession struct {
	Ordinal int
	Week    int
	Day     int
	Title   string // "" if none
	Slots   []DraftSlot
}

// DraftSlot is a slot as written.
type DraftSlot struct {
	Position     int
	Name         string
	Prescription Prescription
	Line         int
}

// NameResolution says which movement a document name means.
type NameResolution struct {
	Name     string      `json:"name" jsonschema:"an exercise name as written in the document"`
	Movement MovementRef `json:"movement" jsonschema:"the movement that name means"`
}

// ImportRequest is everything an import is planned from.
type ImportRequest struct {
	Draft         DraftProgram
	Source        string   // the submitted markdown, kept byte for byte
	ParseWarnings []string // the parser's warnings, rendered with their lines
	Title         string   // overrides the document's title
	Resolutions   []NameResolution
	ResumeAt      *SessionRef // nil means ordinal 1
}

// ActiveProgram is the user's active program, as an import or a position
// needs it.
type ActiveProgram struct {
	ID            string
	Title         string
	ResumeOrdinal int
	Sessions      []SessionState  // in program order
	Repeats       bool            // a rotation (design §5.4)
	Events        []RotationEvent // a rotation's workouts and skips, in any order; nil for a weekly program
}

// ImportPlan is the structural summary an import previews and commits
// (design §7.3). It never lists slots.
type ImportPlan struct {
	Title                  string           `json:"title" jsonschema:"the program's title"`
	Repeats                bool             `json:"repeats" jsonschema:"the program is a rotation: it has no weeks, and its sessions repeat in order and never complete"`
	Weeks                  int              `json:"weeks" jsonschema:"weeks in the program; 0 in a rotation"`
	Sessions               int              `json:"sessions" jsonschema:"sessions in the program"`
	Slots                  int              `json:"slots" jsonschema:"prescribed movements across all sessions"`
	UniqueNames            int              `json:"unique_names" jsonschema:"distinct exercise names in the document"`
	Resolved               ResolvedCounts   `json:"resolved" jsonschema:"how the distinct names resolved"`
	Unlinked               []string         `json:"unlinked" jsonschema:"names that will become movements linked to no library entry"`
	Candidates             []NameCandidates `json:"candidates" jsonschema:"for each name that matches none of the user's movements and no library entry, in the document's order, what it most likely means; a name a resolution makes unlinked is not listed"`
	AliasesToAdd           int              `json:"aliases_to_add" jsonschema:"document names that will become new aliases of the movements they resolved to"`
	ResumeAt               SessionOut       `json:"resume_at" jsonschema:"the session the user resumes at"`
	SessionsMarkedComplete int              `json:"sessions_marked_complete" jsonschema:"sessions before the resume point, which count as completed"`
	Replaces               *ReplacedProgram `json:"replaces" jsonschema:"the active program this one replaces; null when there is none"`
}

// ResolvedCounts counts the document's distinct names by resolution.
type ResolvedCounts struct {
	Alias           int `json:"alias" jsonschema:"names that are already aliases of the user's movements (or were resolved to one by id)"`
	LibraryExisting int `json:"library_existing" jsonschema:"names that match a library entry the user already has one movement linked to"`
	LibraryNew      int `json:"library_new" jsonschema:"names that match a library entry and get a new linked movement"`
	UnlinkedNew     int `json:"unlinked_new" jsonschema:"names that get a new movement linked to no library entry"`
}

// ReplacedProgram is the active program an import deactivates.
type ReplacedProgram struct {
	ID                string `json:"id" jsonschema:"the program's id"`
	Title             string `json:"title" jsonschema:"the program's title"`
	CompletedSessions int    `json:"completed_sessions" jsonschema:"sessions it had completed; for a rotation, in its current pass"`
}

// MovementTarget is the movement a slot or alias will point at: an
// existing movement's ID, or the index of a planned creation (New >= 0).
type MovementTarget struct {
	ID  string
	New int // index into ProgramImport.Create; -1 for an existing movement
}

// PlannedAlias is an alias the commit adds.
type PlannedAlias struct {
	Alias  string
	Target MovementTarget
}

// PlannedSession is a session the commit inserts. A rotation's has week
// and day 0: it is stored with neither.
type PlannedSession struct {
	Ordinal int
	Week    int
	Day     int
	Title   string
	Slots   []PlannedSlot
}

// PlannedSlot is a slot the commit inserts.
type PlannedSlot struct {
	Position     int
	DocumentName string
	Prescription Prescription
	Target       MovementTarget
}

// ProgramImport is a planned import: what the preview shows and everything
// the commit writes.
type ProgramImport struct {
	Plan     ImportPlan
	Effects  []string
	Warnings []string

	Title          string
	Source         string
	Repeats        bool
	ResumeOrdinal  int
	LibraryVersion string
	Weeks          []DraftWeek
	Sessions       []PlannedSession
	Create         []Movement // planned movements, without ids, created in this order
	Aliases        []PlannedAlias
	Replaces       string // the active program's id; "" when there is none
	replaced       string // how far the replaced program had got, in words
}

// docName is one distinct exercise name in a document.
type docName struct {
	key   string
	name  string // as first written
	units []MeasureUnit
	slots []slotAt
}

type slotAt struct {
	session DraftSession
	slot    DraftSlot
}

// PlanImport normalises an import (design §5.3) against the user's
// movements and active program. It is used by the preview and, again inside
// the write transaction, by the commit.
func PlanImport(req ImportRequest, ms Movements, active *ActiveProgram, lib *Library) (ProgramImport, *Error) {
	imp := ProgramImport{Source: req.Source, Repeats: req.Draft.Repeats, LibraryVersion: lib.Version(), Weeks: req.Draft.Weeks, Replaces: ""}
	title := strings.TrimSpace(req.Title)
	if n := utf8.RuneCountInString(title); n > MaxTitle {
		return ProgramImport{}, Invalid("title", fmt.Sprintf("the title is %d characters; the limit is %d", n, MaxTitle)).
			WithHint(fmt.Sprintf("shorten it to %d characters or fewer", MaxTitle))
	}
	if title == "" {
		if n := utf8.RuneCountInString(strings.TrimSpace(req.Draft.Title)); n > MaxTitle {
			return ProgramImport{}, Invalid("markdown", fmt.Sprintf("the document's title is %d characters; the limit is %d", n, MaxTitle)).
				WithHint("shorten it, or pass title")
		}
	}
	imp.Title = cmp.Or(title, strings.TrimSpace(req.Draft.Title), "Untitled program")
	if len(req.Draft.Sessions) == 0 {
		return ProgramImport{}, Invalid("markdown", "the document has no sessions").
			WithHint(`start each session with a day header such as "## Day 1 — Pull", then a table with Exercise and Sets × Reps columns`)
	}

	// The distinct names, in order of first appearance.
	var names []*docName
	byKey := map[string]*docName{}
	slots := 0
	for _, s := range req.Draft.Sessions {
		for _, sl := range s.Slots {
			slots++
			k := Key(sl.Name)
			n := byKey[k]
			if n == nil {
				n = &docName{key: k, name: sl.Name}
				byKey[k] = n
				names = append(names, n)
			}
			if !slices.Contains(n.units, sl.Prescription.Unit) {
				n.units = append(n.units, sl.Prescription.Unit)
			}
			n.slots = append(n.slots, slotAt{s, sl})
		}
	}

	resolutionFor := map[string]int{}
	for i, r := range req.Resolutions {
		field := fmt.Sprintf("resolutions[%d]", i)
		k := Key(r.Name)
		if byKey[k] == nil {
			return ProgramImport{}, Invalid(field+".name", fmt.Sprintf("%q is not an exercise name in the document", r.Name)).
				WithHint("name it as the document writes it; the import preview lists the names that would become unlinked movements")
		}
		if j, dup := resolutionFor[k]; dup {
			return ProgramImport{}, Invalid(field+".name", fmt.Sprintf("%q is already resolved by resolutions[%d]", r.Name, j)).
				WithHint("give each name one resolution")
		}
		resolutionFor[k] = i
	}

	targets := map[string]MovementTarget{} // name key → target
	planned := map[string]int{}            // Key(planned name) → index into imp.Create
	unlinked := []string{}                 // every name that becomes an unlinked movement (the plan's list)
	var unresolved []string                // those of them nobody resolved (the warning's list)
	var counts ResolvedCounts
	for _, n := range names {
		unit := MeasureUnit("")
		if len(n.units) == 1 {
			unit = n.units[0]
		}
		defaults := CreateDefaults{Name: n.name, RepUnit: unit, Laterality: Bilateral}
		var (
			res   Resolution
			err   *Error
			field string
		)
		if i, ok := resolutionFor[n.key]; ok {
			field = fmt.Sprintf("resolutions[%d]", i)
			res, err = Resolve(req.Resolutions[i].Movement, ms, lib, defaults)
			if err != nil {
				return ProgramImport{}, err.Under(field + ".movement")
			}
			if res.Status == ResolvedUnresolved {
				return ProgramImport{}, Invalid(field+".movement.name",
					fmt.Sprintf("%q matches none of your movements and no library entry", req.Resolutions[i].Movement.Name)).
					WithHint(unmatchedHint(req.Resolutions[i].Movement.Name, ms, lib))
			}
			if owner, aliased := ms.Aliases[n.key]; aliased && (res.Planned() || res.Movement.ID != owner) {
				m, _ := ms.byID(owner)
				return ProgramImport{}, Conflict(field, fmt.Sprintf("%q already means your movement %s (%s)", n.name, m.Name, owner)).
					WithHint(fmt.Sprintf("pass {id: %q} or omit the resolution", owner))
			}
		} else {
			field = "markdown"
			res, err = Resolve(MovementRef{Name: n.name}, ms, lib, CreateDefaults{})
			if err != nil {
				return ProgramImport{}, err.At(field).WithHint(fmt.Sprintf("pass resolutions: [{name: %q, movement: {id: …}}] with the one this name means", n.name))
			}
			if res.Status == ResolvedUnresolved {
				if unit == "" {
					return ProgramImport{}, Invalid(field, fmt.Sprintf("%q is prescribed in %s, so its movement's unit can't be inferred", n.name, joinUnits(n.units))).
						WithHint(fmt.Sprintf("pass resolutions: [{name: %q, movement: {create: {rep_unit: …}}}], or a movement id", n.name))
				}
				if res, err = Resolve(MovementRef{Create: &MovementCreate{}}, ms, lib, defaults); err != nil {
					return ProgramImport{}, err.At(field)
				}
				unresolved = append(unresolved, n.name)
			}
		}

		switch res.Status {
		case ResolvedID, ResolvedAlias:
			counts.Alias++
		case ResolvedLibraryExisting:
			counts.LibraryExisting++
		case ResolvedLibraryNew:
			counts.LibraryNew++
		case ResolvedUnlinkedNew:
			counts.UnlinkedNew++
			unlinked = append(unlinked, n.name)
		case ResolvedAmbiguous, ResolvedUnresolved: // returned as errors above
		}

		target := MovementTarget{ID: res.Movement.ID, New: -1}
		if res.Planned() {
			pk := Key(res.Movement.Name)
			if owner, taken := ms.Aliases[pk]; taken {
				m, _ := ms.byID(owner)
				return ProgramImport{}, Conflict(field, fmt.Sprintf("%q would create a movement named %s, which already names your movement %s (%s)",
					n.name, res.Movement.Name, m.Name, owner)).WithHint(fmt.Sprintf("pass resolutions: [{name: %q, movement: {id: %q}}]", n.name, owner))
			}
			if i, ok := planned[pk]; ok {
				if imp.Create[i] != res.Movement {
					return ProgramImport{}, Conflict(field, fmt.Sprintf("%q and another name would create two different movements named %s", n.name, res.Movement.Name)).
						WithHint("give one of them a different name with {create: {name: …}}")
				}
				target = MovementTarget{New: i}
			} else {
				target = MovementTarget{New: len(imp.Create)}
				planned[pk] = len(imp.Create)
				imp.Create = append(imp.Create, res.Movement)
			}
		}
		targets[n.key] = target

		switch {
		case target.New < 0 && ms.Aliases[n.key] != target.ID,
			target.New >= 0 && n.key != Key(imp.Create[target.New].Name):
			imp.Aliases = append(imp.Aliases, PlannedAlias{Alias: n.name, Target: target})
		}
	}
	if err := checkNewKeys(imp); err != nil {
		return ProgramImport{}, err
	}

	// Sessions, the resume point, and position.
	states := make([]SessionState, len(req.Draft.Sessions))
	for i, s := range req.Draft.Sessions {
		ps := PlannedSession{Ordinal: s.Ordinal, Week: s.Week, Day: s.Day, Title: s.Title}
		if req.Draft.Repeats {
			ps.Day = 0
		}
		for _, sl := range s.Slots {
			ps.Slots = append(ps.Slots, PlannedSlot{Position: sl.Position, DocumentName: sl.Name, Prescription: sl.Prescription, Target: targets[Key(sl.Name)]})
		}
		imp.Sessions = append(imp.Sessions, ps)
		states[i] = SessionState{SessionOut: sessionOut(s.Ordinal, s.Week, s.Day, s.Title)}
	}
	resume := states[0]
	if req.ResumeAt != nil {
		found, err := FindSession(states, *req.ResumeAt)
		if err != nil {
			if err.Code == CodeNotFound {
				hint := fmt.Sprintf("give a session the document has, from %s to %s",
					SessionLabel(states[0].SessionOut), SessionLabel(states[len(states)-1].SessionOut))
				if req.Draft.Repeats && req.ResumeAt.Ordinal == 0 {
					hint = rotationOrdinalHint(req.Draft.Sessions, req.ResumeAt.Day)
				}
				return ProgramImport{}, Invalid("resume_at", strings.Replace(err.Message, "this program", "this document", 1)).WithHint(hint)
			}
			return ProgramImport{}, err.Under("resume_at")
		}
		resume = found
	}
	imp.ResumeOrdinal = resume.Ordinal

	imp.Plan = ImportPlan{
		Title:                  imp.Title,
		Repeats:                imp.Repeats,
		Weeks:                  len(req.Draft.Weeks),
		Sessions:               len(req.Draft.Sessions),
		Slots:                  slots,
		UniqueNames:            len(names),
		Resolved:               counts,
		Unlinked:               unlinked,
		Candidates:             []NameCandidates{},
		AliasesToAdd:           len(imp.Aliases),
		ResumeAt:               resume.SessionOut,
		SessionsMarkedComplete: resume.Ordinal - 1,
	}
	if active != nil {
		imp.Replaces = active.ID
		pos := active.Position()
		imp.Plan.Replaces = &ReplacedProgram{ID: active.ID, Title: active.Title, CompletedSessions: pos.CompletedSessions}
		imp.replaced = plural(pos.CompletedSessions, "session", "sessions") + " completed"
		if active.Repeats {
			workouts := 0
			for _, e := range active.Events {
				if !e.Skip {
					workouts++
				}
			}
			imp.replaced = fmt.Sprintf("a rotation in pass %d, %s", *pos.Pass, plural(workouts, "workout", "workouts"))
		}
	}

	imp.Effects = importEffects(imp, ms)
	imp.Warnings = append([]string{}, req.ParseWarnings...)
	listed := make([]string, len(unresolved))
	for i, n := range unresolved {
		imp.Plan.Candidates = append(imp.Plan.Candidates, closestCandidates(n, ms, lib))
		listed[i] = withClosest(imp.Plan.Candidates[i])
	}
	switch len(unresolved) {
	case 0:
	case 1:
		imp.Warnings = append(imp.Warnings, "1 name matches none of your movements and no library entry, "+
			"so it will become an unlinked movement (no demo, family or equipment): "+listed[0])
	default:
		imp.Warnings = append(imp.Warnings, fmt.Sprintf("%d names match none of your movements and no library entry, "+
			"so they will become unlinked movements (no demo, family or equipment): %s", len(unresolved), strings.Join(listed, ", ")))
	}
	for _, n := range names {
		m := imp.movement(targets[n.key], ms)
		for _, at := range n.slots {
			if at.slot.Prescription.Unit != m.RepUnit {
				imp.Warnings = append(imp.Warnings, fmt.Sprintf("%s is prescribed in %s (first at %s slot %d), but its movement %s counts %s",
					n.name, at.slot.Prescription.Unit, SessionLabel(sessionOut(at.session.Ordinal, at.session.Week, at.session.Day, "")), at.slot.Position, m.Name, m.RepUnit))
				break
			}
		}
	}
	return imp, nil
}

// movement is the movement a target points at.
func (imp ProgramImport) movement(t MovementTarget, ms Movements) Movement {
	if t.New >= 0 {
		return imp.Create[t.New]
	}
	m, _ := ms.byID(t.ID)
	return m
}

// checkNewKeys refuses an import whose new aliases and new movements' own
// names would claim one key twice.
func checkNewKeys(imp ProgramImport) *Error {
	seen := map[string]string{}
	claim := func(name string) *Error {
		k := Key(name)
		if other, dup := seen[k]; dup {
			return Conflict("resolutions", fmt.Sprintf("%q and %q would both become the name %q", other, name, k)).
				WithHint("resolve one of them to the other's movement, or give it a different name with {create: {name: …}}")
		}
		seen[k] = name
		return nil
	}
	for _, m := range imp.Create {
		if err := claim(m.Name); err != nil {
			return err
		}
	}
	for _, a := range imp.Aliases {
		if err := claim(a.Alias); err != nil {
			return err
		}
	}
	return nil
}

// rotationOrdinalHint answers a rotation's resume_at given by week and day:
// a rotation's sessions have only ordinals, so it names the ordinal of the
// session written as that day, or the range when no day has that number.
func rotationOrdinalHint(sessions []DraftSession, day int) string {
	for _, s := range sessions {
		if s.Day == day {
			return fmt.Sprintf("a rotation's sessions go by ordinal: pass {ordinal: %d}", s.Ordinal)
		}
	}
	return fmt.Sprintf("a rotation's sessions go by ordinal: pass {ordinal: N}, from 1 to %d", len(sessions))
}

func importEffects(imp ProgramImport, ms Movements) []string {
	slots := 0
	for _, s := range imp.Sessions {
		slots += len(s.Slots)
	}
	effects := []string{fmt.Sprintf("Imports %q: %s, %s, %s", imp.Title,
		plural(len(imp.Weeks), "week", "weeks"), plural(len(imp.Sessions), "session", "sessions"), plural(slots, "slot", "slots"))}
	if imp.Repeats {
		effects[0] = fmt.Sprintf("Imports %q: a rotation of %s, %s", imp.Title,
			plural(len(imp.Sessions), "session", "sessions"), plural(slots, "slot", "slots"))
	}
	// Name what the user is confirming: each link (up to ten; a whole program is counted),
	// and each unlinked movement with whatever it doesn't take by default.
	var linked, unlinked []string
	for _, m := range imp.Create {
		if m.LibraryID != "" {
			linked = append(linked, m.Name+" → library "+m.LibraryID)
			continue
		}
		var notes []string
		if m.Laterality != Bilateral {
			notes = append(notes, string(m.Laterality))
		}
		if m.RepUnit != Reps {
			notes = append(notes, string(m.RepUnit))
		}
		if len(notes) > 0 {
			unlinked = append(unlinked, m.Name+" ("+strings.Join(notes, ", ")+")")
		} else {
			unlinked = append(unlinked, m.Name)
		}
	}
	switch n := len(linked); {
	case n == 0:
	case n <= 10:
		effects = append(effects, "Creates "+plural(n, "movement", "movements")+" linked to the library: "+strings.Join(linked, ", "))
	default:
		effects = append(effects, "Creates "+plural(n, "movement", "movements")+" linked to the library")
	}
	if len(unlinked) > 0 {
		effects = append(effects, "Creates "+plural(len(unlinked), "unlinked movement", "unlinked movements")+": "+strings.Join(unlinked, ", "))
	}
	if len(imp.Aliases) > 0 {
		var parts []string
		for i, a := range imp.Aliases {
			if i == 10 {
				parts = append(parts, fmt.Sprintf("and %d more", len(imp.Aliases)-10))
				break
			}
			parts = append(parts, a.Alias+" → "+imp.movement(a.Target, ms).Name)
		}
		effects = append(effects, "Adds "+plural(len(imp.Aliases), "alias", "aliases")+": "+strings.Join(parts, ", "))
	}
	if r := imp.Plan.Replaces; r != nil {
		effects = append(effects, fmt.Sprintf("Replaces the active program %q (%s); its workouts stay in your history", r.Title, imp.replaced))
	}
	if n := imp.Plan.SessionsMarkedComplete; n > 0 {
		effects = append(effects, fmt.Sprintf("Starts at %s: marks the %s before it complete", SessionLabel(imp.Plan.ResumeAt), plural(n, "session", "sessions")))
	}
	return append(effects, "Next session becomes "+SessionLabel(imp.Plan.ResumeAt))
}

// plural renders "1 week" or "3 weeks".
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func joinUnits(us []MeasureUnit) string {
	parts := make([]string, len(us))
	for i, u := range us {
		parts[i] = string(u)
	}
	return strings.Join(parts, " and in ")
}

// Position is where the user stands once the import commits: nothing done
// in the new program yet, every session before the resume point complete.
func (imp ProgramImport) Position() Position {
	a := ActiveProgram{ResumeOrdinal: imp.ResumeOrdinal, Repeats: imp.Repeats}
	for _, s := range imp.Sessions {
		a.Sessions = append(a.Sessions, SessionState{SessionOut: sessionOut(s.Ordinal, s.Week, s.Day, s.Title)})
	}
	return a.Position()
}

// sessionOut is a session as outputs return it: labelled with its week and
// day, or with neither in a rotation (week 0).
func sessionOut(ordinal, week, day int, title string) SessionOut {
	if week == 0 {
		return Unlabelled(ordinal, title)
	}
	return Labelled(ordinal, week, day, title)
}

// MovementsCreated counts the planned creations: linked to the library, and not.
func (imp ProgramImport) MovementsCreated() (linked, unlinked int) {
	for _, m := range imp.Create {
		if m.LibraryID != "" {
			linked++
		} else {
			unlinked++
		}
	}
	return linked, unlinked
}

// MaxReason is the longest skip reason, in characters.
const MaxReason = 500

// NoActiveProgram is the error for an operation that needs an active program.
func NoActiveProgram(what string) *Error {
	return &Error{Code: CodeNoActiveProgram, Message: "there is no active program " + what, Hint: "import a program first"}
}

// SkipRecord is what skip_session stores and echoes: the session and its
// status afterwards.
type SkipRecord struct {
	Session SessionOut    `json:"session" jsonschema:"the session"`
	Status  SessionStatus `json:"status" jsonschema:"its status afterwards: skipped, or pending (or before_resume) once unskipped; in a rotation, for the current pass"`
}

// SkipPlan is a planned skip or unskip.
type SkipPlan struct {
	ProgramID string
	Ordinal   int
	Skip      bool     // true adds the skip; false removes it
	Reason    string   // "" when none; only with Skip
	Repeats   bool     // a rotation's skip, which counts for one pass
	SkippedOn string   // a rotation's skip: today, the date its pass is walked by
	SkipIDs   []string // a rotation's unskip: the skips it removes
	Record    SkipRecord
	Effects   []string
	Position  Position // afterwards
}

// PlanSkip decides a skip_session (design §5.6) at now, in the profile's
// timezone: only in the active program; a session with a workout, one
// before the resume point, or one already skipped cannot be skipped; only a
// skipped session can be unskipped. In a rotation all of that is for the
// current pass, and a skip is dated today, so it counts for that pass only.
// The effects name the next session only when it changes (decision 0034).
// Error fields are the tool's input names.
func PlanSkip(active *ActiveProgram, ref SessionRef, skipped bool, reason string, now time.Time, timezone string) (SkipPlan, *Error) {
	if active == nil {
		return SkipPlan{}, NoActiveProgram("to skip a session in")
	}
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n > MaxReason {
		return SkipPlan{}, Invalid("reason", fmt.Sprintf("the reason is %d characters; the limit is %d", n, MaxReason)).
			WithHint(fmt.Sprintf("shorten it to %d characters or fewer", MaxReason))
	}
	s, err := FindSession(active.Sessions, ref)
	if err != nil {
		return SkipPlan{}, err.Under("session")
	}
	label := SessionLabel(s.SessionOut)
	status := active.Status(s.Ordinal)
	p := SkipPlan{ProgramID: active.ID, Ordinal: s.Ordinal, Skip: skipped, Repeats: active.Repeats}
	after := *active
	after.Sessions, after.Events = slices.Clone(active.Sessions), slices.Clone(active.Events)
	if skipped {
		const wrongSession = "if that workout was recorded against the wrong session, correct or delete it"
		switch {
		case status == StatusCompleted && active.Repeats:
			return SkipPlan{}, Conflict("session", label+" is already done this pass").WithHint(wrongSession)
		case status == StatusCompleted:
			return SkipPlan{}, Conflict("session", label+" has a workout, so it is already complete").WithHint(wrongSession)
		case status == StatusBeforeResume:
			resume := SessionOut{Ordinal: active.ResumeOrdinal}
			if r, err := FindSession(active.Sessions, SessionRef{Ordinal: active.ResumeOrdinal}); err == nil {
				resume = r.SessionOut
			}
			return SkipPlan{}, Conflict("session", fmt.Sprintf("%s is before the resume point (%s), so it already counts as complete", label, SessionLabel(resume))).
				WithHint("nothing needs skipping: the position has moved past it")
		case status == StatusSkipped && active.Repeats:
			return SkipPlan{}, Conflict("session", label+" is already skipped this pass").WithHint("pass skipped: false to unskip it")
		case status == StatusSkipped:
			return SkipPlan{}, Conflict("session", label+" is already skipped").WithHint("pass skipped: false to unskip it")
		}
		p.Reason = reason
		p.Effects = []string{"Skips " + label}
		if reason != "" {
			p.Effects[0] += " (" + reason + ")"
		}
		if active.Repeats {
			p.SkippedOn = Today(now, timezone)
			after.Events = append(after.Events, RotationEvent{Ordinal: s.Ordinal, Date: p.SkippedOn, CreatedAt: Timestamp(now), ID: plannedID, Skip: true})
		}
	} else {
		if active.Repeats {
			// This pass's skips of the session, or the skip that just finished
			// the last pass, which unskipping takes the rotation back into.
			c := active.current()
			skips := c.skips[s.Ordinal]
			if len(skips) == 0 && c.rolledBy != nil && c.rolledBy.Skip && c.rolledBy.Ordinal == s.Ordinal {
				skips = []RotationEvent{*c.rolledBy}
			}
			if len(skips) == 0 {
				return SkipPlan{}, NotFound("session", label+" is not skipped this pass").
					WithHint("a skip counts for the pass it falls in: only this pass's, or one that just finished the last pass, can be removed")
			}
			for _, e := range skips {
				p.SkipIDs = append(p.SkipIDs, e.ID)
			}
			after.Events = slices.DeleteFunc(after.Events, func(x RotationEvent) bool { return x.Skip && slices.Contains(p.SkipIDs, x.ID) })
		} else if !s.Skipped {
			return SkipPlan{}, NotFound("session", label+" is not skipped").
				WithHint("only a skipped session can be unskipped; get_program shows each session's status")
		}
		p.Effects = []string{"Unskips " + label}
	}
	for i := range after.Sessions {
		if !active.Repeats && after.Sessions[i].Ordinal == s.Ordinal {
			after.Sessions[i].Skipped = skipped
		}
	}

	// A skip's record says skipped even when it finishes a rotation's pass,
	// which leaves the session pending in the next one.
	p.Record = SkipRecord{Session: s.SessionOut, Status: StatusSkipped}
	if !skipped {
		p.Record.Status = after.Status(s.Ordinal)
	}
	p.Position = after.Position()
	p.Effects = append(p.Effects, nextEffect(active.Position(), p.Position)...)
	return p, nil
}
