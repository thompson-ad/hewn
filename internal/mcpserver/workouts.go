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
		description: "Post-workout recap. Records what the user did against one session of the active program: one performance per slot " +
			"(done, swapped or dropped, with a reason) plus any added work, each with sets of actual reps or seconds and external load, " +
			"left and right sets for unilateral movements. Warm-ups are not recorded; RPE and RIR belong in notes. " +
			"Not for choosing loads or writing programs.",
		kind: kindWrite,
	}, s.previewRecord, s.recordWorkout)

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

// recap loads what a recap is normalised against and plans it.
func (s *server) recap(tx *sqlite.Tx, userID string, in training.WorkoutIn, now time.Time) (training.WorkoutPlan, error) {
	profile, err := tx.Profile(userID)
	if err != nil {
		return training.WorkoutPlan{}, err
	}
	ms, err := tx.UserMovements(userID)
	if err != nil {
		return training.WorkoutPlan{}, err
	}
	r := training.Recap{In: in, Movements: ms, Profile: profile}
	active, ok, err := tx.ActiveProgram(userID)
	if err != nil {
		return training.WorkoutPlan{}, err
	}
	if ok {
		if r.Program, err = loadSnapshot(tx, userID, active, true); err != nil {
			return training.WorkoutPlan{}, err
		}
	}
	plan, perr := training.PlanWorkout(r, s.lib, now)
	if perr != nil {
		return training.WorkoutPlan{}, perr
	}
	return plan, nil
}

// loadSnapshot loads a program as a recap needs it.
func loadSnapshot(tx *sqlite.Tx, userID string, p sqlite.Program, active bool) (*training.ProgramSnapshot, error) {
	sessions, err := tx.ProgramSessions(userID, p.ID)
	if err != nil {
		return nil, err
	}
	snap := &training.ProgramSnapshot{ID: p.ID, Title: p.Title, ResumeOrdinal: p.ResumeOrdinal, Active: active}
	for _, ps := range sessions {
		snap.Sessions = append(snap.Sessions, ps.SessionState)
	}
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
		plan, err = s.recap(tx, c.userID, in, c.now)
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
		plan, err := s.recap(tx, c.userID, in, c.now)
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
	return training.ComputePosition(active.Sessions, active.ResumeOrdinal), nil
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
	Limit int `json:"limit,omitzero" jsonschema:"how many workouts to return, 1–20; default 5"`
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
	ProgramID    *string                `json:"program_id" jsonschema:"the program the session belongs to"`
	Session      *training.SessionOut   `json:"session" jsonschema:"the session it answers"`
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
