package hewntest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// ProgramBuilder composes a program document in Hewn's canonical markdown:
//
//	Program().Week(1).Day(1, "Push").Slot("Pull Up", "3 × 5–8").Markdown()
type ProgramBuilder struct {
	lines []string
	slot  int
}

// Program starts a program document.
func Program() *ProgramBuilder { return &ProgramBuilder{} }

// Title adds a "# Title" line.
func (b *ProgramBuilder) Title(title string) *ProgramBuilder {
	b.lines = append(b.lines, "# "+title, "")
	return b
}

// Week starts a week, with optional notes under its header.
func (b *ProgramBuilder) Week(n int, notes ...string) *ProgramBuilder {
	b.lines = append(b.lines, fmt.Sprintf("# Week %d", n), "")
	for _, note := range notes {
		b.lines = append(b.lines, "_"+note+"_", "")
	}
	return b
}

// Day starts a day of the current week and its exercise table. An empty
// title writes a bare "## Day N".
func (b *ProgramBuilder) Day(n int, title string) *ProgramBuilder {
	header := fmt.Sprintf("## Day %d", n)
	if title != "" {
		header += " — " + title
	}
	b.lines = append(b.lines, header, "", "| # | Exercise | Sets × Reps |", "|---|---|---|")
	b.slot = 0
	return b
}

// Slot adds an exercise row to the current day.
func (b *ProgramBuilder) Slot(name, prescription string) *ProgramBuilder {
	b.slot++
	b.lines = append(b.lines, fmt.Sprintf("| %d | %s | %s |", b.slot, name, prescription))
	return b
}

// Markdown renders the document.
func (b *ProgramBuilder) Markdown() string {
	return strings.Join(b.lines, "\n") + "\n"
}

// FixtureProgram is the reference 30-week program as one document: index.md
// then week-01.md … week-30.md, separated by blank lines.
func FixtureProgram(tb testing.TB) string {
	tb.Helper()
	_, file, _, _ := runtime.Caller(0)
	dir := filepath.Join(filepath.Dir(file), "..", "..", "testdata", "programs", "30-training-weeks")
	weeks, err := filepath.Glob(filepath.Join(dir, "week-*.md"))
	if err != nil || len(weeks) != 30 {
		tb.Fatalf("hewntest: fixture weeks: %d files, %v", len(weeks), err)
	}
	var parts []string
	for _, f := range append([]string{filepath.Join(dir, "index.md")}, weeks...) {
		b, err := os.ReadFile(f) //nolint:gosec // the fixture's files, found next to this source file
		if err != nil {
			tb.Fatal(err)
		}
		parts = append(parts, string(b))
	}
	return strings.Join(parts, "\n")
}

// Preview calls preview_write for tool with args.
func (u *User) Preview(tb testing.TB, tool string, args any) Result {
	tb.Helper()
	return u.Call(tb, "preview_write", map[string]any{"tool": tool, "arguments": args})
}

// Imported is a committed import.
type Imported struct {
	ProgramID string
	Output    json.RawMessage // import_program's whole structured output
}

// ImportProgram previews args for import_program, commits them, and checks
// that the commit echoes the plan the preview showed and that get_program
// now shows the new program as active. args is import_program's input.
func (u *User) ImportProgram(tb testing.TB, args map[string]any) Imported {
	tb.Helper()
	pre := u.Preview(tb, "import_program", args)
	if pre.IsError {
		tb.Fatalf("hewntest: preview import_program: %s", pre.Text)
	}
	var preview struct {
		Mode   string         `json:"mode"`
		Record map[string]any `json:"record"`
	}
	if err := json.Unmarshal(pre.Structured, &preview); err != nil || preview.Mode != "preview" {
		tb.Fatalf("hewntest: preview output %s: %v", pre.Structured, err)
	}

	res := u.Call(tb, "import_program", args)
	if res.IsError {
		tb.Fatalf("hewntest: import_program: %s", res.Text)
	}
	var committed struct {
		Mode   string         `json:"mode"`
		Record map[string]any `json:"record"`
	}
	if err := json.Unmarshal(res.Structured, &committed); err != nil || committed.Mode != "committed" {
		tb.Fatalf("hewntest: import_program output %s: %v", res.Structured, err)
	}
	for k, v := range preview.Record {
		if got, _ := json.Marshal(committed.Record[k]); string(got) != mustJSON(tb, v) {
			tb.Fatalf("hewntest: committed %s = %s, but the preview showed %s", k, got, mustJSON(tb, v))
		}
	}
	program, _ := committed.Record["program"].(map[string]any)
	id, _ := program["id"].(string)

	var current struct {
		Status  string `json:"status"`
		Program struct {
			ID string `json:"id"`
		} `json:"program"`
	}
	u.Decode(tb, "get_program", nil, &current)
	if current.Status != "ok" || current.Program.ID != id || id == "" {
		tb.Fatalf("hewntest: after the import get_program shows %+v, want program %q active", current, id)
	}
	return Imported{ProgramID: id, Output: res.Structured}
}

// ImportFixtureProgram imports the reference 30-week program and checks
// what it made: 30 weeks, 90 sessions, 540 slots, and Week 1 Day 1 next.
func (u *User) ImportFixtureProgram(tb testing.TB) Imported {
	tb.Helper()
	imp := u.ImportProgram(tb, map[string]any{"markdown": FixtureProgram(tb)})
	var out struct {
		Record struct {
			Weeks    int `json:"weeks"`
			Sessions int `json:"sessions"`
			Slots    int `json:"slots"`
		} `json:"record"`
		Position struct {
			Next struct {
				Ordinal int `json:"ordinal"`
				Week    int `json:"week"`
				Day     int `json:"day"`
			} `json:"next"`
		} `json:"position"`
	}
	if err := json.Unmarshal(imp.Output, &out); err != nil {
		tb.Fatal(err)
	}
	r, n := out.Record, out.Position.Next
	if r.Weeks != 30 || r.Sessions != 90 || r.Slots != 540 || n.Ordinal != 1 || n.Week != 1 || n.Day != 1 {
		tb.Fatalf("hewntest: fixture import made %+v with next %+v, want 30/90/540 and Week 1 Day 1 (ordinal 1)", r, n)
	}
	return imp
}

func mustJSON(tb testing.TB, v any) string {
	tb.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		tb.Fatal(err)
	}
	return string(b)
}

// RowCounts counts the rows in every table (Litestream's and SQLite's own
// excepted), to prove that something wrote nothing.
func (s *Server) RowCounts(tb testing.TB) map[string]int {
	tb.Helper()
	counts, err := s.d.DB.RowCounts(tb.Context())
	if err != nil {
		tb.Fatalf("hewntest: row counts: %v", err)
	}
	return counts
}
