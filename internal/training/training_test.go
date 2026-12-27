package training

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestReportSetsEverythingButTheRecord(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name              string
		in                Committed[string]
		effects, warnings []string
		want              Committed[string]
	}{
		{"nil lists become empty ones", Committed[string]{Record: "r"}, nil, nil,
			Committed[string]{Mode: "committed", Record: "r", Effects: []string{}, Warnings: []string{}}},
		{"the plan's replace what was there",
			Committed[string]{Mode: "preview", Record: "r", Effects: []string{"mine"}, Warnings: []string{"mine"}},
			[]string{"did it"}, []string{"check it"},
			Committed[string]{Mode: "committed", Record: "r", Effects: []string{"did it"}, Warnings: []string{"check it"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := tt.in
			got.Report(tt.effects, tt.warnings)
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("Report (-want +got):\n%s", diff)
			}
		})
	}
}
