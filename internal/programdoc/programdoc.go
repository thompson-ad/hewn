// Package programdoc parses Hewn's canonical program markdown (design §5.2)
// into weeks, sessions and slots, deterministically, with every problem
// reported against its line. It is pure and imports only the standard
// library: the agent converts any other format into this grammar, and the
// submitted text is kept alongside what is parsed from it.
//
//	# Optional Program Title
//
//	# Week 1
//	_Week notes: any non-table text before the first day header._
//
//	## Day 1 — Push / Pull
//	| # | Exercise   | Sets × Reps | Demo |
//	|---|------------|-------------|------|
//	| 1 | Pull Up    | 3 × 5–8     | …    |
//	| 2 | Side Plank | 2 × 30–45 s | …    |
//
//	Session notes: any other text under the day header, before or after its tables.
//
// A document with no week header is a rotation: its days, in day order,
// repeat (design §5.2).
package programdoc

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MaxBytes is the largest document Parse accepts.
const MaxBytes = 1_000_000

// The bounds a prescription and a header number must respect. MaxSeconds is
// the ceiling a recorded set has too, training.MaxSeconds: neither package
// imports the other, so a test in mcpserver holds them equal.
const (
	MaxSets    = 20
	MaxReps    = 200
	MaxSeconds = 43_200 // 12 hours
	maxNumber  = 1000   // week and day numbers
)

// MaxText is the longest exercise name, week title or day title, in
// characters: the limit a program title has.
const MaxText = 200

// Unit is what a prescription counts: reps or seconds.
type Unit string

// The prescription units.
const (
	Reps    Unit = "reps"
	Seconds Unit = "seconds"
)

// Document is a parsed program. Sessions are in program order, numbered by
// Ordinal from 1. A weekly program's sessions carry a week and a day; a
// rotation's carry a day, which only orders them, and week 0.
type Document struct {
	Title    string // the first H1 that is not a week or day header; "" if none
	Repeats  bool   // a rotation: the document has no week header
	Weeks    []Week // in week order; none in a rotation
	Sessions []Session
}

// Week is a week header and the notes before its first day.
type Week struct {
	Number int
	Title  string // the header's remainder, or "Week N"
	Notes  string // "" if none
	Line   int
}

// Session is a day: its position in the program and its slots in order.
type Session struct {
	Ordinal int
	Week    int // 0 in a rotation
	Day     int
	Title   string // the header's remainder; "" if none
	Notes   string // the text under the header; "" if none
	Line    int
	Slots   []Slot
}

// Slot is one prescribed movement, as written.
type Slot struct {
	Position     int
	Name         string
	Prescription Prescription
	Line         int
}

// Prescription is sets of a rep or seconds range.
type Prescription struct {
	Sets int
	Min  int
	Max  int
	Unit Unit
}

// Severity says whether a problem stops the document being used.
type Severity string

// The severities.
const (
	Error   Severity = "error"
	Warning Severity = "warning"
)

// Problem is something wrong with the document, at a line (1-based). A
// problem about the whole document is at line 1.
type Problem struct {
	Line     int
	Severity Severity
	Message  string
}

func (p Problem) String() string {
	if p.Severity == Warning {
		return fmt.Sprintf("line %d: warning: %s", p.Line, p.Message)
	}
	return fmt.Sprintf("line %d: %s", p.Line, p.Message)
}

// HasErrors reports whether any problem is an error.
func HasErrors(problems []Problem) bool {
	return slices.ContainsFunc(problems, func(p Problem) bool { return p.Severity == Error })
}

var (
	weekHeader   = regexp.MustCompile(`(?i)^#{1,3}\s*week\s+0*(\d+)\b(.*)$`)
	dayHeader    = regexp.MustCompile(`(?i)^#{1,4}\s*day\s+0*(\d+)\b\s*[—–:-]?\s*(.*)$`)
	divider      = regexp.MustCompile(`^(?:(?:-\s*){3,}|(?:\*\s*){3,}|(?:_\s*){3,})$`)
	h1           = regexp.MustCompile(`^#\s+(.*)$`)
	link         = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	htmlTag      = regexp.MustCompile(`(?i)</?(?:a|b|i|u|em|strong|span|br|font|sup|sub|small|mark|p|div)` + htmlAttrs + `\s*/?>`)
	prescription = regexp.MustCompile(`^(\d+)\s*[x×*]\s*(\d+)(?:\s*[-–—]\s*(\d+))?\s*(s|sec|secs|second|seconds|min|mins|minute|minutes)?\.?\s*(?:(?:each|per)\s+(?:side|leg|arm)|/\s*(?:side|leg|arm))?$`)
)

// htmlAttrs is a tag's attributes, each name=value with the value quoted or
// bare: "<a lot of weight>" has words, not attributes, so it is no tag.
const htmlAttrs = `(?:\s+[a-z_:][-a-z0-9_:.]*\s*=\s*(?:"[^"]*"|'[^']*'|[^\s"'<>=` + "`" + `]+))*`

// ParsePrescription reads a cell like "3 × 8–10", "2 × 30–45 s" or
// "1 × 30–45 min". Minutes become seconds here, so nothing downstream sees
// them. A bare m is no suffix: it could mean metres.
func ParsePrescription(cell string) (Prescription, error) {
	m := prescription.FindStringSubmatch(strings.TrimSpace(strings.ToLower(cell)))
	if m == nil {
		return Prescription{}, fmt.Errorf("unparseable prescription %q", cell)
	}
	p := Prescription{Unit: Reps}
	scale, maxValue := 1, MaxReps
	limit, written := strconv.Itoa(MaxReps), "" // for the errors: the bound, and the unit after a value
	if m[4] != "" {
		p.Unit, maxValue, limit = Seconds, MaxSeconds, strconv.Itoa(MaxSeconds)
		if strings.HasPrefix(m[4], "min") {
			scale, written = 60, " min"
			limit = fmt.Sprintf("%d (%d min)", MaxSeconds, MaxSeconds/60)
		}
	}
	// Values are held to the bound as written, 720 min for 43,200 s, so a long
	// run of digits can't overflow into the range when it is converted.
	value := func(s string) (int, error) {
		n, ok := bounded(s, maxValue/scale)
		if !ok {
			return 0, fmt.Errorf("%s must be between 1 and %s, got %s%s", p.Unit, limit, digits(s), written)
		}
		return n, nil
	}
	var ok bool
	if p.Sets, ok = bounded(m[1], MaxSets); !ok {
		return Prescription{}, fmt.Errorf("sets must be between 1 and %d, got %s", MaxSets, digits(m[1]))
	}
	var err error
	if p.Min, err = value(m[2]); err != nil {
		return Prescription{}, err
	}
	p.Max = p.Min
	if m[3] != "" {
		if p.Max, err = value(m[3]); err != nil {
			return Prescription{}, err
		}
	}
	if p.Max < p.Min {
		return Prescription{}, fmt.Errorf("the range %s–%s runs backwards", digits(m[2]), digits(m[3]))
	}
	p.Min, p.Max = p.Min*scale, p.Max*scale
	return p, nil
}

// bounded parses decimal digits as a number in 1..limit.
func bounded(s string, limit int) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 1 && n <= limit
}

// digits renders a run of digits without its leading zeros.
func digits(s string) string {
	if t := strings.TrimLeft(s, "0"); t != "" {
		return t
	}
	return "0"
}

// cleanName turns a name cell into the name as written: links become their
// text; the inline HTML tags a pasted document carries (htmlTag), *, _ and
// backticks go. Any other angle-bracketed text, such as "DB Row <bench
// supported>", is part of the name, so it can't join another movement's
// history by losing its words.
func cleanName(cell string) string {
	s := link.ReplaceAllString(cell, "$1")
	s = htmlTag.ReplaceAllString(s, " ")
	s = strings.NewReplacer("*", "", "_", "", "`", "").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

// cleanNote is a line of notes without the emphasis that wraps it.
func cleanNote(line string) string {
	return strings.TrimSpace(strings.Trim(line, "_*"))
}

// headerTitle is a header's remainder without a leading separator.
func headerTitle(rest string) string {
	return strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(rest), "—–:-"))
}

type week struct {
	Week
	days   map[int]*day
	sawDay bool
	notes  []string // its text so far, a line each; joined once, in document
}

type day struct {
	Session
	sawRow  bool
	notes   []string // its text so far, a line each; joined once, in document
	ignored []string // why each of its tables was ignored
}

// parser holds the state of one Parse.
type parser struct {
	problems []Problem
	title    string
	weeks    map[int]*week
	sawWeek  bool
	rotation map[int]*day // a rotation's days by number; nil in a weekly program
	sawDay   bool         // a day header was seen
	week     *week        // the current week; may be an orphan that is not kept
	day      *day         // the current day; may be an orphan that is not kept
}

func (p *parser) errorf(line int, format string, args ...any) {
	p.problems = append(p.problems, Problem{Line: line, Severity: Error, Message: fmt.Sprintf(format, args...)})
}

func (p *parser) warn(line int, message string) {
	p.problems = append(p.problems, Problem{Line: line, Severity: Warning, Message: message})
}

// Parse reads a program document. The Document holds whatever could be
// parsed; it is usable only when no problem is an error (HasErrors).
func Parse(src string) (Document, []Problem) {
	if len(src) > MaxBytes {
		return Document{}, []Problem{{Line: 1, Severity: Error,
			Message: fmt.Sprintf("the document is %d bytes; the limit is %d", len(src), MaxBytes)}}
	}
	p := &parser{weeks: map[int]*week{}}
	var lines []string
	for l := range strings.Lines(src) {
		// A byte-order mark is not text: before the first line, or where files were joined.
		lines = append(lines, strings.TrimPrefix(strings.TrimRight(l, "\r\n"), "\uFEFF"))
	}
	if !slices.ContainsFunc(lines, func(l string) bool { return weekHeader.MatchString(strings.TrimSpace(l)) }) {
		p.rotation = map[int]*day{}
	}
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		n := i + 1
		switch {
		case strings.HasPrefix(line, "|"):
			end := i
			for end+1 < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[end+1]), "|") {
				end++
			}
			p.table(lines[i:end+1], n)
			i = end
		case weekHeader.MatchString(line):
			m := weekHeader.FindStringSubmatch(line)
			p.startWeek(m[1], m[2], n)
		case dayHeader.MatchString(line):
			m := dayHeader.FindStringSubmatch(line)
			p.startDay(m[1], m[2], n)
		default:
			if m := h1.FindStringSubmatch(line); m != nil && p.title == "" {
				p.title = strings.TrimSpace(m[1])
			}
			note := cleanNote(line)
			switch {
			case note == "":
			case p.day != nil:
				// A divider between days is not something the program says about one.
				if !divider.MatchString(line) {
					p.day.notes = append(p.day.notes, note)
				}
			case p.week != nil:
				p.week.notes = append(p.week.notes, note)
			}
		}
	}
	return p.document()
}

func (p *parser) startWeek(number, rest string, line int) {
	p.sawWeek = true
	p.day = nil
	n, ok := bounded(number, maxNumber)
	if !ok {
		p.errorf(line, "week numbers run from 1 to %d, got %s", maxNumber, digits(number))
		p.week = &week{days: map[int]*day{}} // an orphan: parsed, not kept
		return
	}
	if w, dup := p.weeks[n]; dup {
		p.errorf(line, "duplicate Week %d (first at line %d)", n, w.Line)
		p.week = w
		return
	}
	title := headerTitle(rest)
	if title == "" {
		title = fmt.Sprintf("Week %d", n)
	}
	if c := utf8.RuneCountInString(title); c > MaxText {
		p.errorf(line, "the Week %d title is %d characters; the limit is %d", n, c, MaxText)
	}
	p.week = &week{Number: n, Title: title, Line: line, days: map[int]*day{}}
	p.weeks[n] = p.week
}

func (p *parser) startDay(number, rest string, line int) {
	p.sawDay = true
	n, ok := bounded(number, maxNumber)
	days, in := p.rotation, "" // where the day goes, and " in Week N" for messages
	switch {
	case p.week != nil:
		p.week.sawDay = true
		days, in = p.week.days, fmt.Sprintf(" in Week %d", p.week.Number)
	case p.rotation == nil:
		p.errorf(line, "Day %s comes before any \"# Week N\" header; a program has weeks throughout or none", digits(number))
		p.day = &day{}
		return
	}
	if !ok {
		p.errorf(line, "day numbers run from 1 to %d, got %s", maxNumber, digits(number))
		p.day = &day{}
		return
	}
	if d, dup := days[n]; dup {
		p.errorf(line, "duplicate Day %d%s (first at line %d)", n, in, d.Line)
		p.day = d
		return
	}
	p.day = &day{Day: n, Title: strings.TrimSpace(rest), Line: line}
	if p.week != nil {
		p.day.Week = p.week.Number
	}
	if c := utf8.RuneCountInString(p.day.Title); c > MaxText {
		p.errorf(line, "the %s title is %d characters; the limit is %d", p.day.label(), c, MaxText)
	}
	days[n] = p.day
}

// label names the day in messages: "Week 1 Day 2", or "Day 2" in a rotation.
func (d *day) label() string {
	if d.Week == 0 {
		return fmt.Sprintf("Day %d", d.Day)
	}
	return fmt.Sprintf("Week %d Day %d", d.Week, d.Day)
}

// ignore warns that the table at line first was ignored, and why. A day
// keeps the reason, for the error if it ends up with no exercises.
func (p *parser) ignore(first int, why string) {
	p.warn(first, "table ignored: "+why)
	if p.day != nil {
		p.day.ignored = append(p.day.ignored, fmt.Sprintf("the table at line %d was ignored because %s", first, why))
	}
}

// table reads a run of lines starting with "|" that begins at line first.
func (p *parser) table(rows []string, first int) {
	if p.day == nil {
		p.ignore(first, "it is not inside a day section")
		return
	}
	if len(rows) < 2 || !isSeparator(cells(rows[1])) {
		p.ignore(first, "its second row is not a header separator such as |---|---|")
		return
	}
	nameCol, doseCol := columns(cells(rows[0]))
	const (
		noName = "no exercise column (a header containing exercise, movement or lift, or equal to name)"
		noDose = "no prescription column (a header containing sets, reps, prescription or dose)"
	)
	switch {
	case nameCol < 0 && doseCol < 0:
		p.ignore(first, "it has "+noName+" and "+noDose)
		return
	case nameCol < 0:
		p.ignore(first, "it has "+noName)
		return
	case doseCol < 0:
		p.ignore(first, "it has "+noDose)
		return
	}
	for i, row := range rows[2:] {
		line := first + 2 + i
		c := cells(row)
		p.day.sawRow = true
		name := cleanName(cell(c, nameCol))
		if name == "" {
			p.errorf(line, "empty exercise name")
			continue
		}
		if c := utf8.RuneCountInString(name); c > MaxText {
			p.errorf(line, "the exercise name is %d characters; the limit is %d", c, MaxText)
			continue
		}
		pr, err := ParsePrescription(cell(c, doseCol))
		if err != nil {
			if strings.HasPrefix(err.Error(), "unparseable") {
				p.errorf(line, "%s: %v (write it like \"3 × 8–10\", \"2 × 30–45 s\" or \"1 × 30–45 min\")", name, err)
			} else {
				p.errorf(line, "%s: %v", name, err)
			}
			continue
		}
		p.day.Slots = append(p.day.Slots, Slot{Position: len(p.day.Slots) + 1, Name: name, Prescription: pr, Line: line})
	}
}

// cells splits a table row into its trimmed cells, without the outer pipes.
// An escaped pipe (\|) is a pipe inside its cell.
func cells(row string) []string {
	row = strings.TrimSpace(row)
	row = strings.TrimPrefix(row, "|")
	if strings.HasSuffix(row, "|") && !strings.HasSuffix(row, `\|`) {
		row = row[:len(row)-1]
	}
	var parts []string
	var c strings.Builder
	for i := 0; i < len(row); i++ { // bytewise: | and \ never occur inside a multibyte rune
		switch {
		case row[i] == '\\' && i+1 < len(row) && row[i+1] == '|':
			c.WriteByte('|')
			i++
		case row[i] == '|':
			parts = append(parts, strings.TrimSpace(c.String()))
			c.Reset()
		default:
			c.WriteByte(row[i])
		}
	}
	return append(parts, strings.TrimSpace(c.String()))
}

func cell(c []string, i int) string {
	if i < len(c) {
		return c[i]
	}
	return ""
}

func isSeparator(c []string) bool {
	for _, s := range c {
		if !strings.Contains(s, "-") || strings.Trim(s, "-: ") != "" {
			return false
		}
	}
	return true
}

// columns finds the name and prescription columns in a header row.
func columns(header []string) (name, dose int) {
	name, dose = -1, -1
	for i, h := range header {
		h = strings.ToLower(cleanName(h))
		if name < 0 && (h == "name" || containsAny(h, "exercise", "movement", "lift")) {
			name = i
			continue
		}
		if dose < 0 && containsAny(h, "sets", "reps", "prescription", "dose") {
			dose = i
		}
	}
	return name, dose
}

// missing gives the runs of consecutive day numbers in want, which is in
// order, that days lacks: {{1, 2}, {4, 4}}.
func missing(days map[int]*day, want []int) [][2]int {
	var runs [][2]int
	for _, n := range want {
		if days[n] != nil {
			continue
		}
		if last := len(runs) - 1; last >= 0 && runs[last][1] == n-1 {
			runs[last][1] = n
		} else {
			runs = append(runs, [2]int{n, n})
		}
	}
	return runs
}

// toLast are the day numbers from Day 1 to the last in days: what days would
// have without gaps, since a day is a session's number (decision 0072).
func toLast(days map[int]*day) []int {
	last := 0
	for n := range days {
		last = max(last, n)
	}
	var want []int
	for n := 1; n <= last; n++ {
		want = append(want, n)
	}
	return want
}

// anyWeek has each day number that any week has, as the first week in
// numbers that has it writes it. numbers are the weeks, in order.
func (p *parser) anyWeek(numbers []int) map[int]*day {
	days := map[int]*day{}
	for _, w := range numbers {
		for n, d := range p.weeks[w].days {
			if days[n] == nil {
				days[n] = d
			}
		}
	}
	return days
}

// dayList names runs of day numbers: "Day 2", "Day 1 or Day 2", "Days 1–3",
// "Day 1, Day 3 or Days 5–9".
func dayList(runs [][2]int) string {
	var items []string
	for _, r := range runs {
		switch r[1] - r[0] {
		case 0:
			items = append(items, fmt.Sprintf("Day %d", r[0]))
		case 1:
			items = append(items, fmt.Sprintf("Day %d", r[0]), fmt.Sprintf("Day %d", r[1]))
		default:
			items = append(items, fmt.Sprintf("Days %d–%d", r[0], r[1]))
		}
	}
	if len(items) == 1 {
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " or " + items[len(items)-1]
}

func containsAny(s string, subs ...string) bool {
	return slices.ContainsFunc(subs, func(sub string) bool { return strings.Contains(s, sub) })
}

// document checks what was collected and puts it in program order.
func (p *parser) document() (Document, []Problem) {
	doc := Document{Title: p.title, Repeats: p.rotation != nil}
	if p.rotation != nil && !p.sawDay {
		p.errorf(1, "no days: the document needs at least one \"## Day N\" header")
	}
	keep := func(days map[int]*day) {
		for _, d := range days {
			if !d.sawRow && len(d.ignored) > 0 {
				p.errorf(d.Line, "%s has no exercises: %s", d.label(), strings.Join(d.ignored, "; "))
			} else if !d.sawRow {
				p.errorf(d.Line, "%s has no exercises", d.label())
			}
			d.Notes = strings.Join(d.notes, "\n")
			if len(d.Slots) > 0 {
				doc.Sessions = append(doc.Sessions, d.Session)
			}
		}
	}
	keep(p.rotation)
	if runs := missing(p.rotation, toLast(p.rotation)); len(runs) > 0 {
		p.warn(p.rotation[runs[0][1]+1].Line, "the rotation has no "+dayList(runs))
	}
	// Weeks that skip look like a document cut off or pasted short. They are
	// checked from the first week, since a block of weeks may start after
	// Week 1 (decision 0036).
	numbers := slices.Sorted(maps.Keys(p.weeks))
	for i := 1; i < len(numbers); i++ {
		prev, n := numbers[i-1], numbers[i]
		switch {
		case n == prev+2:
			p.warn(p.weeks[n].Line, fmt.Sprintf("Week %d is missing", prev+1))
		case n > prev+2:
			p.warn(p.weeks[n].Line, fmt.Sprintf("weeks %d–%d are missing", prev+1, n-1))
		}
	}
	// A number no week has is one gap in the program, so it is said once: a
	// rest day was counted, or a day was lost from every week (decision 0072).
	days := p.anyWeek(numbers)
	if runs := missing(days, toLast(days)); len(runs) > 0 {
		p.warn(days[runs[0][1]+1].Line, "no week has "+dayList(runs)+" (days number a week's sessions from 1; a rest day isn't one)")
	}
	weekly := slices.Sorted(maps.Keys(days))
	for _, w := range p.weeks {
		w.Notes = strings.Join(w.notes, "\n")
		doc.Weeks = append(doc.Weeks, w.Week)
		if !w.sawDay {
			p.errorf(w.Line, "Week %d has no days", w.Number)
		}
		keep(w.days)
		// A week with no days at all is an error already.
		if runs := missing(w.days, weekly); len(w.days) > 0 && len(runs) > 0 {
			p.warn(w.Line, fmt.Sprintf("Week %d has no %s", w.Number, dayList(runs)))
		}
	}
	slices.SortFunc(doc.Weeks, func(a, b Week) int { return cmp.Compare(a.Number, b.Number) })
	slices.SortFunc(doc.Sessions, func(a, b Session) int {
		return cmp.Or(cmp.Compare(a.Week, b.Week), cmp.Compare(a.Day, b.Day))
	})
	for i := range doc.Sessions {
		doc.Sessions[i].Ordinal = i + 1
	}
	slices.SortStableFunc(p.problems, func(a, b Problem) int { return cmp.Compare(a.Line, b.Line) })
	return doc, p.problems
}
