package hewntest

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The protocols a client can speak.
const (
	Modern = "2026-07-28" // multi-round trips: a tool call may answer input_required
	Legacy = "2025-11-25"
)

// Asked is one confirmation a host showed the user: the message and the
// form's schema.
type Asked struct {
	Message string
	Schema  map[string]any
}

// Answer is the user's answer to a host's confirmation: "accept" with the
// form's content, "decline" or "cancel".
type Answer func(Asked) (action string, content map[string]any)

// The answers a user gives.
var (
	Yes     Answer = func(Asked) (string, map[string]any) { return "accept", map[string]any{"confirm": true} }
	No      Answer = func(Asked) (string, map[string]any) { return "decline", nil }
	Dismiss Answer = func(Asked) (string, map[string]any) { return "cancel", nil }
	False   Answer = func(Asked) (string, map[string]any) { return "accept", map[string]any{"confirm": false} }
)

// Host is a host that shows the user what a server asks them to confirm (a
// form elicitation) and answers as the user does.
type Host struct {
	mu     sync.Mutex
	asked  []Asked
	answer Answer
}

// Asked is every confirmation the host has shown, in order.
func (h *Host) Asked() []Asked {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]Asked(nil), h.asked...)
}

// Answer makes the user answer every confirmation from now on with a.
func (h *Host) Answer(a Answer) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.answer = a
}

func (h *Host) elicit(_ context.Context, req *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
	var schema map[string]any
	if b, err := json.Marshal(req.Params.RequestedSchema); err == nil {
		_ = json.Unmarshal(b, &schema)
	}
	asked := Asked{Message: req.Params.Message, Schema: schema}
	h.mu.Lock()
	h.asked = append(h.asked, asked)
	answer := h.answer
	h.mu.Unlock()
	action, content := answer(asked)
	return &mcp.ElicitResult{Action: action, Content: content}, nil
}

// UserWithHost enables a user called name, as User does, whose client is a
// host speaking protocol that can show the user a confirmation (it takes
// form elicitation) and answers each as answer says. The SDK client retries
// a call that asked with the answer, as a host does.
func (s *Server) UserWithHost(tb testing.TB, name, protocol string, answer Answer) (*User, *Host) {
	tb.Helper()
	subject := "user_" + strings.ToLower(name)
	s.d.EnableUser(tb, subject, name)
	h := &Host{answer: answer}
	session := s.d.ConnectWith(tb, s.d.Issuer.Token(tb, subject), &mcp.ClientOptions{ElicitationHandler: h.elicit}, protocol)
	return &User{Name: name, Subject: subject, session: session}, h
}
