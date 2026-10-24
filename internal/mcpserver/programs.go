package mcpserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/thompson-ad/hewn/internal/programdoc"
	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/training"
)

func (s *server) addProgramTools() {
	addWriteTool(s, tool{
		name:  "import_program",
		title: "Import a program",
		description: "Imports a training program written in Hewn program markdown and makes it the active program, replacing any other. " +
			`The markdown has "# Week N" headers, optional week notes, "## Day N — Title" headers, and for each day a table with ` +
			`Exercise and "Sets × Reps" columns, with prescriptions like "3 × 8–10" or "2 × 30–45 s". ` +
			"Without week headers, the days form a rotation that repeats in day order and never completes. " +
			"The whole document travels in this one call, up to 1,000,000 bytes. Link-only columns such as demo links are not needed, " +
			"since each movement's demo comes from the library, and a long program can be imported a block of weeks at a time, " +
			"with resume_at at the block's first session. " +
			"Each exercise name resolves to one of the user's movements or a library entry, or becomes a new unlinked movement; " +
			"resolutions say which movement an ambiguous or unknown name means. History stays with the movements, so it survives the change of program. " +
			"Returns a structural summary, not the slots. Not for recording workouts.",
		kind: kindWrite,
	}, s.previewImport, s.importProgram)

	addWriteTool(s, tool{
		name:  "skip_session",
		title: "Skip a session",
		description: "Marks a session of the active program skipped, so it stops being next, or with skipped false removes the skip. " +
			"A skipped session counts as completed. A session with a workout, one before the resume point, or one already skipped " +
			"cannot be skipped. In a rotation a skip counts for the current pass only, and a session done or skipped in that pass " +
			"cannot be skipped. Not for recording a session that was partly done, which is a workout with dropped slots.",
		kind: kindWrite,
	}, s.previewSkip, s.skipSession)

	addTool(s, tool{
		name:  "get_program",
		title: "Get the program",
		description: "Program overview: the active program's weeks and sessions with each session's status, slot count and workouts, " +
			"the user's position, and earlier programs. Optionally one week in detail with every slot's movement and prescription, " +
			"or the submitted document. Not for recording or reading workouts.",
		kind: kindRead,
	}, s.getProgram)
}

// importProgramIn is import_program's input (design §7.4).
type importProgramIn struct {
	Markdown    string                    `json:"markdown" jsonschema:"the program in Hewn program markdown"`
	Title       string                    `json:"title,omitzero" jsonschema:"the program's title; defaults to the document's first H1 that is not a week header"`
	Resolutions []training.NameResolution `json:"resolutions,omitzero" jsonschema:"which movement a document name means, for names that are ambiguous or should not become new movements"`
	ResumeAt    *training.SessionRef      `json:"resume_at,omitzero" jsonschema:"where the user is in the program: sessions before it count as completed. Defaults to the first session"`
}

// importRecord is the committed import: the plan and what was made.
type importRecord struct {
	training.ImportPlan
	Program          importedProgram  `json:"program" jsonschema:"the new active program"`
	MovementsCreated movementsCreated `json:"movements_created" jsonschema:"movements the import created"`
	AliasesAdded     int              `json:"aliases_added" jsonschema:"document names added as aliases"`
}

type importedProgram struct {
	ID             string `json:"id" jsonschema:"the program's id"`
	Title          string `json:"title" jsonschema:"the program's title"`
	LibraryVersion string `json:"library_version" jsonschema:"the movement library version the import resolved names against"`
}

type movementsCreated struct {
	Linked   int `json:"linked" jsonschema:"new movements linked to a library entry"`
	Unlinked int `json:"unlinked" jsonschema:"new movements linked to nothing"`
}

// importProgramOut is import_program's output.
type importProgramOut struct {
	training.Committed[importRecord]
	Position training.Position `json:"position" jsonschema:"where the user is in the new program"`
}

// planImport parses and normalises an import against the user's current
// state, in whichever transaction it is given.
func (s *server) planImport(tx *sqlite.Tx, userID string, in importProgramIn) (training.ProgramImport, error) {
	doc, problems := programdoc.Parse(in.Markdown)
	if len(in.Markdown) > programdoc.MaxBytes {
		// Too long for one call: say how to get under the limit (decision 0036).
		return training.ProgramImport{}, documentError(problems).WithHint("leave out link-only columns such as demo links " +
			"(each movement's demo comes from the library), or import a block of weeks now and the next block later, " +
			"with resume_at at its first session")
	}
	if programdoc.HasErrors(problems) {
		return training.ProgramImport{}, documentError(problems)
	}
	ms, err := tx.UserMovements(userID)
	if err != nil {
		return training.ProgramImport{}, err
	}
	active, err := loadActive(tx, userID)
	if err != nil {
		return training.ProgramImport{}, err
	}
	var warnings []string
	for _, p := range problems {
		warnings = append(warnings, fmt.Sprintf("line %d: %s", p.Line, p.Message))
	}
	imp, perr := training.PlanImport(training.ImportRequest{
		Draft:         draftOf(doc),
		Source:        in.Markdown,
		ParseWarnings: warnings,
		Title:         in.Title,
		Resolutions:   in.Resolutions,
		ResumeAt:      in.ResumeAt,
	}, ms, active, s.lib)
	if perr != nil {
		return training.ProgramImport{}, perr
	}
	return imp, nil
}

func (s *server) previewImport(ctx context.Context, c call, in importProgramIn) (preview, error) {
	var imp training.ProgramImport
	err := s.db.Read(ctx, func(tx *sqlite.Tx) (err error) {
		imp, err = s.planImport(tx, c.userID, in)
		return err
	})
	if err != nil {
		return preview{}, err
	}
	return preview{Record: imp.Plan, Effects: imp.Effects, Warnings: imp.Warnings}, nil
}

func (s *server) importProgram(ctx context.Context, c call, in importProgramIn) (importProgramOut, error) {
	var out importProgramOut
	err := s.write(ctx, func(tx *sqlite.Tx) error {
		imp, err := s.planImport(tx, c.userID, in)
		if err != nil {
			return err
		}
		saved, err := tx.SaveImport(c.userID, imp, training.Timestamp(c.now))
		if err != nil {
			return err
		}
		linked, unlinked := imp.MovementsCreated()
		out = importProgramOut{
			Committed: training.Commit(importRecord{
				ImportPlan:       imp.Plan,
				Program:          importedProgram{ID: saved.ProgramID, Title: imp.Title, LibraryVersion: imp.LibraryVersion},
				MovementsCreated: movementsCreated{Linked: linked, Unlinked: unlinked},
				AliasesAdded:     len(imp.Aliases),
			}, imp.Effects, imp.Warnings),
			Position: imp.Position(),
		}
		return nil
	})
	return out, err
}

// documentError lists a document's errors, each with its line.
func documentError(problems []programdoc.Problem) *training.Error {
	var errs []string
	for _, p := range problems {
		if p.Severity == programdoc.Error {
			errs = append(errs, fmt.Sprintf("line %d: %s", p.Line, p.Message))
		}
	}
	const limit = 20
	head := "the document has a problem: "
	if len(errs) > 1 {
		head = fmt.Sprintf("the document has %d problems: ", len(errs))
	}
	if len(errs) > limit {
		errs = append(errs[:limit], fmt.Sprintf("and %d more", len(errs)-limit))
	}
	return training.Invalid("markdown", head+strings.Join(errs, "; ")).WithHint("fix the document and preview the import again")
}

// draftOf converts the parser's document into training's draft.
func draftOf(doc programdoc.Document) training.DraftProgram {
	d := training.DraftProgram{Title: doc.Title, Repeats: doc.Repeats}
	for _, w := range doc.Weeks {
		d.Weeks = append(d.Weeks, training.DraftWeek{Number: w.Number, Title: w.Title, Notes: w.Notes})
	}
	for _, s := range doc.Sessions {
		ds := training.DraftSession{Ordinal: s.Ordinal, Week: s.Week, Day: s.Day, Title: s.Title}
		for _, sl := range s.Slots {
			p := sl.Prescription
			ds.Slots = append(ds.Slots, training.DraftSlot{Position: sl.Position, Name: sl.Name, Line: sl.Line,
				Prescription: training.Prescription{Sets: p.Sets, Min: p.Min, Max: p.Max, Unit: training.MeasureUnit(p.Unit)}})
		}
		d.Sessions = append(d.Sessions, ds)
	}
	return d
}

// loadActive loads the user's active program as position needs it, or nil
// when there is none.
func loadActive(tx *sqlite.Tx, userID string) (*training.ActiveProgram, error) {
	p, ok, err := tx.ActiveProgram(userID)
	if err != nil || !ok {
		return nil, err
	}
	rows, err := tx.ProgramSessions(userID, p.ID)
	if err != nil {
		return nil, err
	}
	return positioned(tx, userID, p, rows)
}

// positioned is program p as position needs it, from its sessions: their
// states and, for a rotation, the workouts its passes are walked from.
func positioned(tx *sqlite.Tx, userID string, p sqlite.Program, rows []sqlite.ProgramSession) (*training.ActiveProgram, error) {
	a := &training.ActiveProgram{ID: p.ID, Title: p.Title, ResumeOrdinal: p.ResumeOrdinal, Repeats: p.Repeats}
	for _, r := range rows {
		a.Sessions = append(a.Sessions, r.SessionState)
	}
	if p.Repeats {
		var err error
		if a.Events, err = tx.RotationEvents(userID, p.ID); err != nil {
			return nil, err
		}
	}
	return a, nil
}

// programStatus says whether there is an active program.
type programStatus string

const (
	programOK       programStatus = "ok"
	noActiveProgram programStatus = "no_active_program"
)

// getProgramIn is get_program's input.
type getProgramIn struct {
	Week                  int  `json:"week,omitzero" jsonschema:"a week to return in detail, with every slot's movement and prescription; 0 or omitted: none, the overview alone"`
	IncludeSourceDocument bool `json:"include_source_document,omitzero" jsonschema:"also return the submitted markdown, byte for byte"`
}

// getProgramOut is get_program's output (design §7.4).
type getProgramOut struct {
	Status           programStatus      `json:"status" jsonschema:"ok, or no_active_program when nothing has been imported"`
	Program          *activeProgramOut  `json:"program" jsonschema:"the active program; null when there is none"`
	Position         *training.Position `json:"position" jsonschema:"where the user is; null when there is no active program"`
	Weeks            []programWeekOut   `json:"weeks" jsonschema:"the program's weeks in order, each with its sessions"`
	WeekDetail       *weekDetailOut     `json:"week_detail,omitzero" jsonschema:"the requested week with its slots"`
	PreviousPrograms []previousProgram  `json:"previous_programs" jsonschema:"programs this user imported before, newest first; their workouts stay in history"`
	SourceDocument   string             `json:"source_document,omitzero" jsonschema:"the submitted markdown, when asked for"`
}

type activeProgramOut struct {
	ID             string              `json:"id" jsonschema:"the program's id"`
	Title          string              `json:"title" jsonschema:"the program's title"`
	CreatedAt      string              `json:"created_at" jsonschema:"when it was imported, UTC RFC 3339"`
	LibraryVersion string              `json:"library_version" jsonschema:"the movement library version it was imported against"`
	ResumeAt       training.SessionOut `json:"resume_at" jsonschema:"the session the import resumed at; earlier sessions count as completed"`
	Repeats        bool                `json:"repeats" jsonschema:"the program is a rotation: it has no weeks, and its sessions repeat in order and never complete"`
}

type programWeekOut struct {
	Week     *int                `json:"week" jsonschema:"the week number; null for sessions without a week"`
	Title    *string             `json:"title" jsonschema:"the week's title"`
	Notes    *string             `json:"notes" jsonschema:"the week's notes from the program; null when none"`
	Sessions []programSessionOut `json:"sessions" jsonschema:"the week's sessions in order"`
}

type programSessionOut struct {
	Ordinal         int                    `json:"ordinal" jsonschema:"the session's position in program order"`
	Day             *int                   `json:"day" jsonschema:"the day within the week; null without a week"`
	Title           *string                `json:"title" jsonschema:"the day's title; null when none"`
	SlotCount       int                    `json:"slot_count" jsonschema:"prescribed movements in the session"`
	Status          training.SessionStatus `json:"status" jsonschema:"completed (has a workout), skipped, before_resume, or pending; in a rotation, for the current pass"`
	WorkoutCount    int                    `json:"workout_count" jsonschema:"workouts recorded against the session"`
	LastPerformedOn *string                `json:"last_performed_on" jsonschema:"the latest of those workouts' dates; null when none"`
}

type weekDetailOut struct {
	Week     int               `json:"week" jsonschema:"the week number"`
	Title    *string           `json:"title" jsonschema:"the week's title"`
	Notes    *string           `json:"notes" jsonschema:"the week's notes; null when none"`
	Sessions []weekDetailOfDay `json:"sessions" jsonschema:"the week's sessions in order, with their slots"`
}

type weekDetailOfDay struct {
	Ordinal int                    `json:"ordinal" jsonschema:"the session's position in program order"`
	Day     int                    `json:"day" jsonschema:"the day within the week"`
	Title   *string                `json:"title" jsonschema:"the day's title; null when none"`
	Status  training.SessionStatus `json:"status" jsonschema:"completed, skipped, before_resume, or pending"`
	Slots   []slotOut              `json:"slots" jsonschema:"the session's slots in order"`
}

type slotOut struct {
	Position     int                    `json:"position" jsonschema:"the slot's place in the session, from 1"`
	DocumentName string                 `json:"document_name" jsonschema:"the exercise name as the program wrote it"`
	Movement     training.MovementBrief `json:"movement" jsonschema:"the user's movement this slot prescribes"`
	Prescription training.Prescription  `json:"prescription" jsonschema:"sets and the rep or seconds range"`
}

type previousProgram struct {
	ID        string `json:"id" jsonschema:"the program's id"`
	Title     string `json:"title" jsonschema:"the program's title"`
	CreatedAt string `json:"created_at" jsonschema:"when it was imported, UTC RFC 3339"`
}

func (s *server) getProgram(ctx context.Context, c call, in getProgramIn) (getProgramOut, error) {
	if in.Week < 0 {
		return getProgramOut{}, training.Invalid("week", "must be at least 1").WithHint("give a week from 1, or 0 or leave it out for the overview")
	}
	out := getProgramOut{Status: noActiveProgram, Weeks: []programWeekOut{}, PreviousPrograms: []previousProgram{}}
	err := s.db.Read(ctx, func(tx *sqlite.Tx) error {
		prev, err := tx.PreviousPrograms(c.userID)
		if err != nil {
			return err
		}
		for _, p := range prev {
			out.PreviousPrograms = append(out.PreviousPrograms, previousProgram{ID: p.ID, Title: p.Title, CreatedAt: p.CreatedAt})
		}
		p, ok, err := tx.ActiveProgram(c.userID)
		if err != nil || !ok {
			return err
		}
		sessions, err := tx.ProgramSessions(c.userID, p.ID)
		if err != nil {
			return err
		}
		weeks, err := tx.ProgramWeeks(c.userID, p.ID)
		if err != nil {
			return err
		}
		active, err := positioned(tx, c.userID, p, sessions)
		if err != nil {
			return err
		}
		out.Status = programOK
		out.Position = new(active.Position())
		out.Program = &activeProgramOut{ID: p.ID, Title: p.Title, CreatedAt: p.CreatedAt, LibraryVersion: p.LibraryVersion, Repeats: p.Repeats}
		if r, err := training.FindSession(active.Sessions, training.SessionRef{Ordinal: p.ResumeOrdinal}); err == nil {
			out.Program.ResumeAt = r.SessionOut
		}
		out.Weeks = groupWeeks(weeks, sessions, active)

		if in.Week > 0 {
			if out.WeekDetail, err = weekDetail(tx, c.userID, p, in.Week, weeks, sessions, active, s.lib); err != nil {
				return err
			}
		}
		if in.IncludeSourceDocument {
			if out.SourceDocument, err = tx.SourceDocument(c.userID, p.ID); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

// groupWeeks puts sessions under their weeks, in program order; sessions
// without a week go under a final week: null. Each status is active's: in a
// rotation, for its current pass.
func groupWeeks(weeks []sqlite.ProgramWeek, sessions []sqlite.ProgramSession, active *training.ActiveProgram) []programWeekOut {
	out := []programWeekOut{}
	index := map[int]int{}
	for _, w := range weeks {
		index[w.Week] = len(out)
		out = append(out, programWeekOut{Week: new(w.Week), Title: orNull(w.Title), Notes: orNull(w.Notes), Sessions: []programSessionOut{}})
	}
	unlabelled := -1
	for _, ps := range sessions {
		i, ok := -1, false
		if ps.Week != nil {
			i, ok = index[*ps.Week]
		}
		if !ok {
			if unlabelled < 0 {
				unlabelled = len(out)
				out = append(out, programWeekOut{Sessions: []programSessionOut{}})
			}
			i = unlabelled
		}
		out[i].Sessions = append(out[i].Sessions, programSessionOut{
			Ordinal: ps.Ordinal, Day: ps.Day, Title: ps.Title, SlotCount: ps.SlotCount,
			Status: active.Status(ps.Ordinal), WorkoutCount: ps.Workouts, LastPerformedOn: orNull(ps.LastPerformedOn),
		})
	}
	return out
}

func weekDetail(tx *sqlite.Tx, userID string, p sqlite.Program, week int, weeks []sqlite.ProgramWeek,
	sessions []sqlite.ProgramSession, active *training.ActiveProgram, lib *training.Library) (*weekDetailOut, error) {
	var w *sqlite.ProgramWeek
	for i := range weeks {
		if weeks[i].Week == week {
			w = &weeks[i]
		}
	}
	if w == nil {
		hint := fmt.Sprintf("give a week from 1 to %d, or leave week out for the overview", len(weeks))
		if p.Repeats {
			hint = "a rotation has no weeks; get_next_session with a session's ordinal reads its slots"
		}
		return nil, training.NotFound("week", fmt.Sprintf("the program has no Week %d (it has %d weeks)", week, len(weeks))).WithHint(hint)
	}
	slots, err := tx.WeekSlots(userID, p.ID, week)
	if err != nil {
		return nil, err
	}
	d := &weekDetailOut{Week: week, Title: orNull(w.Title), Notes: orNull(w.Notes), Sessions: []weekDetailOfDay{}}
	for _, ps := range sessions {
		if ps.Week == nil || *ps.Week != week {
			continue
		}
		day := weekDetailOfDay{Ordinal: ps.Ordinal, Day: *ps.Day, Title: ps.Title,
			Status: active.Status(ps.Ordinal), Slots: []slotOut{}}
		for _, sl := range slots {
			if sl.Ordinal == ps.Ordinal {
				day.Slots = append(day.Slots, slotOut{Position: sl.Position, DocumentName: sl.DocumentName,
					Movement: sl.Movement.Brief(lib), Prescription: sl.Prescription})
			}
		}
		d.Sessions = append(d.Sessions, day)
	}
	return d, nil
}

// orNull is nil for "".
func orNull(s string) *string {
	if s == "" {
		return nil
	}
	return new(s)
}

// skipSessionIn is skip_session's input (design §7.4).
type skipSessionIn struct {
	Session training.SessionRef `json:"session" jsonschema:"the session, by ordinal or by week and day"`
	Skipped *bool               `json:"skipped,omitzero" jsonschema:"true (the default) skips it; false removes its skip"`
	Reason  string              `json:"reason,omitzero" jsonschema:"why it is skipped, in the user's words"`
}

// skipSessionOut is skip_session's output.
type skipSessionOut struct {
	training.Committed[training.SkipRecord]
	Position training.Position `json:"position" jsonschema:"where the user is afterwards"`
}

func (s *server) planSkip(tx *sqlite.Tx, c call, in skipSessionIn) (training.SkipPlan, error) {
	active, err := loadActive(tx, c.userID)
	if err != nil {
		return training.SkipPlan{}, err
	}
	profile, err := tx.Profile(c.userID)
	if err != nil {
		return training.SkipPlan{}, err
	}
	p, perr := training.PlanSkip(active, in.Session, in.Skipped == nil || *in.Skipped, in.Reason, c.now, profile.Timezone)
	if perr != nil {
		return training.SkipPlan{}, perr
	}
	return p, nil
}

func (s *server) previewSkip(ctx context.Context, c call, in skipSessionIn) (preview, error) {
	var p training.SkipPlan
	err := s.db.Read(ctx, func(tx *sqlite.Tx) (err error) {
		p, err = s.planSkip(tx, c, in)
		return err
	})
	if err != nil {
		return preview{}, err
	}
	return preview{Record: p.Record, Effects: p.Effects}, nil
}

func (s *server) skipSession(ctx context.Context, c call, in skipSessionIn) (skipSessionOut, error) {
	var out skipSessionOut
	err := s.write(ctx, func(tx *sqlite.Tx) error {
		p, err := s.planSkip(tx, c, in)
		if err != nil {
			return err
		}
		switch {
		case p.Repeats && p.Skip:
			err = tx.RotationSkip(c.userID, p.ProgramID, p.Ordinal, p.Reason, p.SkippedOn, training.Timestamp(c.now))
		case p.Repeats:
			for _, id := range p.SkipIDs {
				if err = tx.RotationUnskip(c.userID, id); err != nil {
					break
				}
			}
		case p.Skip:
			err = tx.Skip(c.userID, p.ProgramID, p.Ordinal, p.Reason, training.Timestamp(c.now))
		default:
			err = tx.Unskip(c.userID, p.ProgramID, p.Ordinal)
		}
		if err != nil {
			return err
		}
		// The position is read back as stored, as the workout writes' echo is.
		pos, err := currentPosition(tx, c.userID)
		if err != nil {
			return err
		}
		out = skipSessionOut{Committed: training.Commit(p.Record, p.Effects, nil), Position: pos}
		return nil
	})
	return out, err
}
