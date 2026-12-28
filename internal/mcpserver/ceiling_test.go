package mcpserver_test

import (
	"testing"

	"github.com/thompson-ad/hewn/internal/programdoc"
	"github.com/thompson-ad/hewn/internal/training"
)

// TestPrescribedAndRecordedTimeShareOneCeiling holds two constants equal that
// can't be one: programdoc and training may not import each other (design
// §5.2, §5.5). What a program can prescribe, a recap can record.
func TestPrescribedAndRecordedTimeShareOneCeiling(t *testing.T) {
	t.Parallel()
	if programdoc.MaxSeconds != training.MaxSeconds {
		t.Errorf("a prescription goes up to %d seconds and a recorded set up to %d; they must be equal",
			programdoc.MaxSeconds, training.MaxSeconds)
	}
}
