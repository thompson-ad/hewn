# Hewn — agent guide

Hewn is an agent-first workout tracker: a single Go binary serving MCP tools over HTTPS, backed by SQLite, with no UI of its own. The agent (Claude, ChatGPT) is the interface; this server stores facts and returns them. It never suggests loads or progression.

This file is the first thing any agent session reads. It says where things are, how to add things, how we test, and which rules are enforced by the build. It is grown by every slice that teaches the codebase something; keep it short and current. If it disagrees with the code, the code is right and this file is a bug.

## Read in this order

1. This file.
2. `docs/ux-spec.md` — what the product does. Authoritative for behaviour.
3. `docs/system-design.md` — every technical decision. §0.2 says which parts of the UX spec are built in step 1.
4. `docs/roadmap.md` — what comes next, and §3: the three rules nobody breaks.
5. `docs/build-plan.md` — how step 1 is built, slice by slice.
6. `docs/decisions/` — why things are the way they are. `docs/progress.md` — what is done.

## Architecture in one screen

Functional core, imperative shell. Packages are architectural roles; a feature is the file with the same name in each package.

```
cmd/hewn                 main → run(ctx, args, getenv, stdout, stderr); serve | migrate | user add|list|remove | version
internal/training        pure domain: types, errors, ids, name resolution, library, position, and one rules file per feature.
                         Imports the standard library only. No I/O. `now` is passed in.
internal/programdoc      canonical markdown → Document. Pure. Imports nothing internal.
internal/sqlite          the only database/sql user. Open (writer + reader pool), DB.Read / DB.Write, *Tx methods taking userID,
                         migrator (PRAGMA user_version), migrations/ (additive, immutable once committed).
internal/authn           AuthKit JWT verifier → *auth.TokenInfo. Imports nothing internal.
internal/mcpserver       the edge: HTTP routes, MCP server, middleware, addTool/addWriteTool, preview_write, one tools file per feature,
                         the embedded manual and the static landing page served at /.
internal/mcpservertest   the protocol driver for tests: production handler on httptest, test issuer, test DB, SDK client.
internal/hewntest        the test DSL: Start, User, self-verifying fixtures, builders. Tests say what; this says how.
internal/acceptance      black-box scenarios, one file per feature area, plus the journey test and the sweep.
internal/arch            guard tests only.
deploy/, scripts/        the server's config and the four scripts: provision, deploy, remote, smoke.
```

Import direction (enforced by `internal/arch`): `cmd → mcpserver → {sqlite, programdoc, training}`; `sqlite → training`; `acceptance → hewntest → {mcpservertest, sqlitetest, authntest, training}`. `training`, `programdoc` and `authn` import nothing internal. `mcpserver` never imports `authn`.

A tool handler is thin: `db.Read`/`db.Write` → load snapshot → pure rule → save → shape output. Rules live in `training`. SQL lives in `sqlite`. Nothing else knows about either.

## How to add a tool

1. Find it in `docs/system-design.md` §7.4: name, kind, inputs, outputs, description. Those are the contract; don't improvise them.
2. Write its acceptance scenarios first in `internal/acceptance/<area>_test.go`, through `hewntest`, red for the right reason.
3. Put the rule in `internal/training/<feature>.go` as pure functions driven by table tests.
4. Put the queries in `internal/sqlite/<feature>.go` as `*Tx` methods taking `userID`: parameterised, explicit column lists, user-scoped.
5. Register in `internal/mcpserver/<feature>.go` through `addTool` or `addWriteTool`. Optional inputs are tagged `omitzero`. A write tool's description carries the WRITE sentence and the tool joins the `preview_write` registry automatically. Descriptions describe what a tool does and is not for; they never instruct the model. Behavioural rules go in the manual (decision 0015).
6. `make golden` regenerates `internal/mcpserver/testdata/tools/<name>.json`. Review the diff: it is the contract agents will depend on.
7. `make check`. Commit in green. Push. Deploy. Tick `docs/progress.md`. Record any shape decision in `docs/decisions/`.

Adding a fixture: only when a second scenario would repeat setup. Fixtures go through the real tools, never SQL, and assert their own result before returning.

## How we test

- **Outer loop first**: acceptance scenarios through the real edge with real SQLite and real JWTs, written before the code, named `TestA<NN>_<Behaviour>`, Given / When / Then in comments. Readability over DRY. Decode into the test's own structs.
- **Inner loop**: table-driven tests with `t.Parallel()` on the pure rules in `training`. The hot spots get the deepest tables: recap normalisation, the parser, position.
- **No mocks.** Real implementations everywhere. The parser and the set normaliser are fuzzed.
- **One journey test** mirrors `docs/qa-script.md`: import → read → record → correct → progression → skip → read → re-import.
- **Guards** (`docs/system-design.md` §11.3): migration immutability, import boundaries, tool-contract compatibility against the baseline frozen at the last tag.
- Tests must be simpler than the code they test. Don't export private functions to test them. Do test middleware; it runs on every request.

## Rules the build enforces

1. Migrations are additive. `0001_init.sql` and every later migration is immutable once committed (`TestMigrationsImmutable`). Need a change? New file.
2. Tools are never renamed or removed; contracts only widen (`TestToolContractsCompatible` after `v0.1.0`).
3. Shared vocabulary only grows. Every session output is `SessionOut`; every workout output has a nullable session.
4. `training` imports only the standard library (`TestImportBoundaries`).

## Conventions

- One error type, `training.Error{Code, Field, Message, Hint}`. Codes: `invalid_input`, `not_found`, `conflict`, `no_active_program`, `forbidden`, `internal`. Every hint is a next step an agent can take.
- Ids are `<prefix>_<26 base32 chars>` from UUIDv7: `usr mov prg wo prf set bw skp`. Wrong kind is `invalid_input`.
- Timestamps are UTC RFC3339 strings; dates are `YYYY-MM-DD`; never bind a `time.Time`.
- Sessions are identified by `(program_id, ordinal)`; week and day are labels. Inputs accept `{ordinal}` or `{week, day}`; outputs always carry all three.
- Writes: `preview_write` is read-only and returns the normalised record and effects; the write tool takes the same arguments and commits. No token.
- **The tools are the only way data changes** (decision 0014). The landing page at `/` explains; host-rendered widgets may display tool output; nothing outside the tools writes training data. Never add a form, endpoint or script that edits the database directly.
- Never log tokens, `Authorization` headers, profile bodies or notes.

## Commands

```
make check        gofmt, tidy-diff, vet, go fix diff, go test -race -shuffle=on, govulncheck   ← the definition of done
make lint         golangci-lint v2.14.0
make smoke        the real binary: /up, metadata, 401, tools/list count, CLI, clean SIGTERM
make golden       regenerate tool snapshots and goldens (review the diff)
make fuzz         30s per fuzz target
make run-dev      local server with a dev token, for agent QA through Claude Code
make deploy       build, upload, switch, restart, health-check by sha      make rollback SHA=<sha>
make provision    one-time server setup (orchestrator only)                make user-add SUBJECT=<sub> NAME=<name>
make logs         journalctl -f over SSH                                   make restore-check
make baseline     freeze the tool-contract baseline (at a tag)
```

## Gotchas learned so far

- (grown by slices; add one line each, newest last)
