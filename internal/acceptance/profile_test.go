package acceptance

import (
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/hewntest"
)

type profileOut struct {
	Units     string `json:"units"`
	Timezone  string `json:"timezone"`
	Body      string `json:"body"`
	UpdatedAt string `json:"updated_at"`
}

type profileCommitted struct {
	Mode     string     `json:"mode"`
	Record   profileOut `json:"record"`
	Effects  []string   `json:"effects"`
	Warnings []string   `json:"warnings"`
}

func TestA34_UpdateProfileReplacesAndAppends(t *testing.T) {
	t.Parallel()
	// Given a user with the default profile, at a known time
	clk := &clock{t: time.Date(2026, 10, 12, 9, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	body := "## Gyms\n- Home: barbell, rack, dumbbells to 30 kg\n\n## Rules\n- Never barbell back squats."

	// When they replace the body and set their units and timezone
	var replaced profileCommitted
	decode(t, aaron.Call(t, "update_profile", map[string]any{"mode": "replace", "body": body, "units": "lb", "timezone": "Pacific/Auckland"}), &replaced)

	// Then the profile is exactly that, and the effects say so
	want := profileOut{Units: "lb", Timezone: "Pacific/Auckland", Body: body, UpdatedAt: "2026-10-12T09:00:00Z"}
	if diff := cmp.Diff(want, replaced.Record); diff != "" || replaced.Mode != "committed" {
		t.Errorf("record (-want +got):\n%s", diff)
	}
	wantEffects := []string{"Replaces the profile body", "Sets units to lb (was kg)", "Sets timezone to Pacific/Auckland (was UTC)"}
	if diff := cmp.Diff(wantEffects, replaced.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}
	var got profileOut
	aaron.Decode(t, "get_profile", nil, &got)
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("get_profile (-want +got):\n%s", diff)
	}
	// And the session read carries the same profile
	var read sessionRead
	aaron.Decode(t, "get_next_session", nil, &read)
	if read.Profile == nil {
		t.Fatal("get_next_session returned no profile")
	}
	if diff := cmp.Diff(want, *read.Profile); diff != "" {
		t.Errorf("get_next_session profile (-want +got):\n%s", diff)
	}

	// When they append a standing rule later
	clk.advance(time.Hour)
	var appended profileCommitted
	decode(t, aaron.Call(t, "update_profile", map[string]any{"mode": "append", "body": "  - Knees: no deep lunges.\n"}), &appended)

	// Then it follows the old body after a blank line, trimmed, and nothing else changed
	want.Body, want.UpdatedAt = body+"\n\n- Knees: no deep lunges.", "2026-10-12T10:00:00Z"
	aaron.Decode(t, "get_profile", nil, &got)
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("after append (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"Appends 24 characters to the profile body"}, appended.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}

	// When they replace the body with nothing
	decode(t, aaron.Call(t, "update_profile", map[string]any{"mode": "replace", "body": ""}), &replaced)
	// Then it is empty, and the units and timezone stay
	if replaced.Record.Body != "" || replaced.Record.Units != "lb" || replaced.Record.Timezone != "Pacific/Auckland" {
		t.Errorf("cleared = %+v", replaced.Record)
	}
	if diff := cmp.Diff([]string{"Clears the profile body"}, replaced.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}
}

func TestA34_UpdateProfileValidatesItsInput(t *testing.T) {
	t.Parallel()
	// Given a user with the default profile
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	var before profileOut
	aaron.Decode(t, "get_profile", nil, &before)

	for name, tc := range map[string]struct {
		args map[string]any
		want string
	}{
		"replace without a body": {map[string]any{"mode": "replace", "units": "lb"},
			"invalid_input: body: replace needs the whole new body (it may be empty). Nothing was changed. Next: pass body, or use mode append"},
		"append with nothing": {map[string]any{"mode": "append"},
			"invalid_input: body: append needs body, units or timezone"},
		"an unknown timezone": {map[string]any{"mode": "append", "timezone": "Mars/Olympus_Mons"},
			`invalid_input: timezone: "Mars/Olympus_Mons" is not an IANA time zone name. Nothing was changed. Next: use a name like Europe/London or Pacific/Auckland`},
		"the local timezone": {map[string]any{"mode": "append", "timezone": "Local"},
			`invalid_input: timezone: "Local" is not an IANA time zone name`},
		"a body too long": {map[string]any{"mode": "replace", "body": strings.Repeat("x", 20001)},
			"invalid_input: body: the profile would be 20001 characters; the limit is 20000. Nothing was changed. Next: condense it"},
	} {
		// When they preview or commit a bad update
		for _, res := range []hewntest.Result{aaron.Preview(t, "update_profile", tc.args), aaron.Call(t, "update_profile", tc.args)} {
			// Then it is invalid, naming the field
			if !res.IsError || !strings.HasPrefix(res.Text, tc.want) {
				t.Errorf("%s: %+v, want %s", name, res, tc.want)
			}
		}
	}
	// And units outside kg and lb fail the schema, previewed or not
	for _, res := range []hewntest.Result{
		aaron.Preview(t, "update_profile", map[string]any{"mode": "append", "units": "stone"}),
		aaron.Call(t, "update_profile", map[string]any{"mode": "append", "units": "stone"}),
	} {
		if !res.IsError || !strings.Contains(res.Text, "units") {
			t.Errorf("units stone = %+v", res)
		}
	}
	// And the profile is unchanged
	var after profileOut
	aaron.Decode(t, "get_profile", nil, &after)
	if diff := cmp.Diff(before, after); diff != "" {
		t.Errorf("profile changed (-before +after):\n%s", diff)
	}
}

func TestA24_PreviewingAProfileUpdateWritesNothing(t *testing.T) {
	t.Parallel()
	// Given a user with a profile
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	decode(t, aaron.Call(t, "update_profile", map[string]any{"mode": "replace", "body": "Home gym only."}), &profileCommitted{})
	var before profileOut
	aaron.Decode(t, "get_profile", nil, &before)
	counts := srv.RowCounts(t)

	// When they preview replacing it, and appending to it with new units and timezone
	var preview struct {
		Mode    string     `json:"mode"`
		Record  profileOut `json:"record"`
		Effects []string   `json:"effects"`
	}
	decode(t, aaron.Preview(t, "update_profile", map[string]any{"mode": "replace", "body": "Two gyms now."}), &preview)
	if preview.Record.Body != "Two gyms now." {
		t.Errorf("replace preview = %+v", preview)
	}
	decode(t, aaron.Preview(t, "update_profile", map[string]any{"mode": "append", "body": "Travel gym: dumbbells.", "units": "lb", "timezone": "Europe/London"}), &preview)
	if preview.Record.Body != "Home gym only.\n\nTravel gym: dumbbells." || preview.Record.Units != "lb" || preview.Record.Timezone != "Europe/London" {
		t.Errorf("append preview = %+v", preview)
	}

	// Then the stored profile and every row count are unchanged
	var after profileOut
	aaron.Decode(t, "get_profile", nil, &after)
	if diff := cmp.Diff(before, after); diff != "" {
		t.Errorf("profile changed (-before +after):\n%s", diff)
	}
	if diff := cmp.Diff(counts, srv.RowCounts(t)); diff != "" {
		t.Errorf("row counts changed (-before +after):\n%s", diff)
	}
}

func TestA21_TodayIsTheProfileTimezonesDate(t *testing.T) {
	t.Parallel()
	// Given a user in Pacific/Auckland at 23:30 UTC on 12 October, which is already the 13th there
	clk := &clock{t: time.Date(2026, 10, 12, 23, 30, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	decode(t, aaron.Call(t, "update_profile", map[string]any{"mode": "append", "timezone": "Pacific/Auckland"}), &profileCommitted{})
	aaron.ImportFixtureProgram(t)

	// When they record a workout without a date
	c := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Week1Day1().Build()))

	// Then it is dated the 13th
	if c.Record.PerformedOn != "2026-10-13" {
		t.Errorf("performed_on = %s, want 2026-10-13", c.Record.PerformedOn)
	}
	// And the 14th is still the future
	if res := aaron.Call(t, "record_workout", hewntest.Week1Day2().On("2026-10-14").Build()); !res.IsError ||
		!strings.HasPrefix(res.Text, "invalid_input: performed_on: 2026-10-14 is in the future: today is 2026-10-13 in Pacific/Auckland") {
		t.Errorf("the 14th = %+v", res)
	}
}

func TestA61_UpdateProfileNeedsAModeOnlyWithABody(t *testing.T) {
	t.Parallel()
	// Given a user whose profile has a body
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	body := "## Gyms\n- Home: rack, barbell."
	aaron.Decode(t, "update_profile", map[string]any{"mode": "replace", "body": body}, &profileCommitted{})

	// When they preview, then commit, a change of timezone alone, with no mode
	tz := map[string]any{"timezone": "Pacific/Pago_Pago"}
	var pre importPreview
	decode(t, aaron.Preview(t, "update_profile", tz), &pre)
	var set profileCommitted
	decode(t, aaron.Call(t, "update_profile", tz), &set)

	// Then the timezone changes and the body stays, and both say only that
	want := []string{"Sets timezone to Pacific/Pago_Pago (was UTC)"}
	if diff := cmp.Diff(want, pre.Effects); diff != "" {
		t.Errorf("preview effects (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(want, set.Effects); diff != "" {
		t.Errorf("commit effects (-want +got):\n%s", diff)
	}
	if set.Record.Timezone != "Pacific/Pago_Pago" || set.Record.Body != body {
		t.Errorf("record = %+v, want the new timezone and the same body", set.Record)
	}

	// When they send a body without a mode, or nothing at all
	var before profileOut
	aaron.Decode(t, "get_profile", nil, &before)
	for name, tc := range map[string]struct {
		args map[string]any
		want string
	}{
		"a body without a mode": {map[string]any{"body": "- Knees: no deep lunges."},
			"invalid_input: mode: give replace or append with a body. Nothing was changed. Next: "},
		"nothing to change": {map[string]any{},
			"invalid_input: arguments: there is nothing to change. Nothing was changed. Next: give body with mode replace or append, or units or timezone"},
	} {
		for _, res := range []hewntest.Result{aaron.Preview(t, "update_profile", tc.args), aaron.Call(t, "update_profile", tc.args)} {
			// Then it is invalid, previewed or not
			if !res.IsError || !strings.HasPrefix(res.Text, tc.want) {
				t.Errorf("%s: %+v, want %s", name, res, tc.want)
			}
		}
	}
	// And the profile is unchanged
	var after profileOut
	aaron.Decode(t, "get_profile", nil, &after)
	if diff := cmp.Diff(before, after); diff != "" {
		t.Errorf("profile changed (-before +after):\n%s", diff)
	}
}
