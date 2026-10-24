package mcpserver

import (
	"context"
	"time"

	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/training"
)

func (s *server) addWorkoutTools() {
	addWriteTool(s, tool{
		name:  "record_workout",
		title: "Record a workout",
		description: "Post-workout recap. Records what the user did, against one session of the active program or as a one-off workout " +
			"that answers no session. Against a session: one performance per slot (done, swapped or dropped, with a reason) plus any added work. " +
			"A one-off: added work only, and the position does not move. Each performance has sets of actual reps or seconds and external load, " +
			"left and right sets for unilateral movements. Warm-ups are not recorded; RPE and RIR belong in notes. " +
			"Not for choosing loads or writing programs.",
		kind: kindWrite,
	}, s.previewRecord, s.recordWorkout)

	addWriteTool(s, tool{
		name:  "update_workout",
		title: "Correct a workout",
		description: "Corrects a recorded workout by id: replaces its session, date, gym, notes, bodyweight and every performance and set " +
			"with the recap given, keeping its id and when it was first recorded. Takes record_workout's recap plus workout_id. " +
			"A correction keeps the workout's kind: a one-off stays a one-off, and a workout against a session keeps answering a session " +
			"of its own program. Not for recording a new workout.",
		kind:       kindWriteDestructive,
		idempotent: true,
	}, s.previewUpdate, s.updateWorkout)

	addWriteTool(s, tool{
		name:  "delete_workout",
		title: "Delete a workout",
		description: "Deletes a recorded workout by id, with its performances, sets and the bodyweight recorded with it; the session it answered " +
			"becomes incomplete again unless something else completes it. Not for skipping a session.",
		kind:       kindWriteDestructive,
		idempotent: true,
	}, s.previewDelete, s.deleteWorkout)

	addTool(s, tool{
		name:  "get_workout",
		title: "Get a workout",
		description: "Returns one recorded workout by id exactly as stored: its session, date, gym, notes, bodyweight, and every performance " +
			"with its movement, the slot's movement, reason and sets. Not for history across workouts.",
		kind: kindRead,
	}, s.getWorkout)

	addTool(s, tool{
		name:  "list_recent_workouts",
		title: "List recent workouts",
		description: "Lists the user's most recent workouts, newest first, each with its session, date, gym and a one-line summary " +
			"of every performance, for audit and correction. Not for a movement's progression.",
		kind: kindRead,
	}, s.listRecentWorkouts)
}

// recordWorkoutOut is record_workout's output (design §7.4).
type recordWorkoutOut struct {
	training.Committed[training.WorkoutOut]
	Position training.Position `json:"position" jsonschema:"where the user is in the active program afterwards"`
}

// recap loads what a recap is normalised against and plans it. A new
// workout answers a session of the active program, or none (a one-off); an
// update (replacing not nil) answers one of the program its workout already
// belongs to, active or not, so correcting an old workout never moves it to a
// new program. A recap with no session loads no program at all: a one-off
// answers none and leaves the position alone, which the commit reads back
// (echoWorkout), and a correction that drops its workout's session is
// refused before any program is needed.
func (s *server) recap(tx *sqlite.Tx, userID string, in training.WorkoutIn, now time.Time, replacing *training.StoredWorkout) (training.WorkoutPlan, error) {
	profile, err := tx.Profile(userID)
	if err != nil {
		return training.WorkoutPlan{}, err
	}
	ms, err := tx.UserMovements(userID)
	if err != nil {
		return training.WorkoutPlan{}, err
	}
	r := training.Recap{In: in, Movements: ms, Profile: profile, Replacing: replacing}
	if in.Session == nil {
		if r.OneOffs, err = tx.OneOffWorkouts(userID); err != nil {
			return training.WorkoutPlan{}, err
		}
	} else if r.Program, err = recapProgram(tx, userID, replacing); err != nil {
		return training.WorkoutPlan{}, err
	}
	plan, perr := training.PlanWorkout(r, s.lib, now)
	if perr != nil {
		return training.WorkoutPlan{}, perr
	}
	// A load far over a movement's heaviest needs that movement's history,
	// known once the recap is planned; a correction's own workout is left out.
	except := ""
	if replacing != nil {
		except = replacing.ID
	}
	heaviest, err := tx.HeaviestLoads(userID, plan.Workout.MovementIDs(), except)
	if err != nil {
		return training.WorkoutPlan{}, err
	}
	plan.Warnings = append(plan.Warnings, training.OverHeaviest(plan.Workout, heaviest)...)
	return plan, nil
}

// recapProgram loads the program a recap against a session answers: the
// active one for a new workout, the workout's own for a correction; nil when
// there is none.
func recapProgram(tx *sqlite.Tx, userID string, replacing *training.StoredWorkout) (*training.ProgramSnapshot, error) {
	var (
		program sqlite.Program
		ok      bool
		err     error
	)
	switch {
	case replacing == nil:
		program, ok, err = tx.ActiveProgram(userID)
	case replacing.ProgramID != "":
		program, err = tx.Program(userID, replacing.ProgramID)
		ok = err == nil
	}
	if err != nil || !ok {
		return nil, err
	}
	return loadSnapshot(tx, userID, program)
}

// loadSnapshot loads a program as a recap needs it.
func loadSnapshot(tx *sqlite.Tx, userID string, p sqlite.Program) (*training.ProgramSnapshot, error) {
	sessions, err := tx.ProgramSessions(userID, p.ID)
	if err != nil {
		return nil, err
	}
	a, err := positioned(tx, userID, p, sessions)
	if err != nil {
		return nil, err
	}
	snap := &training.ProgramSnapshot{ActiveProgram: *a, Active: p.Active, CreatedAt: p.CreatedAt}
	if snap.Slots, err = tx.ProgramSlots(userID, p.ID); err != nil {
		return nil, err
	}
	if snap.Workouts, err = tx.ProgramWorkouts(userID, p.ID); err != nil {
		return nil, err
	}
	return snap, nil
}

func (s *server) previewRecord(ctx context.Context, c call, in training.WorkoutIn) (preview, error) {
	var plan training.WorkoutPlan
	err := s.db.Read(ctx, func(tx *sqlite.Tx) (err error) {
		plan, err = s.recap(tx, c.userID, in, c.now, nil)
		return err
	})
	if err != nil {
		return preview{}, err
	}
	return preview{Record: plan.Workout.Out(s.lib), Effects: plan.Effects, Warnings: plan.Warnings}, nil
}

func (s *server) recordWorkout(ctx context.Context, c call, in training.WorkoutIn) (recordWorkoutOut, error) {
	var out recordWorkoutOut
	err := s.db.Write(ctx, func(tx *sqlite.Tx) error {
		plan, err := s.recap(tx, c.userID, in, c.now, nil)
		if err != nil {
			return err
		}
		id, err := tx.SaveWorkout(c.userID, plan, training.Timestamp(c.now))
		if err != nil {
			return err
		}
		out, err = s.echoWorkout(tx, c.userID, id, plan.Effects, plan.Warnings)
		return err
	})
	return out, err
}

// echoWorkout reads a workout back as stored, inside the write that stored
// it, with the active program's position afterwards.
func (s *server) echoWorkout(tx *sqlite.Tx, userID, id string, effects, warnings []string) (recordWorkoutOut, error) {
	stored, err := tx.Workout(userID, id)
	if err != nil {
		return recordWorkoutOut{}, err
	}
	pos, err := currentPosition(tx, userID)
	if err != nil {
		return recordWorkoutOut{}, err
	}
	return recordWorkoutOut{Committed: training.Commit(stored.Out(s.lib), effects, warnings), Position: pos}, nil
}

// currentPosition is the active program's position; zero when there is none.
func currentPosition(tx *sqlite.Tx, userID string) (training.Position, error) {
	active, err := loadActive(tx, userID)
	if err != nil || active == nil {
		return training.Position{}, err
	}
	return active.Position(), nil
}

// updateWorkoutIn is update_workout's input: a recap, the workout it
// replaces, and optionally the version of it the correction was made from.
type updateWorkoutIn struct {
	WorkoutID string `json:"workout_id" jsonschema:"the workout to correct (wo_…)"`
	training.WorkoutIn
	ExpectedUpdatedAt string `json:"expected_updated_at,omitzero" jsonschema:"the workout's updated_at as get_workout returned it (UTC RFC 3339); when given and the workout has changed since, the correction is refused"`
}

// planUpdate loads the workout an update replaces and plans the update.
func (s *server) planUpdate(tx *sqlite.Tx, c call, in updateWorkoutIn) (training.WorkoutPlan, error) {
	if err := (workoutIDIn{in.WorkoutID}).check(); err != nil {
		return training.WorkoutPlan{}, err
	}
	stored, err := tx.Workout(c.userID, in.WorkoutID)
	if err != nil {
		return training.WorkoutPlan{}, err
	}
	if err := training.CheckUnchanged(stored, in.ExpectedUpdatedAt, "correction"); err != nil {
		return training.WorkoutPlan{}, err
	}
	return s.recap(tx, c.userID, in.WorkoutIn, c.now, &stored)
}

func (s *server) previewUpdate(ctx context.Context, c call, in updateWorkoutIn) (preview, error) {
	var plan training.WorkoutPlan
	err := s.db.Read(ctx, func(tx *sqlite.Tx) (err error) {
		plan, err = s.planUpdate(tx, c, in)
		return err
	})
	if err != nil {
		return preview{}, err
	}
	return preview{Record: plan.Workout.Out(s.lib), Effects: plan.Effects, Warnings: plan.Warnings}, nil
}

func (s *server) updateWorkout(ctx context.Context, c call, in updateWorkoutIn) (recordWorkoutOut, error) {
	var out recordWorkoutOut
	err := s.db.Write(ctx, func(tx *sqlite.Tx) error {
		plan, err := s.planUpdate(tx, c, in)
		if err != nil {
			return err
		}
		if err := tx.ReplaceWorkout(c.userID, in.WorkoutID, plan, training.Timestamp(c.now)); err != nil {
			return err
		}
		out, err = s.echoWorkout(tx, c.userID, in.WorkoutID, plan.Effects, plan.Warnings)
		return err
	})
	return out, err
}

// deleteWorkoutIn is delete_workout's input: the workout, and optionally the
// version of it the delete was made from.
type deleteWorkoutIn struct {
	WorkoutID         string `json:"workout_id" jsonschema:"the workout's id (wo_…)"`
	ExpectedUpdatedAt string `json:"expected_updated_at,omitzero" jsonschema:"the workout's updated_at as get_workout returned it (UTC RFC 3339); when given and the workout has changed since, the delete is refused"`
}

// planDelete loads the workout a delete removes and decides its effects.
func (s *server) planDelete(tx *sqlite.Tx, c call, in deleteWorkoutIn) (training.StoredWorkout, training.DeletePlan, error) {
	if err := (workoutIDIn{in.WorkoutID}).check(); err != nil {
		return training.StoredWorkout{}, training.DeletePlan{}, err
	}
	stored, err := tx.Workout(c.userID, in.WorkoutID)
	if err != nil {
		return training.StoredWorkout{}, training.DeletePlan{}, err
	}
	if err := training.CheckUnchanged(stored, in.ExpectedUpdatedAt, "delete"); err != nil {
		return training.StoredWorkout{}, training.DeletePlan{}, err
	}
	var snap *training.ProgramSnapshot
	if stored.ProgramID != "" {
		p, err := tx.Program(c.userID, stored.ProgramID)
		if err != nil {
			return training.StoredWorkout{}, training.DeletePlan{}, err
		}
		if snap, err = loadSnapshot(tx, c.userID, p); err != nil {
			return training.StoredWorkout{}, training.DeletePlan{}, err
		}
	}
	return stored, training.PlanDelete(stored, snap), nil
}

func (s *server) previewDelete(ctx context.Context, c call, in deleteWorkoutIn) (preview, error) {
	var (
		stored training.StoredWorkout
		plan   training.DeletePlan
	)
	err := s.db.Read(ctx, func(tx *sqlite.Tx) (err error) {
		stored, plan, err = s.planDelete(tx, c, in)
		return err
	})
	if err != nil {
		return preview{}, err
	}
	return preview{Record: stored.Out(s.lib), Effects: plan.Effects}, nil
}

func (s *server) deleteWorkout(ctx context.Context, c call, in deleteWorkoutIn) (recordWorkoutOut, error) {
	var out recordWorkoutOut
	err := s.db.Write(ctx, func(tx *sqlite.Tx) error {
		stored, plan, err := s.planDelete(tx, c, in)
		if err != nil {
			return err
		}
		if err := tx.DeleteWorkout(c.userID, in.WorkoutID); err != nil {
			return err
		}
		pos, err := currentPosition(tx, c.userID)
		if err != nil {
			return err
		}
		out = recordWorkoutOut{Committed: training.Commit(stored.Out(s.lib), plan.Effects, nil), Position: pos}
		return nil
	})
	return out, err
}

// workoutIDIn names one workout.
type workoutIDIn struct {
	WorkoutID string `json:"workout_id" jsonschema:"the workout's id (wo_…)"`
}

func (in workoutIDIn) check() error {
	if err := training.CheckID(training.KindWorkout, in.WorkoutID); err != nil {
		return err.At("workout_id")
	}
	return nil
}

func (s *server) getWorkout(ctx context.Context, c call, in workoutIDIn) (training.WorkoutOut, error) {
	if err := in.check(); err != nil {
		return training.WorkoutOut{}, err
	}
	var out training.WorkoutOut
	err := s.db.Read(ctx, func(tx *sqlite.Tx) error {
		w, err := tx.Workout(c.userID, in.WorkoutID)
		out = w.Out(s.lib)
		return err
	})
	return out, err
}

// listRecentWorkoutsIn is list_recent_workouts' input.
type listRecentWorkoutsIn struct {
	Limit int `json:"limit,omitzero" jsonschema:"how many workouts to return, 1–20; 0 or omitted: 5"`
}

// listRecentWorkoutsOut is list_recent_workouts' output (design §7.4).
type listRecentWorkoutsOut struct {
	Total    int             `json:"total" jsonschema:"how many workouts the user has recorded in all"`
	Workouts []recentWorkout `json:"workouts" jsonschema:"the newest workouts, by date and then by when they were recorded"`
}

type recentWorkout struct {
	ID           string                 `json:"id" jsonschema:"the workout's id"`
	PerformedOn  string                 `json:"performed_on" jsonschema:"the local date it was done"`
	Gym          string                 `json:"gym" jsonschema:"where it was done"`
	ProgramID    *string                `json:"program_id" jsonschema:"the program the session belongs to; null for a one-off workout"`
	Session      *training.SessionOut   `json:"session" jsonschema:"the session it answers; null for a one-off workout"`
	Notes        *string                `json:"notes" jsonschema:"the workout's note; null when none"`
	Performances []recentPerformanceOut `json:"performances" jsonschema:"each performance in order, summarised"`
}

type recentPerformanceOut struct {
	Slot         *int                       `json:"slot" jsonschema:"the slot's position; null when added"`
	Status       training.PerformanceStatus `json:"status" jsonschema:"done, swapped, dropped or added"`
	MovementName string                     `json:"movement_name" jsonschema:"the movement performed; for a dropped slot, the slot's movement"`
	SetCount     int                        `json:"set_count" jsonschema:"how many sets were recorded"`
}

func (s *server) listRecentWorkouts(ctx context.Context, c call, in listRecentWorkoutsIn) (listRecentWorkoutsOut, error) {
	limit := in.Limit
	if limit == 0 {
		limit = 5
	}
	if limit < 1 || limit > 20 {
		return listRecentWorkoutsOut{}, training.Invalid("limit", "must be from 1 to 20")
	}
	out := listRecentWorkoutsOut{Workouts: []recentWorkout{}}
	err := s.db.Read(ctx, func(tx *sqlite.Tx) error {
		ids, total, err := tx.RecentWorkouts(c.userID, limit)
		if err != nil {
			return err
		}
		out.Total = total
		for _, id := range ids {
			w, err := tx.Workout(c.userID, id)
			if err != nil {
				return err
			}
			o := w.Out(s.lib)
			r := recentWorkout{ID: o.ID, PerformedOn: o.PerformedOn, Gym: o.Gym, ProgramID: o.ProgramID, Session: o.Session, Notes: o.Notes,
				Performances: []recentPerformanceOut{}}
			for _, p := range o.Performances {
				name := ""
				switch {
				case p.Movement != nil:
					name = p.Movement.Name
				case p.Prescribed != nil:
					name = p.Prescribed.Name
				}
				r.Performances = append(r.Performances, recentPerformanceOut{Slot: p.Slot, Status: p.Status, MovementName: name, SetCount: len(p.Sets)})
			}
			out.Workouts = append(out.Workouts, r)
		}
		return nil
	})
	return out, err
}
