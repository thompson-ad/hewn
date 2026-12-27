package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/training"
)

// kind classifies a tool; its annotations follow from it and, for a write,
// from whether it is idempotent (design §7.2).
type kind int

const (
	kindRead kind = iota
	kindWrite
	kindWriteDestructive
)

func annotations(t tool) *mcp.ToolAnnotations {
	switch t.kind {
	case kindRead:
		return &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)}
	case kindWrite:
		return &mcp.ToolAnnotations{DestructiveHint: new(false), IdempotentHint: t.idempotent, OpenWorldHint: new(false)}
	case kindWriteDestructive:
		return &mcp.ToolAnnotations{DestructiveHint: new(true), IdempotentHint: t.idempotent, OpenWorldHint: new(false)}
	}
	panic(fmt.Sprintf("mcpserver: unknown tool kind %d", t.kind))
}

// tool is a tool's contract apart from its schemas, which come from the
// handler's In and Out types.
type tool struct {
	name        string
	title       string
	description string
	kind        kind
	idempotent  bool // a write whose repeat with the same arguments changes nothing further

	// patchInput adjusts the inferred input schema, for a constraint the
	// types cannot carry (preview_write's list of write tools).
	patchInput func(*jsonschema.Schema)
}

// call is what a handler receives besides its input: the resolved user, the
// one clock reading for this request, the request id, and the arguments as
// sent.
type call struct {
	userID    string
	now       time.Time // read once per request (design §5.7)
	requestID string
	arguments json.RawMessage // what In was decoded from: a write's idempotency key and the hash of what it came with
	host      hostCall        // whether the host can confirm a write, and a retry's answer
}

// enumSchemas declares every enum type's values (design §7.2). A pointer to
// one of these types is nullable, and nullEnums adds null to its values.
var enumSchemas = map[reflect.Type]*jsonschema.Schema{
	reflect.TypeFor[training.LoadUnit]():          enumOf(training.LoadUnits),
	reflect.TypeFor[training.MeasureUnit]():       enumOf(training.MeasureUnits),
	reflect.TypeFor[training.DistanceUnit]():      enumOf(training.DistanceUnits),
	reflect.TypeFor[training.Laterality]():        enumOf(training.Lateralities),
	reflect.TypeFor[training.Equipment]():         enumOf(training.EquipmentValues),
	reflect.TypeFor[training.SessionStatus]():     enumOf(training.SessionStatuses),
	reflect.TypeFor[training.PerformanceStatus](): enumOf(training.PerformanceStatuses),
	reflect.TypeFor[training.Reason]():            enumOf(training.Reasons),
	reflect.TypeFor[training.Side]():              enumOf(training.Sides),
	reflect.TypeFor[training.ProfileMode]():       enumOf(training.ProfileModes),
	reflect.TypeFor[training.Scope]():             enumOf(training.Scopes),
	reflect.TypeFor[training.ReadStatus]():        enumOf(training.ReadStatuses),
	reflect.TypeFor[programStatus]():              enumOf([]programStatus{programOK, noActiveProgram}),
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
	// The inference shares sub-schemas (the enum declarations above among
	// them) between calls and servers; copy before changing any.
	s = s.CloneSchemas()
	nullEnums(s)
	return s, nil
}

func nullEnums(s *jsonschema.Schema) {
	if s == nil {
		return
	}
	if len(s.Enum) > 0 && slices.Contains(s.Types, "null") && !slices.Contains(s.Enum, any(nil)) {
		s.Enum = slices.Concat(s.Enum, []any{nil}) // a new array: the clone shares the old one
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
// schemas from In and Out, keeps the input schema for checkArguments,
// resolves the caller to an enabled user before the handler runs, and
// renders errors as "<code>: <message> Next: <hint>", a write's saying
// nothing was changed.
func addTool[In, Out any](s *server, t tool, h func(ctx context.Context, c call, in In) (Out, error)) {
	in, err := schemaFor[In]()
	if err != nil {
		panic(fmt.Sprintf("mcpserver: %s input schema: %v", t.name, err))
	}
	if t.patchInput != nil {
		t.patchInput(in)
	}
	resolved, err := in.Resolve(nil)
	if err != nil {
		panic(fmt.Sprintf("mcpserver: %s input schema: %v", t.name, err))
	}
	s.inputs[t.name] = inputSchema{tool: t.name, resolved: resolved}
	out, err := schemaFor[Out]()
	if err != nil {
		panic(fmt.Sprintf("mcpserver: %s output schema: %v", t.name, err))
	}
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:         t.name,
		Title:        t.title,
		Description:  t.description,
		Annotations:  annotations(t),
		InputSchema:  in,
		OutputSchema: out,
	}, func(ctx context.Context, req *mcp.CallToolRequest, input In) (*mcp.CallToolResult, Out, error) {
		var zero Out
		c, err := s.resolve(ctx, req)
		if err != nil {
			return nil, zero, s.render(ctx, t, err)
		}
		c.arguments, c.host = req.Params.Arguments, hostOf(req)
		output, err := h(ctx, c, input)
		if ask, ok := errors.AsType[*inputRequired](err); ok {
			return ask.result, zero, nil // the SDK marks it input_required and sends no output
		}
		if err != nil {
			return nil, zero, s.render(ctx, t, err)
		}
		return nil, output, nil
	})
}

// nothingWasChanged ends the message of every error a write returns.
const nothingWasChanged = "Nothing was changed."

// nothingChanged returns a copy of e whose message ends by saying so. Every
// error a write returns, from its commit or its preview, carries it: a
// commit is one transaction that an error rolls back, and a preview never
// writes (design §7.2). A panic's error does not, since it may come after
// the commit.
func nothingChanged(e *training.Error) *training.Error {
	c := *e
	c.Message = strings.TrimSuffix(c.Message, ".") + ". " + nothingWasChanged
	return &c
}

// errorMetaKey is where a tool error's _meta says what kind of error it is,
// for a host or a harness to act on without reading the text (decision 0055).
const errorMetaKey = "me.hewn/error"

// errorMeta is e's _meta: {code, field?, retryable, changed?}. changed is
// false exactly when the message says nothing was changed (decision 0045),
// and absent otherwise: on a read's error, and on a panic, which may come
// after a commit.
func errorMeta(e *training.Error) mcp.Meta {
	m := map[string]any{"code": string(e.Code), "retryable": e.Code.Retryable()}
	if e.Field != "" {
		m["field"] = e.Field
	}
	if strings.HasSuffix(e.Message, nothingWasChanged) {
		m["changed"] = false
	}
	return mcp.Meta{errorMetaKey: m}
}

// toolError is the result of a tool call that failed with e: the text an
// agent reads, the _meta a host reads, and e itself for the middleware.
func toolError(e *training.Error) *mcp.CallToolResult {
	r := &mcp.CallToolResult{Meta: errorMeta(e)}
	r.SetError(e)
	return r
}

// writeSentence ends every write tool's description (design §7.2).
const writeSentence = "Commits a write. preview_write takes the same name and arguments and returns the normalised record " +
	"and effects without writing, so the user can confirm first. The result echoes what was stored."

// preview is what previewing a write shows: the normalised record it would
// store, its effects and warnings.
type preview struct {
	Record   any
	Effects  []string
	Warnings []string
}

// writePlan is what a write tool's plan function decides: what a preview
// shows, and what the tool's save function needs to store it.
type writePlan[P any] struct {
	preview
	ToSave P
}

// previewer previews one write tool from raw arguments.
type previewer func(ctx context.Context, c call, args map[string]any) (preview, error)

// idempotencyKeyField is the input every write tool takes besides its own
// (decision 0056). addWriteTool adds it to the schema, so no write's In
// type carries it.
const idempotencyKeyField = "idempotency_key"

// idempotencyKeyDescription describes idempotency_key in every write's schema.
const idempotencyKeyDescription = "a key for this write, 1–100 letters, digits, _ or -, such as the idempotency_key preview_write " +
	"returns; the same key with the same arguments within 7 days returns the first call's result instead of writing again. " +
	"Empty or omitted: no key"

// keyOf is the idempotency key in a write's arguments: "" when there is none,
// and an error when it isn't one.
func keyOf(args map[string]any) (string, *training.Error) {
	key, _ := args[idempotencyKeyField].(string) // the schema has made it a string
	if key == "" {
		return "", nil
	}
	return key, training.CheckIdempotencyKey(key)
}

// writeOutput is a write's output: a Committed, or a struct that embeds one.
type writeOutput interface {
	Report(effects, warnings []string)
	Warn(string)
}

// addWriteTool registers a write tool (design §6): the commit as a tool
// whose description ends with the WRITE sentence and whose input takes an
// idempotency_key, and the preview, which preview_write dispatches to with
// the same arguments. A host that can confirm the write is asked first, when
// Config.ConfirmWithHost is on (confirmWithHost, decision 0057).
//
// plan loads what the tool's rule needs and runs the rule; it never writes.
// save stores a plan and returns the record, read back where the tool does
// so, with any fields the tool has beside it. A preview is plan in a read
// transaction. A commit is plan again and then save, inside the write's one
// transaction, since the data may have changed since the preview (decision
// 0004); that is also the transaction the key is read and stored in
// (decision 0056). The commit's mode, effects and warnings are set here,
// from the plan it ran, over anything save put there.
func addWriteTool[In, P, Out any](s *server, t tool, plan func(tx *sqlite.Tx, c call, in In) (writePlan[P], error),
	save func(tx *sqlite.Tx, c call, in In, p P) (Out, error)) {
	if t.kind != kindWrite && t.kind != kindWriteDestructive {
		panic(fmt.Sprintf("mcpserver: write tool %s has a read kind", t.name))
	}
	if _, ok := any(new(Out)).(writeOutput); !ok {
		panic(fmt.Sprintf("mcpserver: write tool %s's output has no Committed to report on", t.name))
	}
	t.description += " " + writeSentence
	patch := t.patchInput
	t.patchInput = func(in *jsonschema.Schema) {
		if patch != nil {
			patch(in)
		}
		in.Properties[idempotencyKeyField] = &jsonschema.Schema{Type: "string", Description: idempotencyKeyDescription}
		in.PropertyOrder = append(in.PropertyOrder, idempotencyKeyField)
	}
	commit := func(tx *sqlite.Tx, c call, in In) (Out, error) {
		var zero Out
		p, err := plan(tx, c, in)
		if err != nil {
			return zero, err
		}
		out, err := save(tx, c, in, p.ToSave)
		if err != nil {
			return zero, err
		}
		any(&out).(writeOutput).Report(p.Effects, p.Warnings)
		return out, nil
	}
	addTool(s, t, func(ctx context.Context, c call, in In) (Out, error) {
		var zero Out
		var args map[string]any
		if len(c.arguments) > 0 {
			if err := json.Unmarshal(c.arguments, &args); err != nil {
				return zero, err // checkArguments has made it an object
			}
		}
		if err := s.confirmWithHost(ctx, t.name, c, args); err != nil {
			return zero, err
		}
		return keyedWrite(ctx, s, t.name, c, args, in, commit)
	})

	input := s.inputs[t.name]
	s.previews[t.name] = func(ctx context.Context, c call, args map[string]any) (preview, error) {
		if args == nil {
			args = map[string]any{}
		}
		// Check against the tool's own schema, as checkArguments does before a commit.
		if e := input.check(args); e != nil {
			return preview{}, e
		}
		if _, e := keyOf(args); e != nil {
			return preview{}, e
		}
		b, err := json.Marshal(args)
		if err != nil {
			return preview{}, training.Invalid("arguments", err.Error()).WithHint("check them against the tool's input schema")
		}
		var in In
		if err := json.Unmarshal(b, &in); err != nil {
			return preview{}, training.Invalid("arguments", err.Error()).WithHint("check them against the tool's input schema")
		}
		var p writePlan[P]
		err = s.db.Read(ctx, func(tx *sqlite.Tx) (err error) {
			p, err = plan(tx, c, in)
			return err
		})
		if err != nil {
			return preview{}, err
		}
		return p.preview, nil
	}
}

// keyedWrite runs a write's commit, given the arguments as sent, in one
// transaction (design §6), which first purges the user's keys past
// training.KeyLifetime. A write sent with a key it has used before for the
// same call replays that call's result, with a warning saying so, and
// writes nothing; with a key used for another call it is a conflict. A new
// key is stored with the result in the same transaction, so a write that
// fails spends no key (decision 0056).
func keyedWrite[In, Out any](ctx context.Context, s *server, tool string, c call, args map[string]any, in In,
	commit func(tx *sqlite.Tx, c call, in In) (Out, error)) (Out, error) {
	var out Out
	key, kerr := keyOf(args)
	if kerr != nil {
		return out, kerr
	}
	w := training.KeyedWrite{Key: key, Tool: tool, ArgsSHA256: training.ArgumentsSHA256(args)}
	err := s.write(ctx, func(tx *sqlite.Tx) error {
		if err := tx.PurgeIdempotencyKeys(c.userID, training.KeysExpireBefore(c.now)); err != nil {
			return err
		}
		if key != "" {
			used, ok, err := tx.IdempotencyKey(c.userID, key)
			if err != nil {
				return err
			}
			var first *training.UsedKey
			if ok {
				first = &used
			}
			replay, kerr := w.Against(first)
			if kerr != nil {
				return kerr
			}
			if replay {
				if err := json.Unmarshal(used.Result, &out); err != nil {
					return fmt.Errorf("replay %s's result: %w", tool, err)
				}
				any(&out).(writeOutput).Warn(training.ReplayWarning(used, key))
				return nil
			}
		}
		var err error
		if out, err = commit(tx, c, in); err != nil || key == "" {
			return err
		}
		result, err := json.Marshal(out)
		if err != nil {
			return err
		}
		return tx.SaveIdempotencyKey(c.userID, key, training.UsedKey{Tool: tool, ArgsSHA256: w.ArgsSHA256, Result: result,
			CreatedAt: training.Timestamp(c.now)})
	})
	return out, err
}

// previewWriteIn names a write tool and the arguments it would receive.
type previewWriteIn struct {
	Tool      string         `json:"tool" jsonschema:"the write tool to preview"`
	Arguments map[string]any `json:"arguments" jsonschema:"the arguments the write tool would receive; a commit may add the idempotency_key the preview returns and, for a recap against a session, program_id"`
}

// previewWriteOut is a preview: what the write would store, without storing it.
type previewWriteOut struct {
	Mode           string         `json:"mode" jsonschema:"always preview: nothing was written"`
	Tool           string         `json:"tool" jsonschema:"the write tool previewed"`
	Record         map[string]any `json:"record" jsonschema:"the normalised record the write would store, in the shape the write tool's result echoes"`
	Effects        []string       `json:"effects" jsonschema:"what the write would do, in words"`
	Warnings       []string       `json:"warnings" jsonschema:"things worth telling the user before they confirm"`
	IdempotencyKey string         `json:"idempotency_key" jsonschema:"a fresh key, new with each preview, that the write tool takes as idempotency_key; nothing is stored with it until a write is sent with it"`
}

// addPreviewTool registers preview_write. It is registered after every write
// tool, so its input lists exactly the write tools there are.
func (s *server) addPreviewTool() {
	names := slices.Sorted(maps.Keys(s.previews))
	addTool(s, tool{
		name:  "preview_write",
		title: "Preview a write",
		description: "Shows what a write tool would store, without writing: it checks the arguments as that tool would, " +
			"normalises them against the user's current data, and returns the record with its effects and warnings. " +
			"Takes the write tool's name and the arguments it would receive; a commit may add the idempotency_key " +
			"the preview returns and, for a recap against a session, program_id. Not a write: nothing is stored.",
		kind: kindRead,
		patchInput: func(in *jsonschema.Schema) {
			for _, n := range names {
				in.Properties["tool"].Enum = append(in.Properties["tool"].Enum, n)
			}
		},
	}, func(ctx context.Context, c call, in previewWriteIn) (previewWriteOut, error) {
		run, ok := s.previews[in.Tool]
		if !ok {
			return previewWriteOut{}, training.Invalid("tool", fmt.Sprintf("%q is not a write tool", in.Tool)).
				WithHint("give one of " + joinWith(names, "or"))
		}
		p, err := run(ctx, c, in.Arguments)
		if err != nil {
			if e, ok := errors.AsType[*training.Error](err); ok {
				return previewWriteOut{}, nothingChanged(e) // as the write itself would say
			}
			return previewWriteOut{}, err
		}
		b, err := json.Marshal(p.Record)
		if err != nil {
			return previewWriteOut{}, err
		}
		var record map[string]any
		if err := json.Unmarshal(b, &record); err != nil {
			return previewWriteOut{}, err
		}
		return previewWriteOut{Mode: "preview", Tool: in.Tool, Record: record,
			Effects: nonNil(p.Effects), Warnings: nonNil(p.Warnings), IdempotencyKey: training.NewIdempotencyKey()}, nil
	})
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// resolve maps the token's subject to an enabled user (design §9). An
// unknown subject is forbidden, and logged at warn once per hour.
func (s *server) resolve(ctx context.Context, req *mcp.CallToolRequest) (call, error) {
	now := s.now()
	c := call{now: now, requestID: requestID(ctx)}
	if req.Extra == nil || req.Extra.TokenInfo == nil {
		return c, training.Forbidden("no verified identity reached this tool.").
			WithHint("reconnect Hewn in the host, so its calls carry the user's sign-in")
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
			WithHint("the user sends this id to the person who invited them; once it is enabled, the same request works, with nothing to reconnect")
	}
	c.userID = u.ID
	requestLogFrom(ctx).set(func(rl *requestLog) { rl.userID = u.ID })
	return c, nil
}

// codeCancelled codes a call its client cancelled, in the request log. It
// is not one of the codes an agent reads (design §7.2): the client that
// cancelled reads no answer.
const codeCancelled training.Code = "cancelled"

// render turns a handler error into the tool error an agent reads. A
// *training.Error is shown as is. The request's own cancellation is the
// client's doing: it is logged at info and coded cancelled. Anything else is
// logged as an error and becomes an internal error carrying the request id.
// A write's error says nothing was changed. Never a *jsonrpc.Error.
func (s *server) render(ctx context.Context, t tool, err error) error {
	e, ok := errors.AsType[*training.Error](err)
	switch {
	case ok:
		requestLogFrom(ctx).set(func(rl *requestLog) { rl.code = string(e.Code) })
	case errors.Is(err, context.Canceled) && ctx.Err() != nil:
		// The client gave up on the call (a 2026-07-28 client's request ends
		// with its HTTP request): nothing failed here (decision 0051).
		id := requestID(ctx)
		requestLogFrom(ctx).set(func(rl *requestLog) { rl.code = string(codeCancelled) })
		s.log.InfoContext(ctx, "request cancelled by the client", "tool", t.name, "request_id", id)
		e = &training.Error{Code: codeCancelled, Message: "the client cancelled the call (request " + id + ")"}
	default:
		id := requestID(ctx)
		requestLogFrom(ctx).set(func(rl *requestLog) { rl.code = string(training.CodeInternal) })
		s.log.ErrorContext(ctx, "tool failed", "tool", t.name, "request_id", id, "error", err.Error())
		e = training.Internal(id)
	}
	if t.kind != kindRead {
		return nothingChanged(e)
	}
	return e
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
