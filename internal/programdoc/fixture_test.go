package programdoc_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/programdoc"
)

var update = os.Getenv("HEWN_UPDATE_GOLDEN") == "1"

const fixtureDir = "../../testdata/programs/30-training-weeks"

// fixtureFiles are the reference program's 31 files: index.md, then
// week-01.md … week-30.md.
func fixtureFiles(tb testing.TB) []string {
	tb.Helper()
	weeks, err := filepath.Glob(filepath.Join(fixtureDir, "week-*.md"))
	if err != nil {
		tb.Fatal(err)
	}
	files := append([]string{filepath.Join(fixtureDir, "index.md")}, weeks...)
	var out []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			tb.Fatal(err)
		}
		out = append(out, string(b))
	}
	return out
}

// fixture is the reference program as one document, index first, the files
// separated by a blank line (as hewntest.ImportFixtureProgram sends it).
func fixture(tb testing.TB) string {
	tb.Helper()
	return strings.Join(fixtureFiles(tb), "\n")
}

// rotationFixture is a three-day rotation with no weeks, a link column and a
// seconds slot.
func rotationFixture(tb testing.TB) string {
	tb.Helper()
	b, err := os.ReadFile("testdata/rotation.md")
	if err != nil {
		tb.Fatal(err)
	}
	return string(b)
}

// TestRotationFixture pins the rotation fixture: three sessions in day
// order, no weeks, and its first H1 as the title.
func TestRotationFixture(t *testing.T) {
	t.Parallel()
	doc, problems := programdoc.Parse(rotationFixture(t))
	if len(problems) != 0 {
		t.Fatalf("problems: %v", problems)
	}
	type row struct {
		Ordinal, Week, Day int
		Title              string
		Slots              int
	}
	var got []row
	for _, s := range doc.Sessions {
		got = append(got, row{s.Ordinal, s.Week, s.Day, s.Title, len(s.Slots)})
	}
	want := []row{{1, 0, 1, "Push", 3}, {2, 0, 2, "Pull", 2}, {3, 0, 3, "Legs", 2}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("sessions (-want +got):\n%s", diff)
	}
	if !doc.Repeats || len(doc.Weeks) != 0 || doc.Title != "Freestyle rotation" {
		t.Errorf("repeats %v, weeks %d, title %q", doc.Repeats, len(doc.Weeks), doc.Title)
	}
	if side := doc.Sessions[0].Slots[2]; side.Name != "Side Plank" || side.Prescription.Unit != programdoc.Seconds {
		t.Errorf("Push slot 3 = %+v", side)
	}
}

// TestFixtureFacts pins design §5.2's facts about the reference program.
func TestFixtureFacts(t *testing.T) {
	t.Parallel()
	files := fixtureFiles(t)
	if len(files) != 31 {
		t.Fatalf("fixture has %d files, want 31", len(files))
	}
	doc, problems := programdoc.Parse(fixture(t))
	if programdoc.HasErrors(problems) {
		t.Fatalf("the fixture has errors: %v", problems)
	}

	slots, seconds := 0, 0
	names := map[string]bool{}
	for _, s := range doc.Sessions {
		for _, sl := range s.Slots {
			slots++
			names[sl.Name] = true
			if sl.Prescription.Unit == programdoc.Seconds {
				seconds++
			}
		}
	}
	got := map[string]int{"weeks": len(doc.Weeks), "sessions": len(doc.Sessions), "slots": slots,
		"unique names": len(names), "seconds slots": seconds, "problems": len(problems)}
	want := map[string]int{"weeks": 30, "sessions": 90, "slots": 540, "unique names": 105, "seconds slots": 24, "problems": 1}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("facts (-want +got):\n%s", diff)
	}

	// The index table is ignored with one warning.
	if p := problems[0]; p.Severity != programdoc.Warning || p.Line != 3 || !strings.Contains(p.Message, "not inside a day section") {
		t.Errorf("problem = %v, want the index table's warning at line 3", p)
	}
	const notes = "Perform in the order listed. Rest 2–3 min after the big lifts, ~90 s after everything else."
	for _, w := range doc.Weeks {
		if w.Notes != notes {
			t.Errorf("Week %d notes = %q", w.Number, w.Notes)
		}
	}
	for _, s := range doc.Sessions {
		if s.Notes != "" {
			t.Errorf("Week %d Day %d notes = %q, want none", s.Week, s.Day, s.Notes)
		}
	}
	s3 := doc.Sessions[2]
	if s3.Ordinal != 3 || s3.Week != 1 || s3.Day != 3 {
		t.Fatalf("ordinal 3 is Week %d Day %d", s3.Week, s3.Day)
	}
	want6 := programdoc.Slot{Position: 6, Name: "Side Plank",
		Prescription: programdoc.Prescription{Sets: 2, Min: 30, Max: 45, Unit: programdoc.Seconds}, Line: s3.Slots[5].Line}
	if diff := cmp.Diff(want6, s3.Slots[5]); diff != "" {
		t.Errorf("ordinal 3 slot 6 (-want +got):\n%s", diff)
	}
	if doc.Title != "30 Training Weeks — Index" {
		t.Errorf("title = %q", doc.Title)
	}
}

// TestFixtureGolden compares the whole parse of the reference program with
// testdata/fixture.golden. Regenerate with make golden and review the diff.
func TestFixtureGolden(t *testing.T) {
	t.Parallel()
	got := render(programdoc.Parse(fixture(t)))
	path := filepath.Join("testdata", "fixture.golden")
	if update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run make golden)", err)
	}
	if got != string(want) {
		out := filepath.Join(t.ArtifactDir(), "fixture.got")
		if err := os.WriteFile(out, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Errorf("parse differs from %s; got written to %s:\n%s", path, out, cmp.Diff(string(want), got))
	}
}

// render writes a parse as one line per week, session and slot.
func render(doc programdoc.Document, problems []programdoc.Problem) string {
	var b strings.Builder
	fmt.Fprintf(&b, "title %q\n", doc.Title)
	for _, p := range problems {
		fmt.Fprintf(&b, "problem %s\n", p)
	}
	for _, w := range doc.Weeks {
		fmt.Fprintf(&b, "week %d %q line %d notes %q\n", w.Number, w.Title, w.Line, w.Notes)
	}
	for _, s := range doc.Sessions {
		fmt.Fprintf(&b, "session %d week %d day %d %q line %d notes %q\n", s.Ordinal, s.Week, s.Day, s.Title, s.Line, s.Notes)
		for _, sl := range s.Slots {
			p := sl.Prescription
			fmt.Fprintf(&b, "  slot %d %q %d × %d–%d %s line %d\n", sl.Position, sl.Name, p.Sets, p.Min, p.Max, p.Unit, sl.Line)
		}
	}
	return b.String()
}
