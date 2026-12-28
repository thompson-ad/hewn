package sqlite

import (
	"path/filepath"
	"testing"
)

// TestSessionsFromBeforeNotes: a session stored before migration 0006, and
// one the previous binary inserts after it, with the column list it had,
// both read back with null notes (roadmap §3 rule 1).
func TestSessionsFromBeforeNotes(t *testing.T) {
	t.Parallel()
	const before = 5 // the schema version before sessions had notes
	db, dir := openFresh(t)
	snapshots, now := filepath.Join(dir, "snapshots"), fixedNow("2026-10-01T06:00:00Z")
	ms := embedded(t)
	if _, err := db.migrate(t.Context(), snapshots, ms[:before], now); err != nil {
		t.Fatal(err)
	}
	const insertSession = `INSERT INTO sessions (program_id, ordinal, week, day, title) VALUES ('prg_x', ?, ?, ?, ?)`

	// Given a session stored before the migration
	db.exec(t, `INSERT INTO users (id, auth_subject, display_name, created_at) VALUES ('usr_x', 'sub', 'A', '2026-10-01T06:00:00Z')`)
	db.exec(t, `INSERT INTO programs (id, user_id, title, source_document, resume_ordinal, is_active, library_version, repeats, created_at)
		VALUES ('prg_x', 'usr_x', 'P', '# Week 1', 1, 1, '1.0.0+test', 0, '2026-10-01T06:00:00Z')`)
	db.exec(t, `INSERT INTO program_weeks (program_id, week, title, notes) VALUES ('prg_x', 1, 'Week 1', NULL)`)
	db.exec(t, insertSession, 1, 1, 1, "Push")

	// When the database is migrated, and the previous binary inserts another
	if _, err := db.migrate(t.Context(), snapshots, ms, now); err != nil {
		t.Fatal(err)
	}
	db.exec(t, insertSession, 2, 1, 2, "Pull")

	// Then both are stored with null notes, and read back whole with none
	err := db.Read(t.Context(), func(tx *Tx) error {
		var null int
		if err := tx.tx.QueryRowContext(tx.ctx, `SELECT count(*) FROM sessions WHERE notes IS NULL`).Scan(&null); err != nil {
			return err
		}
		if null != 2 {
			t.Errorf("%d sessions have null notes, want 2", null)
		}
		ss, err := tx.ProgramSessions("usr_x", "prg_x")
		if err != nil {
			return err
		}
		if len(ss) != 2 || *ss[0].Title != "Push" || *ss[1].Title != "Pull" || ss[0].Notes != "" || ss[1].Notes != "" {
			t.Errorf("sessions = %+v, want Push and Pull without notes", ss)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
