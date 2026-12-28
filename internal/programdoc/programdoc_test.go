package programdoc

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestParsePrescription(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   string
		want Prescription
		err  string // "" means valid
	}{
		{"3 × 5–8", Prescription{Sets: 3, Min: 5, Max: 8, Unit: Reps}, ""},
		{"2 × 30–45 s", Prescription{Sets: 2, Min: 30, Max: 45, Unit: Seconds}, ""},
		{"3x10", Prescription{Sets: 3, Min: 10, Max: 10, Unit: Reps}, ""},
		{"3 X 8-12", Prescription{Sets: 3, Min: 8, Max: 12, Unit: Reps}, ""},
		{"4*6—8", Prescription{Sets: 4, Min: 6, Max: 8, Unit: Reps}, ""},
		{"  3 × 8 – 10  ", Prescription{Sets: 3, Min: 8, Max: 10, Unit: Reps}, ""},
		{"2 × 30 sec", Prescription{Sets: 2, Min: 30, Max: 30, Unit: Seconds}, ""},
		{"2 × 30 secs", Prescription{Sets: 2, Min: 30, Max: 30, Unit: Seconds}, ""},
		{"2 × 20–30 seconds.", Prescription{Sets: 2, Min: 20, Max: 30, Unit: Seconds}, ""},
		{"2 × 45 second", Prescription{Sets: 2, Min: 45, Max: 45, Unit: Seconds}, ""},
		{"3 × 8–10 each side", Prescription{Sets: 3, Min: 8, Max: 10, Unit: Reps}, ""},
		{"3 × 8 per leg", Prescription{Sets: 3, Min: 8, Max: 8, Unit: Reps}, ""},
		{"3 × 8/arm", Prescription{Sets: 3, Min: 8, Max: 8, Unit: Reps}, ""},
		{"2 × 30 s / side", Prescription{Sets: 2, Min: 30, Max: 30, Unit: Seconds}, ""},
		{"03 × 05", Prescription{Sets: 3, Min: 5, Max: 5, Unit: Reps}, ""},
		{"20 × 200", Prescription{Sets: 20, Min: 200, Max: 200, Unit: Reps}, ""},
		{"1 × 43200 s", Prescription{Sets: 1, Min: 43200, Max: 43200, Unit: Seconds}, ""},
		{"1 × 45 min", Prescription{Sets: 1, Min: 2700, Max: 2700, Unit: Seconds}, ""},
		{"1 × 30–45 min", Prescription{Sets: 1, Min: 1800, Max: 2700, Unit: Seconds}, ""},
		{"2 × 5 mins.", Prescription{Sets: 2, Min: 300, Max: 300, Unit: Seconds}, ""},
		{"1 × 1 minute", Prescription{Sets: 1, Min: 60, Max: 60, Unit: Seconds}, ""},
		{"1 x 60-90 Minutes", Prescription{Sets: 1, Min: 3600, Max: 5400, Unit: Seconds}, ""},
		{"3 × 2 min each side", Prescription{Sets: 3, Min: 120, Max: 120, Unit: Seconds}, ""},
		{"1 × 720 min", Prescription{Sets: 1, Min: 43200, Max: 43200, Unit: Seconds}, ""},

		{"", Prescription{}, `unparseable prescription ""`},
		{"3 sets of 8", Prescription{}, `unparseable prescription "3 sets of 8"`},
		{"AMRAP", Prescription{}, `unparseable prescription "AMRAP"`},
		{"1 × 45 m", Prescription{}, `unparseable prescription "1 × 45 m"`},
		{"3 × 8–", Prescription{}, `unparseable prescription "3 × 8–"`},
		{"0 × 8", Prescription{}, "sets must be between 1 and 20, got 0"},
		{"21 × 8", Prescription{}, "sets must be between 1 and 20, got 21"},
		{"3 × 0", Prescription{}, "reps must be between 1 and 200, got 0"},
		{"3 × 8–201", Prescription{}, "reps must be between 1 and 200, got 201"},
		{"2 × 43201 s", Prescription{}, "seconds must be between 1 and 43200, got 43201"},
		{"2 × 0–30 s", Prescription{}, "seconds must be between 1 and 43200, got 0"},
		{"1 × 721 min", Prescription{}, "seconds must be between 1 and 43200 (720 min), got 721 min"},
		{"1 × 30–800 min", Prescription{}, "seconds must be between 1 and 43200 (720 min), got 800 min"},
		{"1 × 0 min", Prescription{}, "seconds must be between 1 and 43200 (720 min), got 0 min"},
		// 60 times this overflows an int64 to 44, inside the range.
		{"1 × 307445734561825861 min", Prescription{}, "seconds must be between 1 and 43200 (720 min), got 307445734561825861 min"},
		{"1 × 45–30 min", Prescription{}, "the range 45–30 runs backwards"},
		{"3 × 10–8", Prescription{}, "the range 10–8 runs backwards"},
		{"99999999999999999999 × 8", Prescription{}, "sets must be between 1 and 20, got 99999999999999999999"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()
			got, err := ParsePrescription(tt.in)
			if tt.err != "" {
				if err == nil || err.Error() != tt.err {
					t.Fatalf("ParsePrescription(%q) error = %v, want %q", tt.in, err, tt.err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParsePrescription(%q) = %v", tt.in, err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("ParsePrescription(%q) (-want +got):\n%s", tt.in, diff)
			}
		})
	}
}

func TestCleanName(t *testing.T) {
	t.Parallel()
	tests := []struct{ in, want string }{
		{"Pull Up", "Pull Up"},
		{"  **Pull Up**  ", "Pull Up"},
		{"[Pull Up](https://example.com/pull-up)", "Pull Up"},
		{"_Side Plank_", "Side Plank"},
		{"`Deadlift`", "Deadlift"},
		{"[**DB Row**](https://x) superset", "DB Row superset"},
		{"<b>Pull Up</b>", "Pull Up"},
		{`<span class="x">Row</span>`, "Row"},
		{"Push<br>Up", "Push Up"},
		{"Push<br />Up", "Push Up"},
		{"[<i>DB Row</i>](https://x)", "DB Row"},
		{"Curl <3", "Curl <3"},
		{"a < b > c", "a < b > c"},
		// Only the inline tags a pasted document carries go, in either case,
		// with or without attributes; any other angle-bracketed text is kept.
		{"<B>Pull Up</B>", "Pull Up"},
		{`<a href="https://x/row" target=_blank>DB Row</a>`, "DB Row"},
		{`<FONT color='red'>Deadlift</FONT>`, "Deadlift"},
		{"<em>Curl</em><sup>1</sup><sub>a</sub><small>x</small><mark>y</mark><u>z</u>", "Curl 1 a x y z"},
		{"<p><div>Row</div></p><strong>!</strong>", "Row !"},
		{"Row<BR/>", "Row"},
		{"DB Row <bench supported>", "DB Row <bench supported>"},
		{"DB Row <bench>", "DB Row <bench>"},
		{"Press <a little lighter>", "Press <a little lighter>"},
		{"Squat <i>", "Squat"},
		{"Squat <i think>", "Squat <i think>"},
		{"Row <table>", "Row <table>"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := cleanName(tt.in); got != tt.want {
			t.Errorf("cleanName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestCells(t *testing.T) {
	t.Parallel()
	tests := []struct {
		row  string
		want []string
	}{
		{"| a | b |", []string{"a", "b"}},
		{"| a | b", []string{"a", "b"}},
		{"  | a |  | ", []string{"a", ""}},
		{"|", []string{""}},
		{`| Curl \| Hammer | 3 × 10 |`, []string{"Curl | Hammer", "3 × 10"}},
		{`| a \|`, []string{"a |"}},
		{`| \|\| | b |`, []string{"||", "b"}},
		{`| a \ b | c |`, []string{`a \ b`, "c"}},
	}
	for _, tt := range tests {
		if diff := cmp.Diff(tt.want, cells(tt.row)); diff != "" {
			t.Errorf("cells(%q) (-want +got):\n%s", tt.row, diff)
		}
	}
}

// doc joins lines into a document.
func doc(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

var table = []string{
	"| # | Exercise | Sets × Reps |",
	"|---|---|---|",
}

func TestParseStructure(t *testing.T) {
	t.Parallel()
	src := doc(
		"# My Program", // 1
		"",
		"# Week 1", // 3
		"_Rest 2 min._",
		"*Keep it tidy.*",
		"## Day 1 — Push", // 6
		table[0], table[1],
		"| 1 | Pull Up | 3 × 5–8 |", // 9
		"| 2 | [Side Plank](https://x) | 2 × 30–45 s |",
		"Superset 1 and 2; tempo 3-1-1.",
		"## Day 2", // 12
		table[0], table[1],
		"| 1 | Deadlift | 3x5 |", // 15
		"### Week 02: Build",     // 16
		"#### Day 1: Legs",       // 17
		"| Movement | Dose |",
		"|:--|--:|",
		"| Squat | 5 × 5 |", // 20
	)
	got, problems := Parse(src)
	if diff := cmp.Diff([]Problem{{Line: 16, Severity: Warning, Message: "Week 2 has no Day 2"}}, problems); diff != "" {
		t.Fatalf("problems (-want +got):\n%s", diff)
	}
	want := Document{
		Title: "My Program",
		Weeks: []Week{
			{Number: 1, Title: "Week 1", Notes: "Rest 2 min.\nKeep it tidy.", Line: 3},
			{Number: 2, Title: "Build", Line: 16},
		},
		Sessions: []Session{
			{Ordinal: 1, Week: 1, Day: 1, Title: "Push", Notes: "Superset 1 and 2; tempo 3-1-1.", Line: 6, Slots: []Slot{
				{Position: 1, Name: "Pull Up", Prescription: Prescription{3, 5, 8, Reps}, Line: 9},
				{Position: 2, Name: "Side Plank", Prescription: Prescription{2, 30, 45, Seconds}, Line: 10},
			}},
			{Ordinal: 2, Week: 1, Day: 2, Title: "", Line: 12, Slots: []Slot{
				{Position: 1, Name: "Deadlift", Prescription: Prescription{3, 5, 5, Reps}, Line: 15},
			}},
			{Ordinal: 3, Week: 2, Day: 1, Title: "Legs", Line: 17, Slots: []Slot{
				{Position: 1, Name: "Squat", Prescription: Prescription{5, 5, 5, Reps}, Line: 20},
			}},
		},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Parse (-want +got):\n%s", diff)
	}
}

// A document with no week header is a rotation (design §5.2): its days,
// sorted by day number, are its sessions, with week 0 and no week notes.
func TestParseRotation(t *testing.T) {
	t.Parallel()
	src := doc(
		"# Freestyle", // 1
		"Kept from what I liked.",
		"## Day 2 — Pull", // 3
		table[0], table[1],
		"| 1 | Pull Up | 3 × 5–8 |", // 6
		"## Day 1: Push",            // 7
		table[0], table[1],
		"| 1 | Flat BB Bench Press | 3 × 7–8 |", // 10
		"| 2 | Side Plank | 2 × 30–45 s |",
	)
	got, problems := Parse(src)
	if len(problems) != 0 {
		t.Fatalf("problems: %v", problems)
	}
	want := Document{
		Title:   "Freestyle",
		Repeats: true,
		Sessions: []Session{
			{Ordinal: 1, Day: 1, Title: "Push", Line: 7, Slots: []Slot{
				{Position: 1, Name: "Flat BB Bench Press", Prescription: Prescription{3, 7, 8, Reps}, Line: 10},
				{Position: 2, Name: "Side Plank", Prescription: Prescription{2, 30, 45, Seconds}, Line: 11},
			}},
			{Ordinal: 2, Day: 2, Title: "Pull", Line: 3, Slots: []Slot{
				{Position: 1, Name: "Pull Up", Prescription: Prescription{3, 5, 8, Reps}, Line: 6},
			}},
		},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Parse (-want +got):\n%s", diff)
	}
}

// Text under a day header is that session's notes (design §5.2), cleaned as
// week notes are, up to the next week or day header.
func TestParseSessionNotes(t *testing.T) {
	t.Parallel()
	ride := []string{"| Exercise | Sets × Reps |", "|---|---|", "| Outdoor Ride | 1 × 45 min |"}
	tests := []struct {
		name          string
		before, after []string // the lines around the day's table
		want          string
	}{
		{"no text", nil, nil, ""},
		{"blank lines", []string{"", "  "}, []string{""}, ""},
		{"before the table", []string{"_Conversational pace._"}, nil, "Conversational pace."},
		{"after the table", nil, []string{"**Rest 2 min.**"}, "Rest 2 min."},
		{"both sides, in order", []string{"Easy.", "", "5 min lead-in."}, []string{"Stretch."}, "Easy.\n5 min lead-in.\nStretch."},
		{"a sub-heading stays", nil, []string{"### Mobility", "Hips, 10 min."}, "### Mobility\nHips, 10 min."},
		{"an H1 that is no week header stays", nil, []string{"# Finisher", "Walk."}, "# Finisher\nWalk."},
		{"a lone divider", nil, []string{"", "---", ""}, ""},
		{"every kind of divider", []string{"***", "* * *", "___"}, []string{"- - -", "-----"}, ""},
		{"a divider between lines", []string{"Easy.", "---", "Nose breathing."}, nil, "Easy.\nNose breathing."},
		{"a dash with words is no divider", nil, []string{"- Hips", "--- cool down"}, "- Hips\n--- cool down"},
		{"an ignored table stays out", []string{"Easy."}, []string{"", "| Zone | Feel |", "|---|---|", "| 2 | chatty |", "", "Stretch."}, "Easy.\nStretch."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			day := append(append(append([]string{"## Day 1"}, tt.before...), ride...), tt.after...)
			next := append([]string{"## Day 2"}, ride...)
			for kind, lines := range map[string][]string{
				"weekly":   append(append(append([]string{"# Title", "# Week 1", "Week text."}, day...), next...), append([]string{"# Week 2", "More."}, day...)...),
				"rotation": append(append([]string{"# Title", "Intro."}, day...), next...),
			} {
				got, problems := Parse(doc(lines...))
				if HasErrors(problems) {
					t.Fatalf("%s: problems: %v", kind, problems)
				}
				want := []string{tt.want, ""}
				if kind == "weekly" {
					want = append(want, tt.want)
					if got.Weeks[0].Notes != "Week text." || got.Weeks[1].Notes != "More." {
						t.Errorf("weeks = %+v, want their own notes only", got.Weeks)
					}
				}
				var notes []string
				for _, s := range got.Sessions {
					notes = append(notes, s.Notes)
				}
				if diff := cmp.Diff(want, notes); diff != "" {
					t.Errorf("%s: session notes (-want +got):\n%s", kind, diff)
				}
			}
		})
	}
}

func TestParseOrdersSessionsByWeekThenDay(t *testing.T) {
	t.Parallel()
	src := doc(
		"# Week 2", "## Day 2", table[0], table[1], "| 1 | C | 1x1 |",
		"## Day 1", table[0], table[1], "| 1 | B | 1x1 |",
		"# Week 1", "## Day 3", table[0], table[1], "| 1 | A | 1x1 |",
	)
	got, problems := Parse(src)
	if diff := cmp.Diff([]Problem{
		{Line: 1, Severity: Warning, Message: "Week 2 has no Day 3"},
		{Line: 10, Severity: Warning, Message: "Week 1 has no Day 1 or Day 2"},
	}, problems); diff != "" {
		t.Fatalf("problems (-want +got):\n%s", diff)
	}
	var order []string
	for _, s := range got.Sessions {
		order = append(order, s.Slots[0].Name)
		if s.Ordinal != len(order) {
			t.Errorf("session %s has ordinal %d, want %d", s.Slots[0].Name, s.Ordinal, len(order))
		}
	}
	if diff := cmp.Diff([]string{"A", "B", "C"}, order); diff != "" {
		t.Errorf("program order (-want +got):\n%s", diff)
	}
	if got.Weeks[0].Number != 1 || got.Weeks[1].Number != 2 {
		t.Errorf("weeks not in order: %+v", got.Weeks)
	}
}

func TestParseHeaders(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, header string
		week         int
		weekTitle    string
	}{
		{"h1", "# Week 3", 3, "Week 3"},
		{"h3 zero padded", "### Week 007", 7, "Week 7"},
		{"lowercase no space", "#week 4", 4, "Week 4"},
		{"title after dash", "## WEEK 5 — Deload", 5, "Deload"},
		{"title after colon", "# Week 6: Peak", 6, "Peak"},
		{"title at the limit", "# Week 8 — " + strings.Repeat("é", MaxText), 8, strings.Repeat("é", MaxText)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, problems := Parse(doc(tt.header, "## Day 1", table[0], table[1], "| 1 | A | 1x1 |"))
			if len(problems) != 0 {
				t.Fatalf("problems: %v", problems)
			}
			if w := got.Weeks[0]; w.Number != tt.week || w.Title != tt.weekTitle {
				t.Errorf("week = %d %q, want %d %q", w.Number, w.Title, tt.week, tt.weekTitle)
			}
		})
	}

	dayTests := []struct {
		name, header string
		day          int
		title        string
	}{
		{"h2 em dash", "## Day 1 — Push / Pull", 1, "Push / Pull"},
		{"h4 en dash", "#### Day 02 – Legs", 2, "Legs"},
		{"colon", "### day 3: Arms", 3, "Arms"},
		{"hyphen", "## Day 4 - Core", 4, "Core"},
		{"no separator", "## Day 5 Conditioning", 5, "Conditioning"},
		{"no title", "## Day 6", 6, ""},
		{"h1", "# Day 7", 7, ""},
		{"title at the limit", "## Day 8 — " + strings.Repeat("é", MaxText), 8, strings.Repeat("é", MaxText)},
	}
	for _, tt := range dayTests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, problems := Parse(doc("# Week 1", tt.header, table[0], table[1], "| 1 | A | 1x1 |"))
			if HasErrors(problems) { // a day after Day 1 warns that the days before it are missing
				t.Fatalf("problems: %v", problems)
			}
			if s := got.Sessions[0]; s.Day != tt.day || s.Title != tt.title {
				t.Errorf("day = %d %q, want %d %q", s.Day, s.Title, tt.day, tt.title)
			}
		})
	}
}

func TestParseTitle(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, src, want string }{
		{"first plain h1", doc("# A", "# B", "# Week 1", "## Day 1", table[0], table[1], "| 1 | A | 1x1 |"), "A"},
		{"week header is not a title", doc("# Week 1", "## Day 1", table[0], table[1], "| 1 | A | 1x1 |"), ""},
		{"h2 is not a title", doc("## Overview", "# Week 1", "## Day 1", table[0], table[1], "| 1 | A | 1x1 |"), ""},
		{"day header is not a title", doc("# Week 1", "# Day 1", table[0], table[1], "| 1 | A | 1x1 |", "# Later"), "Later"},
		{"after a byte-order mark", "\uFEFF" + doc("# A", "## Day 1", table[0], table[1], "| 1 | A | 1x1 |"), "A"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, problems := Parse(tt.src)
			if len(problems) != 0 {
				t.Fatalf("problems: %v", problems)
			}
			if got.Title != tt.want {
				t.Errorf("Title = %q, want %q", got.Title, tt.want)
			}
		})
	}
}

func TestParseTables(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		header []string
		row    string
		want   Slot
	}{
		{"movement column", []string{"| Movement | Prescription |", "|---|---|"}, "| Squat | 5 × 5 |",
			Slot{Position: 1, Name: "Squat", Prescription: Prescription{5, 5, 5, Reps}, Line: 5}},
		{"lift and dose", []string{"| Order | Lift | Notes | Dose |", "| - | - | - | - |"}, "| A1 | Bench | heavy | 4 × 6 |",
			Slot{Position: 1, Name: "Bench", Prescription: Prescription{4, 6, 6, Reps}, Line: 5}},
		{"name column, reps", []string{"| name | reps |", "|--|--|"}, "| Curl | 2 × 12–15 |",
			Slot{Position: 1, Name: "Curl", Prescription: Prescription{2, 12, 15, Reps}, Line: 5}},
		{"indented, no closing pipes", []string{"  | Exercise | Sets", "  |--|--"}, "  | Row | 3 × 10",
			Slot{Position: 1, Name: "Row", Prescription: Prescription{3, 10, 10, Reps}, Line: 5}},
		{"a cleaned name at the limit", table, "| 1 | [**" + strings.Repeat("é", MaxText) + "**](https://example.com/" + strings.Repeat("x", 100) + ") | 3 × 5 |",
			Slot{Position: 1, Name: strings.Repeat("é", MaxText), Prescription: Prescription{3, 5, 5, Reps}, Line: 5}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, problems := Parse(doc("# Week 1", "## Day 1", tt.header[0], tt.header[1], tt.row))
			if len(problems) != 0 {
				t.Fatalf("problems: %v", problems)
			}
			if diff := cmp.Diff([]Slot{tt.want}, got.Sessions[0].Slots); diff != "" {
				t.Errorf("slots (-want +got):\n%s", diff)
			}
		})
	}
}

func TestParseWarnings(t *testing.T) {
	t.Parallel()
	src := doc(
		"# Index",          // 1
		"| Week | Day 1 |", // 2: outside any day: ignored
		"|---|---|",
		"| 01 | Bench |",
		"# Week 1",                   // 5
		"| Exercise | Sets × Reps |", // 6: in the week notes, outside a day
		"|---|---|",
		"## Day 1",         // 8
		"| Demo | Notes |", // 9: no name or prescription column
		"|---|---|",
		"| x | y |",
		"",
		table[0], table[1], // 13
		"| 1 | A | 1x1 |",
		"",
		"| Exercise | Sets |", // 17: one row, no separator
	)
	got, problems := Parse(src)
	want := []Problem{
		{Line: 2, Severity: Warning, Message: "table ignored: it is not inside a day section"},
		{Line: 6, Severity: Warning, Message: "table ignored: it is not inside a day section"},
		{Line: 9, Severity: Warning, Message: "table ignored: it has no exercise column (a header containing exercise, movement or lift, or equal to name) and no prescription column (a header containing sets, reps, prescription or dose)"},
		{Line: 17, Severity: Warning, Message: "table ignored: its second row is not a header separator such as |---|---|"},
	}
	if diff := cmp.Diff(want, problems); diff != "" {
		t.Errorf("problems (-want +got):\n%s", diff)
	}
	if HasErrors(problems) {
		t.Error("HasErrors = true for warnings only")
	}
	if len(got.Sessions) != 1 || len(got.Sessions[0].Slots) != 1 {
		t.Errorf("sessions = %+v, want one with one slot", got.Sessions)
	}
}

func TestParseMissingOneColumnWarns(t *testing.T) {
	t.Parallel()
	_, problems := Parse(doc("# Week 1", "## Day 1", "| Exercise | Notes |", "|--|--|", "| A | b |", "",
		"| Tempo | Sets |", "|--|--|", "| 3 | 3x5 |", "", table[0], table[1], "| 1 | A | 1x1 |"))
	want := []Problem{
		{Line: 3, Severity: Warning, Message: "table ignored: it has no prescription column (a header containing sets, reps, prescription or dose)"},
		{Line: 7, Severity: Warning, Message: "table ignored: it has no exercise column (a header containing exercise, movement or lift, or equal to name)"},
	}
	if diff := cmp.Diff(want, problems); diff != "" {
		t.Errorf("problems (-want +got):\n%s", diff)
	}
}

func TestParseErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		src  string
		want []Problem
	}{
		{"no weeks or days", doc("# Just a title", "Some notes."), []Problem{
			{Line: 1, Severity: Error, Message: "no days: the document needs at least one \"## Day N\" header"}}},
		{"empty document", "", []Problem{
			{Line: 1, Severity: Error, Message: "no days: the document needs at least one \"## Day N\" header"}}},
		{"unparseable prescription", doc("# Week 1", "## Day 1", table[0], table[1], "| 1 | Pull Up | 3 sets of 8 |"), []Problem{
			{Line: 5, Severity: Error, Message: `Pull Up: unparseable prescription "3 sets of 8" (write it like "3 × 8–10", "2 × 30–45 s" or "1 × 30–45 min")`}}},
		{"empty name", doc("# Week 1", "## Day 1", table[0], table[1], "| 1 | **  ** | 3 × 8 |", "| 2 | B | 3 × 8 |"), []Problem{
			{Line: 5, Severity: Error, Message: "empty exercise name"}}},
		{"short row", doc("# Week 1", "## Day 1", table[0], table[1], "| 1 |", "| 2 | B | 3 × 8 |"), []Problem{
			{Line: 5, Severity: Error, Message: "empty exercise name"}}},
		{"sets out of range", doc("# Week 1", "## Day 1", table[0], table[1], "| 1 | A | 21 × 8 |"), []Problem{
			{Line: 5, Severity: Error, Message: "A: sets must be between 1 and 20, got 21"}}},
		{"reps out of range", doc("# Week 1", "## Day 1", table[0], table[1], "| 1 | A | 2 × 201 |"), []Problem{
			{Line: 5, Severity: Error, Message: "A: reps must be between 1 and 200, got 201"}}},
		{"seconds out of range", doc("# Week 1", "## Day 1", table[0], table[1], "| 1 | A | 2 × 43201 s |"), []Problem{
			{Line: 5, Severity: Error, Message: "A: seconds must be between 1 and 43200, got 43201"}}},
		{"duplicate week", doc("# Week 1", "## Day 1", table[0], table[1], "| 1 | A | 1x1 |", "# Week 01", "## Day 2", table[0], table[1], "| 1 | A | 1x1 |"), []Problem{
			{Line: 6, Severity: Error, Message: "duplicate Week 1 (first at line 1)"}}},
		{"duplicate day", doc("# Week 1", "## Day 1", table[0], table[1], "| 1 | A | 1x1 |", "## Day 1", table[0], table[1], "| 1 | B | 1x1 |"), []Problem{
			{Line: 6, Severity: Error, Message: "duplicate Day 1 in Week 1 (first at line 2)"}}},
		{"week without days", doc("# Week 1", "## Day 1", table[0], table[1], "| 1 | A | 1x1 |", "# Week 2", "Rest week."), []Problem{
			{Line: 6, Severity: Error, Message: "Week 2 has no days"}}},
		{"day without slots", doc("# Week 1", "## Day 1", "Rest.", "## Day 2", table[0], table[1], "| 1 | A | 1x1 |"), []Problem{
			{Line: 2, Severity: Error, Message: "Week 1 Day 1 has no exercises"}}},
		{"day whose only table has no prescription column", doc("# Week 1", "## Day 1", "| # | Exercise | Load |", "|---|---|---|", "| 1 | A | 3 × 5 |"), []Problem{
			{Line: 2, Severity: Error, Message: "Week 1 Day 1 has no exercises: the table at line 3 was ignored because it has no prescription column (a header containing sets, reps, prescription or dose)"},
			{Line: 3, Severity: Warning, Message: "table ignored: it has no prescription column (a header containing sets, reps, prescription or dose)"}}},
		{"day whose tables were all ignored", doc("## Day 1", "| Exercise | Sets |", "| A | 1x1 |", "", "| Demo |", "|---|", "| x |"), []Problem{
			{Line: 1, Severity: Error, Message: "Day 1 has no exercises: the table at line 2 was ignored because its second row is not a header separator such as |---|---|; " +
				"the table at line 5 was ignored because it has no exercise column (a header containing exercise, movement or lift, or equal to name) and no prescription column (a header containing sets, reps, prescription or dose)"},
			{Line: 2, Severity: Warning, Message: "table ignored: its second row is not a header separator such as |---|---|"},
			{Line: 5, Severity: Warning, Message: "table ignored: it has no exercise column (a header containing exercise, movement or lift, or equal to name) and no prescription column (a header containing sets, reps, prescription or dose)"}}},
		{"day before any week", doc("## Day 1", table[0], table[1], "| 1 | A | 1x1 |", "# Week 1", "## Day 1", table[0], table[1], "| 1 | A | 1x1 |"), []Problem{
			{Line: 1, Severity: Error, Message: "Day 1 comes before any \"# Week N\" header; a program has weeks throughout or none"}}},
		{"duplicate day in a rotation", doc("## Day 1", table[0], table[1], "| 1 | A | 1x1 |", "## Day 1", table[0], table[1], "| 1 | B | 1x1 |"), []Problem{
			{Line: 5, Severity: Error, Message: "duplicate Day 1 (first at line 1)"}}},
		{"rotation day without slots", doc("## Day 1", "Rest.", "## Day 2", table[0], table[1], "| 1 | A | 1x1 |"), []Problem{
			{Line: 1, Severity: Error, Message: "Day 1 has no exercises"}}},
		{"a rotation day title too long", doc("## Day 1 — "+strings.Repeat("é", MaxText+1), table[0], table[1], "| 1 | A | 1x1 |"), []Problem{
			{Line: 1, Severity: Error, Message: "the Day 1 title is 201 characters; the limit is 200"}}},
		{"rotation day zero", doc("## Day 0", table[0], table[1], "| 1 | A | 1x1 |"), []Problem{
			{Line: 1, Severity: Error, Message: "day numbers run from 1 to 1000, got 0"}}},
		{"week zero", doc("# Week 0", "## Day 1", table[0], table[1], "| 1 | A | 1x1 |"), []Problem{
			{Line: 1, Severity: Error, Message: "week numbers run from 1 to 1000, got 0"}}},
		{"day zero", doc("# Week 1", "## Day 0", table[0], table[1], "| 1 | A | 1x1 |"), []Problem{
			{Line: 2, Severity: Error, Message: "day numbers run from 1 to 1000, got 0"}}},
		{"huge week", doc("# Week 99999999999999999999", "## Day 1", table[0], table[1], "| 1 | A | 1x1 |"), []Problem{
			{Line: 1, Severity: Error, Message: "week numbers run from 1 to 1000, got 99999999999999999999"}}},
		{"a name too long", doc("# Week 1", "## Day 1", table[0], table[1], "| 1 | "+strings.Repeat("é", MaxText+1)+" | 3 × 8 |"), []Problem{
			{Line: 5, Severity: Error, Message: "the exercise name is 201 characters; the limit is 200"}}},
		{"a week title too long", doc("# Week 1 — "+strings.Repeat("é", MaxText+1), "## Day 1", table[0], table[1], "| 1 | A | 1x1 |"), []Problem{
			{Line: 1, Severity: Error, Message: "the Week 1 title is 201 characters; the limit is 200"}}},
		{"a day title too long", doc("# Week 1", "## Day 1 — "+strings.Repeat("é", MaxText+1), table[0], table[1], "| 1 | A | 1x1 |"), []Problem{
			{Line: 2, Severity: Error, Message: "the Week 1 Day 1 title is 201 characters; the limit is 200"}}},
		{"every error is reported", doc("# Week 1", "## Day 1", table[0], table[1], "| 1 | A | nope |", "| 2 | | 3x5 |", "# Week 2"), []Problem{
			{Line: 5, Severity: Error, Message: `A: unparseable prescription "nope" (write it like "3 × 8–10", "2 × 30–45 s" or "1 × 30–45 min")`},
			{Line: 6, Severity: Error, Message: "empty exercise name"},
			{Line: 7, Severity: Error, Message: "Week 2 has no days"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, problems := Parse(tt.src)
			if diff := cmp.Diff(tt.want, problems); diff != "" {
				t.Errorf("problems (-want +got):\n%s", diff)
			}
			if !HasErrors(problems) {
				t.Error("HasErrors = false")
			}
		})
	}
}

// Numbers that skip look like a document cut off or pasted short, so they
// warn. Weeks are checked between the first and the last, since a block of
// weeks may start after Week 1 (decision 0036); a week's days against those
// any week has, and the days no week has from Day 1, once for the program
// (decision 0072); a rotation's days from Day 1.
func TestParseWarnsOfMissingWeeksAndDays(t *testing.T) {
	t.Parallel()
	day := func(n int) []string {
		return []string{fmt.Sprintf("## Day %d", n), table[0], table[1], "| 1 | A | 1x1 |"}
	}
	week := func(n int, days ...int) []string {
		lines := []string{fmt.Sprintf("# Week %d", n)}
		for _, d := range days {
			lines = append(lines, day(d)...)
		}
		return lines
	}
	join := func(parts ...[]string) string { return doc(slices.Concat(parts...)...) }
	const sessions = " (days number a week's sessions from 1; a rest day isn't one)"
	tests := []struct {
		name string
		src  string
		want []Problem
	}{
		{"no gaps", join(week(1, 1, 2, 3), week(2, 1, 2, 3)), nil},
		{"a block that starts after Week 1", join(week(11, 1, 2), week(12, 1, 2)), nil},
		{"weeks out of order", join(week(2, 1), week(1, 1)), nil},
		{"one week missing", join(week(1, 1), week(3, 1)), []Problem{
			{Line: 6, Severity: Warning, Message: "Week 2 is missing"}}},
		{"weeks and days missing", join(week(1, 1), week(5, 3)), []Problem{
			{Line: 1, Severity: Warning, Message: "Week 1 has no Day 3"},
			{Line: 6, Severity: Warning, Message: "weeks 2–4 are missing"},
			{Line: 6, Severity: Warning, Message: "Week 5 has no Day 1"},
			{Line: 7, Severity: Warning, Message: "no week has Day 2" + sessions}}},
		{"two gaps", join(week(1, 1), week(3, 1), week(6, 1)), []Problem{
			{Line: 6, Severity: Warning, Message: "Week 2 is missing"},
			{Line: 11, Severity: Warning, Message: "weeks 4–5 are missing"}}},
		{"a single week with a gap", join(week(1, 1, 3)), []Problem{
			{Line: 6, Severity: Warning, Message: "no week has Day 2" + sessions}}},
		{"a single week with gaps from its first day", join(week(1, 2, 5, 11)), []Problem{
			{Line: 2, Severity: Warning, Message: "no week has Day 1, Day 3, Day 4 or Days 6–10" + sessions}}},
		{"a rest day counted in every week", join(week(1, 1, 2, 4), week(2, 1, 2, 4)), []Problem{
			{Line: 10, Severity: Warning, Message: "no week has Day 3" + sessions}}},
		{"a gap whose next day only a later week has", join(week(1, 1), week(2, 1, 3)), []Problem{
			{Line: 1, Severity: Warning, Message: "Week 1 has no Day 3"},
			{Line: 11, Severity: Warning, Message: "no week has Day 2" + sessions}}},
		{"a week whose first day is missing", join(week(1, 1, 2), week(2, 2)), []Problem{
			{Line: 10, Severity: Warning, Message: "Week 2 has no Day 1"}}},
		{"a week whose last day is missing", join(week(1, 1, 2, 3), week(2, 1, 2)), []Problem{
			{Line: 14, Severity: Warning, Message: "Week 2 has no Day 3"}}},
		{"weeks lacking different days", join(week(1, 1, 2, 3), week(2, 1, 3), week(3, 1, 2), week(4, 1, 2, 3)), []Problem{
			{Line: 14, Severity: Warning, Message: "Week 2 has no Day 2"},
			{Line: 23, Severity: Warning, Message: "Week 3 has no Day 3"}}},
		{"days missing in runs", join(week(1, 1, 2, 3, 4, 5, 6, 7), week(2, 2, 6)), []Problem{
			{Line: 30, Severity: Warning, Message: "Week 2 has no Day 1, Days 3–5 or Day 7"}}},
		{"a week's own gaps beside the program's", join(week(1, 1, 2, 4), week(2, 1)), []Problem{
			{Line: 10, Severity: Warning, Message: "no week has Day 3" + sessions},
			{Line: 14, Severity: Warning, Message: "Week 2 has no Day 2 or Day 4"}}},
		{"a week with no days is an error alone", join(week(1, 1), week(2)), []Problem{
			{Line: 6, Severity: Error, Message: "Week 2 has no days"}}},
		{"a rotation's day missing", join(day(1), day(3)), []Problem{
			{Line: 5, Severity: Warning, Message: "the rotation has no Day 2"}}},
		{"a rotation that starts at Day 2", join(day(2), day(3)), []Problem{
			{Line: 1, Severity: Warning, Message: "the rotation has no Day 1"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, problems := Parse(tt.src)
			if diff := cmp.Diff(tt.want, problems); diff != "" {
				t.Errorf("problems (-want +got):\n%s", diff)
			}
		})
	}
}

// A byte-order mark is not part of the text: not before the first line, nor
// where files were joined.
func TestParseIgnoresAByteOrderMark(t *testing.T) {
	t.Parallel()
	src := "\uFEFF# Week 1\n## Day 1\n" + table[0] + "\n" + table[1] + "\n| 1 | A | 1x1 |\n" +
		"\uFEFF# Week 2\n## Day 1\n" + table[0] + "\n" + table[1] + "\n| 1 | B | 1x1 |\n"
	got, problems := Parse(src)
	if len(problems) != 0 {
		t.Fatalf("problems: %v", problems)
	}
	if len(got.Weeks) != 2 || len(got.Sessions) != 2 {
		t.Errorf("weeks %+v, sessions %d; want 2 and 2", got.Weeks, len(got.Sessions))
	}
}

func TestParseRefusesAHugeDocument(t *testing.T) {
	t.Parallel()
	src := doc("# Week 1", "## Day 1", table[0], table[1], "| 1 | A | 1x1 |") + strings.Repeat("x", MaxBytes)
	got, problems := Parse(src)
	want := []Problem{{Line: 1, Severity: Error, Message: fmt.Sprintf("the document is %d bytes; the limit is 1000000", len(src))}}
	if diff := cmp.Diff(want, problems); diff != "" {
		t.Errorf("problems (-want +got):\n%s", diff)
	}
	if len(got.Sessions) != 0 {
		t.Error("a refused document was parsed")
	}
}

func TestProblemString(t *testing.T) {
	t.Parallel()
	p := Problem{Line: 12, Severity: Error, Message: "empty exercise name"}
	if got := p.String(); got != "line 12: empty exercise name" {
		t.Errorf("String() = %q", got)
	}
	w := Problem{Line: 3, Severity: Warning, Message: "table ignored"}
	if got := w.String(); got != "line 3: warning: table ignored" {
		t.Errorf("String() = %q", got)
	}
}
