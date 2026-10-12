package sqlite

import (
	"database/sql"
	"fmt"

	"github.com/thompson-ad/hewn/internal/training"
)

// MovementSummaries loads the user's live movements, oldest first, each
// with every alias that resolves to it (oldest first), how many
// performances it has, and the latest date it was done.
func (tx *Tx) MovementSummaries(userID string) ([]training.MovementSummary, error) {
	rows, err := tx.tx.QueryContext(tx.ctx, `SELECT m.id, m.name, m.library_id, m.rep_unit, m.laterality,
			(SELECT count(*) FROM performances p JOIN workouts w ON w.id = p.workout_id WHERE p.movement_id = m.id AND w.user_id = m.user_id),
			(SELECT max(w.performed_on) FROM performances p JOIN workouts w ON w.id = p.workout_id WHERE p.movement_id = m.id AND w.user_id = m.user_id)
		FROM movements m WHERE m.user_id = ? AND m.merged_into IS NULL ORDER BY m.created_at, m.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("movement summaries: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []training.MovementSummary{}
	index := map[string]int{}
	for rows.Next() {
		var (
			s             training.MovementSummary
			library, last sql.NullString
			repUnit, lat  string
		)
		if err := rows.Scan(&s.ID, &s.Name, &library, &repUnit, &lat, &s.PerformanceCount, &last); err != nil {
			return nil, err
		}
		s.LibraryID, s.RepUnit, s.Laterality, s.LastPerformedOn = library.String, training.MeasureUnit(repUnit), training.Laterality(lat), last.String
		s.Aliases = []string{}
		index[s.ID] = len(out)
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	aliases, err := tx.tx.QueryContext(tx.ctx, `SELECT movement_id, alias FROM movement_aliases WHERE user_id = ?
		ORDER BY created_at, alias_key`, userID)
	if err != nil {
		return nil, fmt.Errorf("movement aliases: %w", err)
	}
	defer func() { _ = aliases.Close() }()
	for aliases.Next() {
		var id, alias string
		if err := aliases.Scan(&id, &alias); err != nil {
			return nil, err
		}
		if i, ok := index[id]; ok {
			out[i].Aliases = append(out[i].Aliases, alias)
		}
	}
	return out, aliases.Err()
}

// LinkMovement stores one of the user's movements' library link, rep unit
// and laterality (link_movement, design §5.6).
func (tx *Tx) LinkMovement(userID string, m training.Movement) error {
	res, err := tx.tx.ExecContext(tx.ctx, `UPDATE movements SET library_id = ?, rep_unit = ?, laterality = ?
		WHERE user_id = ? AND id = ? AND merged_into IS NULL`, nullable(m.LibraryID), string(m.RepUnit), string(m.Laterality), userID, m.ID)
	if err != nil {
		return fmt.Errorf("link movement: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("link movement: %d rows, %w", n, err)
	}
	return nil
}
