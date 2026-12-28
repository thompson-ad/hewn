package sqlite

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/thompson-ad/hewn/internal/training"
)

// Program is a stored program's own row.
type Program struct {
	ID             string
	Title          string
	CreatedAt      string
	LibraryVersion string
	ResumeOrdinal  int
	Active         bool
	Repeats        bool // a rotation
}

// ProgramSession is a session with its state and the counts an overview shows.
type ProgramSession struct {
	training.SessionState
	SlotCount       int
	LastPerformedOn string // "" when no workout references it
}

// ProgramWeek is a week's label metadata.
type ProgramWeek struct {
	Week  int
	Title string // "" when null
	Notes string // "" when null
}

// ProgramSlot is a slot with the movement it points at.
type ProgramSlot struct {
	Ordinal      int
	Position     int
	DocumentName string
	Prescription training.Prescription
	Movement     training.Movement
}

// ActiveProgram loads the user's active program; ok is false when there is none.
func (tx *Tx) ActiveProgram(userID string) (p Program, ok bool, err error) {
	err = tx.tx.QueryRowContext(tx.ctx, `SELECT id, title, created_at, library_version, resume_ordinal, is_active, repeats
		FROM programs WHERE user_id = ? AND is_active = 1`, userID).
		Scan(&p.ID, &p.Title, &p.CreatedAt, &p.LibraryVersion, &p.ResumeOrdinal, &p.Active, &p.Repeats)
	if errors.Is(err, sql.ErrNoRows) {
		return Program{}, false, nil
	}
	if err != nil {
		return Program{}, false, fmt.Errorf("active program: %w", err)
	}
	return p, true, nil
}

// Program loads one of the user's programs, active or not.
func (tx *Tx) Program(userID, programID string) (Program, error) {
	var p Program
	err := tx.tx.QueryRowContext(tx.ctx, `SELECT id, title, created_at, library_version, resume_ordinal, is_active, repeats
		FROM programs WHERE user_id = ? AND id = ?`, userID, programID).
		Scan(&p.ID, &p.Title, &p.CreatedAt, &p.LibraryVersion, &p.ResumeOrdinal, &p.Active, &p.Repeats)
	if errors.Is(err, sql.ErrNoRows) {
		return Program{}, training.NotFound("", "no such program")
	}
	if err != nil {
		return Program{}, fmt.Errorf("program: %w", err)
	}
	return p, nil
}

// PreviousPrograms lists the user's inactive programs, newest first.
func (tx *Tx) PreviousPrograms(userID string) ([]Program, error) {
	rows, err := tx.tx.QueryContext(tx.ctx, `SELECT id, title, created_at, library_version, resume_ordinal, is_active, repeats
		FROM programs WHERE user_id = ? AND is_active = 0 ORDER BY created_at DESC, id DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("previous programs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Program{}
	for rows.Next() {
		var p Program
		if err := rows.Scan(&p.ID, &p.Title, &p.CreatedAt, &p.LibraryVersion, &p.ResumeOrdinal, &p.Active, &p.Repeats); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// programSessionsQuery is ProgramSessions' query, named so a test can read
// its plan. Each session's workouts are joined by the session, through
// workouts_by_session, and counted with their last date in one pass. A
// subquery for the last date alone would let SQLite walk every workout the
// user has by date, one-offs included, for each session (finding 12 of
// docs/stress-test-2026-10-24.md).
const programSessionsQuery = `SELECT s.ordinal, s.week, s.day, s.title, s.notes,
		(SELECT count(*) FROM slots sl WHERE sl.program_id = s.program_id AND sl.ordinal = s.ordinal),
		count(w.id), max(w.performed_on),
		EXISTS (SELECT 1 FROM session_skips k WHERE k.program_id = s.program_id AND k.ordinal = s.ordinal)
	FROM sessions s JOIN programs p ON p.id = s.program_id
	LEFT JOIN workouts w ON w.program_id = s.program_id AND w.ordinal = s.ordinal AND w.user_id = p.user_id
	WHERE p.user_id = ? AND s.program_id = ?
	GROUP BY s.ordinal
	ORDER BY s.ordinal`

// ProgramSessions loads a program's sessions in order, each with its slot
// count, the user's workouts against it, and whether it is skipped.
func (tx *Tx) ProgramSessions(userID, programID string) ([]ProgramSession, error) {
	rows, err := tx.tx.QueryContext(tx.ctx, programSessionsQuery, userID, programID)
	if err != nil {
		return nil, fmt.Errorf("program sessions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []ProgramSession
	for rows.Next() {
		var (
			s                  ProgramSession
			week, day          sql.NullInt64
			title, notes, last sql.NullString
		)
		if err := rows.Scan(&s.Ordinal, &week, &day, &title, &notes, &s.SlotCount, &s.Workouts, &last, &s.Skipped); err != nil {
			return nil, err
		}
		s.Week, s.Day, s.Title = nullInt(week), nullInt(day), nullString(title)
		s.Notes, s.LastPerformedOn = notes.String, last.String
		out = append(out, s)
	}
	return out, rows.Err()
}

// ProgramWeeks loads a program's week labels in order.
func (tx *Tx) ProgramWeeks(userID, programID string) ([]ProgramWeek, error) {
	rows, err := tx.tx.QueryContext(tx.ctx, `SELECT w.week, w.title, w.notes
		FROM program_weeks w JOIN programs p ON p.id = w.program_id
		WHERE p.user_id = ? AND w.program_id = ? ORDER BY w.week`, userID, programID)
	if err != nil {
		return nil, fmt.Errorf("program weeks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []ProgramWeek
	for rows.Next() {
		var (
			w            ProgramWeek
			title, notes sql.NullString
		)
		if err := rows.Scan(&w.Week, &title, &notes); err != nil {
			return nil, err
		}
		w.Title, w.Notes = title.String, notes.String
		out = append(out, w)
	}
	return out, rows.Err()
}

// WeekSlots loads the slots of one week's sessions, by ordinal then position,
// each with its movement.
func (tx *Tx) WeekSlots(userID, programID string, week int) ([]ProgramSlot, error) {
	return tx.slots(userID, programID, &week, nil)
}

// SessionSlots loads one session's slots in position order, each with its
// movement.
func (tx *Tx) SessionSlots(userID, programID string, ordinal int) ([]training.Slot, error) {
	rows, err := tx.slots(userID, programID, nil, &ordinal)
	if err != nil {
		return nil, err
	}
	out := []training.Slot{}
	for _, sl := range rows {
		out = append(out, training.Slot{Position: sl.Position, DocumentName: sl.DocumentName, Prescription: sl.Prescription, Movement: sl.Movement})
	}
	return out, nil
}

// slots loads a program's slots: one week's when week is not nil, one
// session's when ordinal is not nil.
func (tx *Tx) slots(userID, programID string, week, ordinal *int) ([]ProgramSlot, error) {
	rows, err := tx.tx.QueryContext(tx.ctx, `SELECT sl.ordinal, sl.position, sl.document_name, sl.sets, sl.min_value, sl.max_value, sl.unit,
			m.id, m.name, m.library_id, m.rep_unit, m.laterality
		FROM slots sl
		JOIN sessions s ON s.program_id = sl.program_id AND s.ordinal = sl.ordinal
		JOIN programs p ON p.id = sl.program_id
		JOIN movements m ON m.id = sl.movement_id AND m.user_id = p.user_id
		WHERE p.user_id = ? AND sl.program_id = ? AND (? IS NULL OR s.week = ?) AND (? IS NULL OR sl.ordinal = ?)
		ORDER BY sl.ordinal, sl.position`, userID, programID, week, week, ordinal, ordinal)
	if err != nil {
		return nil, fmt.Errorf("slots: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []ProgramSlot
	for rows.Next() {
		var (
			sl                 ProgramSlot
			unit, repUnit, lat string
			library            sql.NullString
		)
		if err := rows.Scan(&sl.Ordinal, &sl.Position, &sl.DocumentName, &sl.Prescription.Sets, &sl.Prescription.Min, &sl.Prescription.Max, &unit,
			&sl.Movement.ID, &sl.Movement.Name, &library, &repUnit, &lat); err != nil {
			return nil, err
		}
		sl.Prescription.Unit = training.MeasureUnit(unit)
		sl.Movement.LibraryID, sl.Movement.RepUnit, sl.Movement.Laterality = library.String, training.MeasureUnit(repUnit), training.Laterality(lat)
		out = append(out, sl)
	}
	return out, rows.Err()
}

// SourceDocument loads the markdown a program was imported from.
func (tx *Tx) SourceDocument(userID, programID string) (string, error) {
	var src string
	err := tx.tx.QueryRowContext(tx.ctx, `SELECT source_document FROM programs WHERE user_id = ? AND id = ?`, userID, programID).Scan(&src)
	if errors.Is(err, sql.ErrNoRows) {
		return "", training.NotFound("", "no such program")
	}
	if err != nil {
		return "", fmt.Errorf("source document: %w", err)
	}
	return src, nil
}

// SavedImport is what SaveImport created.
type SavedImport struct {
	ProgramID string
	Created   []string // the planned movements' new ids, in plan order
}

// SaveImport commits a planned import (design §5.3): it creates the planned
// movements, each with its own-name alias; adds the document-name aliases;
// deactivates the active program; and inserts the program, its weeks,
// sessions and slots.
func (tx *Tx) SaveImport(userID string, imp training.ProgramImport, now string) (SavedImport, error) {
	created, err := tx.createMovements(userID, imp.Create, now)
	if err != nil {
		return SavedImport{}, err
	}
	saved := SavedImport{ProgramID: training.NewID(training.KindProgram), Created: created}
	for _, a := range imp.Aliases {
		if err := tx.addAlias(userID, a.Alias, a.Target.StoredID(created), now); err != nil {
			return SavedImport{}, err
		}
	}
	if _, err := tx.tx.ExecContext(tx.ctx, `UPDATE programs SET is_active = 0 WHERE user_id = ? AND is_active = 1`, userID); err != nil {
		return SavedImport{}, fmt.Errorf("deactivate program: %w", err)
	}
	if _, err := tx.tx.ExecContext(tx.ctx, `INSERT INTO programs (id, user_id, title, source_document, resume_ordinal, is_active, library_version, repeats, created_at)
		VALUES (?, ?, ?, ?, ?, 1, ?, ?, ?)`, saved.ProgramID, userID, imp.Title, imp.Source, imp.ResumeOrdinal, imp.LibraryVersion, imp.Repeats, now); err != nil {
		return SavedImport{}, fmt.Errorf("insert program: %w", err)
	}
	for _, w := range imp.Weeks {
		if _, err := tx.tx.ExecContext(tx.ctx, `INSERT INTO program_weeks (program_id, week, title, notes) VALUES (?, ?, ?, ?)`,
			saved.ProgramID, w.Number, nullable(w.Title), nullable(w.Notes)); err != nil {
			return SavedImport{}, fmt.Errorf("insert week: %w", err)
		}
	}
	insertSlot, err := tx.tx.PrepareContext(tx.ctx, `INSERT INTO slots (program_id, ordinal, position, movement_id, document_name, sets, min_value, max_value, unit)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return SavedImport{}, fmt.Errorf("prepare slot insert: %w", err)
	}
	defer func() { _ = insertSlot.Close() }()
	for _, s := range imp.Sessions {
		var week, day any // a rotation's session has neither
		if s.Week > 0 {
			week, day = s.Week, s.Day
		}
		if _, err := tx.tx.ExecContext(tx.ctx, `INSERT INTO sessions (program_id, ordinal, week, day, title, notes) VALUES (?, ?, ?, ?, ?, ?)`,
			saved.ProgramID, s.Ordinal, week, day, nullable(s.Title), nullable(s.Notes)); err != nil {
			return SavedImport{}, fmt.Errorf("insert session: %w", err)
		}
		for _, sl := range s.Slots {
			p := sl.Prescription
			if _, err := insertSlot.ExecContext(tx.ctx, saved.ProgramID, s.Ordinal, sl.Position, sl.Target.StoredID(created), sl.DocumentName,
				p.Sets, p.Min, p.Max, string(p.Unit)); err != nil {
				return SavedImport{}, fmt.Errorf("insert slot: %w", err)
			}
		}
	}
	return saved, nil
}

func (tx *Tx) addAlias(userID, alias, movementID, now string) error {
	if _, err := tx.tx.ExecContext(tx.ctx, `INSERT INTO movement_aliases (user_id, alias_key, alias, movement_id, created_at)
		VALUES (?, ?, ?, ?, ?)`, userID, training.Key(alias), alias, movementID, now); err != nil {
		return fmt.Errorf("insert alias %q: %w", alias, err)
	}
	return nil
}

// nullable binds "" as NULL.
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullInt(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	return new(int(n.Int64))
}

func nullString(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	return new(s.String)
}

// SaveSkip stores a planned skip or unskip (design §5.6): a rotation's in
// rotation_skips, a weekly program's in session_skips.
func (tx *Tx) SaveSkip(userID string, plan training.SkipPlan, now string) error {
	switch {
	case plan.Repeats && plan.Skip:
		return tx.rotationSkip(userID, plan.ProgramID, plan.Ordinal, plan.Reason, plan.SkippedOn, now)
	case plan.Repeats:
		for _, id := range plan.SkipIDs {
			if err := tx.rotationUnskip(userID, id); err != nil {
				return err
			}
		}
		return nil
	case plan.Skip:
		return tx.skip(userID, plan.ProgramID, plan.Ordinal, plan.Reason, now)
	}
	return tx.unskip(userID, plan.ProgramID, plan.Ordinal)
}

// skip marks a session of the user's program skipped.
func (tx *Tx) skip(userID, programID string, ordinal int, reason, now string) error {
	res, err := tx.tx.ExecContext(tx.ctx, `INSERT INTO session_skips (id, program_id, ordinal, reason, created_at)
		SELECT ?, p.id, s.ordinal, ?, ?
		FROM programs p JOIN sessions s ON s.program_id = p.id
		WHERE p.user_id = ? AND p.id = ? AND s.ordinal = ?`,
		training.NewID(training.KindSkip), nullable(reason), now, userID, programID, ordinal)
	if err != nil {
		return fmt.Errorf("insert skip: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("insert skip: %d rows, %w", n, err)
	}
	return nil
}

// rotationSkip skips a session of the user's rotation, dated skippedOn, so
// it counts for the pass that date falls in (design §5.6).
func (tx *Tx) rotationSkip(userID, programID string, ordinal int, reason, skippedOn, now string) error {
	res, err := tx.tx.ExecContext(tx.ctx, `INSERT INTO rotation_skips (id, program_id, ordinal, reason, skipped_on, created_at)
		SELECT ?, p.id, s.ordinal, ?, ?, ?
		FROM programs p JOIN sessions s ON s.program_id = p.id
		WHERE p.user_id = ? AND p.id = ? AND p.repeats = 1 AND s.ordinal = ?`,
		training.NewID(training.KindRotationSkip), nullable(reason), skippedOn, now, userID, programID, ordinal)
	if err != nil {
		return fmt.Errorf("insert rotation skip: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("insert rotation skip: %d rows, %w", n, err)
	}
	return nil
}

// rotationUnskip removes one of the user's rotation skips.
func (tx *Tx) rotationUnskip(userID, id string) error {
	res, err := tx.tx.ExecContext(tx.ctx, `DELETE FROM rotation_skips
		WHERE id = ? AND program_id IN (SELECT id FROM programs WHERE user_id = ?)`, id, userID)
	if err != nil {
		return fmt.Errorf("delete rotation skip: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("delete rotation skip: %d rows, %w", n, err)
	}
	return nil
}

// unskip removes a session's skip from the user's program.
func (tx *Tx) unskip(userID, programID string, ordinal int) error {
	res, err := tx.tx.ExecContext(tx.ctx, `DELETE FROM session_skips
		WHERE program_id = ? AND ordinal = ? AND program_id IN (SELECT id FROM programs WHERE user_id = ?)`,
		programID, ordinal, userID)
	if err != nil {
		return fmt.Errorf("delete skip: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("delete skip: %d rows, %w", n, err)
	}
	return nil
}
