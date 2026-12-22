# Hewn — agent guide

Hewn is an agent-first workout tracker: one Go binary serving MCP tools over HTTPS, backed by SQLite, with no UI of its own. The agent (Claude, ChatGPT) is the interface; the server stores facts and returns them, and never suggests loads or progression.

This file is loaded into every session, so it holds only what every session needs: where things are, the rules, the commands. Procedures live in `.claude/skills/`, test style in `.claude/rules/`, everything else in `docs/`. If this file disagrees with the code, the code is right and this file is a bug.

## Read in this order

1. `docs/ux-spec.md`: what the product does. Authoritative for behaviour.
2. `docs/system-design.md`: every technical decision. §0.2 says what is in step 1, §3 the layout, §7.4 the tool contract, §11 the tests.
3. `docs/roadmap.md`: what comes next, and §3, the three rules nobody breaks.
4. `docs/decisions/`: why things are the way they are. `docs/runbook.md`: how it runs in production.

## Architecture

Functional core, imperative shell. Packages are architectural roles; a feature is the file with the same name in each package (`programs.go` in `training`, `sqlite` and `mcpserver`). The full layout and import direction are design §3; the direction is enforced by `internal/arch`.

- `internal/training`: pure rules and types. Standard library only. No I/O; `now` is passed in.
- `internal/sqlite`: the only `database/sql` user. `*Tx` methods take `userID`. Migrations are additive and immutable.
- `internal/mcpserver`: the edge. `addTool` and `addWriteTool`, `preview_write`, the embedded manual, the landing page at `/`.
- `internal/hewntest` and `internal/acceptance`: the test DSL and the black-box scenarios.

A handler is thin: load snapshot → pure rule → save → shape output. To add or change a tool, use the `add-tool` skill; to check agent behaviour against the manual, `agent-qa`.

## Rules the build enforces

1. Migrations are additive and immutable once committed (`TestMigrationsImmutable`). Need a change? New file.
2. Tools are never renamed or removed; contracts only widen (`TestToolContractsCompatible`, after `v0.1.0`).
3. `training` imports only the standard library (`TestImportBoundaries`).
4. Every error an agent can see ends in a `Next:` hint unless `namesItsFix` lists it (`TestEveryErrorSaysWhatWillWork`).

## Rules the build cannot enforce

- The tools are the only way data changes (decision 0014). Never add a form, endpoint or script that edits the database directly.
- Descriptions describe; the manual instructs (decision 0015). A tool description never tells the model how to behave or when to call another tool.
- An output that names a session returns `SessionOut` (only `get_program`'s overview nests rows under their week); every workout output has a nullable session (roadmap §3).
- Timestamps are UTC RFC3339 strings and dates are `YYYY-MM-DD`. Never bind a `time.Time`.
- No mocks: real SQLite, real JWTs, the real HTTP edge. Scenarios are written before the code they prove.
- Never log tokens, `Authorization` headers, profile bodies or notes. Never print `~/.config/hewn/litestream.env`.

## Commands

```
make check        gofmt, tidy-diff, vet, go fix diff, go test -race -shuffle=on, govulncheck   ← the definition of done
make lint         golangci-lint v2.14.0                                    make build   linux/amd64 binary in build/
make smoke        the real binary: /up, landing page, metadata, 401, tools/list count, CLI, clean SIGTERM
make golden       regenerate tool snapshots and goldens (review the diff)  make fuzz   30s per fuzz target
make run-dev      local server with a dev token, for agent QA through Claude Code
make deploy       build, upload, switch, restart, health-check by sha      make rollback SHA=<sha>
make provision    one-time server setup                                    make user-add SUBJECT=<sub> NAME=<name>
make logs         journalctl -f over SSH    make restore-check    make baseline (freeze contracts, at a tag)    make migrate (dev db)
```

## Agent skills

### Issue tracker

GitHub Issues on `thompson-ad/hewn`, through the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

The five default roles, each label named for its role (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`). See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: `GLOSSARY.md` at the root (created when first needed) and decision records in `docs/decisions/`. See `docs/agents/domain.md`.

## Gotchas

Things that cost a session once and should not cost another. One line each, newest last. Capped at fifteen: prune at every tag.
- A nil `*training.Error` stored in an `error` is not nil. Return a literal `nil`, never a `*training.Error` variable that may be nil.
- `make check` fails on `go fix -diff` (modernize: embedded fields in composite literals, and more): run `go fix ./...` before it.
- A planned movement's name must be checked against the user's aliases on every path (`{create}`, import, recap `{name}`), or the commit fails as `internal` (0029).
