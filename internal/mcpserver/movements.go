package mcpserver

import (
	"context"
	"fmt"
	"slices"

	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/training"
)

func (s *server) addMovementTools() {
	addTool(s, tool{
		name:  "list_movements",
		title: "List movements",
		description: "Lists the user's movements, the identities their history attaches to, in name order: each with its other names " +
			"(aliases), laterality, rep unit, library link, how many times it has been done and when last. A query keeps those whose " +
			"name or an alias has its words. Returns at most limit of them from offset, and the total that match. " +
			"Not for the movement library, which search_library covers.",
		kind: kindRead,
	}, s.listMovements)

	addTool(s, tool{
		name:  "search_library",
		title: "Search the movement library",
		description: "Searches the shared movement library by name words, family, movement pattern, a piece of equipment used, or the " +
			"equipment available (entries needing nothing else). Returns at most limit full library records from offset, each with the " +
			"user's movements linked to it, and the total that match. Not for the user's own movements, which list_movements covers.",
		kind: kindRead,
	}, s.searchLibrary)

	addWriteTool(s, tool{
		name:  "link_movement",
		title: "Link a movement to the library",
		description: "Links one of the user's movements to a library entry, relinks it to another, or with library_id null unlinks it. " +
			"A movement with no performances takes the entry's rep unit and laterality; one with history keeps its own. " +
			"History stays with the movement whatever it links to. Not for renaming or merging movements.",
		kind:       kindWrite,
		idempotent: true,
	}, s.previewLink, s.linkMovement)
}

// listMovementsIn is list_movements' input (design §7.4).
type listMovementsIn struct {
	Query  string `json:"query,omitzero" jsonschema:"words that a movement's name or one of its aliases must have"`
	Limit  int    `json:"limit,omitzero" jsonschema:"how many movements to return, 1–100; 0 or omitted: 50"`
	Offset int    `json:"offset,omitzero" jsonschema:"how many of the matching movements to skip, to read the next page; 0 or omitted: none"`
}

// listMovementsOut is list_movements' output (design §7.4).
type listMovementsOut struct {
	Total     int              `json:"total" jsonschema:"how many movements match in all"`
	Movements []listedMovement `json:"movements" jsonschema:"the matching movements, in name order; at most limit"`
}

type listedMovement struct {
	training.LinkedMovement
	PerformanceCount int     `json:"performance_count" jsonschema:"how many performances it has, across every program"`
	LastPerformedOn  *string `json:"last_performed_on" jsonschema:"the latest local date it was done; null when never"`
}

func (s *server) listMovements(ctx context.Context, c call, in listMovementsIn) (listMovementsOut, error) {
	var rows []training.MovementSummary
	err := s.db.Read(ctx, func(tx *sqlite.Tx) (err error) {
		rows, err = tx.MovementSummaries(c.userID)
		return err
	})
	if err != nil {
		return listMovementsOut{}, err
	}
	page, total, lerr := training.ListMovements(rows, in.Query, in.Limit, in.Offset)
	if lerr != nil {
		return listMovementsOut{}, lerr
	}
	out := listMovementsOut{Total: total, Movements: []listedMovement{}}
	for _, r := range page {
		out.Movements = append(out.Movements, listedMovement{
			MovementBrief: r.Brief(s.lib), Aliases: r.Aliases,
			PerformanceCount: r.PerformanceCount, LastPerformedOn: orNull(r.LastPerformedOn),
		})
	}
	return out, nil
}

// searchLibraryIn is search_library's input (design §7.4).
type searchLibraryIn struct {
	Query              string               `json:"query,omitzero" jsonschema:"words the entry's name must have, each the start of a word, such as 'db split'; a plural, a spelled-out dumbbell, barbell or lateral, and a word split in two (pull down) match the library's spelling"`
	Family             string               `json:"family,omitzero" jsonschema:"a library family, such as single_leg_rdl"`
	MovementPattern    string               `json:"movement_pattern,omitzero" jsonschema:"a movement pattern, such as hinge or vertical_pull"`
	UsesEquipment      training.Equipment   `json:"uses_equipment,omitzero" jsonschema:"only entries that use this equipment"`
	AvailableEquipment []training.Equipment `json:"available_equipment,omitzero" jsonschema:"the equipment a gym has: only entries that need nothing else (bodyweight is always available)"`
	Limit              int                  `json:"limit,omitzero" jsonschema:"how many entries to return, 1–50; 0 or omitted: 20"`
	Offset             int                  `json:"offset,omitzero" jsonschema:"how many of the matching entries to skip, in result order, to read the next page; 0 or omitted: none"`
}

// searchLibraryOut is search_library's output (design §7.4).
type searchLibraryOut struct {
	LibraryVersion string          `json:"library_version" jsonschema:"the library's version"`
	Total          int             `json:"total" jsonschema:"how many entries match in all"`
	Results        []libraryResult `json:"results" jsonschema:"the matching entries, an exact name first, then the fewest words, then by name; at most limit"`
}

type libraryResult struct {
	training.LibraryMovement
	UserMovements []training.MovementName `json:"user_movements" jsonschema:"the user's movements linked to this entry; empty when none"`
}

func (s *server) searchLibrary(ctx context.Context, c call, in searchLibraryIn) (searchLibraryOut, error) {
	limit, lerr := training.Limit("limit", in.Limit, 20, 50)
	if lerr != nil {
		return searchLibraryOut{}, lerr
	}
	found, serr := s.lib.Search(training.LibraryFilter{Query: in.Query, Family: in.Family, MovementPattern: in.MovementPattern,
		UsesEquipment: in.UsesEquipment, AvailableEquipment: in.AvailableEquipment})
	if serr != nil {
		return searchLibraryOut{}, serr
	}
	page, perr := training.Page(found, limit, in.Offset)
	if perr != nil {
		return searchLibraryOut{}, perr
	}
	var ms training.Movements
	err := s.db.Read(ctx, func(tx *sqlite.Tx) (err error) {
		ms, err = tx.UserMovements(c.userID)
		return err
	})
	if err != nil {
		return searchLibraryOut{}, err
	}
	out := searchLibraryOut{LibraryVersion: s.lib.Version(), Total: len(found), Results: []libraryResult{}}
	for _, e := range page {
		r := libraryResult{LibraryMovement: e, UserMovements: []training.MovementName{}}
		for _, m := range ms.List {
			if m.LibraryID == e.ID {
				r.UserMovements = append(r.UserMovements, training.MovementName{ID: m.ID, Name: m.Name})
			}
		}
		out.Results = append(out.Results, r)
	}
	return out, nil
}

// linkMovementIn is link_movement's input (design §7.4).
type linkMovementIn struct {
	MovementID string  `json:"movement_id" jsonschema:"the movement to link (mov_…)"`
	LibraryID  *string `json:"library_id" jsonschema:"the library entry to link it to; null unlinks it"`
}

func (s *server) planLink(tx *sqlite.Tx, userID string, in linkMovementIn) (training.LinkPlan, error) {
	rows, err := tx.MovementSummaries(userID)
	if err != nil {
		return training.LinkPlan{}, err
	}
	p, perr := training.PlanLink(in.MovementID, in.LibraryID, rows, s.lib)
	if perr != nil {
		return training.LinkPlan{}, perr
	}
	return p, nil
}

func (s *server) previewLink(ctx context.Context, c call, in linkMovementIn) (preview, error) {
	var p training.LinkPlan
	err := s.db.Read(ctx, func(tx *sqlite.Tx) (err error) {
		p, err = s.planLink(tx, c.userID, in)
		return err
	})
	if err != nil {
		return preview{}, err
	}
	return preview{Record: p.Record, Effects: p.Effects, Warnings: p.Warnings}, nil
}

func (s *server) linkMovement(tx *sqlite.Tx, c call, in linkMovementIn) (training.Committed[training.LinkedMovement], error) {
	var none training.Committed[training.LinkedMovement]
	p, err := s.planLink(tx, c.userID, in)
	if err != nil {
		return none, err
	}
	if err := tx.LinkMovement(c.userID, p.Movement); err != nil {
		return none, err
	}
	rows, err := tx.MovementSummaries(c.userID)
	if err != nil {
		return none, err
	}
	i := slices.IndexFunc(rows, func(r training.MovementSummary) bool { return r.ID == in.MovementID })
	if i < 0 {
		return none, fmt.Errorf("link_movement: movement %s is gone after the update", in.MovementID)
	}
	return training.Commit(rows[i].Linked(s.lib), p.Effects, p.Warnings), nil
}
