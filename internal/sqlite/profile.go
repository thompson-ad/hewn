package sqlite

import (
	"fmt"

	"github.com/thompson-ad/hewn/internal/training"
)

// SaveProfile stores the user's whole profile.
func (tx *Tx) SaveProfile(userID string, p training.Profile) error {
	res, err := tx.tx.ExecContext(tx.ctx, `UPDATE profiles SET units = ?, timezone = ?, body = ?, updated_at = ? WHERE user_id = ?`,
		string(p.Units), p.Timezone, p.Body, p.UpdatedAt, userID)
	if err != nil {
		return fmt.Errorf("update profile: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("update profile: %d rows, %w", n, err)
	}
	return nil
}
