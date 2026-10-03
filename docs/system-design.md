# Hewn v1 — System Design (rev 2.1)

Status: build contract, rev 2.1, 2026-10-02.

Rev 2 re-derives the structure from how experienced Go developers build services in 2026. Legacy hewn's layout is not a reference. Rev 2.1 replaces Kamal and containers with systemd and Caddy (§10.4). §13 lists the research behind every change.

- Behaviour comes from `docs/ux-spec.md`, a verbatim copy of `track-any-program-ux-spec.md`. That document is authoritative for what the product does.
- This document fixes every technical decision.
- `docs/build-plan.md` says who builds what.

Rules for builders:
- Follow this document exactly.
- Where it is silent, choose the simplest behaviour consistent with the UX spec and report the choice.
- Where it contradicts the UX spec or reality (an SDK API differs, a fixture disagrees), stop that part and report it. Never resolve a conflict silently.

---

## 0. Decisions to review before building

| # | Decision | Where |
|---|---|---|
| 1 | Everything is called `hewn`. Repo `thompson-ad/hewn` (private), module `github.com/thompson-ad/hewn`, binary, system user and systemd service `hewn`, database `hewn.db`. The legacy repo becomes `hewn-legacy` and is archived. | §3 |
| 2 | One static Go binary with SQLite, run by systemd on the existing droplet, with Caddy in front for HTTPS. No containers anywhere. The MCP endpoint is `https://app.hewn.me/mcp`. | §1, §10 |
| 3 | WorkOS AuthKit is the OAuth authorization server. Hewn is only a resource server: it verifies JWTs with `golang-jwt` and `keyfunc`, and allowlists users with `hewn user add`. Legacy hewn's own OAuth server is not ported. | §9 |
| 4 | Litestream, installed from its official `.deb`, runs as its own systemd service under the same user as the app and streams the database to Cloudflare R2. A snapshot is taken before any migration. | §10 |
| 5 | Writes are two-phase, and the host only prompts on the commit. The read-only `preview_write` tool normalises a write and returns a confirm token. Write tools *require* that token and commit only the previewed record. A token can be used once: replaying it returns the original result. | §6 |
| 6 | Programs arrive as canonical markdown. The agent converts other formats into it. The app parses deterministically and keeps the submitted text. | §5.2 |
| 7 | Gym equipment is a parameter of the morning read. The profile stays opaque text (UX §9). | §7.4 |
| 8 | Substitutes are same-family alternatives the gym supports, capped at 8 with the total reported. If the family has no other member the read says so, and `search_library` filters by `movement_pattern`. | §7.4 |
| 9 | The morning read returns only the library fields the UX spec relies on. Coaching heuristics appear only in `search_library`. | §7.4 |
| 10 | The app computes swap proposals (the third occurrence). The agent judges recurring notes. Declines are recorded with `dismiss_proposal`. | §5.6 |
| 11 | Every workout answers a session of the active program. Extra work is an *added* performance. | §5.5 |
| 12 | For unilateral slots, "3 × 8–10" means three sets per side. | §5.5 |
| 13 | Import continues history. A document name that matches a library entry resolves to the user's existing movement linked to it, if there is exactly one. | §5.1 |
| 14 | Programs are immutable and never deleted. Promoting a swap is the only edit, and only touches uncompleted sessions. | §5.3, §5.7 |
| 15 | Each set's load carries its own unit. "Today" is the current date in the profile's timezone. | §5.8 |
| 16 | Deleting a workout also deletes the bodyweight entry recorded with it. | §5.5 |
| 17 | **Six packages, organised by role, with features as files.** A pure domain core (`training`) sits under an imperative shell (`mcpserver`). Dependencies are passed explicitly: no service locator, no DI framework, and no interface until a second implementation exists. | §3 |
| 18 | **Hand-written SQL** through `database/sql`, all of it in one `sqlite` package, with a writer handle and a reader pool. No sqlc, no ORM. | §3, §10.3 |
| 19 | **24 tools.** Reads are consolidated, there is one generic preview, and `tools/list` is served sorted by name (the SDK's behaviour). | §7.4 |
| 20 | **Deploys are a script, not a platform.** `scripts/deploy.sh` does the whole deploy, rolling back if the health check fails:<br>1. cross-compiles the binary<br>2. uploads it as a new release<br>3. switches a symlink and restarts the service<br>4. checks health<br><br>Only one process ever opens the database. Kamal was evaluated and dropped (§13). | §10.4 |

---

## 1. Shape

```
Claude / ChatGPT  (web, desktop, mobile)
   │  MCP over HTTPS — Streamable HTTP, stateless (2026-07-28 and 2025-x clients)
   │  Authorization: Bearer <JWT from AuthKit>  ◄──── OAuth 2.1 sign-in (PKCE, CIMD/DCR) ──── WorkOS AuthKit
   ▼
app.hewn.me ── Caddy (automatic HTTPS; holds requests while hewn restarts) ── DigitalOcean droplet
   │  reverse_proxy 127.0.0.1:8080
   ├── hewn.service  (systemd; user hewn; /opt/hewn/current/hewn serve; listens on loopback only)
   │      RequireBearerToken → mcp server (recover/log middleware) → tool handler
   │      handler: db.Read/db.Write → load → pure training rules → (confirm) → save
   │      /var/lib/hewn/hewn.db  (WAL)  ◄──────────┐
   └── litestream.service  (systemd; user hewn) ───┘── WAL ──► Cloudflare R2 (hewn-backups)

Deploys: laptop cross-compiles → uploads /opt/hewn/releases/<sha> → switches the `current` symlink
         → systemctl restart hewn → health check → automatic rollback on failure.
```

---

## 2. Stack and versions

| Concern | Choice |
|---|---|
| Go | `go 1.27.1` in `go.mod`, which implies the toolchain. Hewn is an application, so the `go` line is the version we write against. It sets the language level, the GODEBUG defaults, the `stdversion` vet check (run by `go test` since 1.27), and which modernizers `go fix` applies. Every build, local or CI (`go-version-file: go.mod`), uses that toolchain; `GOTOOLCHAIN=auto` downloads it. There is no second place for the version to drift. |
| MCP | `github.com/modelcontextprotocol/go-sdk` v1.8.0: packages `mcp`, `auth` and `oauthex`, plus `github.com/google/jsonschema-go` v0.4.3 (already an SDK dependency) for enum schemas. |
| SQLite | `modernc.org/sqlite` v1.60.1 (pure Go, driver name `sqlite`). It requires go ≥ 1.26 and pins `modernc.org/libc` v1.77.1. |
| JWT | `github.com/golang-jwt/jwt/v5` v5.3.1 (already an SDK dependency) and `github.com/MicahParks/keyfunc/v3` v3.8.2. |
| Test assertions | The standard `testing` package plus `github.com/google/go-cmp` v0.7.0 (already an SDK dependency). No testify. |
| Standard library features in use | `uuid` (NewV7, 1.27); `encoding/json` (the v1 API on the v2 engine, 1.27); ServeMux method and wildcard patterns; `log/slog`; `embed`; `time/tzdata`; `cmp.Or`; `errors.AsType` (1.26); `new(expr)` (1.26); struct-literal keys through embedded fields (1.27); `strings.Lines` and `CutLast`; `sync.OnceValues`; `signal.NotifyContext` with cause (1.26); `testing/synctest` with `httptest.NewTestServer` (1.27); `T.Context` and `T.ArtifactDir`. |
| Tooling (kept out of `go.mod`) | golangci-lint v2.14.0 (binary, or `go run …@v2.14.0`); govulncheck v1.8.0 via `go run golang.org/x/vuln/cmd/govulncheck@v1.8.0`; `go fix` modernizers; `go mod tidy -diff`. Ops checks: shellcheck, `caddy validate` and `systemd-analyze verify`, run through throwaway containers when not installed locally (§10.7). Docker is a development convenience only; nothing in production uses containers. |
| Artifact | A static Linux binary: `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o build/hewn ./cmd/hewn`. Go stamps the commit into the binary automatically, and `debug.ReadBuildInfo` reads it back for `hewn version` and `/up`. Deploys refuse a dirty tree. |
| Runtime and deploy | systemd on the existing Ubuntu droplet. Caddy 2.11, from its official apt repository, handles HTTPS automatically. `scripts/provision.sh` (idempotent) and `scripts/deploy.sh` run over SSH. No Docker, registry or Ruby. |
| Backups | Litestream 0.5.17 from its official `.deb`, checked against a SHA-256 pinned in the repo (from the release's `checksums.txt`). It runs as a systemd service streaming to Cloudflare R2. |
| Authorization server | WorkOS AuthKit (hosted). |

**Direct dependencies:** the go-sdk, modernc sqlite and keyfunc. golang-jwt, go-cmp and jsonschema-go come along through the SDK already. Nothing else is added without integrator approval.

**SDK v1.8.0 facts, verified in the source.** Builders must still run `go doc` on the pinned SDK before writing edge code.

- **Tools**
  - `tools/list` is served **sorted by tool name**, not in registration order.
  - `mcp.AddTool[In,Out]` infers both schemas.
  - The SDK validates input before the handler runs.
  - A struct field is **required unless tagged `omitempty` or `omitzero`**.
  - The `jsonschema:"…"` tag sets only the description.
  - Structs get `additionalProperties: false`.
  - Enums need `jsonschema.For[T](&jsonschema.ForOptions{TypeSchemas: …})`, with the result set on `Tool.InputSchema` and `Tool.OutputSchema`.
- **Results and errors**
  - `Out` becomes `structuredContent`. If `Content` is left unset, the SDK adds a JSON text block.
  - A plain returned `error` becomes `isError: true` text.
  - A returned `*jsonrpc.Error`, or any output-schema validation failure, becomes a **protocol error**. Never return the former, and keep output schemas truthful.
  - A nullable enum (a pointer to an enum type) must list `null` among its enum values, otherwise output validation fails.
- **Annotations:** `ReadOnlyHint` and `IdempotentHint` are `bool`. `DestructiveHint` and `OpenWorldHint` are `*bool`, and **nil means true**.
- **Middleware:** the SDK does **not** recover panics (handlers run on jsonrpc2 goroutines). `Server.AddReceivingMiddleware` wraps every method on the handler's goroutine; use it for recovery and logging.
- **Streamable HTTP**
  - `mcp.NewStreamableHTTPHandler(getServer func(*http.Request) *mcp.Server, opts *mcp.StreamableHTTPOptions)`.
  - With `Stateless: true`: no session id, GET and DELETE return 405, and the server can't send requests to the client.
  - Only stateless handlers accept 2026-07-28 clients. 2025-x clients still `initialize` and work.
  - Further options: `MaxRequestBodyBytes` and `PropagateRequestCancellation`.
- **Auth**
  - `auth.RequireBearerToken(verifier, opts)` returns 401 **only** for errors wrapping `auth.ErrInvalidToken`; any other error becomes a 500.
  - It re-checks `exp` with `opts.ClockSkew`, which defaults to 0.
  - Inside a tool, read the identity from `req.Extra.TokenInfo`, which is nil over in-memory transports.
  - `auth.ProtectedResourceMetadataHandler` serves RFC 9728 metadata.

---

## 3. Architecture and layout

**Principles**

- **Packages are architectural roles; features are files inside them.** The roles are core, adapters and edge.
- **Functional core, imperative shell.** All product rules are pure functions in `training`. A tool handler loads a snapshot, calls a rule, and saves the outcome in one transaction.
- **Explicit wiring.** `main` calls `run(ctx, args, getenv, stdout, stderr) error`, and `mcpserver.New(...)` takes every dependency as an argument. `routes.go` lists every route.
- **Interfaces only at the consumer, and only when needed.** The one used is the SDK's `auth.TokenVerifier` function type. Tests run against real SQLite and real JWTs: no mocks, and no repository interfaces.
- **One error type**, `training.Error`. It is translated at the storage edge (`sql.ErrNoRows` becomes `not_found`) and rendered at the MCP edge.
- **Standard library first.** Each dependency in §2 replaces something we would otherwise have to write and secure ourselves.

```
hewn/
├── cmd/hewn/main.go                    F   main → run(); serve | migrate | user add|list|remove | version
├── internal/
│   ├── training/                       pure domain — imports stdlib only (incl. uuid)
│   │   ├── training.go                 F   package doc; vocabulary types + JSON tags (§7.3); enums; SessionRef
│   │   ├── errors.go                   F   Error{Code, Field, Message, Hint}, codes, constructors
│   │   ├── ids.go                      F   NewID(kind) = prefix + base32(uuid.NewV7()); CheckID(kind, s)
│   │   ├── names.go                    F   Key(); name resolution (§5.1) over loaded snapshots; candidates
│   │   ├── library.go, library.json    F   embedded library (§5.9): indexes, Search, UsableWith, Brief
│   │   ├── position.go                 F   completion + next session (§5.4)
│   │   ├── proposals.go                F   pending swaps + recent-note selection (§5.6)
│   │   ├── movements.go                S1  create / link / alias / merge rules (§5.7)
│   │   ├── programs.go                 S2  import plan, resume point, skip + promote rules (§5.3, §5.7)
│   │   ├── recap.go                    S3  recap normalisation (§5.5)
│   │   ├── today.go                    S4  morning-read assembly: equipment check, alternatives (§7.4)
│   │   └── profile.go                  S5  replace/append, units, timezone (§5.7)
│   ├── programdoc/                     S2  canonical markdown → Document, line-numbered problems (§5.2); golden + fuzz tests
│   ├── sqlite/                         the only database/sql user
│   │   ├── sqlite.go                   F   Open (writer + reader pool), DB.Read / DB.Write, Tx, Close
│   │   ├── migrate.go, migrations/     F   user_version migrator, pre-migration snapshots, 0001_init.sql
│   │   ├── shared.go                   F   loaders several features use: user+profile, movement briefs, aliases,
│   │   │                                    active program + session states, swap counts, recent notes, dismissals,
│   │   │                                    confirmations, app secret
│   │   ├── movements.go                S1
│   │   ├── programs.go                 S2
│   │   ├── workouts.go                 S3
│   │   ├── history.go                  S4  last performances, progression
│   │   ├── profile.go                  S5
│   │   └── sqlitetest/                 F   migrated template copied per test (sync.OnceValues + VACUUM INTO); seeders
│   ├── confirm/                        F   canonical JSON, HMAC Sign/Verify, ErrInvalid (§6)
│   ├── authn/                          F   AuthKit verifier (golang-jwt + keyfunc) → *auth.TokenInfo; dev-token guard (§9)
│   │   └── authntest/                  F   test issuer: JWKS server + token minting
│   ├── mcpserver/
│   │   ├── server.go                   F   Config; New(cfg, db, lib, verifier, now, log) http.Handler
│   │   ├── routes.go                   F   every route (§10.2)
│   │   ├── middleware.go               F   HTTP request log; MCP receiving middleware: recover, log
│   │   ├── tool.go                     F   addTool / addWriteTool (kinds → annotations, schemas incl. null-aware enums,
│   │   │                                    user resolution, error rendering); preview_write dispatcher (§6)
│   │   ├── manual.go, manual.md        F   embedded manual (§8); get_manual
│   │   ├── movements.go                S1  list_movements, search_library, create_movement, link_movement, add_alias, merge_movements
│   │   ├── programs.go                 S2  stage_program_import, import_program, get_program, skip_session, promote_swap
│   │   ├── workouts.go                 S3  record_workout, update_workout, delete_workout, get_workout, list_recent_workouts, record_bodyweight
│   │   ├── today.go                    S4  get_next_session
│   │   ├── history.go                  S4  get_progression
│   │   ├── profile.go                  S5  get_profile, update_profile, dismiss_proposal
│   │   ├── testdata/tools/<name>.json      per-tool contract snapshot, owned by whoever owns the tool
│   │   └── mcpservertest/              F   Start(t, …): production server on httptest + authntest issuer + sqlitetest DB;
│   │                                        Client (SDK client, bearer token, chosen protocol version); Call/Preview/Commit
│   └── acceptance/                     S7  black-box tests (test files only), with their own result structs
├── testdata/programs/30-training-weeks/      F   index.md + week-01…30.md
├── Makefile, .golangci.yml                   F   `make check` is everyone's definition of done
├── deploy/hewn.service, deploy/litestream-override.conf, deploy/Caddyfile,
│   deploy/litestream.yml, deploy/hewn.env                                  S6   server config (§10.4), installed by provision.sh
├── scripts/provision.sh, scripts/deploy.sh, scripts/remote.sh, scripts/smoke.sh,
│   scripts/ops-check.sh, .github/workflows/ci.yml                          S6   Makefile ops targets only call these
├── docs/ux-spec.md, docs/movement-schema.md, docs/system-design.md, docs/build-plan.md     F (copied)
└── docs/runbook.md, docs/qa-script.md, README.md                                         S6
```

- **Import direction**:
  - `cmd → mcpserver → {sqlite, programdoc, confirm, training}`
  - `sqlite → training`
  - `authn` and `programdoc` import nothing internal; `training` imports nothing internal
  - `cmd` hands `authn`'s verifier to `mcpserver` as an `auth.TokenVerifier`, so `mcpserver` never imports `authn`
- **File ownership**: every `F` file is written in Phase 0. Every `S` file is created as a compiling stub in Phase 0 and replaced by its owner in Phase 1 (build plan §4–§5).
- **Prefix rule**: within a shared package, unexported identifiers and test names in slice files carry the feature prefix (`recapSides`, `TestRecap…`), so merging never produces "redeclared" errors.

**Sources** (master copies in `~/code/specs/hewn/`; the repo copies are canonical once committed):
- `track-any-program-ux-spec.md` → `docs/ux-spec.md`, unchanged.
- `hewn-system-design.md` → `docs/system-design.md`; `hewn-build-plan.md` → `docs/build-plan.md`.
- `movement_library.json` → `internal/training/library.json`.
- `movement_schema.md` → `docs/movement-schema.md`.
- `30-training-weeks/*` → `testdata/programs/30-training-weeks/`.

These are copied and committed before the build starts (build plan §2). Phase 0 verifies they're present and unchanged; it doesn't copy them again.

---

## 4. Data model

The full DDL lives in `internal/sqlite/migrations/0001_init.sql`.

**Conventions**

- **Every table is `STRICT`.** Tables with composite primary keys and small rows are also `WITHOUT ROWID`.
- **Ids** are text: a kind prefix plus 26 characters of lowercase base32 of a UUIDv7 (§7.2).
- **Timestamps** are fixed-width UTC `time.RFC3339`, e.g. `2026-10-01T06:12:00Z`. Every `*_at` column has `CHECK (<col> GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')`.
- **Local dates** are `YYYY-MM-DD`. Every date column has `CHECK (<col> GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]')`.
- **Never bind a `time.Time`.** Format it first; modernc would store `Time.String()`.
- **Extensible enums** (measure units, deviation reasons, load units) are validated in Go, not with `CHECK`. Fixed ones use `CHECK`.
- **Every query filters by user**, either directly or through an owned parent. Every exported `sqlite` method takes `userID` explicitly.
- **The schema version is `PRAGMA user_version`.** There is no migrations table.

```sql
CREATE TABLE app_secrets (
  name       TEXT PRIMARY KEY,                 -- 'confirm_hmac_key'
  value      BLOB NOT NULL,
  created_at TEXT NOT NULL CHECK (created_at GLOB '…Z')        -- the RFC3339 GLOB above
) STRICT;

CREATE TABLE users (
  id           TEXT PRIMARY KEY,               -- usr_
  auth_subject TEXT NOT NULL UNIQUE,           -- AuthKit user id = JWT "sub"
  display_name TEXT NOT NULL,
  created_at   TEXT NOT NULL CHECK (created_at GLOB '…Z')
) STRICT;

CREATE TABLE profiles (
  user_id    TEXT PRIMARY KEY REFERENCES users(id),
  units      TEXT NOT NULL DEFAULT 'kg',       -- 'kg' | 'lb'
  timezone   TEXT NOT NULL DEFAULT 'UTC',      -- IANA zone name
  body       TEXT NOT NULL DEFAULT '',         -- opaque markdown (UX §3 Profile)
  updated_at TEXT NOT NULL CHECK (updated_at GLOB '…Z')
) STRICT;

CREATE TABLE movements (
  id          TEXT PRIMARY KEY,                -- mov_
  user_id     TEXT NOT NULL REFERENCES users(id),
  name        TEXT NOT NULL,
  library_id  TEXT,                            -- library slug; NULL = unlinked; never an identity (UX §9)
  rep_unit    TEXT NOT NULL,                   -- 'reps' | 'seconds'
  laterality  TEXT NOT NULL CHECK (laterality IN ('bilateral','unilateral','alternating')),
  merged_into TEXT REFERENCES movements(id),   -- set when merged away; such rows are hidden everywhere
  created_at  TEXT NOT NULL CHECK (created_at GLOB '…Z')
) STRICT;
CREATE INDEX movements_by_user    ON movements(user_id);
CREATE INDEX movements_by_library ON movements(user_id, library_id);

CREATE TABLE movement_aliases (                -- every name that resolves to a movement, incl. its own
  user_id     TEXT NOT NULL REFERENCES users(id),
  alias_key   TEXT NOT NULL,                   -- training.Key(alias), §5.1
  alias       TEXT NOT NULL,
  movement_id TEXT NOT NULL REFERENCES movements(id),
  created_at  TEXT NOT NULL CHECK (created_at GLOB '…Z'),
  PRIMARY KEY (user_id, alias_key)
) STRICT, WITHOUT ROWID;
CREATE INDEX aliases_by_movement ON movement_aliases(movement_id);

CREATE TABLE programs (
  id              TEXT PRIMARY KEY,            -- prg_
  user_id         TEXT NOT NULL REFERENCES users(id),
  title           TEXT NOT NULL,
  source_document TEXT NOT NULL,               -- submitted markdown, byte-for-byte (UX §9)
  resume_week     INTEGER NOT NULL,            -- sessions before (resume_week, resume_day) are completed
  resume_day      INTEGER NOT NULL,
  is_active       INTEGER NOT NULL CHECK (is_active IN (0,1)),
  library_version TEXT NOT NULL,
  created_at      TEXT NOT NULL CHECK (created_at GLOB '…Z')
) STRICT;
CREATE UNIQUE INDEX one_active_program ON programs(user_id) WHERE is_active = 1;

CREATE TABLE program_weeks (
  program_id TEXT NOT NULL REFERENCES programs(id),
  week       INTEGER NOT NULL CHECK (week > 0),
  title      TEXT,
  notes      TEXT,
  PRIMARY KEY (program_id, week)
) STRICT, WITHOUT ROWID;

CREATE TABLE sessions (
  program_id TEXT NOT NULL,
  week       INTEGER NOT NULL,
  day        INTEGER NOT NULL CHECK (day > 0),
  ordinal    INTEGER NOT NULL,                 -- 1..N in program order (week, day)
  title      TEXT,
  PRIMARY KEY (program_id, week, day),
  UNIQUE (program_id, ordinal),
  FOREIGN KEY (program_id, week) REFERENCES program_weeks(program_id, week)
) STRICT, WITHOUT ROWID;

CREATE TABLE slots (
  program_id    TEXT NOT NULL,
  week          INTEGER NOT NULL,
  day           INTEGER NOT NULL,
  position      INTEGER NOT NULL CHECK (position > 0),
  movement_id   TEXT NOT NULL REFERENCES movements(id),
  document_name TEXT NOT NULL,                 -- exercise name as written
  sets          INTEGER NOT NULL CHECK (sets BETWEEN 1 AND 20),
  min_value     INTEGER NOT NULL CHECK (min_value > 0),
  max_value     INTEGER NOT NULL CHECK (max_value >= min_value),
  unit          TEXT NOT NULL,                 -- 'reps' | 'seconds'
  PRIMARY KEY (program_id, week, day, position),
  FOREIGN KEY (program_id, week, day) REFERENCES sessions(program_id, week, day)
) STRICT, WITHOUT ROWID;
CREATE INDEX slots_by_movement ON slots(movement_id);

CREATE TABLE session_skips (
  id         TEXT PRIMARY KEY,                 -- skp_
  program_id TEXT NOT NULL,
  week       INTEGER NOT NULL,
  day        INTEGER NOT NULL,
  reason     TEXT,
  created_at TEXT NOT NULL CHECK (created_at GLOB '…Z'),
  UNIQUE (program_id, week, day),
  FOREIGN KEY (program_id, week, day) REFERENCES sessions(program_id, week, day)
) STRICT;

CREATE TABLE workouts (
  id           TEXT PRIMARY KEY,               -- wo_
  user_id      TEXT NOT NULL REFERENCES users(id),
  program_id   TEXT NOT NULL,                  -- session referenced by position (UX §9)
  week         INTEGER NOT NULL,
  day          INTEGER NOT NULL,
  performed_on TEXT NOT NULL CHECK (performed_on GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
  gym          TEXT NOT NULL,
  notes        TEXT,
  created_at   TEXT NOT NULL CHECK (created_at GLOB '…Z'),
  updated_at   TEXT NOT NULL CHECK (updated_at GLOB '…Z'),
  FOREIGN KEY (program_id, week, day) REFERENCES sessions(program_id, week, day)
) STRICT;
CREATE INDEX workouts_by_user_date ON workouts(user_id, performed_on);
CREATE INDEX workouts_by_session   ON workouts(program_id, week, day);

CREATE TABLE performances (
  id                     TEXT PRIMARY KEY,     -- prf_
  workout_id             TEXT NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
  position               INTEGER NOT NULL,
  slot_position          INTEGER,              -- NULL for 'added'
  status                 TEXT NOT NULL CHECK (status IN ('done','swapped','dropped','added')),
  movement_id            TEXT REFERENCES movements(id),   -- performed; NULL only for 'dropped'
  prescribed_movement_id TEXT REFERENCES movements(id),   -- slot's movement when recorded; NULL for 'added'
  reason                 TEXT,                 -- required unless 'done' (validated in Go)
  notes                  TEXT,
  UNIQUE (workout_id, position),
  CHECK ((status = 'dropped') = (movement_id IS NULL)),
  CHECK ((status = 'added')   = (slot_position IS NULL)),
  CHECK ((status = 'added')   = (prescribed_movement_id IS NULL))
) STRICT;
CREATE INDEX performances_by_movement   ON performances(movement_id);
CREATE INDEX performances_by_prescribed ON performances(prescribed_movement_id);

CREATE TABLE sets (
  id             TEXT PRIMARY KEY,             -- set_
  performance_id TEXT NOT NULL REFERENCES performances(id) ON DELETE CASCADE,
  position       INTEGER NOT NULL,
  side           TEXT NOT NULL CHECK (side IN ('left','right','none')),
  value          REAL NOT NULL CHECK (value >= 0),   -- reps or seconds actually done
  unit           TEXT NOT NULL,                -- measure unit (UX §9): 'reps' | 'seconds' today
  load           REAL,                         -- external load: NULL not recorded, 0 unloaded, <0 assisted
  load_unit      TEXT,                         -- 'kg' | 'lb'; NULL iff load IS NULL
  notes          TEXT,
  UNIQUE (performance_id, position),
  CHECK ((load IS NULL) = (load_unit IS NULL))
) STRICT;

CREATE TABLE bodyweight_entries (
  id          TEXT PRIMARY KEY,                -- bw_
  user_id     TEXT NOT NULL REFERENCES users(id),
  measured_on TEXT NOT NULL CHECK (measured_on GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
  value       REAL NOT NULL CHECK (value > 0),
  unit        TEXT NOT NULL,                   -- 'kg' | 'lb'
  workout_id  TEXT REFERENCES workouts(id) ON DELETE CASCADE,
  created_at  TEXT NOT NULL CHECK (created_at GLOB '…Z')
) STRICT;
CREATE INDEX bodyweight_by_user    ON bodyweight_entries(user_id, measured_on);
CREATE INDEX bodyweight_by_workout ON bodyweight_entries(workout_id);   -- cascade deletes

CREATE TABLE proposal_dismissals (
  id         TEXT PRIMARY KEY,                 -- dis_
  user_id    TEXT NOT NULL REFERENCES users(id),
  kind       TEXT NOT NULL,                    -- 'promote_swap' | 'profile_note'
  key        TEXT NOT NULL,                    -- 'mov_A>mov_B' | Key(note)
  created_at TEXT NOT NULL CHECK (created_at GLOB '…Z'),
  UNIQUE (user_id, kind, key)
) STRICT;

CREATE TABLE program_imports (                 -- staged documents awaiting import_program
  id              TEXT PRIMARY KEY,            -- imp_
  user_id         TEXT NOT NULL REFERENCES users(id),
  title           TEXT NOT NULL,
  source_document TEXT NOT NULL,
  parsed_json     TEXT NOT NULL CHECK (json_valid(parsed_json)),
  created_at      TEXT NOT NULL CHECK (created_at GLOB '…Z'),
  expires_at      TEXT NOT NULL CHECK (expires_at GLOB '…Z')   -- +24h; expired rows purged on every stage/import
) STRICT;

CREATE TABLE confirmations (                   -- single-use confirm tokens + idempotent replay (§6)
  token_mac     TEXT PRIMARY KEY,
  user_id       TEXT NOT NULL REFERENCES users(id),
  tool          TEXT NOT NULL,
  response_json TEXT NOT NULL CHECK (json_valid(response_json)),
  created_at    TEXT NOT NULL CHECK (created_at GLOB '…Z')    -- purged after 7 days on each commit
) STRICT;
```

(`'…Z'` abbreviates the RFC3339 GLOB given in the conventions. Write it in full in the DDL.)

---

## 5. Domain rules

All rule functions live in `training` and are **pure**:
- Their inputs are snapshots loaded by `sqlite`, plus `now`.
- Their outputs are decisions, normalised records or `*training.Error`.
- They do no I/O and never call `time.Now()`.

### 5.1 Names, aliases and resolution

**`Key(s)`** normalises a name in these steps:
1. Map `–` `—` `‐` `−` to `-`, and `×` to `x`.
2. Lowercase it, using Unicode-aware lowercasing.
3. Trim it.
4. Collapse runs of whitespace into one space.

Aliases are unique per user by key. A movement's own name is inserted as an alias when it is created.

**Resolving a name** for user U:
1. If an alias key matches, resolve to that movement. Status `alias`.
2. Otherwise, find a library entry L whose `Key(name)` or `Key(source_name)` equals the key. Then count U's live movements with `library_id = L.id`:
   - exactly one: resolve to it. Status `library_linked_movement`.
   - none: status `library_new`. On commit, create a movement named `L.name`, linked to L, taking `rep_unit` and `laterality` from L.
   - more than one: status `ambiguous`.
3. Otherwise the status is `unresolved`.

**Candidates** for an ambiguous or unresolved name are up to 5 of U's movements and up to 5 library entries. Rank them by the Jaccard similarity of the word tokens of their keys, require a score of at least 0.2, and break ties by name. The ranking is deterministic.

### 5.2 Program documents (canonical markdown)

The agent converts any input into this grammar (the manual carries a short version). The reference program already conforms.

```markdown
# Optional Program Title            ← first H1 that is not a week header (used if no title param)

# Week 1                            ← week header: #, ## or ### + "Week" + number (zero-padding ok)
_Week notes: any non-table text before the first day header._

## Day 1 — Push / Pull · Bench focus   ← day header: up to #### + "Day" + number, optional separator + title
| # | Exercise           | Sets × Reps | Demo |
|---|--------------------|-------------|------|
| 1 | Pull Up            | 3 × 5–8     | …    |
| 2 | Side Plank         | 2 × 30–45 s | …    |
```

Parsing (`programdoc.Parse(src string) (Document, []Problem)`, pure):
- **Lines** come from `strings.Lines`, processed in order, tracking the current week and day.
- **Week header**: `^#{1,3}\s*week\s+0*(\d+)\b(.*)$`, case-insensitive. Its title is the trimmed remainder, or `Week N`.
- **Day header**: `^#{1,4}\s*day\s+0*(\d+)\b\s*[—–:-]?\s*(.*)$`, case-insensitive. The session title is the remainder, or null if it's empty.
- **Week notes**: non-blank, non-table lines between a week header and its first day header, joined with newlines, with wrapping `_` and `*` stripped. Text inside a day section stays in the source document but is not structured. That covers supersets, tempo and coach notes (UX §5.1).
- **Tables** are runs of lines starting with `|`:
  - Row 1 is the header and row 2 the separator.
  - The name column is the first header containing `exercise`, `movement` or `lift`, or equal to `name`.
  - The prescription column is the first header containing `sets`, `reps`, `prescription` or `dose`.
  - A table missing either column, or outside a day section (for example the index table), is ignored with a warning that gives its line.
- **Name cell**: replace `[text](url)` with `text`, strip `*`, `_` and backticks, then trim.
- **Prescription cell**: lowercase and trim it, then match `^(\d+)\s*[x×*]\s*(\d+)(?:\s*[-–—]\s*(\d+))?\s*(s|sec|secs|second|seconds)?\.?\s*(?:(?:each|per)\s+(?:side|leg|arm)|/\s*(?:side|leg|arm))?$`.
  - This gives sets, min, max (equal to min if absent) and unit: seconds if the suffix is present, otherwise reps.
  - A per-side suffix is accepted and ignored, because laterality comes from the movement.
- **Errors** are collected in full, each with a line number:
  - an unparseable prescription
  - an empty name
  - a duplicate week, or a duplicate day within a week
  - a week without days, or a day without slots
  - no weeks at all
  - sets outside 1–20, reps outside 1–200, or seconds outside 1–3600
  - a document over 1,000,000 bytes
- **Program order**: sessions sorted by (week, day) and numbered 1..N.
- **Reference fixture facts** (assert these in the golden test):

  | Fact | Value |
  |---|---|
  | Files | 31 (index.md + 30 weeks), concatenated index first |
  | Weeks / sessions / slots | 30 / 90 / 540 |
  | Unique names | 105, all exact library matches |
  | Seconds-unit slots | 24 |
  | Week notes | Every week reads `Perform in the order listed. Rest 2–3 min after the big lifts, ~90 s after everything else.` |
  | Week 1, Day 3, slot 6 | `Side Plank`, 2 × 30–45 seconds |
  | Index table | ignored with one warning |
- **Fuzz targets** `FuzzParse` and `FuzzPrescription` are seeded with the 31 fixture files and every error case. They must hold these properties:
  - no panics
  - the same input always gives the same result
  - every problem's line number lies within the document
  - accepted documents respect the bounds
  - ordinals run 1..N

### 5.3 Import

**`stage_program_import`** (single-phase)
1. Parse the document (§5.2). On any error, return `invalid_input` listing every problem.
2. Resolve each unique name (§5.1).
3. Store a `program_imports` row that expires in 24 hours, purging expired rows first.
4. Return a structural summary (UX §5.1 step 3), the problem names with their candidates, and the active program's progress, so the agent can ask where the user is.

**`import_program`** (two-phase, §6)
- Load the staged import. It must belong to the user and not have expired.
- Validation:
  - Every `ambiguous` or `unresolved` name needs a resolution. Resolutions may also override any other name.
  - A resolution is a `MovementRef` (§7.3): `{id}`, `{name}` (must resolve by alias), or `{create:{…}}` (validated as in `create_movement`).
  - If a document name's key already aliases a *different* movement from the one resolved, return `conflict`, suggesting `merge_movements` or a different resolution.
  - `resume_at` must be a session in the document. It defaults to the first session.
- **Effects**:
  - movements to create, broken down as linked or unlinked
  - aliases to add: every document name points at its resolved movement
  - the active program being replaced, with its completed count; history is kept
  - the resume point and how many sessions it marks complete
- **Warnings**: a slot's unit differs from its movement's `rep_unit`.
- **Commit**, in one transaction:
  1. Create the movements, each with its own-name alias.
  2. Add the document-name aliases.
  3. Deactivate the old active program.
  4. Insert the program, its weeks, sessions and slots, with `library_version`.
  5. Delete the staged import.

### 5.4 Position (UX §6)

- **Active program**: the user's program with `is_active = 1`. There is at most one.
- **Completed session**: true if any of these hold:
  - a workout by the user references (program_id, week, day)
  - a skip exists for it
  - its ordinal is lower than the ordinal of (resume_week, resume_day)
- **Overview status** precedence: `completed` (has a workout), then `skipped`, then `before_resume`, then `pending`.
- **Next**: the uncompleted session with the lowest ordinal. If there is none, the program is complete.
- No date, calendar or elapsed time affects position.

### 5.5 Workouts: normalising a recap (`record_workout`, `update_workout`)

The input is a `WorkoutIn` (§7.3), normalised in this order:

1. **Session**: `session` must be in the active program. Otherwise return `no_active_program` or `not_found`.
2. **Date**: `performed_on` defaults to today in the profile's timezone. It must be on or before today.
3. **Gym**: `gym` is required, non-empty after trimming.
4. **Performances**, in input order (`position` = index + 1):

   | status | slot | movement | reason | sets |
   |---|---|---|---|---|
   | `done` | required | optional; if given it must be the slot's movement | — | ≥ 1 |
   | `swapped` | required | required, and different from the slot's movement | required | ≥ 1 |
   | `dropped` | required | must be absent | required | must be absent |
   | `added` | must be absent | required | required | ≥ 1 |

   - Each slot appears at most once.
   - **Every slot of the session must appear.** The error lists each missing slot by position and document name.
   - **Movement refs** resolve per §5.1. An id must belong to the user and not be merged. A `{create}` is planned and validated like `create_movement`, but created only on commit.
   - **Reasons**: `equipment_busy | equipment_unavailable | time | pain | preference | fatigue | other`, validated in Go and extensible.
5. **Sets**, each at position index + 1:
   - `unit` defaults to the movement's `rep_unit` and must equal it.
   - Reps are whole numbers, 0–1000. Seconds are 0–7200.
   - A unilateral movement must give `side` as `left` or `right`; the error says "record left and right sets separately". For other movements `side` is `none` or omitted.
   - `load` is optional. Null means not recorded; use it for a lift the user can't remember, alongside a note.
   - If `load` is present, `load_unit` defaults to the profile's units. `load_unit` without `load` is invalid. Negative load means assisted.
6. **Bodyweight**: optional `{value > 0, unit = profile units by default}`. It becomes a `bodyweight_entries` row dated `performed_on` and linked to the workout.
7. **Notes**: trimmed; an empty note becomes null.
8. **Warnings**, which don't block:
   - The session is already completed, so this records a repeat.
   - A workout for the same session on the same date exists, so this may be a duplicate.
   - A swapped-in movement's rep unit differs from the slot's unit.
   - A load unit differs from the profile's units.
9. **Effects**, as human-readable strings, for example:
   - `Records Week 3 Day 2 on 2026-10-01 at Home`
   - `Completes Week 3 Day 2` or `Repeats Week 3 Day 2`
   - `Drops slot 5 Hip Adduction Machine (time)`
   - `Creates movement Landmine Press (linked to library landmine-press)`
   - `Records bodyweight 82 kg`
   - `Next session becomes Week 3 Day 3`
10. **Triggered proposals**: swaps in this record whose (prescribed, performed) pair reaches at least 3 occurrences when this record is included. They must not be dismissed, and the prescribed movement must still be in an uncompleted session (§5.6).

`update_workout` uses the same input plus `workout_id`. In one transaction it replaces all performances, sets and the linked bodyweight entry. It keeps the id and `created_at` and updates `updated_at`.

`delete_workout` cascades to performances, sets and the linked bodyweight entry. If nothing else completes that session any more, the effects include `Week 3 Day 2 becomes incomplete again`.

### 5.6 Proposals (UX §8)

- **Pending swaps** for user U with active program P are pairs (prescribed_movement_id, movement_id) where:
  - the pair comes from U's performances with status `swapped`, from any program
  - prescribed and performed differ
  - the pair occurs at least 3 times
  - the prescribed movement is in a slot of an uncompleted session of P
  - the key `mov_X>mov_Y` is not dismissed

  For each pair return `key`, both movements as briefs, `occurrences`, and `uncompleted_sessions_affected`.
- **Recent notes**: workout notes and performance notes from U's workouts dated within the last 90 days, newest first, at most 10. Each has its workout id, date, scope and movement name (for performance notes). The agent judges whether a note recurs.
- **Declined profile notes**: the keys of U's `profile_note` dismissals.

### 5.7 Maintenance (UX §5.6)

- **`create_movement`**
  - `name` is required unless `library_id` is given, in which case it defaults to the library name.
  - If the name's key is already an alias, return `conflict`, suggesting `add_alias` or `merge_movements`.
  - With `library_id`, `rep_unit` and `laterality` come from the library. If explicit values contradict it, return `invalid_input`.
  - An unlinked movement needs both `rep_unit` and `laterality`.
- **`link_movement`**
  - A `library_id` of null unlinks.
  - Linking never changes `rep_unit` or `laterality`; if they differ from the library entry, warn.
- **`add_alias`**
  - A key already pointing at the same movement is `conflict` ("already an alias").
  - A key pointing at a different movement is `conflict`, suggesting `merge_movements`.
- **`merge_movements(survivor_id, merged_id)`**
  - Both must be live, distinct and owned by the user. Their `rep_unit` and `laterality` must match; otherwise `conflict` explains why the histories can't combine.
  - On commit, re-point `performances.movement_id`, `performances.prescribed_movement_id`, `slots.movement_id` and `movement_aliases` from merged to survivor. Then set `merged.merged_into = survivor`.
  - If the survivor is unlinked and the merged movement is linked, the survivor adopts the link, and the effects say so.
  - Proposal counting ignores any pair whose two sides become equal.
- **`skip_session`**
  - Active program only.
  - With `skipped=true`, a session that already has a workout is `conflict`, and a `before_resume` or already-skipped session is `conflict`.
  - With `skipped=false`, the skip is removed; no skip means `not_found`.
- **`promote_swap(prescribed_movement_id, performed_movement_id)`**
  - Both movements must be live, distinct and share a `rep_unit`.
  - The affected slots are slots of the active program with `movement_id = prescribed` in sessions that are not completed. None affected is `conflict` ("nothing to promote").
  - On commit those slots get `movement_id = performed`, and `document_name` is unchanged.
- **`update_profile`**
  - `mode=replace` sets body to the input body (required, may be empty).
  - `mode=append` sets body to the trimmed old body + `\n\n` + the trimmed input.
  - `units` must be `kg` or `lb`. `timezone` must be accepted by `time.LoadLocation`.
- **`record_bodyweight`**: value > 0. Unit defaults to the profile's. `measured_on` defaults to today and must be on or before today.
- **`dismiss_proposal`**
  - kind is `promote_swap` (key must match `^mov_[0-9a-z]{26}>mov_[0-9a-z]{26}$`) or `profile_note` (key is `Key(note)`).
  - It is idempotent.

### 5.8 Dates, units, bodyweight

- `now func() time.Time` is passed explicitly. `nil` means `time.Now`, as with `tls.Config.Time`.
- Handlers call it once per request and pass the result down.
- Today = `now.In(profileLoc).Format(time.DateOnly)`. Stored timestamps are `now.UTC().Format(time.RFC3339)`.
- Units come from the profile and default to kg.
- The latest bodyweight entry (by `measured_on`, then `created_at`) is returned by the morning read. If there is none, the read returns null.

### 5.9 Library

- It is loaded once from the embedded `library.json` using `sync.OnceValues`.
- Loading fails if any of these hold:
  - `schema_version` is not `1.x`
  - an `id` is duplicated
  - any two entries share a `Key(name)` or `Key(source_name)`
  - an `equipment`, `laterality` or `rep_unit` value is unknown
- The version string is `<schema_version>+<generated>`, for example `1.0.0+2026-07-04`.
- The equipment vocabulary has 17 values: `back_extension_bench band barbell bodyweight box cable dip_station dumbbell ez_bar ghd kettlebell machine preacher_bench pull_up_bar smith_machine trap_bar trx`.
- `UsableWith(m, available)` is true when every value in `m.equipment` is in `available ∪ {bodyweight}`.

---

## 6. Write protocol: preview, then confirm

The goal is "confirm before every write, echo after" (UX §2.4), enforced by the server rather than only by the manual. The host prompts only on the commit.

- **Two-phase write tools**: `import_program`, `record_workout`, `update_workout`, `delete_workout`, `skip_session`, `promote_swap`, `create_movement`, `link_movement`, `add_alias`, `merge_movements`, `update_profile`, `record_bodyweight`. Each **requires** `confirm_token` in its input schema.
- **Single-phase writes**:
  - `stage_program_import` stages a document and changes no user-visible state.
  - `dismiss_proposal` records a "no" the user has just given.

**`preview_write`** (Read)
- **In**: `{tool: <one of the 12 two-phase tool names>, arguments: object}`. `arguments` holds the exact arguments for that tool, without `confirm_token`.
- **Steps**:
  1. Validate `arguments` against the target tool's inferred input schema, with `confirm_token` removed from `required`.
  2. Decode `arguments` into the tool's `In` type.
  3. Run the tool's pure normalisation on a read snapshot (`db.Read`).
- **Out**: `{mode:"preview", tool, record, effects, warnings, confirm_token, expires_at}`.
- **Never writes.** Planned movement creations are only described.

**Commit** (the write tool, called with the same arguments plus `confirm_token`). Everything happens inside one `db.Write` transaction:
1. If `confirmations` already holds this token's MAC for this user and tool, return the stored `response_json` unchanged, plus the warning `already committed — returning the original result`. Nothing is written. This makes client retries safe.
2. Normalise again against current state. If the record is no longer valid, fail with the ordinary error.
3. Verify the token against `(tool, user_id, canonical(normalized), expiry)`. A mismatch, an expired token or a malformed token returns `confirm_token_invalid: the arguments differ from the preview or the preview expired. Next: call preview_write again and show the user the new record.`
4. Apply the write.
5. Insert into `confirmations (token_mac, user_id, tool, response_json, now)` and purge rows older than 7 days.
6. Return `{mode:"committed", record, effects, warnings}` plus any tool-specific extras.

**Token format**: `v1.<expiry unix seconds>.<base64url(HMAC-SHA256(key, tool ‖ 0x00 ‖ user_id ‖ 0x00 ‖ expiry ‖ 0x00 ‖ canonical))>`.
- The TTL is **1 hour**.
- The key is 32 bytes from `crypto/rand`, stored in `app_secrets.confirm_hmac_key` and generated on first boot.
- `canonical` is `encoding/json.Marshal` of the normalised struct. Struct fields encode in declaration order and map keys are sorted, so the output is deterministic. The normalised struct contains no generated ids or timestamps.
- A toolchain upgrade between preview and commit could, in rare cases, change the bytes; the agent then simply previews again.

**Later, not in v1**: when hosts support MRTR form elicitation (2026-07-28), a write tool may ask the host to confirm, carrying this token as `requestState`. Claude doesn't support elicitation yet.

---

## 7. MCP surface

### 7.1 Server

```go
srv := mcp.NewServer(&mcp.Implementation{Name: "hewn", Version: version},
	&mcp.ServerOptions{Instructions: manualText, Logger: log})
srv.AddReceivingMiddleware(recoverMiddleware(log), logMiddleware(log)) // first = outermost
mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv },
	&mcp.StreamableHTTPOptions{Stateless: true, MaxRequestBodyBytes: 2 << 20, PropagateRequestCancellation: true})
mux.Handle("/mcp", auth.RequireBearerToken(verifier, &auth.RequireBearerTokenOptions{
	ResourceMetadataURL: publicURL + "/.well-known/oauth-protected-resource/mcp", ClockSkew: 60 * time.Second})(mcpHandler))
```

- One shared server serves every request.
- Recovery turns a panic into an `internal` tool error with a request id, which is logged with its stack. The server keeps serving.

### 7.2 Conventions

- **Tool order**: `tools/list` is served sorted by name, by the SDK. A per-tool contract snapshot (name, title, annotations, description, input and output schemas) is checked by a test against `internal/mcpserver/testdata/tools/<name>.json`. Regenerate the snapshots with `HEWN_UPDATE_GOLDEN=1`.
- **Results**: typed `Out` structs. The SDK fills `structuredContent` and the JSON text block, and a test asserts that `content[0].text` decodes to `structuredContent`.
- **Errors**:
  - Handlers return a `*training.Error`. `addTool` renders it with `errors.AsType` as `<code>: <message>`, with ` Next: <hint>` appended when there is a hint.
  - The codes:

    | Code | Used for |
    |---|---|
    | `invalid_input` | message includes the field path |
    | `not_found` | |
    | `conflict` | |
    | `no_active_program` | |
    | `confirm_token_invalid` | |
    | `forbidden` | |
    | `internal` | message includes a request id that is also logged |

  - Other users' ids are reported as `not_found`.
  - Never return a `*jsonrpc.Error`.
- **JSON tags**:
  - Every **optional input** field is tagged `omitzero`; without it the SDK marks the field required.
  - Optional outputs that may be **absent** use `omitzero`.
  - Outputs that are always present but may be null are pointers without omit, and their enum schemas include `null`.
- **Annotations** are set by `addTool` from the tool's Kind, and every tool also has a `Title`:

  | Kind | ToolAnnotations |
  |---|---|
  | Read | `{ReadOnlyHint: true, OpenWorldHint: new(false)}` |
  | Write | `{DestructiveHint: new(false), OpenWorldHint: new(false)}` |
  | WriteDestructive | `{DestructiveHint: new(true), OpenWorldHint: new(false)}` |
- **Identity**:
  1. `req.Extra.TokenInfo.UserID` holds the JWT `sub`. If `Extra` is nil, the call is `forbidden`.
  2. Look up `users.auth_subject`.
  3. An unknown subject gets `forbidden` with the enabling command (§9).
- **Ids**: `<prefix>_<26 chars>`, with prefixes `usr mov prg wo prf set bw skp imp dis`.
  - The 26 characters are lowercase base32 (`0123456789abcdefghjkmnpqrstvwxyz`, unpadded) of `uuid.NewV7()`. They sort by creation time.
  - `CheckID` verifies the prefix, the decoding and the version-7 nibble.
  - An id of the wrong kind is `invalid_input`: `expected a workout id (wo_…), got mov_…`.
- **Descriptions**:
  - The first sentence says what the tool is for and when to call it.
  - Every two-phase write's description contains: `WRITE — first call preview_write with this tool's name and arguments, show the user the returned record and effects, and only after they say yes call this tool with the same arguments plus confirm_token. Retrying with the same confirm_token is safe.`
  - Every field has a `jsonschema` description. Enums are declared through `TypeSchemas`.
- **Sizes**: nothing returns the whole library, and capped lists always report a `total`.

### 7.3 Vocabulary (`internal/training/training.go`; JSON names in snake_case)

```ts
type ID = string; type LocalDate = string                       // "YYYY-MM-DD"
type SessionRef = { week: number, day: number }
type MeasureUnit = "reps" | "seconds"; type LoadUnit = "kg" | "lb"; type Side = "left" | "right" | "none"
type Laterality = "bilateral" | "unilateral" | "alternating"; type Status = "done" | "swapped" | "dropped" | "added"
type Reason = "equipment_busy" | "equipment_unavailable" | "time" | "pain" | "preference" | "fatigue" | "other"
type Equipment = /* 17 values, §5.9 */ string

type LibraryBrief  = { id, name, family, equipment: Equipment[], demo_url, load_progression, caution_tags: string[] }
type MovementBrief = { id: ID, name, laterality: Laterality, rep_unit: MeasureUnit, library: LibraryBrief | null }
type MovementRef   = { id?: ID, name?: string, create?: { name?, library_id?, rep_unit?, laterality? } }  // exactly one
type Prescription  = { sets, min, max, unit: MeasureUnit }
type SetIn  = { side?: Side, value: number, unit?: MeasureUnit, load?: number | null, load_unit?: LoadUnit, notes?: string }
type SetOut = { position, side: Side, value, unit: MeasureUnit, load: number | null, load_unit: LoadUnit | null, notes: string | null }
type PerformanceIn  = { slot?: number, status: Status, movement?: MovementRef, reason?: Reason, notes?: string, sets?: SetIn[] }
type PerformanceOut = { id?: ID, position, slot: number | null, status: Status, movement: MovementBrief | null,
                        prescribed: MovementBrief | null, reason: Reason | null, notes: string | null, sets: SetOut[] }
type WorkoutIn  = { session: SessionRef, performed_on?: LocalDate, gym: string, notes?: string,
                    bodyweight?: { value, unit?: LoadUnit }, performances: PerformanceIn[] }
type WorkoutOut = { id?: ID, program_id: ID, session: SessionRef & { title: string | null }, performed_on: LocalDate,
                    gym, notes: string | null, bodyweight: { value, unit: LoadUnit } | null, performances: PerformanceOut[] }
type PastPerformance = { workout_id: ID, performed_on: LocalDate, gym, session: SessionRef & { program_id: ID },
                         status: Status, movement: { id: ID, name }, sets: SetOut[], notes: string | null }
type Position  = { next: (SessionRef & { title: string | null }) | null, completed_sessions, total_sessions, program_complete: boolean }
type Profile   = { units: LoadUnit, timezone, body, updated_at }
type Proposals = { promote_swaps: { key, prescribed: MovementBrief, performed: MovementBrief, occurrences, uncompleted_sessions_affected }[],
                   recent_notes: { workout_id, performed_on, scope: "workout" | "performance", movement_name: string | null, note }[],
                   declined_profile_notes: string[] }
type Committed<T> = { mode: "committed", record: T, effects: string[], warnings: string[] }   // embedded in write outputs
```

In this notation, `?` means an optional input field (tagged `omitzero`) or an absent output, and `| null` means always present but possibly null.

### 7.4 Tool catalogue (24 tools, served in name order)

**Edge (F)**

- **`get_manual`** — Read.
  - In: `{}`
  - Out: `{version, text}`
- **`preview_write`** — Read (§6).
  - In: `{tool: <two-phase tool name enum>, arguments: object}`
  - Out: `{mode:"preview", tool, record: object, effects, warnings, confirm_token, expires_at}`

**Today and history (S4)**

- **`get_next_session`** — Read. Description, verbatim:

  > Morning read. Returns the next session to train (or a requested one) with each slot's movement, sets and rep/seconds range, demo link, and the last performances per side with the gym they were done at, plus the user's profile, pending proposals and the Hewn manual. Pass `gym` when the user says where they're training: its name and that gym's equipment from the profile, mapped to the listed equipment values; slots needing missing equipment are flagged with same-family alternatives that gym supports. Returns facts only — never suggest loads.

  - In: `{session?: SessionRef, gym?: {name, equipment?: Equipment[]}, history?: 1..5 (default 2)}`
  - Out:
    ```ts
    { status: "ok" | "no_active_program" | "program_complete",
      program: {id, title, library_version} | null, position: Position | null,
      session: {week, day, ordinal, title, week_title, week_notes, completed, times_completed,
                slots: [{position, document_name, movement: MovementBrief, prescription: Prescription,
                         last_performances: PastPerformance[],
                         equipment_check?: {status: "ok" | "missing" | "unknown_unlinked", missing: Equipment[],
                                            alternatives: [{library: LibraryBrief, laterality, rep_unit, user_movement_id: ID | null}],
                                            alternatives_total, note: string | null}}]} | null,
      bodyweight: {value, unit, measured_on} | null, profile: Profile, proposals: Proposals, manual: {version, text} }
    ```
  - Rules:
    - `last_performances` holds the slot movement's history across any program, newest first, at most `history` entries.
    - `equipment_check` is present only when `gym.equipment` is given.
    - Alternatives are same-family entries with `UsableWith(gym)`, excluding the slot's own entry. They are sorted with entries the user already has as a movement first, then the same laterality, then the same rep_unit, then name, and capped at 8.
    - If the family has no other member, the note reads `no same-family alternatives — use search_library with movement_pattern`.
    - There are no target or suggestion fields anywhere.
- **`get_progression`** — Read (UX §5.5).
  - In: `{movement_id?: ID, name?: string, family?: string, limit?: 1..100 (default 10), since?: LocalDate}`. Give exactly one of `movement_id`, `name` or `family`; a name resolves by alias.
  - Out: `{scope: "movement" | "family", family: string | null, movements: MovementBrief[], total, performances: (PastPerformance)[]}`
    - Results are newest first, across all programs and gyms, with dropped performances excluded.
    - A family covers the user's live movements linked to it; unlinked movements are excluded.

**Programs (S2)**

- **`stage_program_import`** — Write, single-phase. The description carries the grammar summary from §8.
  - In: `{markdown, title?}`
  - Out:
    ```ts
    { import_id, expires_at, title,
      summary: {weeks, sessions, slots, unique_names, seconds_slots,
                resolved: {alias, library_linked_movement, library_new}, ambiguous, unresolved},
      problem_names: [{name, status, candidates: [{kind: "movement" | "library", id, name, family: string | null, score}]}],
      warnings, first_session: SessionRef, last_session: SessionRef,
      active_program: {id, title, completed_sessions, total_sessions, next: SessionRef | null} | null }
    ```
    There is no slot listing.
- **`import_program`** — Write.
  - In: `{import_id, resolutions?: [{name, movement: MovementRef}], resume_at?: SessionRef, confirm_token}`
  - Out: `Committed<{program: {id, title, weeks, sessions, slots, library_version}, movements_created, aliases_added, replaced_program: {id, title} | null, resume_at}> & {position}`
- **`get_program`** — Read.
  - In: `{week?: number, include_source_document?: boolean}`
  - Out:
    ```ts
    { status: "ok" | "no_active_program",
      program: {id, title, created_at, library_version, resume_at} | null, position: Position | null,
      weeks: [{week, title, notes, sessions: [{day, title, slot_count, status, workout_count, last_performed_on}]}],
      week_detail?: {week, title, notes, sessions: [{day, title, status,
                     slots: [{position, document_name, movement: MovementBrief, prescription}]}]},
      previous_programs: [{id, title, created_at}], source_document?: string }
    ```
- **`skip_session`** — Write.
  - In: `{session: SessionRef, skipped?: boolean (default true), reason?, confirm_token}`
  - Out: `Committed<{session, status}> & {position}`
- **`promote_swap`** — WriteDestructive.
  - In: `{prescribed_movement_id, performed_movement_id, confirm_token}`
  - Out: `Committed<{prescribed, performed, slots: [{week, day, position}], slots_updated}>`

**Workouts (S3)**

- **`record_workout`** — Write. Description, verbatim:

  > Post-workout recap. Structure what the user reported against the session: one performance per slot (done, swapped or dropped with a reason) plus any added work; sets with actual reps or seconds and external load; left and right sets for unilateral movements; no warm-ups; RPE/RIR go in notes. WRITE — first call preview_write with this tool's name and arguments, show the user the returned record and effects, and only after they say yes call this tool with the same arguments plus confirm_token. Retrying with the same confirm_token is safe. Then read back the committed record and raise any triggered proposals.

  - In: `WorkoutIn & {confirm_token}`
  - Out: `Committed<WorkoutOut> & {position, triggered_proposals}`
- **`update_workout`** — WriteDestructive.
  - In: `WorkoutIn & {workout_id, confirm_token}`
  - Out: as for `record_workout`.
- **`delete_workout`** — WriteDestructive.
  - In: `{workout_id, confirm_token}`
  - Out: `Committed<WorkoutOut> & {position}`
- **`get_workout`** — Read.
  - In: `{workout_id}`
  - Out: `WorkoutOut`
- **`list_recent_workouts`** — Read.
  - In: `{limit?: 1..20 (default 5)}`
  - Out: `{total, workouts: [{id, performed_on, gym, session: SessionRef & {program_id, title}, notes, performances: [{slot, status, movement_name, set_count}]}]}`
- **`record_bodyweight`** — Write.
  - In: `{value, unit?, measured_on?, confirm_token}`
  - Out: `Committed<{id, value, unit, measured_on}>`

**Movements and library (S1)**

- **`list_movements`** — Read.
  - In: `{query?}`
  - Out: `{total, movements: [{id, name, aliases, laterality, rep_unit, library: LibraryBrief | null, performance_count, last_performed_on: LocalDate | null}]}`
- **`search_library`** — Read.
  - In: `{query?, family?, movement_pattern?, uses_equipment?: Equipment, available_equipment?: Equipment[], limit?: 1..50 (default 20)}`
  - Out: `{library_version, total, results: [<full library record> & {user_movements: [{id, name}]}]}`
- **`create_movement`** — Write.
  - In: `{name?, library_id?, rep_unit?, laterality?, confirm_token}`
  - Out: `Committed<MovementBrief & {aliases}>`
- **`link_movement`** — Write.
  - In: `{movement_id, library_id: string | null, confirm_token}`
  - Out: `Committed<MovementBrief>`
- **`add_alias`** — Write.
  - In: `{movement_id, alias, confirm_token}`
  - Out: `Committed<MovementBrief & {aliases}>`
- **`merge_movements`** — WriteDestructive.
  - In: `{survivor_id, merged_id, confirm_token}`
  - Out: `Committed<{survivor: MovementBrief & {aliases}, moved: {performances, prescribed_refs, slots, aliases}}>`

**Profile (S5)**

- **`get_profile`** — Read.
  - In: `{}`
  - Out: `Profile`
- **`update_profile`** — WriteDestructive. Its description adds: keep the profile condensed and only standing rules in it.
  - In: `{mode: "replace" | "append", body?, units?, timezone?, confirm_token}`
  - Out: `Committed<Profile>`
- **`dismiss_proposal`** — Write, single-phase. Call it only right after the user declines.
  - In: `{kind: "promote_swap" | "profile_note", key}`
  - Out: `{dismissed: {kind, key, created_at}}`

---

## 8. The manual (`internal/mcpserver/manual.md`, embedded; v1)

The text below is final copy. It is the server's `instructions`, it is returned by `get_manual` and `get_next_session`, and its key rules are repeated in tool descriptions.

```markdown
# Hewn — manual for agents (v1)

Hewn stores the user's training program, their movements, and what they actually did. You are the
interface: render everything yourself. Hewn returns facts. It never suggests loads or progression.

## The two moments
1. Morning read — call get_next_session. If the user says where they're training, pass gym with that
   gym's equipment from their profile, mapped to Hewn's equipment values. Render each slot: movement,
   sets and rep/seconds range, demo link, and the last performance per side with the gym it was done at.
   Flag equipment mismatches and offer the listed alternatives. Raise pending proposals.
2. Recap — after training the user describes what happened, often as a voice note. Structure it against
   the session still in context: one performance per slot (done, swapped or dropped) plus any added work,
   with actual reps or seconds and external load, per side for unilateral movements. If anything is
   ambiguous, ask before showing a record. Then preview, show, confirm, commit, and read back.

## Rules
- Confirm before every write: call preview_write with the write tool's name and the exact arguments, show
  the user the returned record and effects, and only after a clear yes call the write tool with the same
  arguments plus confirm_token. Then read back what was stored. If a write call fails or times out, retry
  with the same confirm_token — Hewn never writes twice. Zero silent writes.
- Never record warm-ups. RPE and RIR are not fields; put them in a note if mentioned.
- Never volunteer load targets or progression advice. Show history; the user decides. Advise only if asked.
- Record unilateral movements per side (separate left and right sets). Alternating movements are not per side.
- A set the user can't remember: record it with no load and a note.
- Bodyweight movements: load is external load — omit or 0 when unloaded, positive when added, negative
  when assisted. If no bodyweight entry exists, record the load anyway and tell the user.
- Workout notes stay on the workout. Only standing rules belong in the profile. Keep the profile condensed:
  rewrite it rather than appending indefinitely.
- On the third occurrence of the same swap, propose promoting it (get_next_session and record_workout
  report these). If the user declines, call dismiss_proposal.
- When a note recurs across workouts, propose adding it to the profile; if the user declines, call
  dismiss_proposal with kind profile_note.
- You may propose merging two movements that look identical; the user confirms.
- Ask before skipping a session.

## Formats
- Programs: convert any document (PDF, spreadsheet, CSV, notes) into Hewn program markdown, then call
  stage_program_import: "# Week N", optional week notes, "## Day N — Title", then a table with Exercise and
  "Sets × Reps" columns. Prescriptions look like "3 × 8–10" or "2 × 30–45 s". Keep exercise names exactly
  as written. Link-only columns such as demo videos may be omitted.
- Dates are the user's local dates (YYYY-MM-DD) and default to today. Sessions are identified by week and day.
```

---

## 9. Auth

- **Roles**: Hewn is an OAuth 2.0 protected resource. WorkOS AuthKit is the authorization server. Hewn issues nothing and stores no OAuth state.
- **Verifier** (`authn.Verifier.Verify(ctx, raw string, r *http.Request) (*auth.TokenInfo, error)`):
  ```go
  _, err := jwt.ParseWithClaims(raw, &claims, v.keys.KeyfuncCtx(ctx),
      jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer(v.issuer), jwt.WithAudience(v.audience),
      jwt.WithExpirationRequired(), jwt.WithLeeway(60*time.Second), jwt.WithTimeFunc(v.now))
  // missing/empty sub is also an error
  if err != nil { return nil, fmt.Errorf("%w: %v", auth.ErrInvalidToken, err) }   // 401, never 500
  return &auth.TokenInfo{UserID: claims.Subject, Expiration: claims.ExpiresAt.Time}, nil
  ```
- **JWKS**: `keyfunc.NewDefaultOverrideCtx(ctx, []string{jwksURL}, keyfunc.Override{RefreshInterval: 15*time.Minute, HTTPTimeout: 5*time.Second, RateLimitWaitMax: 2*time.Second})`.
  - It refreshes on an unknown `kid`, rate-limited.
  - Startup doesn't block on the JWKS fetch.
- **Middleware**: `auth.RequireBearerToken(verifier, &auth.RequireBearerTokenOptions{ResourceMetadataURL: "https://app.hewn.me/.well-known/oauth-protected-resource/mcp", ClockSkew: 60*time.Second})`.
  - A missing or invalid token gets `401` with `WWW-Authenticate: Bearer resource_metadata="…"`.
- **Metadata**: `auth.ProtectedResourceMetadataHandler` is mounted at `GET /.well-known/oauth-protected-resource/mcp` (Claude probes this first) and at `GET /.well-known/oauth-protected-resource`.
  - Body: `{"resource":"https://app.hewn.me/mcp","authorization_servers":["<OAUTH_ISSUER>"],"bearer_methods_supported":["header"],"resource_name":"Hewn"}`
  - `resource` must be exactly the MCP URL, and there is exactly one authorization server.
- **Allowlist**: a valid token for an unknown subject passes HTTP auth, but every tool returns:

  `forbidden: this account isn't enabled on this server (subject <sub>). Next: the owner runs  hewn user add --subject <sub> --name "<name>"`
- **Never** log tokens, `Authorization` headers, profile bodies or notes.
- **Dev auth** works only when `HEWN_ENV=development`. `HEWN_DEV_TOKEN` is then accepted for `HEWN_DEV_SUBJECT` (default `dev`). The process refuses to start if `HEWN_DEV_TOKEN` is set while `HEWN_ENV=production`.
- **WorkOS configuration** (owner, see the build plan go-live):
  - The issuer is `https://<subdomain>.authkit.app`, with no trailing slash. JWKS is at `<issuer>/oauth2/jwks`, with RS256 keys that carry `kid`.
  - Under Connect → Configuration, enable both **Client ID Metadata Document**, which is off by default, and **Dynamic Client Registration**.
  - Add the Resource Indicator `https://app.hewn.me/mcp` and set it as the **default**, so clients that omit `resource` still get the right `aud`.
  - Restrict sign-ups if the dashboard allows.

---

## 10. Operations

### 10.1 Configuration

Read through an injected `getenv`, with defaults from `cmp.Or`. Invalid configuration exits with a clear message.
- In production, systemd supplies the values from `/etc/hewn/hewn.env` (`EnvironmentFile`).
- Validation is per subcommand: `serve` needs everything below, while `migrate`, `user` and `version` need only `HEWN_DB_PATH`. That lets `make user-add` run without the OAuth settings.

| Variable | Default | Notes |
|---|---|---|
| `HEWN_ENV` | `production` | `production` or `development` |
| `HEWN_ADDR` | `127.0.0.1:8080` | Loopback only. Caddy is the only way in. |
| `HEWN_DB_PATH` | `/var/lib/hewn/hewn.db` | Inside systemd's `StateDirectory` |
| `HEWN_PUBLIC_URL` | `https://app.hewn.me` | |
| `OAUTH_ISSUER` | — | required in production |
| `OAUTH_AUDIENCE` | `$HEWN_PUBLIC_URL/mcp` | |
| `OAUTH_JWKS_URL` | `$OAUTH_ISSUER/oauth2/jwks` | |
| `HEWN_DEV_TOKEN`, `HEWN_DEV_SUBJECT` | — | development only |
| `HEWN_LOG_LEVEL` | `info` | |

### 10.2 HTTP (`routes.go`)

| Route | Auth | Behaviour |
|---|---|---|
| `/mcp` (any method; the SDK answers GET and DELETE with 405 in stateless mode) | bearer | MCP |
| `GET /.well-known/oauth-protected-resource/mcp`, `GET /.well-known/oauth-protected-resource` | none | §9 |
| `GET /up` | none | `SELECT 1` on the reader and a library check. 200 `ok <version>`, where the version is the VCS revision from `debug.ReadBuildInfo` (or `dev` when the build has no VCS stamp, as with `go test` or `go run`) and the deploy script checks it; otherwise 503. |
| `GET /{$}` | none | 200 text: `Hewn — connect your agent to https://app.hewn.me/mcp` |

- `http.Server` timeouts: ReadHeader 10s, Read 30s, Write 30s, Idle 120s.
- Caddy flushes `text/event-stream` and unknown-length responses immediately, so streamed MCP responses aren't buffered and need no extra proxy config.
- The request log is `slog` JSON: method, path, status, duration, user id, tool, code and request id.

### 10.3 SQLite

**Handles**

```go
base := "file:" + path + "?_pragma=busy_timeout(10000)&_pragma=foreign_keys(1)&_pragma=temp_store(MEMORY)"
writer, _ := sql.Open("sqlite", base+"&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_txlock=immediate")
writer.SetMaxOpenConns(1); writer.SetMaxIdleConns(1)
reader, _ := sql.Open("sqlite", base+"&_pragma=query_only(1)")
reader.SetMaxOpenConns(4); reader.SetMaxIdleConns(4)
```

- **API**: `sqlite.DB` exports `Read(ctx, func(*Tx) error)` (a read-only transaction on the reader pool) and `Write(ctx, func(*Tx) error)` (`BEGIN IMMEDIATE` on the writer). It never exports a bare `*sql.DB`.
  - `Write` refuses to nest: it marks the context.
  - All queries are methods on `*Tx` and take `userID`.
- **Migrations** (`Migrate(ctx, snapshotDir)`): embedded files `migrations/NNNN_name.sql`, each applied on a dedicated `*sql.Conn` from the writer:
  1. A file may start with `-- hewn:foreign_keys=off`; if it does, run `PRAGMA foreign_keys=OFF`.
  2. `BEGIN IMMEDIATE`.
  3. Re-read `user_version`. This is cheap insurance in case `hewn migrate` ran concurrently.
  4. Apply the file.
  5. `PRAGMA foreign_key_check`, which must return no rows.
  6. `PRAGMA user_version = N`.
  7. `COMMIT`.

  Also:
  - Before applying any pending migration to a non-empty database, run `VACUUM INTO '<snapshotDir>/pre-migrate-<from>-to-<to>-<UTC>.db'` and keep the newest 5.
  - Run `PRAGMA optimize` after migrating.
  - If `user_version` is ahead of the binary, `serve` logs a warning and carries on, so a rollback can boot. `migrate` refuses to run.
  - **One process at a time.** A deploy never overlaps two processes: `systemctl restart` stops the old one before starting the new one, so only one hewn process ever has the database open.
  - **Migrations must be additive.** Rolling back to the previous binary after a migration must still work against the new schema.
  - **Migrations must be quick.** They run at startup, before the listener opens, and the deploy health check waits at most 30s.
- **Litestream rules for the app**:
  - Never run `wal_checkpoint(RESTART|TRUNCATE)`.
  - Never delete `-wal` or `-shm` files.
  - Keep the default `wal_autocheckpoint`.
  - Every process opening the file runs as the `hewn` user: the service, Litestream (through its drop-in, §10.4), and CLI commands run with `sudo -u hewn`. If root ever created the `-shm` file, the service couldn't open the database.
  - The database lives on the droplet's local disk, never on a network filesystem.

### 10.4 Server, systemd and deploys

There are no containers. The binary runs under systemd, with Caddy in front for HTTPS. Every file that configures the server lives in the repo under `deploy/` and is installed by `scripts/provision.sh`. SSH runs as `aaron` with the existing key `~/.ssh/spotr` to `165.227.236.140`; the Makefile variables `HOST` and `SSH_KEY` hold these.

**Layout on the droplet**

| Path | Owner and mode | Contents |
|---|---|---|
| `/opt/hewn/releases/<sha>/hewn` | `root:root 0755` | One directory per deployed commit; the newest 5 are kept |
| `/opt/hewn/current` | symlink | The live release, switched atomically |
| `/var/lib/hewn/` | `hewn:hewn 0700` (systemd `StateDirectory`) | `hewn.db`, its `-wal` and `-shm` files, `snapshots/`, and Litestream's `.hewn.db-litestream/` |
| `/etc/hewn/hewn.env` | `root:hewn 0640` | Non-secret config (§10.1), from `deploy/hewn.env` |
| `/etc/hewn/litestream.env` | `root:root 0600` | The two R2 keys. systemd reads this as root before dropping privileges. |
| `/etc/litestream.yml` | `root:root 0644` | From `deploy/litestream.yml`; no secrets |
| `/etc/caddy/Caddyfile` | `root:root 0644` | From `deploy/Caddyfile` |

- `hewn` is a system user with no login shell.
- The binary belongs to root, so the service can't modify its own code.

**`deploy/hewn.service`**

```ini
[Unit]
Description=Hewn MCP server
After=network-online.target
Wants=network-online.target

[Service]
Type=exec
User=hewn
Group=hewn
EnvironmentFile=/etc/hewn/hewn.env
ExecStart=/opt/hewn/current/hewn serve
Restart=on-failure
RestartSec=2s
TimeoutStopSec=15s
StateDirectory=hewn
StateDirectoryMode=0700
WorkingDirectory=/var/lib/hewn
UMask=0077
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectKernelLogs=yes
ProtectControlGroups=yes
ProtectClock=yes
ProtectHostname=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
RestrictNamespaces=yes
RestrictRealtime=yes
RestrictSUIDSGID=yes
LockPersonality=yes
MemoryDenyWriteExecute=yes
SystemCallArchitectures=native
CapabilityBoundingSet=
AmbientCapabilities=

[Install]
WantedBy=multi-user.target
```

- `ProtectSystem=strict` makes the whole filesystem read-only except `/var/lib/hewn`, which `StateDirectory` creates and owns.
- Outbound HTTPS, for the AuthKit JWKS, uses the system CA bundle and DNS, both of which stay readable.
- After provisioning, review `systemd-analyze security hewn.service`; the runbook records the score.

**`deploy/litestream-override.conf`** (installed as `/etc/systemd/system/litestream.service.d/override.conf`)

Litestream's packaged unit is just `ExecStart=/usr/bin/litestream replicate` with `Restart=always`. It runs as **root**, with no hardening. The drop-in runs it as `hewn`, gives it the keys and sandboxes it:

```ini
[Unit]
After=hewn.service

[Service]
User=hewn
Group=hewn
EnvironmentFile=/etc/hewn/litestream.env
UMask=0077
NoNewPrivileges=yes
ProtectSystem=strict
ReadWritePaths=/var/lib/hewn
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
CapabilityBoundingSet=
```

**`deploy/Caddyfile`**

```caddyfile
app.hewn.me {
	reverse_proxy 127.0.0.1:8080 {
		lb_try_duration 15s
		lb_try_interval 250ms
	}
}
```

- Caddy obtains and renews the certificate itself, and redirects HTTP to HTTPS.
- **Restarts don't drop requests.** While hewn restarts, connections to `127.0.0.1:8080` are refused. Caddy retries them for up to 15s; its docs say "if the connection to the upstream failed, a retry is always allowed", which covers MCP's POSTs too. A deploy is a pause of a second or two, not a burst of errors.
- **Install and updates:**
  - Caddy comes from its official apt repository (caddyserver.com/docs/install).
  - `provision.sh` adds that repository's origin to unattended-upgrades, so Caddy security releases apply automatically. Use the origin shown by `apt-cache policy caddy`.

**`scripts/provision.sh`** (`make provision`)

It's idempotent: re-running it is also how changed config reaches the server. It runs over SSH as `aaron` with sudo, and `--dry-run` prints every remote command instead of running it.
0. Refuse to run while `deploy/hewn.env` or `deploy/litestream.yml` still contains a `<…>` placeholder, such as the AuthKit subdomain or the R2 account id.
1. Refuse to run if anything other than Caddy listens on ports 80 or 443, for example a leftover kamal-proxy. This check comes before anything is installed, because a fresh Caddy install binds port 80 immediately.
2. Ensure the `sqlite3` and `curl` packages, the system user `hewn`, and the directories in the layout table. Install Caddy from its apt repository, enable its security updates (above), and install `deploy/Caddyfile`. Then `caddy validate` and `systemctl reload caddy`.
3. Install Litestream:
   1. Download the `.deb` for the pinned version (0.5.17).
   2. Verify it against the SHA-256 constant in the script, which S6 copies from the release's `checksums.txt`. Abort on a mismatch.
   3. Install `/etc/litestream.yml` and the drop-in **before** the package, so Litestream can never run as root or without its config.
   4. Install the package, then run `systemctl daemon-reload`.
   5. Settle the service state:
      - If `/var/lib/hewn/hewn.db` doesn't exist yet, stop and disable Litestream in case the package started it. The first deploy enables it.
      - If Litestream is already running, leave it running. If its config or drop-in changed, restart it.
4. Write `/etc/hewn/hewn.env` from `deploy/hewn.env`. Write `/etc/hewn/litestream.env` from `LITESTREAM_ACCESS_KEY_ID` and `LITESTREAM_SECRET_ACCESS_KEY` in your shell. The secrets travel over SSH on stdin, never on a command line; the script aborts if either is unset.
5. Install `hewn.service`, run `systemctl daemon-reload`, and `systemctl enable hewn`.
   - On a fresh server it doesn't start hewn; the first deploy does that.
   - On re-provisioning, if hewn is running and its unit or env file changed, restart it. Caddy holds requests during the restart.

It leaves the firewall, SSH configuration and every other account alone; the legacy hardening stays as it is.

**`scripts/deploy.sh`** (`make deploy`; `--dry-run` prints every step instead of running it)
1. **Refuse unsafe deploys.** The working tree must be clean, and CI must have passed for `HEAD`: `gh run list -c "$(git rev-parse HEAD)" -w ci.yml --json conclusion -q '.[0].conclusion'` must print `success`. `--force` skips the CI check, but never the clean-tree check.
2. **Build:** `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o build/hewn ./cmd/hewn`.
3. **Upload** to a temporary path, then `install -o root -g root -m 0755` into `/opt/hewn/releases/<sha>/hewn`.
4. **Switch.** Record where `current` points now. Switch it atomically: `ln -sfn` to a temporary name, then `mv -T` over `current`.
5. **Restart:** `systemctl restart hewn`. `serve` takes the snapshot and migrates before it listens (§10.3).
6. **Check health.** Over SSH, poll `http://127.0.0.1:8080/up` for up to 30s until it answers `ok <sha>`.
7. **On failure, roll back:**
   1. Point `current` at the previous release and restart.
   2. Print the last 50 lines of `journalctl -u hewn` and exit non-zero.

   Any migration that already ran stays applied. The previous binary starts against it (§10.3), and the pre-migration snapshot is there if a manual restore is ever needed.
8. **On success:**
   1. Run `systemctl enable --now litestream` if Litestream isn't running yet, so it only ever starts once the database exists.
   2. Remove all but the newest 5 releases.

**Other operational targets.** These run through `scripts/remote.sh <command>`, which S6 owns; the Makefile only delegates to it.
- `make user-add SUBJECT=… NAME=…` runs `sudo -u hewn /opt/hewn/current/hewn user add --subject … --name …` over SSH.
- `make logs` runs `journalctl -u hewn -f -o cat` over SSH.
- `make restore-drill` runs the drill described in §10.5.

**Secrets**: only the two R2 keys. Hewn itself holds none: JWKS keys are public, and the confirm key lives in the database.

**Host prerequisites**: the legacy app, its database container, kamal-proxy and Docker are removed (build plan §8, step 1), so ports 80 and 443 are free. The firewall already allows 22, 80 and 443.

### 10.5 Litestream

```yaml
# deploy/litestream.yml  →  /etc/litestream.yml (the packaged unit's default config path)
dbs:
  - path: /var/lib/hewn/hewn.db
    replica:
      type: s3
      bucket: hewn-backups
      path: hewn
      endpoint: https://<R2_ACCOUNT_ID>.r2.cloudflarestorage.com
      region: auto
      access-key-id: ${LITESTREAM_ACCESS_KEY_ID}
      secret-access-key: ${LITESTREAM_SECRET_ACCESS_KEY}
```

- Exactly one replicator ever runs: the `litestream` systemd service.
- It starts only once the database exists: the first successful deploy enables it (§10.4).
- Restarting hewn doesn't affect it; it keeps following the WAL.
- Litestream adds `_litestream_seq` and `_litestream_lock` tables to `hewn.db`. Exclude them from row counts.
- **Restore procedure** (in the runbook):
  1. `sudo systemctl stop hewn litestream`.
  2. In `/var/lib/hewn`, move aside `hewn.db`, its `-wal` and `-shm` files, and `.hewn.db-litestream/`.
  3. Run:

     `sudo systemd-run --wait --pty --uid=hewn --gid=hewn -p EnvironmentFile=/etc/hewn/litestream.env /usr/bin/litestream restore -config /etc/litestream.yml /var/lib/hewn/hewn.db`

     This runs as `hewn` with the keys loaded, without putting them on a command line. Adding `-timestamp` restores to a point in time; rehearse it.
  4. `sudo -u hewn sqlite3 /var/lib/hewn/hewn.db 'PRAGMA integrity_check'`.
  5. `sudo systemctl start hewn litestream`.
- **Restore drill** (`make restore-drill`):
  1. Restore the latest replica into `/var/lib/hewn/drill/` on the server, using the same `systemd-run` form with `-o`.
  2. Run `integrity_check`.
  3. Compare row counts per table with the live database, excluding `_litestream_*`.
  4. Delete the drill copy.

### 10.6 Shutdown and runtime

`run()` uses `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)`. When it fires:
1. Call `stop()`, so a second signal kills the process immediately.
2. Log `context.Cause(ctx)`, which names the signal.
3. Call `srv.Shutdown` with a 10s budget.
4. Close the database handles.

- systemd sends SIGTERM and waits `TimeoutStopSec=15s` before SIGKILL, which leaves 5s of headroom over the 10s budget.
- Once the old process closes its listener and before the new one opens, Caddy holds incoming requests (§10.4).
- GOMAXPROCS and GOMEMLIMIT stay at their defaults.

### 10.7 Checks, CI, monitoring

**`make check`** is the definition of done for every agent. It runs:
- `gofmt -l .`, which must report nothing
- `go mod tidy -diff`
- `go vet ./...`
- `go fix ./...` followed by `git diff --exit-code`
- `go test -race -shuffle=on ./...`
- `go run golang.org/x/vuln/cmd/govulncheck@v1.8.0 ./...`

**Other targets**:
- `make lint`: golangci-lint v2.14.0. `.golangci.yml` sets `version: "2"`, `linters.default: standard` plus bodyclose, errorlint, exhaustive, gosec, modernize, noctx, nolintlint, rowserrcheck, sqlclosecheck, thelper, usetesting and sloglint, with gofmt and goimports as formatters.
- `make fuzz`: 60s per target.
- `make golden`: sets `HEWN_UPDATE_GOLDEN=1`.
- `make smoke` runs `scripts/smoke.sh`:
  1. Build the binary and start `hewn serve` with `HEWN_ENV=development`, a dev token, a database in a temporary directory, and a free loopback port.
  2. Check that `/up` answers `ok <version>`, both metadata documents work, and `/mcp` without a token gets 401.
  3. Send `tools/list` as a plain JSON-RPC POST using protocol version 2025-11-25 headers. It must return exactly as many tools as there are contract snapshots in `internal/mcpserver/testdata/tools/`: 24 in the merged tree, and fewer in a single slice's worktree.
  4. Run `hewn user add` and `hewn user list` against the same database.
  5. Shut the server down with SIGTERM and check that it exits 0 within 10s.
- `make ops-check` runs `scripts/ops-check.sh`:
  - **shellcheck** on `scripts/*.sh`.
  - **`caddy validate --adapter caddyfile --config deploy/Caddyfile`**.
  - **`systemd-analyze verify`** on `deploy/hewn.service` and on Litestream's unit with the drop-in applied, using stub executables at `/opt/hewn/current/hewn` and `/usr/bin/litestream`.
  - **Dry runs** of `scripts/provision.sh --dry-run` and `scripts/deploy.sh --dry-run`, with a dummy host and dummy keys. Each must exit 0 and print its planned command sequence. In dry-run mode, `deploy.sh` makes no `gh` or SSH calls.

  Each check uses the local tool when it's installed. Otherwise it runs a throwaway container, so Docker is only a development convenience: `koalaman/shellcheck:stable`, `caddy:2.11`, or a Debian image with `systemd` installed.
- `make run-dev`, `make migrate`, `make provision`, `make deploy`, `make user-add`, `make logs`, `make restore-drill` (§10.4–§10.5).

**Portability.** The owner's Mac runs the stock macOS tools, and CI and the server run newer ones, so both must work.
- **Makefile:** must work with **GNU Make 3.81** (macOS's `/usr/bin/make`) as well as 4.x. No `.ONESHELL`, `$(file …)`, `::=`, `!=`, grouped targets (`&:`) or `.RECIPEPREFIX`.
- **Scripts:** must run under **bash 3.2** (macOS) as well as bash 5 (CI and the server). No associative arrays, `mapfile`/`readarray`, `${var,,}`/`${var^^}`, `declare -n`, negative array indices, `|&`, `&>>` or `coproc`.
- **Proof:** the `--dry-run` passes in `make ops-check` run under the local bash, so every local run exercises the macOS side.
- **CI does the rest.** Linux runs the real `systemd-analyze` and bash 5.

**CI** (`.github/workflows/ci.yml`; on push to main, pull requests, and weekly). Its `permissions` are `contents: read`.
- **Test job:** `actions/setup-go` with `go-version-file: go.mod` and `cache-dependency-path: go.sum`, then `make check`, then `golangci/golangci-lint-action` pinned to v2.14.0.
- **Ops job:** `make smoke` and `make ops-check`, on `ubuntu-24.04`, where shellcheck and systemd are already installed.
- **Gate:** `scripts/deploy.sh` deploys only commits whose CI run succeeded.

**Monitoring**: an external uptime check on `https://app.hewn.me/up`, set up by the owner.

---

## 11. Testing and acceptance

### 11.1 Layers

| Layer | How |
|---|---|
| Rules (`training`) | Table-driven subtests with `t.Parallel()`. No database and no mocks. Assertions use the standard library plus `cmp.Diff`. |
| Parser (`programdoc`) | Golden test on the fixture (§5.2 facts) plus a golden output file, `T.ArtifactDir` for diffs, `FuzzParse` and `FuzzPrescription`. Any failing input the fuzzer finds is committed. |
| Storage (`sqlite`) | Each test copies the migrated template into `t.TempDir()` and opens it with the production `Open`. Also: a golden `sqlite_schema` test, `foreign_key_check` after seeding, and every query exercised. |
| Edge (`mcpserver`) | `mcpservertest.Start` runs the production `http.Server` handler on httptest, with the `authntest` issuer and the SDK client over Streamable HTTP. The suite runs under **both** protocol versions: `ClientSessionOptions{ProtocolVersion: "2025-11-25"}` and the default 2026-07-28. Per-tool contract snapshots, manual golden. Token-expiry and JWKS-refresh tests run in `synctest` bubbles with `httptest.NewTestServer`. |
| CLI | `run(ctx, args, getenv, stdout, stderr)` is called in-process. Tests pass a `getenv` and never use `t.Setenv`, so they can run in parallel. |
| Acceptance (`acceptance`) | Black-box tests through `mcpservertest`, decoding into their own structs. Each row below maps to at least one test named `TestA<NN>_…`. |
| Binary smoke | `scripts/smoke.sh`, locally and in CI (§10.7): the real binary, real HTTP, the CLI, and a clean shutdown. |
| Ops config | `make ops-check` (§10.7): shellcheck, `caddy validate` and `systemd-analyze verify` on the shipped files, plus `--dry-run` passes of `provision.sh` and `deploy.sh`, so their command sequences are checked without a server. |
| Agents | `docs/qa-script.md`: scripted conversations for Claude (and ChatGPT if used) after deploy, including prompts that must *not* call a tool. |

### 11.2 Acceptance matrix

| ID | UX ref | Behaviour |
|---|---|---|
| A01 | §5.1, §1 | Staging the 30-week fixture for a fresh user gives 30 weeks, 90 sessions, 540 slots and 105 names, all `library_new`, with 0 ambiguous and 0 unresolved. Importing creates 105 linked movements. Next is W1D1. |
| A02 | §5.1.3 | The staging output is a summary, with no slot listing. |
| A03 | §5.1.4 | `resume_at` W3D1 marks W1D1–W2D3 `before_resume`. Next is W3D1. |
| A04 | §7 | An unresolved name with no resolution is `invalid_input`. `{create: unlinked}` works, and the movement can be linked later. |
| A05 | §5.1.2, §7 | A name is `ambiguous` when two linked movements share a library entry. The chosen resolution becomes an alias, and re-staging shows `alias`. |
| A06 | §5.1.5, §1 | History survives a different program: program-1 performances appear in program 2's morning read and in `get_progression`. |
| A07 | §7 | Re-uploading mid-way with `resume_at` marks earlier sessions complete. The old program becomes inactive, and its workouts stay visible. |
| A08 | §9 | `get_program(include_source_document)` returns the submitted markdown byte-for-byte. |
| A09 | §5.1 | A bad prescription returns `invalid_input` with its line number, and nothing is staged. |
| A10 | §5.2 | The morning read returns week notes, title, ordered slots, prescriptions, library brief, profile and manual. |
| A11 | §5.2, §7 | Last performances: up to 2 per slot movement, newest first, with date, gym and sides. |
| A12 | §5.2, §7 | A gym without `trx` flags the TRX slot. TRX Fall Out has no alternatives, so the note appears. A large family is capped at 8 with the right total. |
| A13 | §2.2 | No load-target or suggestion fields appear in any read output. |
| A14 | §5.2 | The `session` parameter returns a completed session, with `completed: true` and `times_completed`. |
| A15 | §6 | Status is `no_active_program` before any import, and `program_complete` at the end. |
| A16 | §5.3 | "8, 8, 7 at 80 kg" stores three sets with the actual reps. |
| A17 | §5.3, §7 | A unilateral set without a side is invalid; left and right sets are stored and read back. |
| A18 | §5.3 | The swapped, dropped and added rules (the §5.5 table). |
| A19 | §5.3, §7 | A slot missing from the recap is `invalid_input`, naming its position and name. |
| A20 | §5.3, §7 | An unremembered set (`load: null` plus a note) is accepted. |
| A21 | §5.3 | Recap bodyweight creates an entry, appears in the morning read, and is deleted with the workout. |
| A22 | §5.3, §7 | `performed_on` defaults to today in the profile timezone (`now` = 23:30 UTC, Pacific/Auckland gives the next day). Backdating works; a future date is invalid. |
| A23 | §5.3, §6 | Dropped slots still complete the session. A repeat is allowed, with a warning. |
| A24 | §5.3 | An inline `{create}` movement exists only after the commit. |
| A25 | §2.4 | `preview_write` writes nothing. A write tool called without `confirm_token` fails input validation. Row counts (excluding `_litestream_*`) are unchanged. |
| A26 | §2.4 | A token from different arguments, a different tool, another user, or past its 1h expiry is `confirm_token_invalid`. |
| A27 | §2.4 | The commit echoes the stored record with ids, and `get_workout` returns it identically. |
| A28 | §5.4 | `update_workout` replaces the record by id. `created_at` is kept and `updated_at` changes. |
| A29 | §7 | A duplicate preview warns. `delete_workout` removes the duplicate, and completion is recomputed. |
| A30 | §5.5 | `get_progression` by movement or name respects the limit, includes sides, date and gym, spans programs and excludes drops. |
| A31 | §5.5, §7 | `get_progression(family)` aggregates paused and normal bench, and excludes unlinked movements. |
| A32 | §5.5 | `list_recent_workouts` and `list_movements` work. `search_library` filters by query, family, `uses_equipment`, `available_equipment` and `movement_pattern`, and reports a `total`. |
| A33 | §5.6 | `promote_swap` touches only uncompleted sessions, and the proposal then disappears. |
| A34 | §5.6, §7 | Merging moves history and makes the merged name an alias. A `rep_unit` mismatch is `conflict`. |
| A35 | §5.6 | `create_movement` with the library or unlinked, link and relink, and the `add_alias` collision hint. |
| A36 | §5.6, §6 | Skip and unskip. Skipping a session that has a workout is `conflict`. |
| A37 | §6 | Recording D3 before D2 leaves D2 as next. |
| A38 | §5.6 | `update_profile` replace and append work, units and timezone are validated, and `get_profile` reflects them. |
| A39 | §5.6 | `record_bodyweight` works standalone, and the morning read uses the latest entry. |
| A40 | §7 | Negative and zero loads are stored. The load unit is defaulted, and a unit without a load is invalid. |
| A41 | §7 | A timed hold stores seconds; `unit: "reps"` on a seconds movement is invalid. |
| A42 | §8, §7 | After the third identical swap, `triggered_proposals` and the morning read list it. `dismiss_proposal` suppresses it. |
| A43 | §8 | Recent notes come back (≤10, ≤90 days), and dismissed profile notes are listed. |
| A44 | §9 | User B gets `not_found` for user A's ids, and B's lists exclude A's data. |
| A45 | auth | No token gives 401 with `resource_metadata`. Wrong `aud`, wrong `iss`, an expired token, `alg` HS256, a missing `exp`, or an unknown `kid` (after refresh) all give **401, never 500**. An unknown subject gets `forbidden` naming the subject. |
| A46 | auth | Both metadata paths return the exact `resource` and a single authorization server. |
| A47 | §8 | The manual is in the instructions, `get_manual` and `get_next_session`. Every two-phase tool requires `confirm_token`, and its description contains the WRITE sentence. |
| A48 | §7.2 | `content[0].text` decodes to `structuredContent`. Every tool matches its contract snapshot (title, annotations with explicit pointer values, description, schemas). |
| A49 | §7 | Replaying a committed `confirm_token` returns the original response with the "already committed" warning. Nothing is written and row counts are unchanged. |
| A50 | — | The edge suite passes under both the `2025-11-25` and `2026-07-28` protocol versions. |
| A51 | — | A handler panic gives an `internal` tool error with a request id, and the server keeps serving. |
| A52 | — | Outputs whose enum fields are null (a set with no load, a performance with no reason) pass the SDK's output-schema validation. |

---

## 12. Out of scope (do not build)

- Everything in UX §10.
- Any UI, and any HTML beyond the `/` text.
- An OAuth authorization server.
- Free-standing workouts.
- Deleting movements.
- Editing programs beyond promoting a swap.
- Rate limiting, metrics endpoints, multi-region, staging.
- Containers, a container registry, Kamal or any other deploy platform. Production is a binary, two systemd units and Caddy.
- RPE or RIR fields.
- Prompts or resources beyond tools.
- MRTR or elicitation (§6, later).
- Program generation or advice of any kind.

---

## 13. Rev 2 research basis

**Layout and architecture**
- [go.dev module layout](https://go.dev/doc/modules/layout) and the Google Go style guide on [package names](https://google.github.io/styleguide/go/decisions#package-names) and [package size](https://google.github.io/styleguide/go/best-practices#package-size).
- [Ryer 2024](https://grafana.com/blog/2024/02/09/how-i-write-http-services-in-go-after-13-years/), [Johnson](https://www.gobeyond.dev/standard-package-layout/), [Edwards 2025](https://www.alexedwards.net/blog/11-tips-for-structuring-your-go-projects), and [mcp-grafana](https://github.com/grafana/mcp-grafana).

**Go 1.26 and 1.27**
- The [1.26](https://go.dev/doc/go1.26) and [1.27](https://go.dev/doc/go1.27) release notes: uuid, json/v2, `new(expr)`, `errors.AsType`, `httptest.NewTestServer`, embedded-field literal keys, `stdversion` in `go test`.
- [toolchain](https://go.dev/doc/toolchain) and [go fix](https://go.dev/blog/gofix).

**SQLite**
- [modernc changelog](https://gitlab.com/cznic/sqlite/-/blob/master/CHANGELOG.md), [STRICT](https://www.sqlite.org/stricttables.html), [busy handler](https://www.sqlite.org/c3ref/busy_handler.html), [foreign keys and ALTER](https://www.sqlite.org/lang_altertable.html).
- Litestream [tips](https://litestream.io/tips/) (one replicator; never TRUNCATE checkpoints) and the [v0.5.17 release](https://github.com/benbjohnson/litestream/releases/tag/v0.5.17). The release has `.deb` packages and `checksums.txt`, and its packaged unit runs as root, which is why the drop-in exists.
- sqlc was rejected because of unreleased SQLite parser fixes ([#4523](https://github.com/sqlc-dev/sqlc/issues/4523), [#4535](https://github.com/sqlc-dev/sqlc/pull/4535)), its tool-dependency weight, and the merge conflicts its generated files would cause between parallel agents.

**MCP and auth**
- go-sdk v1.8.0 [features.go](https://github.com/modelcontextprotocol/go-sdk/blob/v1.8.0/mcp/features.go) (name-sorted lists), [auth.go](https://github.com/modelcontextprotocol/go-sdk/blob/v1.8.0/auth/auth.go) (ErrInvalidToken → 401), [server.go](https://github.com/modelcontextprotocol/go-sdk/blob/v1.8.0/mcp/server.go) (output validation), [auth example](https://github.com/modelcontextprotocol/go-sdk/tree/v1.8.0/examples/server/auth-middleware) (golang-jwt).
- github-mcp-server [toolsnaps](https://github.com/github/github-mcp-server/blob/main/internal/toolsnaps/toolsnaps.go).
- Claude connector [review criteria](https://claude.com/docs/connectors/building/review-criteria) and [authentication](https://claude.com/docs/connectors/building/authentication); OpenAI [developer mode](https://developers.openai.com/api/docs/guides/developer-mode); [WorkOS AuthKit MCP](https://workos.com/docs/authkit/mcp); [MRTR](https://modelcontextprotocol.io/specification/2026-07-28/basic/patterns/mrtr).

**Testing, ops and deploy**
- Go [TestComments](https://go.dev/wiki/TestComments), [fuzzing](https://go.dev/doc/security/fuzz), [golangci-lint install guidance](https://golangci-lint.run/docs/welcome/install/local/).


**Deploy: Kamal evaluated and dropped (rev 2.1, 2026-10-02)**
- [Kamal](https://github.com/basecamp/kamal/releases) is healthy:
  - v2.12.0 shipped on 18 June 2026, and releases come roughly quarterly.
  - Commits land every month, and 37signals runs its own products on it.
  - The core team is small: one engineer wrote about 181 of the 250 commits in the year to October 2026.
- For one static binary with 1–2 users, though, it added a lot:
  - Ruby, Docker and a registry tunnel on the laptop
  - Docker, kamal-proxy and two containers on the server
  - aligning user ids across those containers
  - a design tax: zero-downtime deploys overlap two processes on the SQLite file
- systemd plus [Caddy](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy#lb_try_duration) gives the same practical result with fewer parts:
  - `lb_try_duration` holds requests while hewn restarts, and per [`lb_retry_match`](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy#lb_retry_match) "if the connection to the upstream failed, a retry is always allowed".
  - Caddy also flushes `text/event-stream` responses immediately.
- **Alternatives considered:**
  - [Uncloud](https://github.com/psviderski/uncloud): pre-1.0, and built for clusters.
  - [Dokku](https://github.com/dokku/dokku): a PaaS layer to learn, where the Litestream sidecar is awkward.
  - [Coolify](https://github.com/coollabsio/coolify) and [Dokploy](https://github.com/Dokploy/dokploy): heavy platforms with a web UI.
  - Managed hosts: they would abandon the droplet, at 3–4× the cost by legacy hewn's own estimate.
  - Docker Compose: containers without the benefits.
