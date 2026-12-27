package mcpserver

import (
	"context"
	"slices"

	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/training"
)

func (s *server) addNextTools() {
	addTool(s, tool{
		name:  "get_next_session",
		title: "Get the next session",
		description: "Session read. Returns the next session to train (or a requested one) with each slot's movement, sets and " +
			"rep/seconds range, demo link, and the last performances per side with the gym they were done at, plus the user's " +
			"profile and the Hewn manual, whose text is left out when known_manual_version is its version. Returns facts only and never suggests loads. It does not check equipment against a gym; " +
			"search_library filters the library by available_equipment and family for that. Not for building or editing programs.",
		kind: kindRead,
	}, s.getNextSession)
}

// getNextSessionIn is get_next_session's input (design §7.4).
type getNextSessionIn struct {
	Session *training.SessionRef `json:"session,omitzero" jsonschema:"a session to read instead of the next one, by ordinal or by week and day"`
	History int                  `json:"history,omitzero" jsonschema:"how many last performances to return per slot, 1–5; 0 or omitted: 2"`

	KnownManualVersion string `json:"known_manual_version,omitzero" jsonschema:"the manual.version of a manual already read; when it is the current version, manual.text is empty"`
}

// getNextSessionOut is get_next_session's output (design §7.4).
type getNextSessionOut struct {
	Status     training.ReadStatus       `json:"status" jsonschema:"ok with a session; no_active_program when nothing has been imported; program_complete when every session is complete and none was asked for"`
	Program    *readProgram              `json:"program" jsonschema:"the active program; null when there is none"`
	Position   *training.Position        `json:"position" jsonschema:"where the user is in the active program; null when there is none"`
	Session    *training.SessionDetail   `json:"session" jsonschema:"the session, with its slots and their history; null unless status is ok"`
	Bodyweight *training.BodyweightEntry `json:"bodyweight" jsonschema:"the user's latest bodyweight entry; null when none was ever recorded"`
	Profile    training.Profile          `json:"profile" jsonschema:"the user's profile"`
	Manual     manualOut                 `json:"manual" jsonschema:"the Hewn manual for agents, the same text as the server instructions and the resource hewn://manual"`
}

type readProgram struct {
	ID             string `json:"id" jsonschema:"the program's id"`
	Title          string `json:"title" jsonschema:"the program's title"`
	LibraryVersion string `json:"library_version" jsonschema:"the movement library version it was imported against"`
}

type manualOut struct {
	Version string `json:"version" jsonschema:"the manual's version, which changes whenever its text does"`
	Text    string `json:"text" jsonschema:"the manual, as markdown; empty when known_manual_version is this version"`
}

func (s *server) getNextSession(ctx context.Context, c call, in getNextSessionIn) (getNextSessionOut, error) {
	history, herr := training.SessionHistory(in.History)
	if herr != nil {
		return getNextSessionOut{}, herr
	}
	out := getNextSessionOut{Status: training.ReadNoActiveProgram, Manual: manualOut{Version: manualVersion, Text: manualText}}
	if in.KnownManualVersion == manualVersion {
		out.Manual.Text = "" // the caller has it (decision 0053)
	}
	err := s.db.Read(ctx, func(tx *sqlite.Tx) (err error) {
		if out.Profile, err = tx.Profile(c.userID); err != nil {
			return err
		}
		if out.Bodyweight, err = tx.LatestBodyweight(c.userID); err != nil {
			return err
		}
		p, ok, err := tx.ActiveProgram(c.userID)
		if err != nil || !ok {
			return err
		}
		sessions, err := tx.ProgramSessions(c.userID, p.ID)
		if err != nil {
			return err
		}
		active, err := positioned(tx, c.userID, p, sessions)
		if err != nil {
			return err
		}
		status, session, perr := training.ChooseSession(active, in.Session)
		if perr != nil {
			return perr
		}
		out.Status = status
		out.Program = &readProgram{ID: p.ID, Title: p.Title, LibraryVersion: p.LibraryVersion}
		out.Position = new(active.Position())
		if session == nil {
			return nil
		}
		slots, err := tx.SessionSlots(c.userID, p.ID, session.Ordinal)
		if err != nil {
			return err
		}
		past := map[string][]training.PastPerformance{}
		for _, sl := range slots {
			if _, done := past[sl.Movement.ID]; done {
				continue
			}
			if past[sl.Movement.ID], _, err = tx.PastPerformances(c.userID, []string{sl.Movement.ID}, "", history); err != nil {
				return err
			}
		}
		var week *training.DraftWeek
		if session.Week != nil {
			weeks, err := tx.ProgramWeeks(c.userID, p.ID)
			if err != nil {
				return err
			}
			if i := slices.IndexFunc(weeks, func(w sqlite.ProgramWeek) bool { return w.Week == *session.Week }); i >= 0 {
				week = &training.DraftWeek{Number: weeks[i].Week, Title: weeks[i].Title, Notes: weeks[i].Notes}
			}
		}
		out.Session = new(training.ReadSession(*session, active.Status(session.Ordinal), week, slots, past, s.lib))
		return nil
	})
	return out, err
}
