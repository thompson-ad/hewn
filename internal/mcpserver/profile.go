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
	}, s.planProfile, s.saveProfile)
}

func (s *server) planProfile(tx *sqlite.Tx, c call, in training.ProfileUpdate) (writePlan[training.Profile], error) {
	var none writePlan[training.Profile]
	current, err := tx.Profile(c.userID)
	if err != nil {
		return none, err
	}
	p, perr := training.PlanProfile(current, in, c.now)
	if perr != nil {
		return none, perr
	}
	return writePlan[training.Profile]{Record: p.Profile, Effects: p.Effects, Warnings: p.Warnings, ToSave: p.Profile}, nil
}

func (s *server) saveProfile(tx *sqlite.Tx, c call, _ training.ProfileUpdate, p training.Profile) (training.Committed[training.Profile], error) {
	var none training.Committed[training.Profile]
	if err := tx.SaveProfile(c.userID, p); err != nil {
		return none, err
	}
	stored, err := tx.Profile(c.userID)
	if err != nil {
		return none, err
	}
	return training.Committed[training.Profile]{Record: stored}, nil
}

func (s *server) getProfile(ctx context.Context, c call, _ getProfileIn) (training.Profile, error) {
	var p training.Profile
	err := s.db.Read(ctx, func(tx *sqlite.Tx) (err error) {
		p, err = tx.Profile(c.userID)
		return err
	})
	return p, err
}
