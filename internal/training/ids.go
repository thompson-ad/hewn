package training

import (
	"encoding/base32"
	"strconv"
	"strings"
	"uuid"
)

// Kind is an id's kind, written as its prefix.
type Kind string

// The id kinds (design §7.2).
const (
	KindUser         Kind = "usr"
	KindMovement     Kind = "mov"
	KindProgram      Kind = "prg"
	KindWorkout      Kind = "wo"
	KindPerformance  Kind = "prf"
	KindSet          Kind = "set"
	KindBodyweight   Kind = "bw"
	KindSkip         Kind = "skp"
	KindRotationSkip Kind = "rsk"
)

var kindNouns = map[Kind]string{
	KindUser:         "user",
	KindMovement:     "movement",
	KindProgram:      "program",
	KindWorkout:      "workout",
	KindPerformance:  "performance",
	KindSet:          "set",
	KindBodyweight:   "bodyweight entry",
	KindSkip:         "skip",
	KindRotationSkip: "rotation skip",
}

// idEncoding is lowercase Crockford base32. Its alphabet is in ASCII order,
// so ids sort the way their UUIDv7s do: by creation time.
var idEncoding = base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding)

const idBodyLen = 26 // 128 bits in 5-bit characters, unpadded

// NewID returns a new id of kind k: "<prefix>_" plus 26 characters of
// base32 of a UUIDv7.
func NewID(k Kind) string {
	u := uuid.NewV7()
	return string(k) + "_" + idEncoding.EncodeToString(u[:])
}

// CheckID reports whether s is a well-formed id of kind k. A malformed id,
// or one of another kind, is invalid_input; the caller sets the field.
func CheckID(k Kind, s string) *Error {
	prefix, body, ok := strings.Cut(s, "_")
	want := "a " + kindNouns[k] + " id (" + string(k) + "_…)"
	if !ok || Kind(prefix) != k {
		if _, known := kindNouns[Kind(prefix)]; ok && known {
			return Invalid("", "expected "+want+", got "+prefix+"_…")
		}
		return Invalid("", "expected "+want+", got "+quoteShort(s))
	}
	b, err := idEncoding.DecodeString(body)
	if len(body) != idBodyLen || err != nil || len(b) != 16 || idEncoding.EncodeToString(b) != body || b[6]>>4 != 7 {
		return Invalid("", "expected "+want+", got a malformed id "+quoteShort(s))
	}
	return nil
}

func quoteShort(s string) string {
	if r := []rune(s); len(r) > 40 {
		s = string(r[:40]) + "…"
	}
	return strconv.Quote(s)
}
