package sqlite

import (
	"strings"
	"testing"
)

// TestHotQueriesReadOnlyWhatTheyNeed pins the plans of the two queries every
// session read makes and every recap's echo repeats, so neither costs more
// with each workout recorded (docs/stress-test-2026-10-24.md, finding 12).
// The session states find a session's workouts by the session, never by
// walking every workout the user has by date; the count of a movement's
// performances starts from the movement's own.
func TestHotQueriesReadOnlyWhatTheyNeed(t *testing.T) {
	t.Parallel()
	db, dir := openFresh(t)
	if _, err := db.Migrate(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		query string
		args  []any
		table string // the plan's alias for the table that grows
		want  string // how every step on it must search
	}{
		{"session states", programSessionsQuery, []any{"usr_a", "prg_a"}, "w", "workouts_by_session (program_id=? AND ordinal=?)"},
		{"a movement's performance count", pastPerformancesCountQuery, []any{"usr_a", `["mov_a"]`, ""}, "p", "performances_by_movement (movement_id=?)"},
		{"a movement's count of performances with sets", pastPerformancesCountQuery + withSets, []any{"usr_a", `["mov_a"]`, ""}, "p", "performances_by_movement (movement_id=?)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rows, err := db.reader.QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+tt.query, tt.args...)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = rows.Close() }()
			var steps []string
			for rows.Next() {
				var (
					id, parent, unused int
					detail             string
				)
				if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
					t.Fatal(err)
				}
				if strings.HasPrefix(detail, "SEARCH "+tt.table+" ") || strings.HasPrefix(detail, "SCAN "+tt.table) {
					steps = append(steps, detail)
				}
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			if len(steps) == 0 {
				t.Fatalf("the plan never reads %s", tt.table)
			}
			for _, d := range steps {
				if !strings.Contains(d, tt.want) {
					t.Errorf("the plan reads %s by %q, not %s", tt.table, d, tt.want)
				}
			}
		})
	}
}
