package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/training"
)

// A host that can show the user a form may confirm a write itself, behind
// Config.ConfirmWithHost (decision 0057). Multi-round trips are a 2026-07-28
// feature: an older client would be sent a server-to-client request, which a
// stateless server can't make, so only a 2026-07-28 client that takes form
// elicitation is ever asked. Every other call writes as it always has.

// confirmRequestID names the one input request a confirmation makes.
const confirmRequestID = "confirm"

// confirmSchema is the confirmation's form: one boolean.
var confirmSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"confirm": map[string]any{"type": "boolean", "title": "Make this write",
			"description": "true makes the write; false leaves everything as it is"},
	},
	"required": []string{"confirm"},
}

// hostCall is what a tools/call says about its host: whether it can confirm
// a write, and, on a retry, the user's answers and the state to check them by.
type hostCall struct {
	confirms  bool // a 2026-07-28 client that takes form elicitation
	responses mcp.InputResponseMap
	state     string
}

func hostOf(req *mcp.CallToolRequest) hostCall {
	h := hostCall{responses: req.Params.InputResponses, state: req.Params.RequestState}
	if req.ProtocolVersion() < "2026-07-28" { // dates in ISO form sort as strings
		return h
	}
	caps := req.ClientCapabilities()
	// An elicitation capability with neither mode named means form (2025-11-25).
	h.confirms = caps != nil && caps.Elicitation != nil && (caps.Elicitation.Form != nil || caps.Elicitation.URL == nil)
	return h
}

// inputRequired is what a write returns instead of committing when it asks
// the host first: not a failure, but the result to send in its place.
type inputRequired struct{ result *mcp.CallToolResult }

func (*inputRequired) Error() string { return "the write asks the host to confirm it" }

// confirmWithHost says whether a write may commit now. It may when the
// setting is off or the host can't confirm, when its idempotency key has
// stored this call's result, which keyedWrite then replays without asking
// (a key used for another call is its conflict, unasked), and when the user
// said yes to a confirmation Hewn signed for this user, tool, arguments and
// key within training.ConfirmLifetime. A no, a dismissal or an unticked box
// is declined. Otherwise the write is previewed and, unless the preview
// refuses it as the commit would, answered with one form elicitation listing
// its effects and warnings, and a signed state; an expired state, or one
// Hewn didn't sign for this call, asks again.
func (s *server) confirmWithHost(ctx context.Context, tool string, c call, args map[string]any) error {
	if !s.cfg.ConfirmWithHost || !c.host.confirms {
		return nil
	}
	key, kerr := keyOf(args)
	if kerr != nil {
		return kerr
	}
	w := training.KeyedWrite{Key: key, Tool: tool, ArgsSHA256: training.ArgumentsSHA256(args)}
	if key != "" {
		// A replay comes before the write's rules (decision 0056), and so before the host.
		replay, err := s.replays(ctx, c, w)
		if err != nil || replay {
			return err
		}
	}
	want := training.Confirming{UserID: c.userID, Tool: tool, ArgsSHA256: w.ArgsSHA256, Key: key}
	if r, answered := c.host.responses[confirmRequestID]; answered {
		e, _ := r.(*mcp.ElicitResult)
		if e == nil || e.Action != "accept" || e.Content["confirm"] != true {
			return training.Declined()
		}
		if training.ConfirmedBy(s.confirmKey, c.host.state, want, c.now) {
			return nil
		}
	}
	p, err := s.previews[tool](ctx, c, args)
	if err != nil {
		return err
	}
	return &inputRequired{&mcp.CallToolResult{
		InputRequests: mcp.InputRequestMap{confirmRequestID: &mcp.ElicitParams{
			Mode:            "form",
			Message:         training.ConfirmMessage(tool, p.Effects, p.Warnings),
			RequestedSchema: confirmSchema,
		}},
		RequestState: training.ConfirmState(s.confirmKey, want, c.now),
	}}
}

// replays reports whether w, sent with a key, would replay a stored result:
// its key's first use, still kept at c.now, was the same call. A key first
// used for another call is that call's conflict. It only reads: keyedWrite
// purges and decides again inside the write.
func (s *server) replays(ctx context.Context, c call, w training.KeyedWrite) (bool, error) {
	var first *training.UsedKey
	err := s.db.Read(ctx, func(tx *sqlite.Tx) error {
		used, ok, err := tx.IdempotencyKey(c.userID, w.Key)
		if ok && used.LiveAt(c.now) {
			first = &used
		}
		return err
	})
	if err != nil {
		return false, err
	}
	replay, kerr := w.Against(first)
	if kerr != nil {
		return false, kerr
	}
	return replay, nil
}
