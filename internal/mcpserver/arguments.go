package mcpserver

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/thompson-ad/hewn/internal/training"
)

// The SDK checks a call's arguments against the tool's input schema before
// the handler runs, and words a refusal as its validator does. Hewn checks
// them first, against the same schema, and words a refusal as it words its
// own errors: invalid_input, the field's path, what the field takes, and a
// hint (decision 0037).

// inputSchema is a tool's input schema, resolved for checking arguments.
type inputSchema struct {
	tool     string
	resolved *jsonschema.Resolved
}

// checkArguments answers a tools/call whose arguments the tool's input
// schema refuses with an invalid_input tool error, before the SDK sees it.
// A call to a tool Hewn does not have stays a protocol error, as the SDK
// would answer it, but names the tools there are (decision 0054).
func (s *server) checkArguments(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		call, ok := req.(*mcp.CallToolRequest)
		if !ok || call.Params == nil {
			return next(ctx, method, req)
		}
		in, ok := s.inputs[call.Params.Name]
		if !ok {
			return nil, unknownTool(call.Params.Name, slices.Collect(maps.Keys(s.inputs)))
		}
		var args any
		if len(call.Params.Arguments) > 0 {
			if err := json.Unmarshal(call.Params.Arguments, &args); err != nil {
				return next(ctx, method, req) // not JSON: the SDK refuses it
			}
		}
		var e *training.Error
		switch a := args.(type) {
		case nil:
			e = in.check(map[string]any{})
		case map[string]any:
			e = in.check(a)
		default:
			e = training.Invalid("arguments", "must be an object, not "+describe(a)).
				WithHint("send the arguments as an object of named fields")
		}
		if e == nil {
			return next(ctx, method, req)
		}
		if _, write := s.previews[call.Params.Name]; write {
			e = nothingChanged(e)
		}
		requestLogFrom(ctx).set(func(rl *requestLog) { rl.code = string(e.Code) })
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: e.Error()}}}, nil
	}
}

// unknownTool is the protocol error for a call to a tool Hewn doesn't have:
// invalid params, as the SDK says, and every tool there is, so an agent whose
// host shows it the error has something to call instead. It is the one
// *jsonrpc.Error Hewn returns (design §7.2).
func unknownTool(name string, tools []string) *jsonrpc.Error {
	return &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams,
		Message: "unknown tool " + quoteShort(name) + "; Hewn's tools are " + joinWith(slices.Sorted(slices.Values(tools)), "and")}
}

// check validates args against the schema. The validator decides; explain
// says why, and the validator's own words are the fallback should explain
// ever miss what it refused.
func (in inputSchema) check(args map[string]any) *training.Error {
	err := in.resolved.Validate(args)
	if err == nil {
		if e := zero(in.resolved.Schema(), args, at{owner: in.tool}); e != nil {
			return e
		}
		return control(in.tool, in.resolved.Schema(), args, at{owner: in.tool})
	}
	if e := explain(in.resolved.Schema(), args, at{owner: in.tool}); e != nil {
		return e
	}
	return training.Invalid("arguments", err.Error()).WithHint("check them against the tool's input schema")
}

// zero finds an explicit 0 in a field numbered from 1, which the handler
// would read as left out (the field is omitzero): a session reference's
// ordinal, week or day, wherever one appears, and a performance's slot. A
// 0 that means a default (history, a limit, get_program's week) is not
// one of these, and passes. The schema can't say this without a keyword
// explain doesn't know, so it runs after the validator has accepted the
// arguments (design §7.2).
func zero(s *jsonschema.Schema, v any, a at) *training.Error {
	switch v := v.(type) {
	case map[string]any:
		for _, name := range slices.Sorted(maps.Keys(v)) {
			p := s.Properties[name]
			if p == nil {
				continue
			}
			if n, ok := v[name].(float64); ok && n == 0 {
				if numbers, hint := fromOne(s, name); numbers != "" {
					return a.field(name, "").invalid(numbers+" start at 1, not 0", hint)
				}
			}
			if e := zero(p, v[name], a.field(name, p.Description)); e != nil {
				return e
			}
		}
	case []any:
		if s.Items != nil {
			for i, item := range v {
				if e := zero(s.Items, item, a.item(i, "")); e != nil {
					return e
				}
			}
		}
	}
	return nil
}

// control finds a C0 control character in a string argument that may not
// hold one (allowed), and refuses it. It follows the schema's properties,
// so preview_write's arguments object is left to the previewed tool's own
// check, and a call and its preview say the same (design §7.2).
func control(tool string, s *jsonschema.Schema, v any, a at) *training.Error {
	switch v := v.(type) {
	case string:
		for _, r := range v {
			if r < 0x20 && !allowed(tool, a.path, r) {
				return a.invalid(fmt.Sprintf("contains a control character (U+%04X)", r), "remove it")
			}
		}
	case map[string]any:
		for _, name := range slices.Sorted(maps.Keys(v)) {
			if p := s.Properties[name]; p != nil {
				if e := control(tool, p, v[name], a.field(name, "")); e != nil {
					return e
				}
			}
		}
	case []any:
		if s.Items != nil {
			for i, item := range v {
				if e := control(tool, s.Items, item, a.item(i, "")); e != nil {
					return e
				}
			}
		}
	}
	return nil
}

// allowed reports whether control character r may stand in the string at
// path of tool's arguments. Tab and newline may stand in any text, and a
// carriage return in markdown (a profile body). A program document is kept
// byte for byte (A08), so it refuses only NUL.
func allowed(tool, path string, r rune) bool {
	switch {
	case tool == "import_program" && path == "markdown":
		return r != 0
	case r == '\t' || r == '\n':
		return true
	case tool == "update_profile" && path == "body":
		return r == '\r'
	}
	return false
}

// fromOne says whether field name of an object with schema s is numbered
// from 1: what it numbers, and the hint; "" if it isn't.
func fromOne(s *jsonschema.Schema, name string) (numbers, hint string) {
	sessionRef := slices.Equal(slices.Sorted(maps.Keys(s.Properties)), []string{"day", "ordinal", "week"})
	switch {
	case sessionRef && name == "ordinal":
		return "ordinals", "give the session's ordinal as get_program lists it, or its week and day"
	case sessionRef && (name == "week" || name == "day"):
		return name + "s", "give the session's week and day as get_program lists them, or its ordinal"
	case name == "slot":
		return "slots", "give the slot's position as get_next_session lists it; an added performance has no slot"
	}
	return "", ""
}

// at is where explain is in the arguments.
type at struct {
	path  string // "performances[1].sets[0].side"; empty at the root
	owner string // what an unknown field here is not a field of: the tool at the root
	about string // the description of the value here
}

func (a at) field(name, about string) at {
	p := plainName(name)
	if a.path != "" {
		p = a.path + "." + p
	}
	return at{path: p, owner: p, about: about}
}

func (a at) item(i int, about string) at {
	p := a.path + "[" + strconv.Itoa(i) + "]"
	return at{path: p, owner: p, about: about}
}

func (a at) invalid(message, hint string) *training.Error {
	return training.Invalid(cmp.Or(a.path, "arguments"), message).WithHint(hint)
}

// explain finds the first value in v that s refuses and says why, or
// returns nil. It knows the keywords Hewn's inferred input schemas use
// (type, enum, properties, required, additionalProperties, items);
// TestInputSchemasUseOnlyKeywordsHewnExplains keeps the schemas to those.
func explain(s *jsonschema.Schema, v any, a at) *training.Error {
	if s == nil {
		return nil
	}
	if want := types(s); len(want) > 0 && !slices.ContainsFunc(want, func(t string) bool { return isType(v, t) }) {
		takes := typesPhrase(want)
		return a.invalid("must be "+takes+", not "+describe(v), give(takes, a.about))
	}
	if len(s.Enum) > 0 && !slices.ContainsFunc(s.Enum, func(e any) bool { return reflect.DeepEqual(e, v) }) {
		takes := enumPhrase(s.Enum)
		got := describe(v)
		if str, ok := v.(string); ok {
			got = quoteShort(str)
		}
		return a.invalid("must be "+takes+", not "+got, give(takes, a.about))
	}
	switch v := v.(type) {
	case map[string]any:
		return explainObject(s, v, a)
	case []any:
		if s.Items != nil {
			for i, item := range v {
				if e := explain(s.Items, item, a.item(i, cmp.Or(s.Items.Description, a.about))); e != nil {
					return e
				}
			}
		}
	}
	return nil
}

// explainObject checks unknown fields first, because a misspelt field is
// often the required one that is missing, then required fields, then each
// field's value, in name order.
func explainObject(s *jsonschema.Schema, v map[string]any, a at) *training.Error {
	names := slices.Sorted(maps.Keys(v))
	if isFalse(s.AdditionalProperties) {
		for _, name := range names {
			if _, ok := s.Properties[name]; !ok {
				return a.field(name, "").invalid("is not a field of "+a.owner, fieldsHint(s))
			}
		}
	}
	for _, name := range s.Required {
		if _, ok := v[name]; !ok {
			p := s.Properties[name]
			if p == nil {
				return a.field(name, "").invalid("is required", "give it")
			}
			return a.field(name, p.Description).invalid("is required", give(takesPhrase(p), p.Description))
		}
	}
	for _, name := range names {
		p, ok := s.Properties[name]
		if !ok {
			p = s.AdditionalProperties
		}
		if p == nil {
			continue
		}
		if e := explain(p, v[name], a.field(name, p.Description)); e != nil {
			return e
		}
	}
	return nil
}

// isFalse reports whether s is the schema false, which jsonschema-go
// represents as {"not": {}}.
func isFalse(s *jsonschema.Schema) bool {
	return s != nil && s.Not != nil && reflect.ValueOf(*s.Not).IsZero()
}

func types(s *jsonschema.Schema) []string {
	if s.Type != "" {
		return []string{s.Type}
	}
	return s.Types
}

// isType reports whether a decoded JSON value v has JSON Schema type t; a
// whole number is an integer, as the validator counts it.
func isType(v any, t string) bool {
	switch v := v.(type) {
	case nil:
		return t == "null"
	case bool:
		return t == "boolean"
	case float64:
		return t == "number" || t == "integer" && v == math.Trunc(v) && !math.IsInf(v, 0)
	case string:
		return t == "string"
	case []any:
		return t == "array"
	case map[string]any:
		return t == "object"
	}
	return false
}

var typeNames = map[string]string{
	"integer": "an integer",
	"number":  "a number",
	"string":  "a string",
	"boolean": "true or false",
	"object":  "an object",
	"array":   "an array",
	"null":    "null",
}

// typesPhrase says what a field of these types takes, null last: "an
// object or null".
func typesPhrase(ts []string) string {
	var words []string
	for _, t := range ts {
		if t != "null" {
			words = append(words, cmp.Or(typeNames[t], t))
		}
	}
	if slices.Contains(ts, "null") {
		words = append(words, "null")
	}
	return strings.Join(words, " or ")
}

// enumPhrase says which values a field takes: "replace or append", "one
// of left, right or none".
func enumPhrase(values []any) string {
	var words []string
	for _, v := range values {
		if s, ok := v.(string); ok {
			words = append(words, s)
		} else {
			words = append(words, describe(v))
		}
	}
	if len(words) > 2 {
		return "one of " + joinWith(words, "or")
	}
	return joinWith(words, "or")
}

// takesPhrase is what the field s takes: its values if it has an enum,
// else its types.
func takesPhrase(s *jsonschema.Schema) string {
	if len(s.Enum) > 0 {
		return enumPhrase(s.Enum)
	}
	return typesPhrase(types(s))
}

func give(takes, about string) string {
	if about == "" {
		return "give " + takes
	}
	return "give " + takes + ": " + about
}

func fieldsHint(s *jsonschema.Schema) string {
	names := slices.Sorted(maps.Keys(s.Properties))
	switch len(names) {
	case 0:
		return "it has no fields: send {}"
	case 1:
		return "its only field is " + names[0]
	}
	return "its fields are " + joinWith(names, "and")
}

// describe names a decoded JSON value without echoing a long one.
func describe(v any) string {
	switch v := v.(type) {
	case nil:
		return "null"
	case bool:
		return strconv.FormatBool(v)
	case float64:
		return strconv.FormatFloat(v, 'g', -1, 64)
	case string:
		return "the string " + quoteShort(v)
	case []any:
		return "an array"
	case map[string]any:
		return "an object"
	}
	return "a value of an unknown kind"
}

// quoteShort quotes s, cut to 40 characters.
func quoteShort(s string) string {
	if r := []rune(s); len(r) > 40 {
		s = string(r[:40]) + "…"
	}
	return strconv.Quote(s)
}

var plain = regexp.MustCompile(`^[A-Za-z0-9_]{1,40}$`)

// plainName is a field name as a path shows it: as is when it is a plain
// name, quoted and cut short otherwise.
func plainName(name string) string {
	if plain.MatchString(name) {
		return name
	}
	return quoteShort(name)
}

// joinWith joins words as a list: "a", "a or b", "a, b or c".
func joinWith(words []string, conj string) string {
	if len(words) <= 1 {
		return strings.Join(words, "")
	}
	return strings.Join(words[:len(words)-1], ", ") + " " + conj + " " + words[len(words)-1]
}
