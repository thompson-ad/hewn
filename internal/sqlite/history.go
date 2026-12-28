package sqlite

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/thompson-ad/hewn/internal/training"
)

// pastPerformancesCountQuery counts the user's performances of some
// movements since a date. CROSS JOIN keeps performances the outer loop
// (SQLite never reorders it), so the count reads the movements' own
// performances through performances_by_movement rather than every workout
// the user has by date: a slot movement with no history costs nothing,
// however many one-offs were recorded (finding 12 of
// docs/stress-test-2026-10-24.md). It is named so a test can read its plan.
const pastPerformancesCountQuery = `SELECT count(*)
	FROM performances p CROSS JOIN workouts w ON w.id = p.workout_id
	WHERE w.user_id = ? AND p.movement_id IN (SELECT value FROM json_each(?)) AND w.performed_on >= ?`

// pastPerformancesQuery loads what pastPerformancesCountQuery counts, and
// pastPerformancesOrder puts it newest first, up to a limit.
const (
	pastPerformancesQuery = `SELECT p.id, w.id, w.performed_on, w.gym, w.program_id, w.ordinal, s.week, s.day, s.title,
		p.status, m.id, m.name, pm.id, pm.name, p.reason, p.notes
	FROM performances p
	JOIN workouts w ON w.id = p.workout_id
	JOIN movements m ON m.id = p.movement_id AND m.user_id = w.user_id
	LEFT JOIN movements pm ON pm.id = p.prescribed_movement_id AND pm.user_id = w.user_id AND p.status = 'swapped'
	LEFT JOIN sessions s ON s.program_id = w.program_id AND s.ordinal = w.ordinal
	WHERE w.user_id = ? AND p.movement_id IN (SELECT value FROM json_each(?)) AND w.performed_on >= ?`
	pastPerformancesOrder = `
	ORDER BY w.performed_on DESC, w.created_at DESC, w.id DESC, p.position DESC
	LIMIT ?`
)

// withSets leaves out, in a query over performances p, those with no sets:
// work done without its numbers (decision 0073).
const withSets = ` AND EXISTS (SELECT 1 FROM sets st WHERE st.performance_id = p.id)`

// PastPerformances loads the user's performances of the given movements
// done on or after since ("" for all), newest first: by the workout's date,
// then by when it was recorded, then later in the workout first. A dropped
// performance has no movement, so it never appears. A swapped one names the
// slot's movement it replaced; any other has no prescribed movement (decision
// 0031). It returns at most limit, and how many there are in all. The newest
// are found by walking the user's workouts newest first, which stops once it
// has them; when there are none, nothing is walked. Work done without its
// numbers is among them, with no sets.
func (tx *Tx) PastPerformances(userID string, movementIDs []string, since string, limit int) ([]training.PastPerformance, int, error) {
	return tx.pastPerformances(userID, movementIDs, since, limit, false)
}

// LastPerformances loads a movement's newest performances for the session
// read, at most limit, as PastPerformances does but only those with sets: one
// without would push out one whose numbers the user can go by (decision 0073).
func (tx *Tx) LastPerformances(userID, movementID string, limit int) ([]training.PastPerformance, error) {
	past, _, err := tx.pastPerformances(userID, []string{movementID}, "", limit, true)
	return past, err
}

// pastPerformances is PastPerformances, or with onlyWithSets those that have
// sets. The count and the walk leave out the same ones: were they to differ, a
// movement with nothing to find would walk the user's whole history.
func (tx *Tx) pastPerformances(userID string, movementIDs []string, since string, limit int, onlyWithSets bool) ([]training.PastPerformance, int, error) {
	ids, err := json.Marshal(append([]string{}, movementIDs...))
	if err != nil {
		return nil, 0, err
	}
	count, walk := pastPerformancesCountQuery, pastPerformancesQuery+pastPerformancesOrder
	if onlyWithSets {
		count, walk = pastPerformancesCountQuery+withSets, pastPerformancesQuery+withSets+pastPerformancesOrder
	}
	var total int
	if err := tx.tx.QueryRowContext(tx.ctx, count, userID, string(ids), since).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count past performances: %w", err)
	}
	if total == 0 {
		return []training.PastPerformance{}, 0, nil
	}
	rows, err := tx.tx.QueryContext(tx.ctx, walk, userID, string(ids), since, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("past performances: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []training.PastPerformance{}
	var performanceIDs []string
	for rows.Next() {
		var (
			pid                                            string
			p                                              training.PastPerformance
			programID, title, prescribedID, prescribedName sql.NullString
			reason, notes                                  sql.NullString
			ordinal, week, day                             sql.NullInt64
			status                                         string
		)
		if err := rows.Scan(&pid, &p.WorkoutID, &p.PerformedOn, &p.Gym, &programID, &ordinal, &week, &day, &title,
			&status, &p.Movement.ID, &p.Movement.Name, &prescribedID, &prescribedName, &reason, &notes); err != nil {
			return nil, 0, err
		}
		p.ProgramID, p.Status, p.Notes = nullString(programID), training.PerformanceStatus(status), nullString(notes)
		if prescribedID.Valid {
			p.Prescribed = &training.MovementName{ID: prescribedID.String, Name: prescribedName.String}
		}
		if reason.Valid {
			p.Reason = new(training.Reason(reason.String))
		}
		if ordinal.Valid {
			p.Session = &training.SessionOut{Ordinal: int(ordinal.Int64), Week: nullInt(week), Day: nullInt(day), Title: nullString(title)}
		}
		p.Sets = []training.SetOut{}
		performanceIDs = append(performanceIDs, pid)
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	sets, err := tx.setsOf(userID, performanceIDs)
	if err != nil {
		return nil, 0, err
	}
	for i, pid := range performanceIDs {
		if s, ok := sets[pid]; ok {
			out[i].Sets = s
		}
	}
	return out, total, nil
}

// setsOf loads the sets of the user's performances, by performance id, in order.
func (tx *Tx) setsOf(userID string, performanceIDs []string) (map[string][]training.SetOut, error) {
	out := map[string][]training.SetOut{}
	if len(performanceIDs) == 0 {
		return out, nil
	}
	ids, err := json.Marshal(performanceIDs)
	if err != nil {
		return nil, err
	}
	rows, err := tx.tx.QueryContext(tx.ctx, `SELECT s.performance_id, s.position, s.side, s.value, s.unit, s.load, s.load_unit, s.distance, s.distance_unit, s.notes
		FROM sets s JOIN performances p ON p.id = s.performance_id JOIN workouts w ON w.id = p.workout_id
		WHERE w.user_id = ? AND s.performance_id IN (SELECT value FROM json_each(?))
		ORDER BY s.performance_id, s.position`, userID, string(ids))
	if err != nil {
		return nil, fmt.Errorf("sets: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			pid, side, unit               string
			s                             training.SetOut
			load, distance                sql.NullFloat64
			loadUnit, distanceUnit, notes sql.NullString
		)
		if err := rows.Scan(&pid, &s.Position, &side, &s.Value, &unit, &load, &loadUnit, &distance, &distanceUnit, &notes); err != nil {
			return nil, err
		}
		s.Side, s.Unit, s.Notes = training.Side(side), training.MeasureUnit(unit), nullString(notes)
		if load.Valid {
			s.Load = new(load.Float64)
		}
		if loadUnit.Valid {
			s.LoadUnit = new(training.LoadUnit(loadUnit.String))
		}
		if distance.Valid {
			s.Distance = new(distance.Float64)
		}
		if distanceUnit.Valid {
			s.DistanceUnit = new(training.DistanceUnit(distanceUnit.String))
		}
		out[pid] = append(out[pid], s)
	}
	return out, rows.Err()
}

// LatestBodyweight loads the user's latest bodyweight entry, by the date it
// was measured and then by when it was recorded (design §5.7); nil when
// there is none.
func (tx *Tx) LatestBodyweight(userID string) (*training.BodyweightEntry, error) {
	var (
		b    training.BodyweightEntry
		unit string
	)
	err := tx.tx.QueryRowContext(tx.ctx, `SELECT value, unit, measured_on FROM bodyweight_entries WHERE user_id = ?
		ORDER BY measured_on DESC, created_at DESC, id DESC LIMIT 1`, userID).Scan(&b.Value, &unit, &b.MeasuredOn)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("latest bodyweight: %w", err)
	}
	b.Unit = training.LoadUnit(unit)
	return &b, nil
}
