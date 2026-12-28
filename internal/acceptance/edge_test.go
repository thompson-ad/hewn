// Package acceptance holds Hewn's black-box scenarios, one file per feature
// area, named TestA<NN>_<Behaviour> after design §11.2. They speak only
// hewntest and decode into their own structs.
package acceptance

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/hewntest"
)

// The skeleton walking: an enabled user lists the tools and reads their profile.
func TestSkeleton_EnabledUserReadsTheDefaultProfile(t *testing.T) {
	t.Parallel()
	// Given a server and a user enabled with `hewn user add`
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")

	// When they list the tools
	var names []string
	for _, raw := range aaron.Tools(t) {
		var tool struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(raw, &tool); err != nil {
			t.Fatal(err)
		}
		names = append(names, tool.Name)
	}
	// Then get_profile is among them
	if !strings.Contains(strings.Join(names, " "), "get_profile") {
		t.Fatalf("tools/list = %v, want get_profile", names)
	}

	// When they read their profile
	var profile struct {
		Units     string `json:"units"`
		Timezone  string `json:"timezone"`
		Body      string `json:"body"`
		UpdatedAt string `json:"updated_at"`
	}
	aaron.Decode(t, "get_profile", nil, &profile)

	// Then it is the default profile
	if profile.Units != "kg" || profile.Timezone != "UTC" || profile.Body != "" || profile.UpdatedAt == "" {
		t.Errorf("profile = %+v, want kg, UTC, empty body and a timestamp", profile)
	}
}

func TestA38_NoTokenIs401WithResourceMetadata(t *testing.T) {
	t.Parallel()
	// Given a server
	srv := hewntest.Start(t)

	// When a client posts to /mcp without a token
	resp := srv.PostMCP(t, "")

	// Then it gets 401 pointing at the resource metadata
	if resp.Status != 401 {
		t.Fatalf("status = %d, want 401", resp.Status)
	}
	want := `Bearer resource_metadata="` + srv.URL() + `/.well-known/oauth-protected-resource/mcp"`
	if got := resp.Header.Get("WWW-Authenticate"); got != want {
		t.Errorf("WWW-Authenticate = %q, want %q", got, want)
	}
}

func TestA38_BadTokensAre401NeverA500(t *testing.T) {
	t.Parallel()
	// Given a server with an enabled user
	srv := hewntest.Start(t)
	srv.User(t, "Aaron")

	tokens := map[string]string{
		"wrong aud":   srv.Token(t, "user_aaron", hewntest.WrongAudience()),
		"wrong iss":   srv.Token(t, "user_aaron", hewntest.WrongIssuer()),
		"expired":     srv.Token(t, "user_aaron", hewntest.Expired()),
		"alg HS256":   srv.Token(t, "user_aaron", hewntest.HS256()),
		"missing exp": srv.Token(t, "user_aaron", hewntest.NoExpiry()),
		"unknown kid": srv.Token(t, "user_aaron", hewntest.UnknownKID()),
		"not a jwt":   "definitely-not-a-jwt",
	}
	for name, token := range tokens {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// When the user's client presents the bad token
			resp := srv.PostMCP(t, token)
			// Then it is refused with 401, with the metadata pointer
			if resp.Status != 401 {
				t.Errorf("status = %d, want 401 (body %q)", resp.Status, resp.Body)
			}
			if !strings.Contains(resp.Header.Get("WWW-Authenticate"), "resource_metadata=") {
				t.Errorf("WWW-Authenticate = %q, want resource_metadata", resp.Header.Get("WWW-Authenticate"))
			}
		})
	}

	// And a good token for the same user works over the same path
	if resp := srv.PostMCP(t, srv.Token(t, "user_aaron")); resp.Status != 200 {
		t.Errorf("a good token: status %d, body %q", resp.Status, resp.Body)
	}
}

func TestA38_UnknownSubjectIsForbiddenAndLogged(t *testing.T) {
	t.Parallel()
	// Given a server, and someone signed in through AuthKit who was never enabled
	srv := hewntest.Start(t)
	stranger := srv.Stranger(t, "user_01STRANGER")

	// When they call a tool
	res := stranger.Call(t, "get_profile", nil)

	// Then the tool refuses, naming the subject and what the person in the chat can do about it,
	// as the landing page says: send the id to whoever invited them, then ask again
	want := `forbidden: this account isn't enabled on this server (subject user_01STRANGER). ` +
		`Next: the user sends this id to the person who invited them; once it is enabled, ` +
		`the same request works, with nothing to reconnect`
	if !res.IsError || res.Text != want {
		t.Errorf("result = %+v\nwant error %q", res, want)
	}
	// And a warn line carries the subject, so the owner can enable it from the journal
	line := logLine(t, srv.Logs(), "unknown subject user_01STRANGER")
	if line["level"] != "WARN" || line["subject"] != "user_01STRANGER" {
		t.Errorf("log line = %v, want WARN with the subject", line)
	}
}

func TestA39_MetadataNamesTheResourceAndOneAuthorizationServer(t *testing.T) {
	t.Parallel()
	// Given a server
	srv := hewntest.Start(t)

	for _, path := range []string{"/.well-known/oauth-protected-resource/mcp", "/.well-known/oauth-protected-resource"} {
		// When a client fetches the protected-resource metadata
		resp := srv.Get(t, path)

		// Then it names exactly the MCP URL and a single authorization server
		if resp.Status != 200 {
			t.Fatalf("%s: status %d", path, resp.Status)
		}
		var meta struct {
			Resource             string   `json:"resource"`
			AuthorizationServers []string `json:"authorization_servers"`
			BearerMethods        []string `json:"bearer_methods_supported"`
			ResourceName         string   `json:"resource_name"`
		}
		if err := json.Unmarshal([]byte(resp.Body), &meta); err != nil {
			t.Fatalf("%s: %v\n%s", path, err, resp.Body)
		}
		if meta.Resource != srv.URL()+"/mcp" {
			t.Errorf("%s: resource = %q, want %q", path, meta.Resource, srv.URL()+"/mcp")
		}
		if len(meta.AuthorizationServers) != 1 || meta.AuthorizationServers[0] == "" {
			t.Errorf("%s: authorization_servers = %v, want exactly one", path, meta.AuthorizationServers)
		}
		if diff := cmp.Diff([]string{"header"}, meta.BearerMethods); diff != "" || meta.ResourceName != "Hewn" {
			t.Errorf("%s: bearer methods %v, name %q", path, meta.BearerMethods, meta.ResourceName)
		}
	}
}

func TestA40_TheManualIsTheServerInstructions(t *testing.T) {
	t.Parallel()
	// Given a server and a connected client
	aaron := hewntest.Start(t).User(t, "Aaron")

	// When the client reads the instructions it received at connection
	got := aaron.Instructions()

	// Then they are the manual, word for word
	want, err := os.ReadFile("../mcpserver/manual.md")
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(string(want), got); diff != "" {
		t.Errorf("instructions differ from manual.md (-want +got):\n%s", diff)
	}
	if !strings.HasPrefix(got, "# Hewn — manual for agents (v3)") {
		t.Errorf("instructions start %q", got[:min(len(got), 40)])
	}
}

func TestA53_TheManualsHeadStandsAlone(t *testing.T) {
	t.Parallel()
	// Given a connected client, whose host may keep only the first 2,048 characters of the instructions
	aaron := hewntest.Start(t).User(t, "Aaron")
	got := aaron.Instructions()
	if len(got) <= 2048 {
		t.Fatalf("the manual is %d bytes; this row is about a longer one", len(got))
	}
	head := strings.Join(strings.Fields(got[:2048]), " ") // bytes: never more text than 2,048 characters; lines joined

	// Then the head says where the full manual is, both places, and holds the whole confirm-before-every-write rule
	// And the rule that one yes covers several previews only when they were shown together (decision 0065)
	// And the whole rule for a write whose result was lost: one sent with a key is sent again exactly, one sent without is
	// checked first, and one whose error says nothing was changed did not land
	for _, want := range []string{
		"The full manual is the resource hewn://manual",
		"get_next_session result holds it as manual.text",
		"Confirm before every write: call preview_write",
		"Zero silent writes.",
		"preview them all and show them together, so that one yes covers them",
		"A yes covers only the previews already shown.",
		"send again exactly the call you sent: its key and every argument, program_id included",
		"A write sent without a key may have landed: check (list_recent_workouts, get_program, list_movements) before sending it again.",
		"A write whose error says nothing was changed did not land.",
	} {
		if !strings.Contains(head, want) {
			t.Errorf("the first 2,048 bytes lack %q", want)
		}
	}

	// And the manual is v3, in its title and in the session read's version (A72)
	var read sessionRead
	aaron.Decode(t, "get_next_session", nil, &read)
	if !strings.HasPrefix(got, "# Hewn — manual for agents (v3)") || read.Manual == nil || !strings.HasPrefix(read.Manual.Version, "v3.") || read.Manual.Text != got {
		t.Errorf("title %q, session read manual %+v", got[:min(len(got), 40)], read.Manual)
	}
}

func TestA72_TheManualIsAResourceAndTheSessionReadCanLeaveItOut(t *testing.T) {
	t.Parallel()
	// Given a connected client, and the manual's version: its title's, and the start of its text's SHA-256
	aaron := hewntest.Start(t).User(t, "Aaron")
	manual := manualFile(t)
	sum := sha256.Sum256([]byte(manual))
	version := "v3." + hex.EncodeToString(sum[:])[:8]

	// When it looks at what the server offers
	var caps struct {
		Resources *struct{} `json:"resources"`
	}
	decode(t, hewntest.Result{Structured: aaron.Capabilities(t)}, &caps)
	type resource struct {
		URI         string `json:"uri"`
		Name        string `json:"name"`
		Title       string `json:"title"`
		Description string `json:"description"`
		MIMEType    string `json:"mimeType"`
		Size        int    `json:"size"`
	}
	var listed []resource
	for _, raw := range aaron.Resources(t) {
		var r resource
		decode(t, hewntest.Result{Structured: raw}, &r)
		listed = append(listed, r)
	}
	// Then it has resources, and the manual is one of them, as markdown, naming its version
	if caps.Resources == nil {
		t.Errorf("capabilities %s don't include resources", aaron.Capabilities(t))
	}
	if len(listed) != 1 || listed[0].URI != "hewn://manual" || listed[0].MIMEType != "text/markdown" || listed[0].Size != len(manual) ||
		listed[0].Title == "" || !strings.Contains(listed[0].Description, version) {
		t.Errorf("resources = %+v, want hewn://manual as text/markdown, %d bytes, naming %s", listed, len(manual), version)
	}

	// When it reads the manual
	var read struct {
		Contents []struct {
			URI      string `json:"uri"`
			MIMEType string `json:"mimeType"`
			Text     string `json:"text"`
		} `json:"contents"`
		TTLMs      int    `json:"ttlMs"`
		CacheScope string `json:"cacheScope"`
	}
	decode(t, hewntest.Result{Structured: aaron.ReadResource(t, "hewn://manual")}, &read)
	// Then it is the manual word for word, which anyone may cache for an hour
	if len(read.Contents) != 1 || read.Contents[0].Text != manual || read.Contents[0].MIMEType != "text/markdown" || read.Contents[0].URI != "hewn://manual" {
		t.Errorf("contents = %.200v", read.Contents)
	}
	if read.TTLMs != 3_600_000 || read.CacheScope != "public" {
		t.Errorf("cache hint = ttlMs %d, cacheScope %q, want an hour, public", read.TTLMs, read.CacheScope)
	}

	// When it reads a session without saying which manual it has
	var first sessionRead
	aaron.Decode(t, "get_next_session", nil, &first)
	// Then the manual comes in full, with its version
	if first.Manual == nil || first.Manual.Version != version || first.Manual.Text != manual {
		t.Errorf("manual = %.200v, want %s in full", first.Manual, version)
	}

	// When it names that version as the one it knows
	var again struct {
		Manual map[string]any `json:"manual"`
	}
	aaron.Decode(t, "get_next_session", map[string]any{"known_manual_version": version}, &again)
	// Then the text is left out, the field still there, and the version still given
	if diff := cmp.Diff(map[string]any{"version": version, "text": ""}, again.Manual); diff != "" {
		t.Errorf("manual with its version known (-want +got):\n%s", diff)
	}

	// When it names another version, such as the title's alone
	var other sessionRead
	aaron.Decode(t, "get_next_session", map[string]any{"known_manual_version": "v3"}, &other)
	// Then the manual comes in full again
	if other.Manual == nil || other.Manual.Text != manual {
		t.Errorf("manual with another version known = %.200v", other.Manual)
	}

	// And the manual's opening says where the full text is, both places
	head, _, _ := strings.Cut(manual, "## Rules")
	if !containsAll(head, "hewn://manual", "get_next_session", "known_manual_version") {
		t.Errorf("the manual's opening doesn't point to the resource and the session read:\n%s", head)
	}
}

func TestA73_ProtocolAnswersSayWhatToDo(t *testing.T) {
	t.Parallel()
	// Given a server and an enabled user's token
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	token := srv.Token(t, aaron.Subject)
	type message struct {
		ID     any `json:"id"`
		Result *struct {
			TTLMs      int    `json:"ttlMs"`
			CacheScope string `json:"cacheScope"`
		} `json:"result"`
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	read := func(r hewntest.Response) message {
		t.Helper()
		var m message
		if err := json.Unmarshal(r.Message(t), &m); err != nil {
			t.Fatalf("decode %.300s: %v", r.Body, err)
		}
		return m
	}

	// When a client lists the tools or the resources, or a 2026-07-28 client discovers the server
	modern := map[string]string{"Mcp-Protocol-Version": "2026-07-28", "Mcp-Method": "server/discover"}
	meta := `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{},` +
		`"io.modelcontextprotocol/clientInfo":{"name":"a73","version":"0"}}`
	for name, resp := range map[string]hewntest.Response{
		"tools/list":      srv.Post(t, token, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`, nil),
		"resources/list":  srv.Post(t, token, `{"jsonrpc":"2.0","id":1,"method":"resources/list","params":{}}`, nil),
		"server/discover": srv.Post(t, token, `{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{`+meta+`}}`, modern),
	} {
		// Then anyone may cache the answer for an hour: it is fixed for the life of the server
		if m := read(resp); resp.Status != 200 || m.Result == nil || m.Result.TTLMs != 3_600_000 || m.Result.CacheScope != "public" {
			t.Errorf("%s: status %d, %.300s; want ttlMs 3600000 and cacheScope public", name, resp.Status, resp.Body)
		}
	}

	// When it calls a tool Hewn doesn't have
	m := read(srv.Post(t, token, `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"log_workout","arguments":{}}}`, nil))
	// Then it is still a protocol error, invalid params, and it names every tool Hewn has
	names := slices.Sorted(maps.Keys(servedTools(t, aaron)))
	want := `unknown tool "log_workout"; Hewn's tools are ` + strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	if m.Error == nil || m.Error.Code != -32602 || m.Error.Message != want {
		t.Errorf("unknown tool = %+v, want -32602 %q", m.Error, want)
	}
	// And a long name is cut short rather than echoed whole
	long := strings.Repeat("x", 100)
	m = read(srv.Post(t, token, `{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"`+long+`","arguments":{}}}`, nil))
	if m.Error == nil || m.Error.Code != -32602 || !strings.HasPrefix(m.Error.Message, `unknown tool "`+strings.Repeat("x", 40)+`…"; Hewn's tools are `) {
		t.Errorf("a long unknown tool = %+v", m.Error)
	}

	// When it sends a body over 2 MB, such as a program document with its link columns
	big := `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"import_program","arguments":{"markdown":"` +
		strings.Repeat("a", 2<<20) + `"}}}`
	before := srv.RowCounts(t)
	resp := srv.Post(t, token, big, nil)
	// Then it is 413 with a JSON-RPC error an agent can read: how large a document may be, and the ways under it
	m = read(resp)
	wantTooLarge := "the request is over 2 MB. A program document may be 1,000,000 bytes: leave out link-only columns, or import a block of weeks with resume_at"
	if resp.Status != 413 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") || m.ID != nil ||
		m.Error == nil || m.Error.Code != -32600 || m.Error.Message != wantTooLarge {
		t.Errorf("over 2 MB: status %d, Content-Type %q, %.300s", resp.Status, resp.Header.Get("Content-Type"), resp.Body)
	}
	// And nothing was stored, and a body under the limit still reaches the tool (A09 has its document check)
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("row counts changed (-before +after):\n%s", diff)
	}
	if r := srv.Post(t, token, `{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"get_profile","arguments":{}}}`, nil); r.Status != 200 {
		t.Errorf("a small call after: status %d, %.300s", r.Status, r.Body)
	}
}

// errorMeta is a tool error's _meta["me.hewn/error"]; nil when there is none.
func errorMeta(t *testing.T, r hewntest.Result) map[string]any {
	t.Helper()
	if len(r.Meta) == 0 {
		return nil
	}
	var m map[string]map[string]any
	if err := json.Unmarshal(r.Meta, &m); err != nil {
		t.Fatalf("decode _meta %s: %v", r.Meta, err)
	}
	return m["me.hewn/error"]
}

func TestA74_EveryToolErrorSaysInItsMetaWhatKindItIs(t *testing.T) {
	t.Parallel()
	// Given a server whose writes wait 50 ms for the writer, with a tool that panics,
	// a user with a program, another user's workout, and someone who was never enabled
	srv := hewntest.Start(t, hewntest.WithWriteWait(50*time.Millisecond), hewntest.WithPanicTool())
	aaron, bea := srv.User(t, "Aaron"), srv.User(t, "Bea")
	aaron.ImportFixtureProgram(t)
	oneOff := hewntest.Workout().Did(hewntest.Movement().Name("Pull Up"), hewntest.Reps(0, 8)).Build()
	beas := bea.RecordWorkout(t, oneOff)
	stranger := srv.Stranger(t, "user_nobody")
	future := maps.Clone(oneOff)
	future["performed_on"] = "2999-01-01"
	wrongType := maps.Clone(oneOff)
	wrongType["gym"] = 5

	// When calls fail in each way a call can
	type kind = map[string]any
	cases := []struct {
		name string
		res  hewntest.Result
		want kind
	}{
		{"a read its rules refuse", aaron.Call(t, "get_workout", map[string]any{"workout_id": beas.ID}),
			kind{"code": "not_found", "field": "workout_id", "retryable": false}},
		{"a read its schema refuses", aaron.Call(t, "get_next_session", map[string]any{"history": "two"}),
			kind{"code": "invalid_input", "field": "history", "retryable": false}},
		{"a write its rules refuse", aaron.Call(t, "record_workout", future),
			kind{"code": "invalid_input", "field": "performed_on", "retryable": false, "changed": false}},
		{"a write its schema refuses", aaron.Call(t, "record_workout", wrongType),
			kind{"code": "invalid_input", "field": "gym", "retryable": false, "changed": false}},
		{"the preview of a refused write", aaron.Preview(t, "record_workout", future),
			kind{"code": "invalid_input", "field": "performed_on", "retryable": false, "changed": false}},
		{"preview_write refusing its own tool", aaron.Call(t, "preview_write", map[string]any{"tool": "get_workout", "arguments": map[string]any{}}),
			kind{"code": "invalid_input", "field": "tool", "retryable": false}},
		{"a read by someone not enabled", stranger.Call(t, "get_profile", nil),
			kind{"code": "forbidden", "retryable": false}},
		{"a write by someone not enabled", stranger.Call(t, "record_workout", oneOff),
			kind{"code": "forbidden", "retryable": false, "changed": false}},
		{"a panic, which may come after a commit", aaron.Call(t, "test_panic", nil),
			kind{"code": "internal", "retryable": true}},
	}
	// And a write while another holds the writer
	release := srv.HoldWriter(t)
	cases = append(cases, struct {
		name string
		res  hewntest.Result
		want kind
	}{"a write the writer is too busy for", aaron.Call(t, "record_workout", oneOff),
		kind{"code": "busy", "retryable": true, "changed": false}})
	release()

	for _, tc := range cases {
		// Then each is a tool error whose _meta says what kind it is: its code and field, whether the
		// same call may simply be sent again, and, for a write, that nothing was changed
		got := errorMeta(t, tc.res)
		if !tc.res.IsError {
			t.Errorf("%s: not an error: %.200s", tc.name, tc.res.Structured)
			continue
		}
		if diff := cmp.Diff(tc.want, got); diff != "" {
			t.Errorf("%s: %s\n_meta[me.hewn/error] (-want +got):\n%s", tc.name, tc.res.Text, diff)
		}
		// And it says what the text says
		if !strings.HasPrefix(tc.res.Text, fmt.Sprint(tc.want["code"], ": ")) ||
			strings.Contains(tc.res.Text, "Nothing was changed.") != (tc.want["changed"] == false) {
			t.Errorf("%s: the text %q disagrees with %v", tc.name, tc.res.Text, tc.want)
		}
	}

	// When an account is over its rate, on a server that lets it make one call and regain almost none
	limited := hewntest.Start(t, hewntest.WithRateLimit(1, 0.001)).User(t, "Cy")
	limited.Call(t, "get_profile", nil)
	// Then a read and a write are refused as worth sending again later, the write saying nothing changed
	for res, want := range map[*hewntest.Result]kind{
		new(limited.Call(t, "get_profile", nil)):       {"code": "rate_limited", "retryable": true},
		new(limited.Call(t, "record_workout", oneOff)): {"code": "rate_limited", "retryable": true, "changed": false},
	} {
		if diff := cmp.Diff(want, errorMeta(t, *res)); diff != "" || !res.IsError {
			t.Errorf("%s\n_meta[me.hewn/error] (-want +got):\n%s", res.Text, diff)
		}
	}

	// And a call that succeeds has no error in its _meta
	if r := aaron.Call(t, "get_profile", nil); r.IsError || errorMeta(t, r) != nil {
		t.Errorf("get_profile = %+v, want no me.hewn/error", r)
	}
}

func TestA75_AnErrorSaysWhatWillWork(t *testing.T) {
	t.Parallel()
	// Given a user, on 2026-10-24 in UTC, with a week of two sessions: pull-ups and a side plank held per side, then deadlifts
	noon := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	aaron := hewntest.Start(t, hewntest.WithClock(func() time.Time { return noon })).User(t, "Aaron")
	aaron.ImportProgram(t, map[string]any{"markdown": hewntest.Program().Week(1).
		Day(1, "Pull").Slot("Pull Up", "3 × 5").Slot("Side Plank", "2 × 30 s").
		Day(2, "Hinge").Slot("Deadlift", "3 × 5").Markdown()})
	day1 := func() *hewntest.WorkoutBuilder {
		return hewntest.Workout().Session(1, 1).Done(1, hewntest.Sets(3, 5, 0)).Done(2, hewntest.Holds(2, 30).PerSide())
	}
	pullUp := movementNamed(t, aaron, "Pull Up")
	// And a one-off they did on 2026-10-20
	oneOff := hewntest.Workout().Did(hewntest.Movement().Name("Pull Up"), hewntest.Reps(0, 8)).On("2026-10-20")
	stored := aaron.RecordWorkout(t, oneOff.Build())
	misdated := oneOff.On("20 Oct").Build()
	misdated["workout_id"] = stored.ID

	// When calls are refused for the reasons an agent most often meets
	for _, tc := range []struct {
		name, tool string
		args       map[string]any
		want       string // the whole error, its hint naming what will work
	}{
		{"reps out of range", "record_workout", hewntest.Workout().Session(1, 1).Done(1, hewntest.Sets(1, 1001, 0)).Done(2, hewntest.Holds(2, 30).PerSide()).Build(),
			"invalid_input: performances[0].sets[0].value: reps are whole numbers from 0 to 1000, not 1001. Nothing was changed. " +
				"Next: give the reps done in the set, a whole number; a part rep goes in the set's notes"},
		{"seconds out of range", "record_workout", hewntest.Workout().Session(1, 1).Done(1, hewntest.Sets(3, 5, 0)).Done(2, hewntest.Holds(1, 46_800).PerSide()).Build(),
			"invalid_input: performances[1].sets[0].value: seconds run from 0 to 43200, not 46800. Nothing was changed. " +
				"Next: give the seconds the set lasted, at most 43200"},
		{"a slot the session doesn't have", "record_workout", day1().Done(9, hewntest.Sets(1, 5, 0)).Build(),
			"invalid_input: performances[2].slot: there is no slot 9: the session has slots 1–2. Nothing was changed. " +
				"Next: give the slot's position as get_next_session lists it; an added performance has no slot"},
		{"a date that isn't one", "record_workout", day1().On("24 Oct").Build(),
			`invalid_input: performed_on: "24 Oct" is not a date in the form YYYY-MM-DD. Nothing was changed. ` +
				"Next: write it as YYYY-MM-DD, such as today's 2026-10-24, or leave it out for today"},
		{"a correction's date that isn't one, where leaving it out keeps the workout's", "update_workout", misdated,
			`invalid_input: performed_on: "20 Oct" is not a date in the form YYYY-MM-DD. Nothing was changed. ` +
				"Next: write it as YYYY-MM-DD, such as today's 2026-10-24, or leave it out to keep the workout's date (2026-10-20)"},
		{"a since that isn't a date", "get_progression", map[string]any{"name": "Pull Up", "since": "3 Oct"},
			`invalid_input: since: "3 Oct" is not a date in the form YYYY-MM-DD Next: write it as YYYY-MM-DD, such as 2026-10-01`},
		{"a resume_at the document doesn't have", "import_program", map[string]any{
			"markdown":  hewntest.Program().Week(1).Day(1, "").Slot("Pull Up", "3 × 5").Day(2, "").Slot("Deadlift", "3 × 5").Markdown(),
			"resume_at": map[string]any{"week": 9, "day": 1}},
			"invalid_input: resume_at: there is no Week 9 Day 1 in this document. Nothing was changed. " +
				"Next: give a session the document has, from Week 1 Day 1 to Week 1 Day 2"},
		{"unskipping a session that isn't skipped", "skip_session", map[string]any{"session": map[string]any{"week": 1, "day": 2}, "skipped": false},
			"not_found: session: Week 1 Day 2 is not skipped. Nothing was changed. " +
				"Next: only a skipped session can be unskipped; get_program shows each session's status"},
		{"none of movement_id, name or family", "get_progression", map[string]any{},
			"invalid_input: give exactly one of movement_id, name or family " +
				"Next: movement_id or name for one of your movements, as list_movements shows them, or family for a library family, as search_library shows them"},
		{"both an id and a name", "record_workout", hewntest.Workout().Did(hewntest.Movement().ID(pullUp.ID).Name("Pull Up"), hewntest.Reps(0, 8)).Build(),
			"invalid_input: performances[0].movement: give exactly one of id, name or create. Nothing was changed. " +
				"Next: {id} for one of your movements, {name} as the user says it, or {create: {…}} for a new one"},
		{"a future date, which the profile's timezone decides", "record_workout", day1().On("2026-10-25").Build(),
			"invalid_input: performed_on: 2026-10-25 is in the future: today is 2026-10-24 in UTC. Nothing was changed. " +
				"Next: give the date it was done; if that is today where the user is, the profile's timezone (UTC) is behind, and update_profile sets it"},
	} {
		// Then each says what will work, and none tells the agent to change what the user said happened
		if r := aaron.Call(t, tc.tool, tc.args); !r.IsError || r.Text != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.name, r.Text, tc.want)
		}
	}
}

func TestA41_TextContentEqualsStructuredContent(t *testing.T) {
	t.Parallel()
	// Given an enabled user
	aaron := hewntest.Start(t).User(t, "Aaron")

	// When they call get_profile
	res := aaron.Call(t, "get_profile", nil)

	// Then content[0].text decodes to exactly the structured content
	var fromText, structured any
	if err := json.Unmarshal([]byte(res.Text), &fromText); err != nil {
		t.Fatalf("content[0].text is not JSON: %v\n%s", err, res.Text)
	}
	if err := json.Unmarshal(res.Structured, &structured); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(structured, fromText); diff != "" {
		t.Errorf("text and structuredContent differ (-structured +text):\n%s", diff)
	}
}

func TestA42_APanicIsAnInternalErrorAndTheServerKeepsServing(t *testing.T) {
	t.Parallel()
	// Given a server with a tool whose handler panics
	srv := hewntest.Start(t, hewntest.WithPanicTool())
	aaron := srv.User(t, "Aaron")

	// When the user calls it
	res := aaron.Call(t, "test_panic", nil)

	// Then the call is an internal tool error carrying a request id
	if !res.IsError || !strings.HasPrefix(res.Text, "internal: something went wrong on the server (request req_") {
		t.Fatalf("result = %+v, want an internal error with a request id", res)
	}
	id := res.Text[strings.Index(res.Text, "req_"):]
	id = id[:strings.IndexByte(id, ')')]
	// And the panic is logged with that id and its stack
	line := logLine(t, srv.Logs(), "panic")
	if line["request_id"] != id || !strings.Contains(line["stack"].(string), "goroutine") {
		t.Errorf("panic log = %v, want request_id %s and a stack", line, id)
	}
	// And the server keeps serving
	var profile struct {
		Units string `json:"units"`
	}
	aaron.Decode(t, "get_profile", nil, &profile)
	if profile.Units != "kg" {
		t.Errorf("after the panic, get_profile = %+v", profile)
	}
}

func TestA46_ArgumentsTheSchemaRefusesAreInvalidInputWithAFieldAndAHint(t *testing.T) {
	t.Parallel()
	// Given an enabled user
	aaron := hewntest.Start(t).User(t, "Aaron")

	for name, tc := range map[string]struct {
		tool  string
		args  any
		field string   // the answer starts "invalid_input: <field>: "
		says  []string // and says these, then a Next: hint
	}{
		"a wrong type": {"get_next_session", map[string]any{"history": "two"},
			"history", []string{`must be an integer, not the string "two"`, "Next: give an integer: how many last performances to return per slot, 1–5"}},
		"a wrong type in a nested object": {"get_next_session", map[string]any{"session": map[string]any{"week": "three", "day": 1}},
			"session.week", []string{`must be an integer, not the string "three"`, "Next: give an integer: the session's week"}},
		"null where null is not allowed": {"get_next_session", map[string]any{"history": nil},
			"history", []string{"must be an integer, not null"}},
		"a value outside the enum": {"update_profile", map[string]any{"mode": "overwrite"},
			"mode", []string{`must be replace or append, not "overwrite"`, "Next: give replace or append: replace sets the body to body"}},
		"a value outside the enum in an array": {"record_workout", hewntest.Week1Day1().Done(2, hewntest.Sets(3, 8, 60).With("side", "middle")).Build(),
			"performances[1].sets[0].side", []string{`must be one of left, right or none, not "middle"`, "Next: give one of left, right or none"}},
		"an unknown property": {"get_next_session", map[string]any{"colour": "red"},
			"colour", []string{"is not a field of get_next_session", "Next: its fields are history, known_manual_version and session"}},
		"an unknown property in a nested object": {"get_next_session", map[string]any{"session": map[string]any{"month": 1}},
			"session.month", []string{"is not a field of session", "Next: its fields are day, ordinal and week"}},
		"a missing required field": {"get_workout", map[string]any{},
			"workout_id", []string{"is required", "Next: give a string: the workout's id (wo_…)"}},
		"a missing required field in an array": {"record_workout", hewntest.Week1Day1().Done(2, hewntest.Sets(3, 8, 60).With("value", nil)).Build(),
			"performances[1].sets[0].value", []string{"is required", "Next: give a number: reps or seconds actually done"}},
		"arguments that are not an object": {"get_profile", []any{1},
			"arguments", []string{"must be an object, not an array", "Next: "}},
	} {
		// When they call the tool with arguments its input schema refuses
		res := aaron.Call(t, tc.tool, tc.args)

		// Then it is a tool error (never a protocol error) in Hewn's words: the field, what it takes, and a hint
		if !res.IsError || !strings.HasPrefix(res.Text, "invalid_input: "+tc.field+": ") || !containsAll(res.Text, tc.says...) {
			t.Errorf("%s: %s(%v) = %+v\nwant invalid_input: %s: …%q", name, tc.tool, tc.args, res, tc.field, tc.says)
		}
		// And previewing a write tool with the same arguments says the same
		if args, ok := tc.args.(map[string]any); ok && (tc.tool == "update_profile" || tc.tool == "record_workout") {
			if pr := aaron.Preview(t, tc.tool, args); !pr.IsError || pr.Text != res.Text {
				t.Errorf("%s: preview_write = %+v\nwant the direct call's %q", name, pr, res.Text)
			}
		}
	}

	// And a long value is not echoed whole
	res := aaron.Call(t, "get_next_session", map[string]any{"history": strings.Repeat("x", 5000)})
	if !res.IsError || !strings.HasPrefix(res.Text, "invalid_input: history: must be an integer, not the string") || len(res.Text) > 400 {
		t.Errorf("a 5000-character history = %d characters: %.400s", len(res.Text), res.Text)
	}
}

// logLine finds the first JSON log line whose msg is msg.
func logLine(t *testing.T, logs, msg string) map[string]any {
	t.Helper()
	sc := bufio.NewScanner(strings.NewReader(logs))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var line map[string]any
		if err := json.Unmarshal(sc.Bytes(), &line); err != nil {
			continue
		}
		if line["msg"] == msg {
			return line
		}
	}
	t.Fatalf("no log line with msg %q in:\n%s", msg, logs)
	return nil
}

// The front door (design §10.2, decisions 0014, 0068): a visitor to the domain sees
// what Hewn is and how to connect, with no scripts and no user data.
func TestLanding_FrontDoorSaysHowToConnect(t *testing.T) {
	t.Parallel()
	// Given a server with an enabled user
	srv := hewntest.Start(t)
	srv.User(t, "Aaron")

	// When a browser asks for /
	resp := srv.Get(t, "/")

	// Then it is an HTML page naming the MCP URL, cached for an hour
	if resp.Status != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("GET / = %d %s", resp.Status, resp.Header.Get("Content-Type"))
	}
	for _, want := range []string{srv.URL() + "/mcp", "github.com/thompson-ad/hewn"} {
		if !strings.Contains(resp.Body, want) {
			t.Errorf("the page does not mention %q", want)
		}
	}
	// And it says what any assistant needs to connect, and that the id in a new user's first
	// "isn't enabled" answer is what the owner needs to let them in
	for _, want := range []string{"OAuth", "invite-only", "user_"} {
		if !strings.Contains(resp.Body, want) {
			t.Errorf("the page does not mention %q", want)
		}
	}
	// And it leaves where to click to each host's own guide, linked by article id so that a
	// retitled article still opens, and repeats none of a host's menus, which go stale
	for _, want := range []string{
		`href="https://support.claude.com/en/articles/11175166"`,
		`href="https://help.openai.com/en/articles/12584461"`,
	} {
		if !strings.Contains(resp.Body, want) {
			t.Errorf("the page does not link to a host's guide: %s", want)
		}
	}
	for _, menu := range []string{"Settings", "developer mode", "Add custom", "published identity"} {
		if strings.Contains(resp.Body, menu) {
			t.Errorf("the page repeats a host's menu: %q", menu)
		}
	}
	if got := resp.Header.Get("Cache-Control"); got != "public, max-age=3600" {
		t.Errorf("Cache-Control = %q", got)
	}
	// And it carries no scripts and nothing about any user
	if strings.Contains(strings.ToLower(resp.Body), "<script") || strings.Contains(resp.Body, "Aaron") {
		t.Error("the landing page has a script or user data")
	}

	// And only the root is the page: anything else is not found
	if resp := srv.Get(t, "/nothing-here"); resp.Status != 404 {
		t.Errorf("GET /nothing-here = %d, want 404", resp.Status)
	}
}

func TestA62_AnExplicitZeroWhereNumberingStartsAt1IsRefused(t *testing.T) {
	t.Parallel()
	// Given a user with a program
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	workout := aaron.RecordWorkout(t, hewntest.Week1Day1().Build())
	slotZero := hewntest.Workout().Session(1, 1).Perf(map[string]any{"slot": 0, "status": "done", "sets": []any{map[string]any{"value": 6}}}).Build()
	correction := hewntest.Week1Day1().Build()
	correction["workout_id"] = workout.ID
	correction["session"] = map[string]any{"ordinal": 0}

	for name, tc := range map[string]struct {
		tool string
		args map[string]any
		want string // the start of the error
	}{
		"a slot": {"record_workout", slotZero,
			"invalid_input: performances[0].slot: slots start at 1, not 0. Nothing was changed. Next: "},
		"a session's ordinal": {"update_workout", correction,
			"invalid_input: session.ordinal: ordinals start at 1, not 0. Nothing was changed. Next: "},
		"a session's week": {"get_next_session", map[string]any{"session": map[string]any{"week": 0, "day": 1}},
			"invalid_input: session.week: weeks start at 1, not 0 Next: "},
		"a session's day": {"skip_session", map[string]any{"session": map[string]any{"week": 1, "day": 0}},
			"invalid_input: session.day: days start at 1, not 0. Nothing was changed. Next: "},
		"a resume point's ordinal": {"import_program", map[string]any{"markdown": hewntest.FixtureProgram(t), "resume_at": map[string]any{"ordinal": 0}},
			"invalid_input: resume_at.ordinal: ordinals start at 1, not 0. Nothing was changed. Next: "},
	} {
		// When they call a tool with 0 where numbering starts at 1
		res := aaron.Call(t, tc.tool, tc.args)
		// Then it is refused as a 0, not read as absent
		if !res.IsError || !strings.HasPrefix(res.Text, tc.want) {
			t.Errorf("%s: %s = %+v\nwant %q…", name, tc.tool, res, tc.want)
		}
		// And previewing a write with the same arguments says the same
		if tc.tool != "get_next_session" {
			if pr := aaron.Preview(t, tc.tool, tc.args); !pr.IsError || pr.Text != res.Text {
				t.Errorf("%s: preview_write = %+v\nwant the direct call's %q", name, pr, res.Text)
			}
		}
	}
}

func TestA62_ZeroMeansTheDefaultWhereItAlwaysHas(t *testing.T) {
	t.Parallel()
	// Given a user with a program and three workouts against Week 1 Day 1
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	for _, on := range []string{"2026-10-01", "2026-10-02", "2026-10-03"} {
		aaron.RecordWorkout(t, hewntest.Week1Day1().On(on).Build())
	}
	week1 := map[string]any{"ordinal": 1}

	for name, tc := range map[string]struct {
		tool                 string
		omitted, zero, other map[string]any // other is a value that gives a different answer
	}{
		"history": {"get_next_session",
			map[string]any{"session": week1}, map[string]any{"session": week1, "history": 0}, map[string]any{"session": week1, "history": 1}},
		"list_recent_workouts' limit": {"list_recent_workouts",
			map[string]any{}, map[string]any{"limit": 0}, map[string]any{"limit": 1}},
		"get_progression's limit": {"get_progression",
			map[string]any{"name": "Pull Up"}, map[string]any{"name": "Pull Up", "limit": 0}, map[string]any{"name": "Pull Up", "limit": 1}},
		"search_library's limit": {"search_library",
			map[string]any{"query": "press"}, map[string]any{"query": "press", "limit": 0}, map[string]any{"query": "press", "limit": 1}},
		"list_movements' limit": {"list_movements",
			map[string]any{}, map[string]any{"limit": 0}, map[string]any{"limit": 1}},
		"get_program's week": {"get_program",
			map[string]any{}, map[string]any{"week": 0}, map[string]any{"week": 1}},
	} {
		// When they pass 0, and when they leave the field out
		zero, omitted := aaron.Call(t, tc.tool, tc.zero), aaron.Call(t, tc.tool, tc.omitted)
		// Then the answers are the same: 0 is the default, as it always was
		if zero.IsError || string(zero.Structured) != string(omitted.Structured) {
			t.Errorf("%s: 0 gives %.300s\nomitted gives %.300s", name, zero.Text, omitted.Text)
		}
		// And it is a real default: another value answers differently
		if other := aaron.Call(t, tc.tool, tc.other); other.IsError || string(other.Structured) == string(omitted.Structured) {
			t.Errorf("%s: %v answers as the default does: %.300s", name, tc.other, other.Text)
		}
	}

	// And each of those fields' descriptions says that 0 or omitted means the default
	tools := servedTools(t, aaron)
	for tool, field := range map[string]string{"get_next_session": "history", "list_recent_workouts": "limit",
		"get_progression": "limit", "search_library": "limit", "list_movements": "limit", "get_program": "week"} {
		props, _ := tools[tool].InputSchema["properties"].(map[string]any)
		f, _ := props[field].(map[string]any)
		if d, _ := f["description"].(string); !strings.Contains(d, "0 or omitted: ") {
			t.Errorf("%s.%s's description = %q, want it to say what 0 or omitted means", tool, field, d)
		}
	}
}

func TestA63_FreeTextRefusesControlCharacters(t *testing.T) {
	t.Parallel()
	// Given a user with a program and a workout
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	workout := aaron.RecordWorkout(t, hewntest.Week1Day1().Build())
	pullUp := hewntest.Movement().Name("Pull Up")
	oneOff := func() *hewntest.WorkoutBuilder { return hewntest.Workout().Did(pullUp, hewntest.Sets(1, 5, 0)) }
	correction := hewntest.Week1Day1().Notes("felt good\r\nslept badly").Build()
	correction["workout_id"] = workout.ID
	md := hewntest.Program().Week(1).Day(1, "").Slot("Pull Up", "3 × 5–8").Markdown()
	before := srv.RowCounts(t)

	for name, tc := range map[string]struct {
		tool  string
		args  map[string]any
		field string
		char  string
	}{
		"a workout's notes":     {"record_workout", oneOff().Notes("felt\x00good").Build(), "notes", "U+0000"},
		"a performance's notes": {"record_workout", oneOff().Note("easy\x01").Build(), "performances[0].notes", "U+0001"},
		"a set's notes": {"record_workout", hewntest.Workout().Did(pullUp, hewntest.Sets(1, 5, 0).With("notes", "grip\x02")).Build(),
			"performances[0].sets[0].notes", "U+0002"},
		"a gym": {"record_workout", oneOff().Gym("City\x1bGym").Build(), "gym", "U+001B"},
		"a created name": {"record_workout", hewntest.Workout().Did(hewntest.Movement().Create("Sled\x00Push").RepUnit("reps").Laterality("bilateral"), hewntest.Sets(1, 20, 0)).Build(),
			"performances[0].movement.create.name", "U+0000"},
		"a vertical tab":              {"record_workout", oneOff().Notes("felt\vgood").Build(), "notes", "U+000B"},
		"a skip reason":               {"skip_session", map[string]any{"session": map[string]any{"week": 1, "day": 3}, "reason": "travel\x07"}, "reason", "U+0007"},
		"a profile body":              {"update_profile", map[string]any{"mode": "replace", "body": "Home\x00"}, "body", "U+0000"},
		"a program's title":           {"import_program", map[string]any{"markdown": md, "title": "Block\x1f"}, "title", "U+001F"},
		"a NUL in a program document": {"import_program", map[string]any{"markdown": md + "\x00"}, "markdown", "U+0000"},
	} {
		// When they call a write with a control character in free text
		want := "invalid_input: " + tc.field + ": contains a control character (" + tc.char + "). Nothing was changed. Next: remove it"
		res := aaron.Call(t, tc.tool, tc.args)
		// Then it is refused, naming the field and the character
		if !res.IsError || res.Text != want {
			t.Errorf("%s: %s = %+v\nwant %q", name, tc.tool, res, want)
		}
		// And previewing it says the same
		if pr := aaron.Preview(t, tc.tool, tc.args); !pr.IsError || pr.Text != res.Text {
			t.Errorf("%s: preview_write = %+v\nwant the direct call's %q", name, pr, res.Text)
		}
	}
	// And nothing was stored
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("row counts changed (-before +after):\n%s", diff)
	}

	// When the text holds only tabs, newlines and carriage returns, as text
	// pasted from Windows does, and a program document any control character but NUL
	notes := "set 1:\tgood\r\nset 2:\thard"
	stored := aaron.RecordWorkout(t, oneOff().Notes(notes).Build())
	var got, corrected struct {
		Notes *string `json:"notes"`
	}
	aaron.Decode(t, "get_workout", map[string]any{"workout_id": stored.ID}, &got)
	aaron.Decode(t, "update_workout", correction, &workoutCommitted{})
	aaron.Decode(t, "get_workout", map[string]any{"workout_id": workout.ID}, &corrected)
	aaron.Decode(t, "update_profile", map[string]any{"mode": "replace", "body": "## Gyms\r\n- Home\r\n"}, &profileCommitted{})
	doc := strings.Replace(md, "| 1 | Pull Up | 3 × 5–8 |", "| 1 | Pull Up | 3 × 5–8 |\r\nSuperset with dips;\x01 tempo 3-1-1.", 1)
	aaron.ImportProgram(t, map[string]any{"markdown": doc})
	var view programView
	aaron.Decode(t, "get_program", map[string]any{"include_source_document": true}, &view)

	// Then each is stored as given
	if got.Notes == nil || *got.Notes != notes {
		t.Errorf("notes = %q, want %q", deref(got.Notes), notes)
	}
	if corrected.Notes == nil || *corrected.Notes != "felt good\r\nslept badly" {
		t.Errorf("the correction's notes = %q, want them with their carriage return", deref(corrected.Notes))
	}
	if view.SourceDocument == nil || *view.SourceDocument != doc {
		t.Errorf("source_document = %q, want %q", deref(view.SourceDocument), doc)
	}
}

func TestA68_AWriteThatCantHaveTheWriterInTimeIsBusy(t *testing.T) {
	t.Parallel()
	// Given a server whose writes wait at most 50 ms for the writer, which takes one write at a time
	srv := hewntest.Start(t, hewntest.WithWriteWait(50*time.Millisecond))
	aaron := srv.User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	oneOff := hewntest.Workout().Did(hewntest.Movement().Name("Pull Up"), hewntest.Reps(0, 8)).Build()
	// And another write holding the writer
	release := srv.HoldWriter(t)
	before := srv.RowCounts(t)

	// When they record a one-off, a session, a skip and a profile change
	writes := []struct {
		tool string
		args map[string]any
	}{
		{"record_workout", oneOff},
		{"record_workout", hewntest.Week1Day1().Build()},
		{"skip_session", map[string]any{"session": map[string]any{"week": 1, "day": 2}}},
		{"update_profile", map[string]any{"units": "lb"}},
	}
	// Then each is busy, saying nothing changed and to retry
	const busy = "busy: the server is busy with other writes. Nothing was changed. Next: retry in a few seconds"
	for _, w := range writes {
		if r := aaron.Call(t, w.tool, w.args); !r.IsError || r.Text != busy {
			t.Errorf("%s while the writer is taken = %+v", w.tool, r)
		}
		// And its preview still answers: previews and reads don't wait for the writer
		if r := aaron.Preview(t, w.tool, w.args); r.IsError {
			t.Errorf("preview of %s while the writer is taken = %s", w.tool, r.Text)
		}
	}
	// And nothing was stored
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("busy writes changed row counts (-before +after):\n%s", diff)
	}
	// And the request log codes them busy, not internal
	deadline := time.Now().Add(5 * time.Second)
	for strings.Count(srv.Logs(), `"code":"busy"`) < len(writes) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if n := strings.Count(srv.Logs(), `"code":"busy"`); n != len(writes) {
		t.Errorf("%d request lines coded busy, want %d", n, len(writes))
	}
	if strings.Contains(srv.Logs(), `"code":"internal"`) {
		t.Errorf("a busy write was logged as internal:\n%s", srv.Logs())
	}

	// When the other write finishes and they send the one-off again, unchanged
	release()
	// Then it commits
	if r := aaron.Call(t, "record_workout", oneOff); r.IsError {
		t.Errorf("the one-off sent again = %s", r.Text)
	}
}

// requestLine waits up to 5 s for the request log line of a call to tool
// (it is written after the response is sent) and returns it; nil if none came.
func requestLine(srv *hewntest.Server, tool string) map[string]any {
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		sc := bufio.NewScanner(strings.NewReader(srv.Logs()))
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			var line map[string]any
			if json.Unmarshal(sc.Bytes(), &line) == nil && line["msg"] == "request" && line["tool"] == tool {
				return line
			}
		}
	}
	return nil
}

func TestA69_AnAccountOverItsRateIsRefusedUntilItWaits(t *testing.T) {
	t.Parallel()
	// Given a server that lets each account make 3 tool calls at once and regain 2 a second
	srv := hewntest.Start(t, hewntest.WithRateLimit(3, 2))
	aaron, bea := srv.User(t, "Aaron"), srv.User(t, "Bea")
	before := srv.RowCounts(t)

	// When Aaron makes three calls in a row
	for range 3 {
		if r := aaron.Call(t, "get_profile", nil); r.IsError {
			t.Fatalf("a call within the burst = %s", r.Text)
		}
	}
	// Then his next read is refused, saying what the limit is and to wait
	oneOff := hewntest.Workout().Did(hewntest.Movement().Name("Pull Up"), hewntest.Reps(0, 8)).Build()
	const read = "rate_limited: too many calls from this account (more than 3 at once, or 2 a second) Next: wait a few seconds, then retry"
	if r := aaron.Call(t, "get_next_session", nil); !r.IsError || r.Text != read {
		t.Errorf("a read over the limit = %+v", r)
	}
	// And so is a preview, which is a call like any other
	if r := aaron.Preview(t, "record_workout", oneOff); !r.IsError || r.Text != read {
		t.Errorf("a preview over the limit = %+v", r)
	}
	// And a write, saying nothing was changed
	const write = "rate_limited: too many calls from this account (more than 3 at once, or 2 a second). Nothing was changed. " +
		"Next: wait a few seconds, then retry"
	if r := aaron.Call(t, "record_workout", oneOff); !r.IsError || r.Text != write {
		t.Errorf("a write over the limit = %+v", r)
	}
	// And nothing was stored
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("refused calls changed row counts (-before +after):\n%s", diff)
	}
	// And the tool list still answers: only tool calls are limited
	if tools := aaron.Tools(t); len(tools) == 0 {
		t.Error("no tools listed")
	}
	// And Bea, another account, isn't limited by his calls
	if r := bea.Call(t, "get_profile", nil); r.IsError {
		t.Errorf("another account's call = %s", r.Text)
	}
	// And the request log codes the refusals rate_limited
	if line := requestLine(srv, "record_workout"); line == nil || line["code"] != "rate_limited" {
		t.Errorf("the refused write's request line = %v", line)
	}

	// When Aaron waits a second
	time.Sleep(time.Second)
	// Then his calls answer again
	if r := aaron.Call(t, "get_next_session", nil); r.IsError {
		t.Errorf("a call after waiting = %s", r.Text)
	}
}

func TestA70_AClientsCancellationIsNotAServerFailure(t *testing.T) {
	t.Parallel()
	// Given a server whose writer another write holds
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	release := srv.HoldWriter(t)
	before := srv.RowCounts(t)

	// When Aaron's one-off waits for the writer and he gives up after 200 ms
	oneOff := hewntest.Workout().Did(hewntest.Movement().Name("Pull Up"), hewntest.Reps(0, 8)).Build()
	if err := aaron.CallAndCancel(t, "record_workout", oneOff, 200*time.Millisecond); err == nil {
		t.Fatal("the call answered while the writer was held")
	}
	// Then the server answers the call it was cancelled in, before the writer is free
	line := requestLine(srv, "record_workout")
	release()
	if line == nil {
		t.Fatalf("no request line for the cancelled call in:\n%s", srv.Logs())
	}
	// And the request line is coded cancelled, not internal
	if line["code"] != "cancelled" {
		t.Errorf("the cancelled call's request line = %v", line)
	}
	// And it is logged at info as the client's doing, with no ERROR line
	logs := srv.Logs()
	if got := logLine(t, logs, "request cancelled by the client"); got["level"] != "INFO" || got["tool"] != "record_workout" || got["request_id"] != line["request_id"] {
		t.Errorf("cancellation log line = %v", got)
	}
	if strings.Contains(logs, `"level":"ERROR"`) {
		t.Errorf("a cancellation logged an error:\n%s", logs)
	}
	// And nothing was stored
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("the cancelled write changed row counts (-before +after):\n%s", diff)
	}
}

// confirmation is the message a host shows for a write: the tool, each effect, and each warning.
func confirmation(tool string, effects, warnings []string) string {
	m := "Confirm this write to Hewn (" + tool + "):\n- " + strings.Join(effects, "\n- ")
	if len(warnings) > 0 {
		m += "\n\nWorth checking first:\n- " + strings.Join(warnings, "\n- ")
	}
	return m
}

// declined is the error of a write the user declined in the host.
const declined = "declined: the user declined this write in the host. Nothing was changed. Next: ask the user what to change, then preview it again"

func pullUps() map[string]any {
	return hewntest.Workout().Did(hewntest.Movement().Name("Pull Up"), hewntest.Reps(0, 8, 7, 6)).Build()
}

func TestA77_AHostThatCanConfirmAsksBeforeAWriteCommits(t *testing.T) {
	t.Parallel()
	// Given a server that lets a write ask the host, and a user whose 2026-07-28 host can show a confirmation, who previewed a one-off
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	srv := hewntest.Start(t, hewntest.WithClock(clk.now), hewntest.WithConfirmWithHost())
	aaron, host := srv.UserWithHost(t, "Aaron", hewntest.Modern, hewntest.Yes)
	var pre workoutPreview
	decode(t, aaron.Preview(t, "record_workout", pullUps()), &pre)

	// When they record it, and the user says yes in the host
	var c workoutCommitted
	decode(t, aaron.Call(t, "record_workout", pullUps()), &c)

	// Then the host asked once, listing what the write does, with a yes-or-no form
	asked := host.Asked()
	if len(asked) != 1 || asked[0].Message != confirmation("record_workout", pre.Effects, pre.Warnings) {
		t.Fatalf("the host was asked %d times: %+v\nwant once: %q", len(asked), asked, confirmation("record_workout", pre.Effects, pre.Warnings))
	}
	props, _ := asked[0].Schema["properties"].(map[string]any)
	confirm, _ := props["confirm"].(map[string]any)
	if len(props) != 1 || confirm["type"] != "boolean" || !slices.Equal(asked[0].Schema["required"].([]any), []any{"confirm"}) {
		t.Errorf("the form's schema: %v, want only a required boolean confirm", asked[0].Schema)
	}
	// And after the yes the write committed once, as the preview showed
	var recent struct {
		Total int `json:"total"`
	}
	aaron.Decode(t, "list_recent_workouts", nil, &recent)
	if c.Mode != "committed" || c.Record.ID == "" || !slices.Equal(c.Effects, pre.Effects) || recent.Total != 1 {
		t.Errorf("committed %+v; %d workouts stored", c, recent.Total)
	}
	// And a read or a preview asks nothing
	aaron.Call(t, "get_profile", nil)
	aaron.Preview(t, "update_profile", map[string]any{"units": "lb"})
	if n := len(host.Asked()); n != 1 {
		t.Errorf("the host was asked %d times after a read and a preview, want still 1", n)
	}
}

func TestA77_AWriteTheUserDeclinesInTheHostChangesNothing(t *testing.T) {
	t.Parallel()
	// Given a user whose host can confirm a write
	srv := hewntest.Start(t, hewntest.WithConfirmWithHost())
	aaron, host := srv.UserWithHost(t, "Aaron", hewntest.Modern, hewntest.No)

	for _, tc := range []struct {
		name   string
		answer hewntest.Answer
	}{{"declines", hewntest.No}, {"dismisses the form", hewntest.Dismiss}, {"answers confirm false", hewntest.False}} {
		// When the user declines, dismisses or unticks the host's confirmation
		host.Answer(tc.answer)
		before, asked := srv.RowCounts(t), len(host.Asked())
		res := aaron.Call(t, "record_workout", pullUps())

		// Then the write is refused, saying the user declined it and nothing was changed, and its _meta says so
		if !res.IsError || res.Text != declined {
			t.Errorf("the user %s: %v %q\nwant %q", tc.name, res.IsError, res.Text, declined)
		}
		if m := errorMeta(t, res); m["code"] != "declined" || m["changed"] != false || m["retryable"] != false {
			t.Errorf("the user %s: _meta[me.hewn/error] = %v", tc.name, m)
		}
		// And it is true: the host was asked once, and no row changed
		if n := len(host.Asked()) - asked; n != 1 {
			t.Errorf("the user %s: the host was asked %d times", tc.name, n)
		}
		if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
			t.Errorf("the user %s: row counts changed (-before +after):\n%s", tc.name, diff)
		}
	}
}

func TestA77_AConfirmationThatExpiredOrIsntHewnsAsksAgain(t *testing.T) {
	t.Parallel()
	// Given a user whose host can confirm a write, who leaves the first confirmation open eleven minutes before saying yes
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	srv := hewntest.Start(t, hewntest.WithClock(clk.now), hewntest.WithConfirmWithHost())
	waited := false
	aaron, host := srv.UserWithHost(t, "Aaron", hewntest.Modern, func(a hewntest.Asked) (string, map[string]any) {
		if !waited {
			waited = true
			clk.advance(11 * time.Minute)
		}
		return hewntest.Yes(a)
	})

	// When they record a one-off
	var c workoutCommitted
	decode(t, aaron.Call(t, "record_workout", pullUps()), &c)

	// Then the confirmation had expired, so the host was asked again, and the second yes committed it
	if n := len(host.Asked()); n != 2 || c.Record.ID == "" {
		t.Errorf("asked %d times, committed %+v; want asked twice, then committed", n, c)
	}

	// When a 2026-07-28 client that takes form elicitation calls a write, with no answer and then with a yes and a state Hewn didn't sign
	token := srv.Token(t, aaron.Subject)
	headers := map[string]string{"Mcp-Protocol-Version": "2026-07-28", "Mcp-Method": "tools/call", "Mcp-Name": "record_workout"}
	args, _ := json.Marshal(pullUps())
	meta := `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{"elicitation":{"form":{}}},` +
		`"io.modelcontextprotocol/clientInfo":{"name":"a77","version":"0"}}`
	before := srv.RowCounts(t)
	for name, extra := range map[string]string{
		"no answer":    ``,
		"forged state": `,"inputResponses":{"confirm":{"action":"accept","content":{"confirm":true}}},"requestState":"forged"`,
	} {
		resp := srv.Post(t, token, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"record_workout","arguments":`+
			string(args)+`,`+meta+extra+`}}`, headers)
		var m struct {
			Result struct {
				ResultType    string `json:"resultType"`
				InputRequests map[string]struct {
					Method string `json:"method"`
					Params struct {
						Mode    string `json:"mode"`
						Message string `json:"message"`
					} `json:"params"`
				} `json:"inputRequests"`
				RequestState string `json:"requestState"`
			} `json:"result"`
		}
		if err := json.Unmarshal(resp.Message(t), &m); err != nil {
			t.Fatal(err)
		}
		// Then it is input_required: one form elicitation, listing the write, and a state to send back
		ask := m.Result.InputRequests["confirm"]
		if m.Result.ResultType != "input_required" || len(m.Result.InputRequests) != 1 || ask.Method != "elicitation/create" ||
			ask.Params.Mode != "form" || !strings.HasPrefix(ask.Params.Message, "Confirm this write to Hewn (record_workout):") ||
			m.Result.RequestState == "" || m.Result.RequestState == "forged" {
			t.Errorf("%s: %.600s", name, resp.Body)
		}
	}
	// And nothing was stored
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("row counts changed (-before +after):\n%s", diff)
	}
}

func TestA77_AWriteSentAgainWithItsKeyReplaysWithoutAskingAgain(t *testing.T) {
	t.Parallel()
	// Given a user whose host can confirm a write, who said yes to a one-off sent with its preview's key at 18:00
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	srv := hewntest.Start(t, hewntest.WithClock(clk.now), hewntest.WithConfirmWithHost())
	aaron, host := srv.UserWithHost(t, "Aaron", hewntest.Modern, hewntest.Yes)
	key := previewKey(t, aaron.Preview(t, "record_workout", pullUps()))
	keyed := pullUps()
	keyed["idempotency_key"] = key
	var first workoutCommitted
	decode(t, aaron.Call(t, "record_workout", keyed), &first)
	if n := len(host.Asked()); n != 1 || first.Record.ID == "" {
		t.Fatalf("asked %d times, committed %+v; want asked once, then committed", n, first)
	}
	before := srv.RowCounts(t)
	clk.advance(time.Minute)

	// When the host sends it again with the key and the same arguments, as a client re-sends a call whose answer it lost
	var replay workoutCommitted
	decode(t, aaron.Call(t, "record_workout", keyed), &replay)

	// Then the user isn't asked again: the call replays the first one's result, as it would before the write's own rules
	want := first
	want.Warnings = append(slices.Clone(first.Warnings), replays("2026-10-12T18:00:00Z", key))
	if diff := cmp.Diff(want, replay); diff != "" {
		t.Errorf("the replay (-first with the warning +replay):\n%s", diff)
	}
	if n := len(host.Asked()); n != 1 {
		t.Errorf("the host was asked %d times, want still 1", n)
	}

	// When the key comes with other arguments
	other := hewntest.Workout().Did(hewntest.Movement().Name("Pull Up"), hewntest.Reps(0, 9, 8, 7)).IdempotencyKey(key).Build()
	res := aaron.Call(t, "record_workout", other)

	// Then it is the key's conflict, as the commit would answer, and the user isn't asked to confirm a write that can't happen
	if !res.IsError || !strings.HasPrefix(res.Text, "conflict: idempotency_key: already used at 2026-10-12T18:00:00Z for different arguments") {
		t.Errorf("the key with other arguments: %v %q", res.IsError, res.Text)
	}
	if n := len(host.Asked()); n != 1 {
		t.Errorf("the host was asked %d times, want still 1", n)
	}
	// And nothing changed
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("row counts changed (-before +after):\n%s", diff)
	}
}

func TestA77_OneYesIsAtMostOneWrite(t *testing.T) {
	t.Parallel()
	// Given a user whose 2026-07-28 host was asked to confirm a one-off sent with the key "first", and said yes with its state
	srv := hewntest.Start(t, hewntest.WithConfirmWithHost())
	aaron := srv.User(t, "Aaron")
	token := srv.Token(t, aaron.Subject)
	headers := map[string]string{"Mcp-Protocol-Version": "2026-07-28", "Mcp-Method": "tools/call", "Mcp-Name": "record_workout"}
	meta := `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{"elicitation":{"form":{}}},` +
		`"io.modelcontextprotocol/clientInfo":{"name":"a77","version":"0"}}`
	type answer struct {
		Result struct {
			ResultType        string `json:"resultType"`
			RequestState      string `json:"requestState"`
			StructuredContent *struct {
				Mode   string `json:"mode"`
				Record struct {
					ID string `json:"id"`
				} `json:"record"`
			} `json:"structuredContent"`
		} `json:"result"`
	}
	send := func(key, extra string) answer {
		t.Helper()
		args := pullUps()
		args["idempotency_key"] = key
		b, _ := json.Marshal(args)
		resp := srv.Post(t, token, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"record_workout","arguments":`+
			string(b)+`,`+meta+extra+`}}`, headers)
		var a answer
		if err := json.Unmarshal(resp.Message(t), &a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	asked := send("first", "")
	yes := `,"inputResponses":{"confirm":{"action":"accept","content":{"confirm":true}}},"requestState":"` + asked.Result.RequestState + `"`
	committed := send("first", yes)
	if asked.Result.ResultType != "input_required" || committed.Result.StructuredContent == nil || committed.Result.StructuredContent.Record.ID == "" {
		t.Fatalf("asked %+v, then %+v; want input_required, then committed", asked.Result, committed.Result)
	}
	before := srv.RowCounts(t)

	// When the host sends the same yes and state with the same arguments under another key
	again := send("second", yes)

	// Then Hewn asks again: the yes was for the call with the first key, and it made one write
	if again.Result.ResultType != "input_required" || again.Result.StructuredContent != nil {
		t.Errorf("the yes under another key: %+v, want input_required", again.Result)
	}
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("row counts changed (-before +after):\n%s", diff)
	}

	// When it sends the yes again with the first key
	replay := send("first", yes)

	// Then it is that write's result again, and still nothing more is stored
	if replay.Result.StructuredContent == nil || replay.Result.StructuredContent.Record.ID != committed.Result.StructuredContent.Record.ID {
		t.Errorf("the yes again with its own key: %+v, want the first write's result", replay.Result)
	}
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("row counts changed (-before +after):\n%s", diff)
	}
}

func TestA77_EveryOtherClientWritesAsBefore(t *testing.T) {
	t.Parallel()
	// Given a server that lets a write ask the host, and one that doesn't
	confirming, plain := hewntest.Start(t, hewntest.WithConfirmWithHost()), hewntest.Start(t)
	modernOff, offHost := plain.UserWithHost(t, "Aaron", hewntest.Modern, hewntest.No)
	legacy, legacyHost := confirming.UserWithHost(t, "Bea", hewntest.Legacy, hewntest.No)
	noForms := confirming.User(t, "Cal")
	refused, refusedHost := confirming.UserWithHost(t, "Dee", hewntest.Modern, hewntest.No)

	// When a host that would decline calls a write on the server that doesn't ask, a 2025-11-25 host calls one on the server that
	// does, and so does a 2026-07-28 client that takes no elicitation
	for name, u := range map[string]*hewntest.User{"with the setting off": modernOff, "on 2025-11-25": legacy, "without elicitation": noForms} {
		var c workoutCommitted
		decode(t, u.Call(t, "record_workout", pullUps()), &c)

		// Then each write commits as it always has
		if c.Mode != "committed" || c.Record.ID == "" {
			t.Errorf("%s: %+v", name, c)
		}
	}
	// And neither host was asked anything
	if n, m := len(offHost.Asked()), len(legacyHost.Asked()); n != 0 || m != 0 {
		t.Errorf("asked: %d with the setting off, %d on 2025-11-25; want none", n, m)
	}

	// When a write the host could confirm is refused by its own rules
	res := refused.Call(t, "record_workout", hewntest.Workout().Did(hewntest.Movement().Name("Pull Up"), hewntest.Reps(0, 8)).On("2999-01-01").Build())

	// Then it is refused as it always was, and the host isn't asked
	if !res.IsError || !strings.HasPrefix(res.Text, "invalid_input: performed_on: 2999-01-01 is in the future") || len(refusedHost.Asked()) != 0 {
		t.Errorf("a future date: %q; asked %d times", res.Text, len(refusedHost.Asked()))
	}
}
