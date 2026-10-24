package training

import (
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestPlanProfile(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 10, 12, 9, 0, 0, 0, time.UTC)
	current := Profile{Units: KG, Timezone: "UTC", Body: "  Home gym.\n", UpdatedAt: "2026-10-01T00:00:00Z"}
	at := func(units LoadUnit, tz, body string) Profile {
		return Profile{Units: units, Timezone: tz, Body: body, UpdatedAt: "2026-10-12T09:00:00Z"}
	}
	tests := []struct {
		name         string
		u            ProfileUpdate
		want         Profile
		wantEffects  []string
		wantWarnings []string
		wantErr      string
	}{
		{name: "replace sets the body exactly", u: ProfileUpdate{Mode: ProfileReplace, Body: new(" Two gyms. ")},
			want: at(KG, "UTC", " Two gyms. "), wantEffects: []string{"Replaces the profile body"}},
		{name: "replace with empty clears it", u: ProfileUpdate{Mode: ProfileReplace, Body: new("")},
			want: at(KG, "UTC", ""), wantEffects: []string{"Clears the profile body"}},
		{name: "replace with the same body", u: ProfileUpdate{Mode: ProfileReplace, Body: new("  Home gym.\n")},
			want: at(KG, "UTC", "  Home gym.\n"), wantEffects: []string{"Leaves the profile as it is"}},
		{name: "append trims both and joins with a blank line", u: ProfileUpdate{Mode: ProfileAppend, Body: new("\n- No lunges. ")},
			want: at(KG, "UTC", "Home gym.\n\n- No lunges."), wantEffects: []string{"Appends 12 characters to the profile body"}},
		{name: "append an empty body only trims", u: ProfileUpdate{Mode: ProfileAppend, Body: new("  "), Units: LB},
			want: at(LB, "UTC", "Home gym."), wantEffects: []string{"Sets units to lb (was kg)"},
			wantWarnings: []string{"loads already recorded keep their own units; new loads default to lb"}},
		{name: "append units and timezone without a body", u: ProfileUpdate{Mode: ProfileAppend, Units: LB, Timezone: "Pacific/Auckland"},
			want:         at(LB, "Pacific/Auckland", "  Home gym.\n"),
			wantEffects:  []string{"Sets units to lb (was kg)", "Sets timezone to Pacific/Auckland (was UTC)"},
			wantWarnings: []string{"loads already recorded keep their own units; new loads default to lb"}},
		{name: "the same units and timezone change nothing", u: ProfileUpdate{Mode: ProfileAppend, Units: KG, Timezone: "UTC"},
			want: at(KG, "UTC", "  Home gym.\n"), wantEffects: []string{"Leaves the profile as it is"}},
		{name: "no mode: the timezone alone", u: ProfileUpdate{Timezone: "Pacific/Pago_Pago"},
			want: at(KG, "Pacific/Pago_Pago", "  Home gym.\n"), wantEffects: []string{"Sets timezone to Pacific/Pago_Pago (was UTC)"}},
		{name: "no mode: units and timezone", u: ProfileUpdate{Units: LB, Timezone: "Pacific/Auckland"},
			want:         at(LB, "Pacific/Auckland", "  Home gym.\n"),
			wantEffects:  []string{"Sets units to lb (was kg)", "Sets timezone to Pacific/Auckland (was UTC)"},
			wantWarnings: []string{"loads already recorded keep their own units; new loads default to lb"}},

		{name: "an unknown mode", u: ProfileUpdate{Mode: "merge", Body: new("x")}, wantErr: `invalid_input: mode: "merge" is not replace or append`},
		{name: "replace without a body", u: ProfileUpdate{Mode: ProfileReplace, Units: LB},
			wantErr: "invalid_input: body: replace needs the whole new body (it may be empty) Next: pass body, or use mode append to add to the current one"},
		{name: "append with nothing", u: ProfileUpdate{Mode: ProfileAppend}, wantErr: "invalid_input: body: append needs body, units or timezone"},
		{name: "a body without a mode", u: ProfileUpdate{Body: new("x"), Units: LB},
			wantErr: "invalid_input: mode: give replace or append with a body Next: replace sets the whole body to body; append adds body after it"},
		{name: "no mode and nothing to change", u: ProfileUpdate{},
			wantErr: "invalid_input: arguments: there is nothing to change Next: give body with mode replace or append, or units or timezone"},
		{name: "a body over the limit", u: ProfileUpdate{Mode: ProfileReplace, Body: new(strings.Repeat("é", MaxProfileBody+1))},
			wantErr: "invalid_input: body: the profile would be 20001 characters; the limit is 20000 Next: condense it: keep standing rules only, and rewrite it with mode replace"},
		{name: "an append that passes the limit", u: ProfileUpdate{Mode: ProfileAppend, Body: new(strings.Repeat("x", MaxProfileBody-10))},
			wantErr: "invalid_input: body: the profile would be 20001 characters; the limit is 20000"},
		{name: "units in stone", u: ProfileUpdate{Mode: ProfileAppend, Units: "stone"}, wantErr: `invalid_input: units: "stone" is not kg or lb`},
		{name: "an unknown timezone", u: ProfileUpdate{Mode: ProfileAppend, Timezone: "Mars/Olympus_Mons"},
			wantErr: `invalid_input: timezone: "Mars/Olympus_Mons" is not an IANA time zone name Next: use a name like Europe/London or Pacific/Auckland`},
		{name: "the host's local zone", u: ProfileUpdate{Mode: ProfileAppend, Timezone: "Local"}, wantErr: `invalid_input: timezone: "Local" is not an IANA time zone name`},
		{name: "a path", u: ProfileUpdate{Mode: ProfileAppend, Timezone: "../../etc/passwd"}, wantErr: `invalid_input: timezone: "../../etc/passwd" is not an IANA time zone name`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p, err := PlanProfile(current, tt.u, now)
			if tt.wantErr != "" {
				if err == nil || !strings.HasPrefix(err.Error(), tt.wantErr) {
					t.Errorf("error\n got %v\nwant %s", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("PlanProfile = %v", err)
			}
			if diff := cmp.Diff(tt.want, p.Profile); diff != "" {
				t.Errorf("profile (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tt.wantEffects, p.Effects); diff != "" {
				t.Errorf("effects (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tt.wantWarnings, p.Warnings); diff != "" {
				t.Errorf("warnings (-want +got):\n%s", diff)
			}
		})
	}
}
