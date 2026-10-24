package sqlite

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/thompson-ad/hewn/internal/training"
)

// PurgeIdempotencyKeys deletes the user's keys created before before (a
// timestamp): they are past training.KeyLifetime.
func (tx *Tx) PurgeIdempotencyKeys(userID, before string) error {
	if _, err := tx.tx.ExecContext(tx.ctx, `DELETE FROM idempotency_keys WHERE user_id = ? AND created_at < ?`, userID, before); err != nil {
		return fmt.Errorf("purge idempotency keys: %w", err)
	}
	return nil
}

// IdempotencyKey reads the first use of the user's key, if it has one.
func (tx *Tx) IdempotencyKey(userID, key string) (training.UsedKey, bool, error) {
	var u training.UsedKey
	var result string
	err := tx.tx.QueryRowContext(tx.ctx, `SELECT tool, args_sha256, result, created_at FROM idempotency_keys WHERE user_id = ? AND key = ?`,
		userID, key).Scan(&u.Tool, &u.ArgsSHA256, &result, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return training.UsedKey{}, false, nil
	}
	if err != nil {
		return training.UsedKey{}, false, fmt.Errorf("idempotency key: %w", err)
	}
	u.Result = []byte(result)
	return u, true, nil
}

// SaveIdempotencyKey stores the first use of the user's key.
func (tx *Tx) SaveIdempotencyKey(userID, key string, u training.UsedKey) error {
	if _, err := tx.tx.ExecContext(tx.ctx, `INSERT INTO idempotency_keys (user_id, key, tool, args_sha256, result, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, userID, key, u.Tool, u.ArgsSHA256, string(u.Result), u.CreatedAt); err != nil {
		return fmt.Errorf("save idempotency key: %w", err)
	}
	return nil
}
