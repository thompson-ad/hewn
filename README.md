# Hewn

An agent-first workout tracker. One Go binary serves MCP tools over HTTPS, backed by SQLite; Claude or ChatGPT is the interface. Hewn stores the user's program, their movements and what they actually did, returns facts, and never suggests loads or progression.

The MCP endpoint is `https://app.hewn.me/mcp`. The page at `https://app.hewn.me/` says how to connect.

## Where things are

| Path | What |
|---|---|
| `cmd/hewn` | `main` → `run()`: `serve`, `migrate`, `user add\|list\|remove`, `version` |
| `internal/training` | pure rules and types; standard library only |
| `internal/sqlite` | storage: the only `database/sql` user; migrations in `migrations/` |
| `internal/authn` | AuthKit JWT verification (Hewn is a resource server only) |
| `internal/mcpserver` | the edge: routes, tools, the embedded manual and landing page |
| `internal/hewntest`, `internal/acceptance` | the test DSL and the black-box scenarios |
| `deploy/`, `scripts/` | the systemd unit, Caddyfile, Litestream config; provision, deploy, remote ops, smoke |
| `docs/` | UX spec, system design, roadmap, build plan, progress ledger, decisions, runbook |

Start with `CLAUDE.md` (the guide for agents working on the code), then `docs/ux-spec.md` and `docs/system-design.md`.

## Develop

Go 1.27 (the toolchain in `go.mod` is fetched automatically).

```
make check     the definition of done: gofmt, tidy, vet, go fix, tests with -race, govulncheck
make lint      golangci-lint v2.14.0
make smoke     build and exercise the real binary
make run-dev   a local server with a dev token, for trying it from Claude Code
```

## Operate

`docs/runbook.md`: provisioning, deploys and rollbacks, backups and restores, enabling users, logs.
