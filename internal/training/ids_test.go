package training

import (
	"slices"
	"strings"
	"testing"
	"uuid"
)

func TestNewIDShape(t *testing.T) {
	t.Parallel()
	for k := range kindNouns {
		id := NewID(k)
		prefix, body, ok := strings.Cut(id, "_")
		if !ok || Kind(prefix) != k {
			t.Errorf("NewID(%s) = %q, want prefix %s_", k, id, k)
		}
		if len(body) != 26 {
			t.Errorf("NewID(%s) body %q has %d chars, want 26", k, body, len(body))
		}
		if strings.Trim(body, "0123456789abcdefghjkmnpqrstvwxyz") != "" {
			t.Errorf("NewID(%s) = %q uses characters outside lowercase Crockford base32", k, id)
		}
		if err := CheckID(k, id); err != nil {
			t.Errorf("CheckID(%s, NewID) = %v", k, err)
		}
	}
}

func TestNewIDSortsByCreation(t *testing.T) {
	t.Parallel()
	ids := make([]string, 1000)
	for i := range ids {
		ids[i] = NewID(KindWorkout)
	}
	if !slices.IsSorted(ids) {
		t.Error("ids generated in sequence do not sort in sequence")
	}
	if len(slices.Compact(slices.Clone(ids))) != len(ids) {
		t.Error("NewID repeated an id")
	}
}

func TestCheckID(t *testing.T) {
	t.Parallel()
	valid := NewID(KindWorkout)
	body := strings.TrimPrefix(valid, "wo_")
	v4 := uuid.NewV4() // same length and alphabet once encoded, but version 4
	tests := []struct {
		name string
		kind Kind
		in   string
		want string // "" for valid
	}{
		{"valid", KindWorkout, valid, ""},
		{"other kind", KindWorkout, "mov_" + body, "expected a workout id (wo_…), got mov_…"},
		{"no prefix", KindWorkout, body, `expected a workout id (wo_…), got "` + body + `"`},
		{"unknown prefix", KindMovement, "xyz_" + body, `expected a movement id (mov_…), got "xyz_` + body + `"`},
		{"empty", KindUser, "", `expected a user id (usr_…), got ""`},
		{"short", KindWorkout, "wo_" + body[:25], "got a malformed id"},
		{"long", KindWorkout, valid + "0", "got a malformed id"},
		{"uppercase", KindWorkout, "wo_" + strings.ToUpper(body), "got a malformed id"},
		{"outside alphabet", KindWorkout, "wo_" + body[:25] + "u", "got a malformed id"},
		{"non-canonical trailing bits", KindWorkout, "wo_" + body[:25] + "1", "got a malformed id"},
		{"not version 7", KindWorkout, "wo_" + idEncoding.EncodeToString(v4[:]), "got a malformed id"},
		{"long input is truncated", KindWorkout, strings.Repeat("x", 100), `…"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := CheckID(tt.kind, tt.in)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("CheckID = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("CheckID(%q) = nil, want an error containing %q", tt.in, tt.want)
			}
			if err.Code != CodeInvalidInput {
				t.Errorf("code = %s, want invalid_input", err.Code)
			}
			if !strings.Contains(err.Message, tt.want) {
				t.Errorf("message = %q, want it to contain %q", err.Message, tt.want)
			}
		})
	}
}
