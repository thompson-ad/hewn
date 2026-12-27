package training

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

// A correction that changes or removes the note on a performance or a set
// says so. Added notes are in TestPlanWorkoutUpdateEffects.
func TestPlanWorkoutUpdatePerformanceAndSetNotes(t *testing.T) {
	t.Parallel()
	noted := func(performance, set string) WorkoutIn {
		in := day1()
		in.Performances[0].Notes, in.Performances[0].Sets[0].Notes = performance, set
		return in
	}
	tests := []struct {
		name          string
		before, after WorkoutIn
		want          string
	}{
		{"a performance's note removed", noted("belt on", ""), noted("", ""), "Changes slot 1 Pull Up: note removed"},
		{"a performance's note changed", noted("belt on", ""), noted("belt off", ""), "Changes slot 1 Pull Up: note changed"},
		{"a set's note removed", noted("", "grip went"), noted("", ""), "Changes slot 1 Pull Up: set 1 note removed"},
		{"a set's note changed", noted("", "grip went"), noted("", "grip held"), "Changes slot 1 Pull Up: set 1 note changed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := planWorkout(t, replacing(tt.after, stored(t, "wo_stored", recapToday, tt.before, nil)))
			want := []string{"Updates workout wo_stored: Week 1 Day 1 on 2026-10-12 at Home", tt.want}
			if diff := cmp.Diff(want, p.Effects); diff != "" {
				t.Errorf("effects (-want +got):\n%s", diff)
			}
		})
	}
}
