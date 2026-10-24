package training

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"time"
	"unicode/utf8"
)

// A write sent with an idempotency key stores its result under the key, in
// the write's own transaction. The same key with the same arguments returns
// that result instead of writing again, so a write whose result was lost can
// be sent again safely (decision 0056).

// KeyLifetime is how long a key is kept: an older one is purged as writes
// happen, and the same key then writes again.
const KeyLifetime = 7 * 24 * time.Hour

// KindIdempotencyKey prefixes the keys preview_write hands out. A key the
// agent makes itself needs no prefix.
const KindIdempotencyKey Kind = "ik"

// NewIdempotencyKey is a fresh key: "ik_" and 26 characters, as an id is.
func NewIdempotencyKey() string {
	return NewID(KindIdempotencyKey)
}

var keyChars = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// CheckIdempotencyKey reports whether key is 1–100 letters, digits, _ or -.
func CheckIdempotencyKey(key string) *Error {
	const takes = "keys are 1–100 letters, digits, _ or -, not "
	const hint = "pass the idempotency_key preview_write returned, or leave it out"
	switch n := utf8.RuneCountInString(key); {
	case n > 100:
		return Invalid("idempotency_key", fmt.Sprintf(takes+"%d characters", n)).WithHint(hint)
	case !keyChars.MatchString(key):
		return Invalid("idempotency_key", takes+quoteShort(key)).WithHint(hint)
	}
	return nil
}

// ArgumentsSHA256 is the hex SHA-256 of a write's arguments with its
// idempotency_key left out, the same for the same arguments in any order.
func ArgumentsSHA256(args map[string]any) string {
	args = maps.Clone(args)
	delete(args, "idempotency_key")
	if args == nil {
		args = map[string]any{}
	}
	b, err := json.Marshal(args) // decoded JSON always encodes; map keys come out sorted
	if err != nil {
		panic(fmt.Sprintf("training: arguments do not encode: %v", err))
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// KeyedWrite is a write call sent with an idempotency key.
type KeyedWrite struct {
	Key        string
	Tool       string
	ArgsSHA256 string
}

// UsedKey is a key's first use: the call it came with, the result that
// call returned, and when.
type UsedKey struct {
	Tool       string
	ArgsSHA256 string
	Result     []byte // the first call's structured result, as JSON
	CreatedAt  string
}

// LiveAt reports whether u is still kept at now: a key past KeyLifetime is
// purged by the next write, which then runs as new.
func (u UsedKey) LiveAt(now time.Time) bool {
	return u.CreatedAt >= KeysExpireBefore(now) // both UTC RFC3339, which sort as strings
}

// Against says what w does, given its key's first use within KeyLifetime
// (nil when there is none): run as a new write, replay the stored result
// (the same tool and arguments), or nothing, refused as a conflict. Only a
// write that landed stores its key, so the same tool with other arguments
// is most likely that write sent again, changed: the hint says it landed,
// and how to get its result, before it offers a new key.
func (w KeyedWrite) Against(used *UsedKey) (replay bool, err *Error) {
	const hint = "preview again for a new key"
	switch {
	case used == nil:
		return false, nil
	case used.Tool != w.Tool:
		return false, Conflict("idempotency_key", "already used at "+used.CreatedAt+" for "+used.Tool).WithHint(hint)
	case used.ArgsSHA256 != w.ArgsSHA256:
		return false, Conflict("idempotency_key", "already used at "+used.CreatedAt+" for different arguments").
			WithHint("the write sent with this key at " + used.CreatedAt + " was stored: if this is that write sent again, " +
				"send it exactly as first sent (every argument, program_id included) or read it back with list_recent_workouts " +
				"or get_program; for a different write, " + hint)
	}
	return true, nil
}

// ReplayWarning is the warning a replayed result carries.
func ReplayWarning(used UsedKey, key string) string {
	return "this replays the result of the call made at " + used.CreatedAt + " with idempotency_key " + key + "; nothing new was changed"
}

// KeysExpireBefore is the creation time before which keys are purged at now.
func KeysExpireBefore(now time.Time) string {
	return Timestamp(now.Add(-KeyLifetime))
}
