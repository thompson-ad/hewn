package programdoc_test

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/programdoc"
)

// errorSeeds are documents that exercise every error and warning.
var errorSeeds = []string{
	"",
	"# Just a title\nSome notes.\n",
	"# Week 1\n## Day 1\n| # | Exercise | Sets × Reps |\n|---|---|---|\n| 1 | Pull Up | 3 sets of 8 |\n",
	"# Week 1\n## Day 1\n| # | Exercise | Sets × Reps |\n|---|---|---|\n| 1 | ** | 3 × 8 |\n",
	"# Week 1\n## Day 1\n| # | Exercise | Sets × Reps |\n|---|---|---|\n| 1 |\n",
	"# Week 1\n## Day 1\n| # | Exercise | Sets × Reps |\n|---|---|---|\n| 1 | A | 21 × 8 |\n| 2 | B | 2 × 201 |\n| 3 | C | 2 × 43201 s |\n| 4 | D | 3 × 10–8 |\n| 5 | E | 1 × 800 min |\n",
	"# Week 1\n## Day 1\n| Exercise | Sets |\n|--|--|\n| A | 1x1 |\n# Week 01\n## Day 1\n| Exercise | Sets |\n|--|--|\n| A | 1x1 |\n",
	"# Week 1\n## Day 1\n| Exercise | Sets |\n|--|--|\n| A | 1x1 |\n# Week 2\nRest week.\n",
	"# Week 1\n## Day 1\nRest.\n## Day 2\n| Exercise | Sets |\n|--|--|\n| A | 1x1 |\n",
	"## Day 1\n| Exercise | Sets |\n|--|--|\n| A | 1x1 |\n# Week 1\n## Day 1\n| Exercise | Sets |\n|--|--|\n| A | 1x1 |\n",
	"# Week 0\n## Day 0\n| Exercise | Sets |\n|--|--|\n| A | 1x1 |\n",
	"# Week 99999999999999999999\n## Day 1\n| Exercise | Sets |\n|--|--|\n| A | 1x1 |\n",
	"# Index\n| Week | Day 1 |\n|---|---|\n| 01 | Bench |\n# Week 1\n## Day 1\n| Demo | Notes |\n|---|---|\n\n| Exercise |\n",
	"# Week 1\r\n## Day 1 — Push\r\n| Exercise | Sets |\r\n|--|--|\r\n| [A](http://x) | 2 × 30–45 s |\r\n| Ride | 1 × 30–45 min |\r\n",
	"## Day 1\n| Exercise | Sets |\n|--|--|\n| A | 1x1 |\n## Day 1\n| Exercise | Sets |\n|--|--|\n| B | 1x1 |\n",
	"## Day 1\nRest.\n## Day 2\n| Exercise | Sets |\n|--|--|\n| A | 1x1 |\n",
	"## Day 0\n| Exercise | Sets |\n|--|--|\n| A | 1x1 |\n",
	// Gaps that warn; a day whose only table is ignored; a byte-order mark, an
	// escaped pipe and HTML tags in a name (S02).
	"# Week 1\n## Day 1\n| Exercise | Sets |\n|--|--|\n| A | 1x1 |\n# Week 5\n## Day 3\n| Exercise | Sets |\n|--|--|\n| B | 1x1 |\n",
	"## Day 2\n| Exercise | Sets |\n|--|--|\n| A | 1x1 |\n## Day 5\n| Exercise | Sets |\n|--|--|\n| B | 1x1 |\n",
	"# Week 1\n## Day 1\n| # | Exercise | Load |\n|---|---|---|\n| 1 | A | 3 × 5 |\n## Day 2\n| Exercise |\n| A |\n",
	"\uFEFF# Arms\n## Day 1\n| Exercise | Sets |\n|--|--|\n| <b>Pull Up</b> | 3 × 5 |\n| Curl \\| Hammer | 3 × 10 |\n\uFEFF## Day 2\n| Exercise | Sets \\|\n|--|--|\n| \\| | 1x1 \\|\n",
	// Text on both sides of a day's table, a sub-heading, dividers and an ignored table.
	"# Week 1\nEasy.\n## Day 1\n_Chatty._\n| Exercise | Sets |\n|--|--|\n| A | 1x1 |\n### Mobility\nHips.\n---\n* * *\n| Zone | Feel |\n|--|--|\n| 2 | ok |\n# Finisher\n",
	// Known inline tags in either case and with attributes, and angle brackets that are no tag (F2).
	"## Day 1\n| Exercise | Sets |\n|--|--|\n| <A HREF=\"x\" target=_blank>Row</A><br /> | 3 × 5 |\n| DB Row <bench supported> | 3 × 10 |\n| Press <a little> | 1x1 |\n",
}

var prescriptionSeeds = []string{
	"3 × 5–8", "2 × 30–45 s", "3x10", "4*6—8", "2 × 30 sec", "3 × 8–10 each side", "3 × 8/arm", "03 × 05",
	"", "3 sets of 8", "0 × 8", "21 × 8", "3 × 0", "3 × 8–201", "2 × 43201 s", "3 × 10–8", "99999999999999999999 × 8",
	"1 × 45 min", "1 × 30–45 minutes", "1 × 720 mins", "1 × 721 min", "1 × 45 m", "1 × 307445734561825861 min",
}

func FuzzParse(f *testing.F) {
	for _, s := range fixtureFiles(f) {
		f.Add(s)
	}
	for _, s := range errorSeeds {
		f.Add(s)
	}
	f.Add(rotationFixture(f))
	f.Fuzz(func(t *testing.T, src string) {
		doc, problems := programdoc.Parse(src)

		// Deterministic.
		doc2, problems2 := programdoc.Parse(src)
		if diff := cmp.Diff(doc, doc2); diff != "" {
			t.Fatalf("two parses differ:\n%s", diff)
		}
		if diff := cmp.Diff(problems, problems2); diff != "" {
			t.Fatalf("two parses' problems differ:\n%s", diff)
		}

		// Every problem's line lies within the document.
		lines := max(1, strings.Count(src, "\n")+1)
		for _, p := range problems {
			if p.Line < 1 || p.Line > lines {
				t.Fatalf("problem %v is outside the document's %d lines", p, lines)
			}
		}
		if programdoc.HasErrors(problems) {
			return
		}

		// An accepted document respects the bounds and numbers its sessions 1..N;
		// it is a rotation exactly when it has no weeks.
		if len(doc.Sessions) == 0 || doc.Repeats != (len(doc.Weeks) == 0) {
			t.Fatalf("accepted a document with %d weeks and %d sessions, repeats %v", len(doc.Weeks), len(doc.Sessions), doc.Repeats)
		}
		for i, s := range doc.Sessions {
			if s.Ordinal != i+1 {
				t.Fatalf("session %d has ordinal %d", i+1, s.Ordinal)
			}
			if (s.Week < 1) != doc.Repeats || s.Day < 1 || len(s.Slots) == 0 {
				t.Fatalf("accepted session %+v", s)
			}
			for j, sl := range s.Slots {
				checkPrescription(t, sl.Prescription)
				if sl.Position != j+1 || sl.Name == "" {
					t.Fatalf("accepted slot %+v at index %d", sl, j)
				}
			}
		}
	})
}

func FuzzPrescription(f *testing.F) {
	for _, s := range prescriptionSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, cell string) {
		p, err := programdoc.ParsePrescription(cell)
		p2, err2 := programdoc.ParsePrescription(cell)
		if p != p2 || (err == nil) != (err2 == nil) {
			t.Fatalf("two parses differ: %v %v / %v %v", p, err, p2, err2)
		}
		if err == nil {
			checkPrescription(t, p)
		}
	})
}

func checkPrescription(t *testing.T, p programdoc.Prescription) {
	t.Helper()
	limit := programdoc.MaxReps
	if p.Unit == programdoc.Seconds {
		limit = programdoc.MaxSeconds
	} else if p.Unit != programdoc.Reps {
		t.Fatalf("unit %q", p.Unit)
	}
	if p.Sets < 1 || p.Sets > programdoc.MaxSets || p.Min < 1 || p.Max < p.Min || p.Max > limit {
		t.Fatalf("accepted prescription %+v", p)
	}
}
