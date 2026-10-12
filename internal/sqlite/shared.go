package sqlite

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/thompson-ad/hewn/internal/training"
)

// User is an enabled account: an AuthKit subject allowed to use this server.
type User struct {
	ID        string
	Subject   string
	Name      string
	CreatedAt string
}

// AddUser enables subject: it inserts the user and their default profile in
// this transaction. An already enabled subject is a conflict.
func (tx *Tx) AddUser(subject, name, now string) (User, error) {
	if subject == "" || name == "" {
		return User{}, training.Invalid("", "subject and name are both required")
	}
	if _, ok, err := tx.UserBySubject(subject); err != nil {
		return User{}, err
	} else if ok {
		return User{}, training.Conflict("subject", "subject "+subject+" is already enabled")
	}
	u := User{ID: training.NewID(training.KindUser), Subject: subject, Name: name, CreatedAt: now}
	if _, err := tx.tx.ExecContext(tx.ctx,
		`INSERT INTO users (id, auth_subject, display_name, created_at) VALUES (?, ?, ?, ?)`,
		u.ID, u.Subject, u.Name, u.CreatedAt); err != nil {
		return User{}, fmt.Errorf("insert user: %w", err)
	}
	p := training.DefaultProfile(now)
	if _, err := tx.tx.ExecContext(tx.ctx,
		`INSERT INTO profiles (user_id, units, timezone, body, updated_at) VALUES (?, ?, ?, ?, ?)`,
		u.ID, string(p.Units), p.Timezone, p.Body, p.UpdatedAt); err != nil {
		return User{}, fmt.Errorf("insert profile: %w", err)
	}
	return u, nil
}

// UserBySubject finds the enabled user for an AuthKit subject.
func (tx *Tx) UserBySubject(subject string) (User, bool, error) {
	var u User
	err := tx.tx.QueryRowContext(tx.ctx,
		`SELECT id, auth_subject, display_name, created_at FROM users WHERE auth_subject = ?`, subject).
		Scan(&u.ID, &u.Subject, &u.Name, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, false, nil
	}
	if err != nil {
		return User{}, false, fmt.Errorf("user by subject: %w", err)
	}
	return u, true, nil
}

// ListUsers lists every enabled user, oldest first.
func (tx *Tx) ListUsers() ([]User, error) {
	rows, err := tx.tx.QueryContext(tx.ctx,
		`SELECT id, auth_subject, display_name, created_at FROM users ORDER BY created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var users []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Subject, &u.Name, &u.CreatedAt); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// RemoveUser disables subject by deleting the user and their profile. A user
// who has any training data is refused: Hewn never deletes history from the
// command line (decision 0014).
func (tx *Tx) RemoveUser(subject string) error {
	u, ok, err := tx.UserBySubject(subject)
	if err != nil {
		return err
	}
	if !ok {
		return training.NotFound("subject", "no enabled user has subject "+subject)
	}
	var owned int
	if err := tx.tx.QueryRowContext(tx.ctx, `SELECT
		(SELECT count(*) FROM movements WHERE user_id = ?1) +
		(SELECT count(*) FROM programs WHERE user_id = ?1) +
		(SELECT count(*) FROM workouts WHERE user_id = ?1) +
		(SELECT count(*) FROM bodyweight_entries WHERE user_id = ?1)`, u.ID).Scan(&owned); err != nil {
		return fmt.Errorf("count user data: %w", err)
	}
	if owned > 0 {
		return training.Conflict("subject", "user "+subject+" has training data and cannot be removed")
	}
	if _, err := tx.tx.ExecContext(tx.ctx, `DELETE FROM profiles WHERE user_id = ?`, u.ID); err != nil {
		return fmt.Errorf("delete profile: %w", err)
	}
	if _, err := tx.tx.ExecContext(tx.ctx, `DELETE FROM users WHERE id = ?`, u.ID); err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	return nil
}

// Profile loads the user's profile.
func (tx *Tx) Profile(userID string) (training.Profile, error) {
	var p training.Profile
	var units string
	err := tx.tx.QueryRowContext(tx.ctx,
		`SELECT units, timezone, body, updated_at FROM profiles WHERE user_id = ?`, userID).
		Scan(&units, &p.Timezone, &p.Body, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return training.Profile{}, training.NotFound("", "this user has no profile")
	}
	if err != nil {
		return training.Profile{}, fmt.Errorf("load profile: %w", err)
	}
	p.Units = training.LoadUnit(units)
	return p, nil
}

// UserMovements loads the user's live movements (oldest first) and every
// alias that points at one.
func (tx *Tx) UserMovements(userID string) (training.Movements, error) {
	ms := training.Movements{Aliases: map[string]string{}}
	rows, err := tx.tx.QueryContext(tx.ctx, `SELECT id, name, library_id, rep_unit, laterality
		FROM movements WHERE user_id = ? AND merged_into IS NULL ORDER BY created_at, id`, userID)
	if err != nil {
		return training.Movements{}, fmt.Errorf("movements: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			m             training.Movement
			library       sql.NullString
			repUnit, side string
		)
		if err := rows.Scan(&m.ID, &m.Name, &library, &repUnit, &side); err != nil {
			return training.Movements{}, err
		}
		m.LibraryID, m.RepUnit, m.Laterality = library.String, training.MeasureUnit(repUnit), training.Laterality(side)
		ms.List = append(ms.List, m)
	}
	if err := rows.Err(); err != nil {
		return training.Movements{}, err
	}
	aliases, err := tx.tx.QueryContext(tx.ctx, `SELECT a.alias_key, a.movement_id
		FROM movement_aliases a JOIN movements m ON m.id = a.movement_id
		WHERE a.user_id = ? AND m.user_id = ? AND m.merged_into IS NULL`, userID, userID)
	if err != nil {
		return training.Movements{}, fmt.Errorf("aliases: %w", err)
	}
	defer func() { _ = aliases.Close() }()
	for aliases.Next() {
		var key, id string
		if err := aliases.Scan(&key, &id); err != nil {
			return training.Movements{}, err
		}
		ms.Aliases[key] = id
	}
	return ms, aliases.Err()
}
