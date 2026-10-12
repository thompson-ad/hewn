package mcpserver

import (
	"context"

	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/training"
)

// getProfileIn takes no arguments.
type getProfileIn struct{}

func (s *server) addProfileTools() {
	addTool(s, tool{
		name:  "get_profile",
		title: "Get profile",
		description: "Returns the user's profile: their units, timezone and the standing information they keep in it " +
			"(gyms and their equipment, injuries and constraints, standing rules, how they want the agent to behave). " +
			"Not for workout history or the program.",
		kind: kindRead,
	}, s.getProfile)

	addWriteTool(s, tool{
		name:  "update_profile",
		title: "Update profile",
		description: "Changes the user's profile: replaces its markdown body or appends to it, and sets the units or timezone. " +
			"The profile holds standing information only (gyms and their equipment, injuries and constraints, standing rules, " +
			"agent preferences) and is kept condensed; one workout's notes are not profile content. Not for recording workouts.",
		kind: kindWriteDestructive,
	}, s.previewProfile, s.updateProfile)
}

func (s *server) planProfile(tx *sqlite.Tx, c call, in training.ProfileUpdate) (training.ProfilePlan, error) {
	current, err := tx.Profile(c.userID)
	if err != nil {
		return training.ProfilePlan{}, err
	}
	p, perr := training.PlanProfile(current, in, c.now)
	if perr != nil {
		return training.ProfilePlan{}, perr
	}
	return p, nil
}

func (s *server) previewProfile(ctx context.Context, c call, in training.ProfileUpdate) (preview, error) {
	var p training.ProfilePlan
	err := s.db.Read(ctx, func(tx *sqlite.Tx) (err error) {
		p, err = s.planProfile(tx, c, in)
		return err
	})
	if err != nil {
		return preview{}, err
	}
	return preview{Record: p.Profile, Effects: p.Effects, Warnings: p.Warnings}, nil
}

func (s *server) updateProfile(ctx context.Context, c call, in training.ProfileUpdate) (training.Committed[training.Profile], error) {
	var out training.Committed[training.Profile]
	err := s.db.Write(ctx, func(tx *sqlite.Tx) error {
		p, err := s.planProfile(tx, c, in)
		if err != nil {
			return err
		}
		if err := tx.SaveProfile(c.userID, p.Profile); err != nil {
			return err
		}
		stored, err := tx.Profile(c.userID)
		if err != nil {
			return err
		}
		out = training.Commit(stored, p.Effects, p.Warnings)
		return nil
	})
	return out, err
}

func (s *server) getProfile(ctx context.Context, c call, _ getProfileIn) (training.Profile, error) {
	var p training.Profile
	err := s.db.Read(ctx, func(tx *sqlite.Tx) (err error) {
		p, err = tx.Profile(c.userID)
		return err
	})
	return p, err
}
