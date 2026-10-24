package training

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxProfileBody is the longest profile body, in characters. The manual asks
// agents to keep the profile condensed; this is the hard stop.
const MaxProfileBody = 20000

// ProfileMode says how update_profile changes the body.
type ProfileMode string

// The profile update modes.
const (
	ProfileReplace ProfileMode = "replace"
	ProfileAppend  ProfileMode = "append"
)

// ProfileModes lists every ProfileMode, in the order schemas show them.
var ProfileModes = []ProfileMode{ProfileReplace, ProfileAppend}

// ProfileUpdate is update_profile's input (design §5.6, §7.4).
type ProfileUpdate struct {
	Mode     ProfileMode `json:"mode,omitzero" jsonschema:"replace sets the body to body; append adds body after the current body and a blank line; needed only with body"`
	Body     *string     `json:"body,omitzero" jsonschema:"markdown: the whole new body for replace (required, may be empty), or the text to add for append"`
	Units    LoadUnit    `json:"units,omitzero" jsonschema:"the default unit for loads and bodyweight; unchanged when omitted"`
	Timezone string      `json:"timezone,omitzero" jsonschema:"an IANA time zone name such as Europe/London; unchanged when omitted"`
}

// ProfilePlan is a planned profile update: the profile afterwards, what the
// update does, and anything worth saying.
type ProfilePlan struct {
	Profile  Profile
	Effects  []string
	Warnings []string
}

// PlanProfile applies u to the current profile at now (design §5.6): replace
// sets the body to the input exactly; append sets it to the trimmed old body,
// a blank line, and the trimmed input. Units must be kg or lb and the
// timezone a name time.LoadLocation accepts. Without a mode only the units
// and timezone change, so a mode is needed only with a body. Error fields
// are the tool's input names.
func PlanProfile(current Profile, u ProfileUpdate, now time.Time) (ProfilePlan, *Error) {
	p := ProfilePlan{Profile: current}
	p.Profile.UpdatedAt = Timestamp(now)
	switch u.Mode {
	case "":
		if u.Body != nil {
			return ProfilePlan{}, Invalid("mode", "give replace or append with a body").
				WithHint("replace sets the whole body to body; append adds body after it")
		}
		if u.Units == "" && u.Timezone == "" {
			return ProfilePlan{}, Invalid("arguments", "there is nothing to change").
				WithHint("give body with mode replace or append, or units or timezone")
		}
	case ProfileReplace:
		if u.Body == nil {
			return ProfilePlan{}, Invalid("body", "replace needs the whole new body (it may be empty)").
				WithHint("pass body, or use mode append to add to the current one")
		}
		p.Profile.Body = *u.Body
		switch {
		case p.Profile.Body == current.Body:
		case strings.TrimSpace(p.Profile.Body) == "":
			p.Effects = append(p.Effects, "Clears the profile body")
		default:
			p.Effects = append(p.Effects, "Replaces the profile body")
		}
	case ProfileAppend:
		if u.Body == nil && u.Units == "" && u.Timezone == "" {
			return ProfilePlan{}, Invalid("body", "append needs body, units or timezone")
		}
		if u.Body != nil {
			add, old := strings.TrimSpace(*u.Body), strings.TrimSpace(current.Body)
			switch {
			case add == "":
				p.Profile.Body = old
			case old == "":
				p.Profile.Body = add
			default:
				p.Profile.Body = old + "\n\n" + add
			}
			if add != "" {
				p.Effects = append(p.Effects, fmt.Sprintf("Appends %s to the profile body", plural(utf8.RuneCountInString(add), "character", "characters")))
			}
		}
	default:
		return ProfilePlan{}, Invalid("mode", fmt.Sprintf("%q is not replace or append", u.Mode))
	}
	if n := utf8.RuneCountInString(p.Profile.Body); n > MaxProfileBody {
		return ProfilePlan{}, Invalid("body", fmt.Sprintf("the profile would be %d characters; the limit is %d", n, MaxProfileBody)).
			WithHint("condense it: keep standing rules only, and rewrite it with mode replace")
	}

	if u.Units != "" {
		if !slices.Contains(LoadUnits, u.Units) {
			return ProfilePlan{}, Invalid("units", fmt.Sprintf("%q is not kg or lb", u.Units))
		}
		if u.Units != current.Units {
			p.Profile.Units = u.Units
			p.Effects = append(p.Effects, fmt.Sprintf("Sets units to %s (was %s)", u.Units, current.Units))
			p.Warnings = append(p.Warnings, fmt.Sprintf("loads already recorded keep their own units; new loads default to %s", u.Units))
		}
	}
	if u.Timezone != "" {
		if _, err := time.LoadLocation(u.Timezone); err != nil || u.Timezone == "Local" {
			return ProfilePlan{}, Invalid("timezone", fmt.Sprintf("%s is not an IANA time zone name", quoteShort(u.Timezone))).
				WithHint("use a name like Europe/London or Pacific/Auckland")
		}
		if u.Timezone != current.Timezone {
			p.Profile.Timezone = u.Timezone
			p.Effects = append(p.Effects, fmt.Sprintf("Sets timezone to %s (was %s)", u.Timezone, current.Timezone))
		}
	}
	if len(p.Effects) == 0 {
		p.Effects = append(p.Effects, "Leaves the profile as it is")
	}
	return p, nil
}
