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
}

func (s *server) getProfile(ctx context.Context, c call, _ getProfileIn) (training.Profile, error) {
	var p training.Profile
	err := s.db.Read(ctx, func(tx *sqlite.Tx) (err error) {
		p, err = tx.Profile(c.userID)
		return err
	})
	return p, err
}
