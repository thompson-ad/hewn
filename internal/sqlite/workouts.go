package sqlite

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/thompson-ad/hewn/internal/training"
)

// ProgramSlots loads every slot of the user's program, by session ordinal,
// each with its movement.
func (tx *Tx) ProgramSlots(userID, programID string) (map[int][]training.Slot, error) {
	rows, err := tx.slots(userID, programID, nil, nil)
	if err != nil {
		return nil, err
	}
	out := map[int][]training.Slot{}
	for _, sl := range rows {
		out[sl.Ordinal] = append(out[sl.Ordinal], training.Slot{Position: sl.Position, DocumentName: sl.DocumentName,
			Prescription: sl.Prescription, Movement: sl.Movement})
	}
	return out, nil
}

// ProgramWorkouts lists the user's workouts against a program: which
// session each answers and when it was done.
func (tx *Tx) ProgramWorkouts(userID, programID string) ([]training.WorkoutRef, error) {
	rows, err := tx.tx.QueryContext(tx.ctx, `SELECT id, ordinal, performed_on FROM workouts
		WHERE user_id = ? AND program_id = ? ORDER BY performed_on, created_at, id`, userID, programID)
	if err != nil {
		return nil, fmt.Errorf("program workouts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []training.WorkoutRef
	for rows.Next() {
		var w training.WorkoutRef
		if err := rows.Scan(&w.ID, &w.Ordinal, &w.PerformedOn); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// RotationEvents lists what a rotation's passes are walked from (design
// §5.4): the user's workouts against the program and its skips.
func (tx *Tx) RotationEvents(userID, programID string) ([]training.RotationEvent, error) {
	rows, err := tx.tx.QueryContext(tx.ctx, `SELECT ordinal, performed_on, created_at, id, 0 FROM workouts
		WHERE user_id = ?1 AND program_id = ?2
		UNION ALL
		SELECT k.ordinal, k.skipped_on, k.created_at, k.id, 1 FROM rotation_skips k JOIN programs p ON p.id = k.program_id
		WHERE p.user_id = ?1 AND k.program_id = ?2
		ORDER BY 2, 3, 4`, userID, programID)
	if err != nil {
		return nil, fmt.Errorf("rotation events: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []training.RotationEvent
	for rows.Next() {
		var e training.RotationEvent
		if err := rows.Scan(&e.Ordinal, &e.Date, &e.CreatedAt, &e.ID, &e.Skip); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// OneOffWorkouts lists the user's one-off workouts, which answer no session,
// with their dates, oldest first.
func (tx *Tx) OneOffWorkouts(userID string) ([]training.WorkoutRef, error) {
	rows, err := tx.tx.QueryContext(tx.ctx, `SELECT w.id, w.performed_on,
			(SELECT json_group_array(DISTINCT p.movement_id) FROM performances p
				WHERE p.workout_id = w.id AND p.movement_id IS NOT NULL)
		FROM workouts w
		WHERE w.user_id = ? AND w.program_id IS NULL ORDER BY w.performed_on, w.created_at, w.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("one-off workouts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []training.WorkoutRef
	for rows.Next() {
		var (
			w         training.WorkoutRef
			movements string
		)
		if err := rows.Scan(&w.ID, &w.PerformedOn, &movements); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(movements), &w.MovementIDs); err != nil {
			return nil, fmt.Errorf("one-off workout %s's movements: %w", w.ID, err)
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// HeaviestLoads finds, for each of the user's movements given, the heaviest
// load above 0 recorded in each unit, leaving out workout except (a
// correction's own; "" leaves out none). A recap warns about a load far
// above it (decision 0049). Movements with no such load are absent.
func (tx *Tx) HeaviestLoads(userID string, movementIDs []string, except string) (map[string][]training.Load, error) {
	out := map[string][]training.Load{}
	if len(movementIDs) == 0 {
		return out, nil
	}
	ids, err := json.Marshal(movementIDs)
	if err != nil {
		return nil, err
	}
	rows, err := tx.tx.QueryContext(tx.ctx, `SELECT p.movement_id, s.load_unit, max(s.load)
		FROM performances p JOIN workouts w ON w.id = p.workout_id JOIN sets s ON s.performance_id = p.id
		WHERE w.user_id = ? AND p.movement_id IN (SELECT value FROM json_each(?)) AND w.id <> ? AND s.load > 0
		GROUP BY p.movement_id, s.load_unit
		ORDER BY p.movement_id, s.load_unit`, userID, string(ids), except)
	if err != nil {
		return nil, fmt.Errorf("heaviest loads: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			id, unit string
			l        training.Load
		)
		if err := rows.Scan(&id, &unit, &l.Value); err != nil {
			return nil, err
		}
		l.Unit = training.LoadUnit(unit)
		out[id] = append(out[id], l)
	}
	return out, rows.Err()
}

// SaveWorkout stores a planned workout (design §5.5): it creates the planned
// movements, each with its own-name alias, then inserts the workout, its
// performances and sets, and its bodyweight entry. It returns the new id.
func (tx *Tx) SaveWorkout(userID string, plan training.WorkoutPlan, now string) (string, error) {
	created, err := tx.createMovements(userID, plan.Create, now)
	if err != nil {
		return "", err
	}
	w := plan.Workout
	id := training.NewID(training.KindWorkout)
	var ordinal any
	if w.Session != nil {
		ordinal = w.Session.Ordinal
	}
	if _, err := tx.tx.ExecContext(tx.ctx, `INSERT INTO workouts (id, user_id, program_id, ordinal, performed_on, gym, notes, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, userID, nullable(w.ProgramID), ordinal, w.PerformedOn, w.Gym, nullable(w.Notes), now, now); err != nil {
		return "", fmt.Errorf("insert workout: %w", err)
	}
	if err := tx.insertWorkoutBody(userID, id, plan, created, now); err != nil {
		return "", err
	}
	return id, nil
}

// ReplaceWorkout replaces one of the user's workouts with a planned one
// (update_workout, design §5.5): it creates the planned movements, rewrites
// the workout's own row (keeping its id and created_at), and replaces all its
// performances, sets and bodyweight entry.
func (tx *Tx) ReplaceWorkout(userID, id string, plan training.WorkoutPlan, now string) error {
	created, err := tx.createMovements(userID, plan.Create, now)
	if err != nil {
		return err
	}
	w := plan.Workout
	var ordinal any
	if w.Session != nil {
		ordinal = w.Session.Ordinal
	}
	res, err := tx.tx.ExecContext(tx.ctx, `UPDATE workouts SET program_id = ?, ordinal = ?, performed_on = ?, gym = ?, notes = ?, updated_at = ?
		WHERE user_id = ? AND id = ?`, nullable(w.ProgramID), ordinal, w.PerformedOn, w.Gym, nullable(w.Notes), now, userID, id)
	if err != nil {
		return fmt.Errorf("update workout: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("update workout: %d rows, %w", n, err)
	}
	if err := tx.clearWorkoutBody(userID, id); err != nil {
		return err
	}
	return tx.insertWorkoutBody(userID, id, plan, created, now)
}

// DeleteWorkout deletes one of the user's workouts with its performances,
// sets and bodyweight entry.
func (tx *Tx) DeleteWorkout(userID, id string) error {
	if err := tx.clearWorkoutBody(userID, id); err != nil {
		return err
	}
	res, err := tx.tx.ExecContext(tx.ctx, `DELETE FROM workouts WHERE user_id = ? AND id = ?`, userID, id)
	if err != nil {
		return fmt.Errorf("delete workout: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("delete workout: %d rows, %w", n, err)
	}
	return nil
}

// clearWorkoutBody deletes a workout's performances (their sets cascade)
// and its bodyweight entry.
func (tx *Tx) clearWorkoutBody(userID, id string) error {
	if _, err := tx.tx.ExecContext(tx.ctx, `DELETE FROM performances
		WHERE workout_id IN (SELECT id FROM workouts WHERE user_id = ? AND id = ?)`, userID, id); err != nil {
		return fmt.Errorf("delete performances: %w", err)
	}
	if _, err := tx.tx.ExecContext(tx.ctx, `DELETE FROM bodyweight_entries WHERE user_id = ? AND workout_id = ?`, userID, id); err != nil {
		return fmt.Errorf("delete bodyweight: %w", err)
	}
	return nil
}

// insertWorkoutBody inserts a planned workout's performances, sets and
// bodyweight entry under workoutID. created are the ids of plan.Create.
func (tx *Tx) insertWorkoutBody(userID, workoutID string, plan training.WorkoutPlan, created []string, now string) error {
	w := plan.Workout
	for i, p := range w.Performances {
		pid := training.NewID(training.KindPerformance)
		movement := nullable(plan.Targets[i].StoredID(created)) // NULL when dropped
		var prescribed, slot any
		if p.Prescribed != nil {
			prescribed = p.Prescribed.ID
		}
		if p.Slot != 0 {
			slot = p.Slot
		}
		if _, err := tx.tx.ExecContext(tx.ctx, `INSERT INTO performances (id, workout_id, position, slot_position, status, movement_id, prescribed_movement_id, reason, notes)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, pid, workoutID, i+1, slot, string(p.Status), movement, prescribed, nullable(string(p.Reason)), nullable(p.Notes)); err != nil {
			return fmt.Errorf("insert performance: %w", err)
		}
		for _, s := range p.Sets {
			var loadUnit any
			if s.LoadUnit != nil {
				loadUnit = string(*s.LoadUnit)
			}
			var distanceUnit any
			if s.DistanceUnit != nil {
				distanceUnit = string(*s.DistanceUnit)
			}
			var notes any
			if s.Notes != nil {
				notes = *s.Notes
			}
			if _, err := tx.tx.ExecContext(tx.ctx, `INSERT INTO sets (id, performance_id, position, side, value, unit, load, load_unit, distance, distance_unit, notes)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, training.NewID(training.KindSet), pid, s.Position, string(s.Side), s.Value, string(s.Unit),
				s.Load, loadUnit, s.Distance, distanceUnit, notes); err != nil {
				return fmt.Errorf("insert set: %w", err)
			}
		}
	}
	if b := w.Bodyweight; b != nil {
		if _, err := tx.tx.ExecContext(tx.ctx, `INSERT INTO bodyweight_entries (id, user_id, measured_on, value, unit, workout_id, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, training.NewID(training.KindBodyweight), userID, w.PerformedOn, b.Value, string(b.Unit), workoutID, now); err != nil {
			return fmt.Errorf("insert bodyweight: %w", err)
		}
	}
	return nil
}

// Workout loads one of the user's workouts. Another user's id, or one that
// doesn't exist, is not_found.
func (tx *Tx) Workout(userID, id string) (training.StoredWorkout, error) {
	var (
		w                       training.StoredWorkout
		programID, title, notes sql.NullString
		ordinal, week, day      sql.NullInt64
	)
	err := tx.tx.QueryRowContext(tx.ctx, `SELECT w.id, w.program_id, w.ordinal, s.week, s.day, s.title, w.performed_on, w.gym, w.notes, w.created_at, w.updated_at
		FROM workouts w LEFT JOIN sessions s ON s.program_id = w.program_id AND s.ordinal = w.ordinal
		WHERE w.user_id = ? AND w.id = ?`, userID, id).
		Scan(&w.ID, &programID, &ordinal, &week, &day, &title, &w.PerformedOn, &w.Gym, &notes, &w.CreatedAt, &w.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return training.StoredWorkout{}, training.NotFound("workout_id", "you have no workout with that id; it may have been deleted").
			WithHint("list_recent_workouts shows your workouts and their ids")
	}
	if err != nil {
		return training.StoredWorkout{}, fmt.Errorf("workout: %w", err)
	}
	w.ProgramID, w.Notes = programID.String, notes.String
	if ordinal.Valid {
		w.Session = &training.SessionOut{Ordinal: int(ordinal.Int64), Week: nullInt(week), Day: nullInt(day), Title: nullString(title)}
	}
	if w.Performances, err = tx.performances(userID, id); err != nil {
		return training.StoredWorkout{}, err
	}
	var b training.Bodyweight
	var unit string
	err = tx.tx.QueryRowContext(tx.ctx, `SELECT value, unit FROM bodyweight_entries WHERE user_id = ? AND workout_id = ?`, userID, id).Scan(&b.Value, &unit)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return training.StoredWorkout{}, fmt.Errorf("workout bodyweight: %w", err)
	default:
		b.Unit = training.LoadUnit(unit)
		w.Bodyweight = &b
	}
	return w, nil
}

// performances loads a workout's performances in position order, with their
// movements and sets.
func (tx *Tx) performances(userID, workoutID string) ([]training.StoredPerformance, error) {
	rows, err := tx.tx.QueryContext(tx.ctx, `SELECT p.id, p.slot_position, p.status, p.reason, p.notes,
			m.id, m.name, m.library_id, m.rep_unit, m.laterality,
			pm.id, pm.name, pm.library_id, pm.rep_unit, pm.laterality
		FROM performances p
		JOIN workouts w ON w.id = p.workout_id
		LEFT JOIN movements m ON m.id = p.movement_id AND m.user_id = w.user_id
		LEFT JOIN movements pm ON pm.id = p.prescribed_movement_id AND pm.user_id = w.user_id
		WHERE w.user_id = ? AND p.workout_id = ?
		ORDER BY p.position`, userID, workoutID)
	if err != nil {
		return nil, fmt.Errorf("performances: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []training.StoredPerformance
	index := map[string]int{}
	for rows.Next() {
		var (
			p                 training.StoredPerformance
			slot              sql.NullInt64
			status            string
			reason, notes     sql.NullString
			performed, slotOf nullMovement
		)
		if err := rows.Scan(&p.ID, &slot, &status, &reason, &notes,
			&performed.id, &performed.name, &performed.library, &performed.repUnit, &performed.laterality,
			&slotOf.id, &slotOf.name, &slotOf.library, &slotOf.repUnit, &slotOf.laterality); err != nil {
			return nil, err
		}
		p.Slot, p.Status = int(slot.Int64), training.PerformanceStatus(status)
		p.Reason, p.Notes = training.Reason(reason.String), notes.String
		p.Movement, p.Prescribed = performed.movement(), slotOf.movement()
		p.Sets = []training.SetOut{}
		index[p.ID] = len(out)
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	sets, err := tx.tx.QueryContext(tx.ctx, `SELECT s.performance_id, s.position, s.side, s.value, s.unit, s.load, s.load_unit, s.distance, s.distance_unit, s.notes
		FROM sets s JOIN performances p ON p.id = s.performance_id JOIN workouts w ON w.id = p.workout_id
		WHERE w.user_id = ? AND w.id = ?
		ORDER BY p.position, s.position`, userID, workoutID)
	if err != nil {
		return nil, fmt.Errorf("sets: %w", err)
	}
	defer func() { _ = sets.Close() }()
	for sets.Next() {
		var (
			pid, side, unit               string
			s                             training.SetOut
			load, distance                sql.NullFloat64
			loadUnit, distanceUnit, notes sql.NullString
		)
		if err := sets.Scan(&pid, &s.Position, &side, &s.Value, &unit, &load, &loadUnit, &distance, &distanceUnit, &notes); err != nil {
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
		i := index[pid]
		out[i].Sets = append(out[i].Sets, s)
	}
	return out, sets.Err()
}

// nullMovement scans a movement from a LEFT JOIN.
type nullMovement struct {
	id, name, library, repUnit, laterality sql.NullString
}

func (n nullMovement) movement() *training.Movement {
	if !n.id.Valid {
		return nil
	}
	return &training.Movement{ID: n.id.String, Name: n.name.String, LibraryID: n.library.String,
		RepUnit: training.MeasureUnit(n.repUnit.String), Laterality: training.Laterality(n.laterality.String)}
}

// RecentWorkouts lists the ids of the user's newest workouts, by date and
// then by when they were recorded, with how many workouts there are in all.
func (tx *Tx) RecentWorkouts(userID string, limit int) (ids []string, total int, err error) {
	if err := tx.tx.QueryRowContext(tx.ctx, `SELECT count(*) FROM workouts WHERE user_id = ?`, userID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count workouts: %w", err)
	}
	rows, err := tx.tx.QueryContext(tx.ctx, `SELECT id FROM workouts WHERE user_id = ?
		ORDER BY performed_on DESC, created_at DESC, id DESC LIMIT ?`, userID, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("recent workouts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, 0, err
		}
		ids = append(ids, id)
	}
	return ids, total, rows.Err()
}

// createMovements creates planned movements, each with its own-name alias,
// and returns their new ids in order.
func (tx *Tx) createMovements(userID string, ms []training.Movement, now string) ([]string, error) {
	ids := make([]string, len(ms))
	for i, m := range ms {
		id := training.NewID(training.KindMovement)
		if _, err := tx.tx.ExecContext(tx.ctx, `INSERT INTO movements (id, user_id, name, library_id, rep_unit, laterality, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, id, userID, m.Name, nullable(m.LibraryID), string(m.RepUnit), string(m.Laterality), now); err != nil {
			return nil, fmt.Errorf("insert movement: %w", err)
		}
		if err := tx.addAlias(userID, m.Name, id, now); err != nil {
			return nil, err
		}
		ids[i] = id
	}
	return ids, nil
}
