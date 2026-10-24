package mcpserver

import (
	"context"

	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/training"
)

func (s *server) addHistoryTools() {
	addTool(s, tool{
		name:  "get_progression",
		title: "Get a progression",
		description: "Progression history: one movement's performances (by movement id, or by any of its names), or every performance " +
			"of the user's movements linked to one library family, newest first, across programs and gyms. Each performance has its " +
			"date, gym and sets per side, and a swap names the movement it replaced and why; dropped slots are left out. " +
			"Raw facts only: nothing is precomputed. Not for the next session.",
		kind: kindRead,
	}, s.getProgression)
}

// getProgressionIn is get_progression's input (design §7.4).
type getProgressionIn struct {
	MovementID string `json:"movement_id,omitzero" jsonschema:"one of the user's movement ids (mov_…); give this, name or family"`
	Name       string `json:"name,omitzero" jsonschema:"a name or alias of one of the user's movements; give this, movement_id or family"`
	Family     string `json:"family,omitzero" jsonschema:"a library family: every movement of the user's linked to an entry in it; give this, movement_id or name"`
	Limit      int    `json:"limit,omitzero" jsonschema:"how many performances to return, 1–100; 0 or omitted: 10"`
	Since      string `json:"since,omitzero" jsonschema:"only performances done on or after this local date, YYYY-MM-DD"`
}

// getProgressionOut is get_progression's output (design §7.4).
type getProgressionOut struct {
	Scope        training.Scope             `json:"scope" jsonschema:"movement or family"`
	Family       *string                    `json:"family" jsonschema:"the family asked for, or the movement's library family; null for an unlinked movement"`
	Movements    []training.MovementBrief   `json:"movements" jsonschema:"the movements covered"`
	Total        int                        `json:"total" jsonschema:"how many performances match in all"`
	Performances []training.PastPerformance `json:"performances" jsonschema:"the newest performances, at most limit"`
}

func (s *server) getProgression(ctx context.Context, c call, in getProgressionIn) (getProgressionOut, error) {
	var out getProgressionOut
	err := s.db.Read(ctx, func(tx *sqlite.Tx) error {
		ms, err := tx.UserMovements(c.userID)
		if err != nil {
			return err
		}
		p, perr := training.PlanProgression(training.ProgressionQuery{MovementID: in.MovementID, Name: in.Name, Family: in.Family,
			Limit: in.Limit, Since: in.Since}, ms, s.lib)
		if perr != nil {
			return perr
		}
		out = getProgressionOut{Scope: p.Scope, Family: p.Family, Movements: []training.MovementBrief{}}
		ids := []string{}
		for _, m := range p.Movements {
			out.Movements = append(out.Movements, m.Brief(s.lib))
			ids = append(ids, m.ID)
		}
		out.Performances, out.Total, err = tx.PastPerformances(c.userID, ids, p.Since, p.Limit)
		return err
	})
	return out, err
}
