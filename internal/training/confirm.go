package training

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
)

// A host that can show the user a form may confirm a write instead of the
// agent (decision 0057). The write answers its first call with the form and
// a state; the host sends the call again with the user's answer and the
// state, and only a yes with a state Hewn signed for this call commits.

// ConfirmLifetime is how long a host's confirmation stays good: a state past
// it asks the user again.
const ConfirmLifetime = 10 * time.Minute

// Confirming is what a confirmation is for: the user, the write tool, the
// hash of its arguments (ArgumentsSHA256, which leaves the key out) and its
// idempotency key ("" when it has none). The key is signed too, so a yes
// sent again under another key asks again: one yes, at most one write
// (decision 0058).
type Confirming struct {
	UserID     string
	Tool       string
	ArgsSHA256 string
	Key        string
}

// ConfirmState is the state a host sends back with its user's answer to a
// confirmation of c asked at now: "v1.<expiry, Unix seconds>.<HMAC-SHA256
// with key over c and the expiry, base64url>". It names the call; it grants
// nothing on its own.
func ConfirmState(key []byte, c Confirming, now time.Time) string {
	expiry := strconv.FormatInt(now.Add(ConfirmLifetime).Unix(), 10)
	return "v1." + expiry + "." + base64.RawURLEncoding.EncodeToString(confirmMAC(key, c, expiry))
}

// ConfirmedBy reports whether state is one ConfirmState signed with key for
// c, and not past its expiry at now.
func ConfirmedBy(key []byte, state string, c Confirming, now time.Time) bool {
	version, rest, _ := strings.Cut(state, ".")
	expiry, sig, ok := strings.Cut(rest, ".")
	if version != "v1" || !ok {
		return false
	}
	mac, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(mac, confirmMAC(key, c, expiry)) {
		return false
	}
	at, err := strconv.ParseInt(expiry, 10, 64)
	return err == nil && !now.After(time.Unix(at, 0))
}

func confirmMAC(key []byte, c Confirming, expiry string) []byte {
	m := hmac.New(sha256.New, key)
	for _, part := range []string{"v1", c.UserID, c.Tool, c.ArgsSHA256, c.Key, expiry} {
		m.Write([]byte(part))
		m.Write([]byte{0})
	}
	return m.Sum(nil)
}

// ConfirmMessage is what the host shows the user: the write tool, each of
// its effects, and each warning, as its preview gives them.
func ConfirmMessage(tool string, effects, warnings []string) string {
	var b strings.Builder
	b.WriteString("Confirm this write to Hewn (" + tool + "):")
	for _, e := range effects {
		b.WriteString("\n- " + e)
	}
	if len(warnings) > 0 {
		b.WriteString("\n\nWorth checking first:")
		for _, w := range warnings {
			b.WriteString("\n- " + w)
		}
	}
	return b.String()
}
