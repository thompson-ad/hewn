# Hewn

An agent-first workout tracker. One Go binary serves MCP tools over HTTPS, backed by SQLite; Claude or ChatGPT is the interface. Hewn stores the user's program, their movements and what they actually did, returns facts, and never suggests loads or progression.

The MCP endpoint is `https://app.hewn.me/mcp`. The page at `https://app.hewn.me/` says how to connect. Hewn is invite-only: the owner enables each new account by its AuthKit id (`docs/runbook.md`, *Connect and enable a user*).

## What it does

Step 1 (design §0.2) is one user, one active program at a time, fixed-list strength programs in canonical markdown, and two hero operations: the session read before training and the recap after it. Sixteen tools, served in name order; the contract for each is design §7.4 and its snapshot is `internal/mcpserver/testdata/tools/<name>.json`.

| | Tools |
|---|---|
| Session read and history | `get_next_session`, `get_progression` |
| Recap and corrections | `record_workout`, `update_workout`, `delete_workout`, `get_workout`, `list_recent_workouts` |
| Programs | `import_program`, `get_program`, `skip_session` |
| Movements and library | `list_movements`, `search_library`, `link_movement` |
| Profile | `get_profile`, `update_profile` |
| Writes | `preview_write` shows what any of the seven write tools would store, without writing |

The agent manual (`internal/mcpserver/manual.md`) is the server's instructions and comes back with every session read: it holds the behavioural rules (confirm before every write, never volunteer loads, record unilateral work per side). Programs arrive as Hewn program markdown in one tool call (up to 1 MB). In practice the limit is how much the agent can write in one reply: about thirty weeks of three sessions once link-only columns are left out. Longer programs import a block of weeks at a time (decision 0036). What comes after step 1 is `docs/roadmap.md`.

## Where things are

| Path | What |
|---|---|
| `cmd/hewn` | `main` → `run()`: `serve`, `migrate`, `user add\|list\|remove`, `version` |
| `internal/training` | pure rules and types; standard library only |
| `internal/sqlite` | storage: the only `database/sql` user; migrations in `migrations/` |
| `internal/authn` | AuthKit JWT verification (Hewn is a resource server only) |
| `internal/mcpserver` | the edge: routes, tools, the embedded manual and landing page |
| `internal/hewntest`, `internal/acceptance` | the test DSL and the black-box scenarios |
| `deploy/`, `scripts/` | the systemd unit, Caddyfile, Litestream config; provision, deploy, remote ops, smoke, agent QA |
| `docs/` | UX spec, system design, roadmap, decision records, runbook, agent QA script, movement library schema |

Start with `CLAUDE.md` (the guide for agents working on the code), then `docs/ux-spec.md` and `docs/system-design.md`.

## Develop

Go 1.27 (the toolchain in `go.mod` is fetched automatically).

```
make check     the definition of done: gofmt, tidy, vet, go fix, tests with -race, govulncheck
make lint      golangci-lint v2.14.0
make smoke     build and exercise the real binary
make run-dev   a local server with a dev token, for trying it from Claude Code
make golden    regenerate tool snapshots and goldens; review the diff, it is the contract
```

The acceptance scenarios (`internal/acceptance`) run against the real HTTP edge with real JWTs and a real SQLite file; there are no mocks. `journey_test.go` is one user's first day end to end and mirrors `docs/qa-script.md`, which checks the same day with a real agent (in Claude, or locally with the `agent-qa` skill).

## Operate

`docs/runbook.md`: provisioning, deploys and rollbacks, backups and restores, enabling users, logs, agent QA, and freezing the tool contracts at a tag.
