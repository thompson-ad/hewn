package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/training"
)

// kind classifies a tool; its annotations follow from it (design §7.2).
type kind int

const (
	kindRead kind = iota
	kindWrite
	kindWriteDestructive
)

func annotations(k kind) *mcp.ToolAnnotations {
	switch k {
	case kindRead:
		return &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)}
	case kindWrite:
		return &mcp.ToolAnnotations{DestructiveHint: new(false), OpenWorldHint: new(false)}
	case kindWriteDestructive:
		return &mcp.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: new(false)}
	}
	panic(fmt.Sprintf("mcpserver: unknown tool kind %d", k))
}

// tool is a tool's contract apart from its schemas, which come from the
// handler's In and Out types.
type tool struct {
	name        string
	title       string
	description string
	kind        kind
}

// call is what a handler receives besides its input: the resolved user, the
// one clock reading for this request, and the request id.
type call struct {
	userID    string
	now       time.Time // read once per request (design §5.7)
	requestID string
}

// enumSchemas declares every enum type's values (design §7.2). A pointer to
// one of these types is nullable, and nullEnums adds null to its values.
var enumSchemas = map[reflect.Type]*jsonschema.Schema{
	reflect.TypeFor[training.LoadUnit]():      enumOf(training.LoadUnits),
	reflect.TypeFor[training.MeasureUnit]():   enumOf(training.MeasureUnits),
	reflect.TypeFor[training.Laterality]():    enumOf(training.Lateralities),
	reflect.TypeFor[training.Equipment]():     enumOf(training.EquipmentValues),
	reflect.TypeFor[training.SessionStatus](): enumOf(training.SessionStatuses),
}

func enumOf[T ~string](values []T) *jsonschema.Schema {
	s := &jsonschema.Schema{Type: "string"}
	for _, v := range values {
		s.Enum = append(s.Enum, string(v))
	}
	return s
}

// schemaFor infers T's schema with the enum declarations, then makes every
// nullable enum list null among its values, as the SDK's validator needs.
func schemaFor[T any]() (*jsonschema.Schema, error) {
	s, err := jsonschema.For[T](&jsonschema.ForOptions{TypeSchemas: enumSchemas})
	if err != nil {
		return nil, err
	}
	nullEnums(s)
	return s, nil
}

func nullEnums(s *jsonschema.Schema) {
	if s == nil {
		return
	}
	if len(s.Enum) > 0 && slices.Contains(s.Types, "null") && !slices.Contains(s.Enum, any(nil)) {
		s.Enum = append(s.Enum, nil)
	}
	for _, p := range s.Properties {
		nullEnums(p)
	}
	nullEnums(s.Items)
	nullEnums(s.AdditionalProperties)
	for _, d := range s.Defs {
		nullEnums(d)
	}
	for _, sub := range slices.Concat(s.AnyOf, s.OneOf, s.AllOf, s.PrefixItems) {
		nullEnums(sub)
	}
}

// addTool registers a tool: it sets the annotations from the kind, the
// schemas from In and Out, resolves the caller to an enabled user before the
// handler runs, and renders errors as "<code>: <message> Next: <hint>".
func addTool[In, Out any](s *server, t tool, h func(ctx context.Context, c call, in In) (Out, error)) {
	in, err := schemaFor[In]()
	if err != nil {
		panic(fmt.Sprintf("mcpserver: %s input schema: %v", t.name, err))
	}
	out, err := schemaFor[Out]()
	if err != nil {
		panic(fmt.Sprintf("mcpserver: %s output schema: %v", t.name, err))
	}
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:         t.name,
		Title:        t.title,
		Description:  t.description,
		Annotations:  annotations(t.kind),
		InputSchema:  in,
		OutputSchema: out,
	}, func(ctx context.Context, req *mcp.CallToolRequest, input In) (*mcp.CallToolResult, Out, error) {
		var zero Out
		c, err := s.resolve(ctx, req)
		if err != nil {
			return nil, zero, s.render(ctx, t.name, err)
		}
		output, err := h(ctx, c, input)
		if err != nil {
			return nil, zero, s.render(ctx, t.name, err)
		}
		return nil, output, nil
	})
}

// resolve maps the token's subject to an enabled user (design §9). An
// unknown subject is forbidden, and logged at warn once per hour.
func (s *server) resolve(ctx context.Context, req *mcp.CallToolRequest) (call, error) {
	now := s.now()
	c := call{now: now, requestID: requestID(ctx)}
	if req.Extra == nil || req.Extra.TokenInfo == nil {
		return c, training.Forbidden("no verified identity reached this tool.")
	}
	subject := req.Extra.TokenInfo.UserID
	var (
		u  sqlite.User
		ok bool
	)
	err := s.db.Read(ctx, func(tx *sqlite.Tx) (err error) {
		u, ok, err = tx.UserBySubject(subject)
		return err
	})
	if err != nil {
		return c, err
	}
	if !ok {
		if s.unknown.due(subject, now) {
			s.log.WarnContext(ctx, "unknown subject "+subject, "subject", subject, "request_id", c.requestID)
		}
		return c, training.Forbidden("this account isn't enabled on this server (subject " + subject + ").").
			WithHint(`the owner runs  hewn user add --subject ` + subject + ` --name "<name>"`)
	}
	c.userID = u.ID
	requestLogFrom(ctx).set(func(rl *requestLog) { rl.userID = u.ID })
	return c, nil
}

// render turns a handler error into the tool error an agent reads. A
// *training.Error is shown as is; anything else is logged and becomes an
// internal error carrying the request id. Never a *jsonrpc.Error.
func (s *server) render(ctx context.Context, toolName string, err error) error {
	if e, ok := errors.AsType[*training.Error](err); ok {
		requestLogFrom(ctx).set(func(rl *requestLog) { rl.code = string(e.Code) })
		return e
	}
	id := requestID(ctx)
	requestLogFrom(ctx).set(func(rl *requestLog) { rl.code = string(training.CodeInternal) })
	s.log.ErrorContext(ctx, "tool failed", "tool", toolName, "request_id", id, "error", err.Error())
	return training.Internal(id)
}

// addPanicTool registers test_panic, whose handler panics (A42). Only when
// Config.PanicToolForTests is set.
func (s *server) addPanicTool() {
	type empty struct{}
	addTool(s, tool{
		name:        "test_panic",
		title:       "Test panic",
		description: "Panics. Registered only in tests, to prove the server recovers.",
		kind:        kindRead,
	}, func(context.Context, call, empty) (empty, error) {
		panic("test_panic was called")
	})
}
