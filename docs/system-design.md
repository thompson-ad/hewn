# Hewn — System Design

Status: rev 4 (2026-10-04), as built and shipped in `v0.1.0` (2026-10-14) and `v0.2.0` (2026-10-24), and kept current since. A change that alters a shape updates the section it touches and adds a record in `docs/decisions/`.

- Behaviour comes from `docs/ux-spec.md`. It is authoritative for what the product does. §0.2 says which parts of it step 1 implements; the rest is in the roadmap, not dropped.
- This document fixes every technical decision for step 1.
- `docs/roadmap.md` says what comes next and the three rules that keep it cheap.
- `CLAUDE.md` is the agent guide, `.claude/skills/` holds the procedures (adding a tool, agent QA), `docs/decisions/` holds why, and `docs/runbook.md` says how it runs.

**Rules for changes**

- Follow this document. Where it is silent, choose the simplest behaviour consistent with the UX spec, and record the choice if it changes a shape.
- Where it contradicts reality (the SDK's API differs, a fixture disagrees), implement what reality does, record the divergence in `docs/decisions/`, update this document, and keep going. Never resolve a conflict silently.
- **Never preclude a roadmap step.** Migrations are additive. Tools are never renamed or removed. New fields are optional. Check the roadmap before changing a shared type.

---

## 0. Decisions

How the design got here (revisions 2.1 to 4) is in git at `v0.1.0`; the reasons that still matter are decision records 0001–0016.

### 0.2 Step 1 scope against the UX spec

| UX spec | Step 1 | Deferred to |
|---|---|---|
| §5.1 Onboarding: profile | In | |
| §5.1 Program upload, steps 1, 3, 4, 5 | In | |
| §5.1 step 2: ask only about ambiguous names | In, through preview plus `resolutions` | Ranked candidates: step 2 |
| §5.2 Session read | In, without equipment flags and pending proposals | Step 5 |
| §5.3 Recap write | In, without triggered proposals | Step 5 |
| §5.4 Corrections | In | |
| §5.5 Desk time | In | |
| §5.6 Promote a swap | — | Step 5 |
| §5.6 Merge, create, add alias | — | Step 2 |
| §5.6 Link or re-link | In | |
| §5.6 Skip a session | In | |
| §5.6 Update the profile | In | |
| §5.6 Record bodyweight | In the recap only | Standalone: step 2 |
| §6 Position | In | |
| §7 Edge cases | In, except: *Same swap recurring*, *Equipment busy or missing* alternatives, *Note that sounds durable* proposals, *Two movements turn out to be the same lift* | Step 5, 5, 5, 2 |
| §8 Manual rules on proposals | Agent-side only: the manual says what to do; the app computes nothing | Step 5 |
| §9 Constraints | All kept, plus two: a workout need not answer a session; a session need not have a week and day | |
| §10 Out of scope | Unchanged | |

Everything deferred is a new tool, a new table, or a new optional field. Nothing in step 1 has to change to add it.

### 0.4 Step 3: one-off workouts, rotations, programs from the library

Shipped as `v0.2.0` on 2026-10-24 (decisions 0038–0041). It adds UX §5.3's one-off workouts, §5.7 going off-plan, §5.8 building from the library, §6's rotations and §7's rows for them.

| Change | Where |
|---|---|
| `session` optional on `record_workout` and `update_workout`; a correction keeps the workout's kind | §5.5, §7.3 |
| A document without weeks is a rotation; `programs.repeats` | §4, §5.2, §5.3 |
| Rotation position by pass; `Position.pass` | §5.4, §7.3 |
| Rotation skips count for one pass; `rotation_skips` | §4, §5.6 |
| Adding a session to a rotation re-imports it; no new tool | §5.3, decision 0039 |
| Building from the library is manual guidance only; the server is unchanged | §8, decision 0038 |

### 0.3 Decisions carried from rev 2.1

| # | Decision | Where |
|---|---|---|
| 1 | Everything is called `hewn`: repo `thompson-ad/hewn` (private), module `github.com/thompson-ad/hewn`, binary, system user and service `hewn`, database `hewn.db`. The legacy repo is `hewn-legacy`, archived. | §3 |
| 2 | One static Go binary with SQLite, run by systemd on the existing droplet, Caddy in front for HTTPS. The MCP endpoint is `https://app.hewn.me/mcp`. | §1, §10 |
| 3 | WorkOS AuthKit is the OAuth authorization server. Hewn is only a resource server: it verifies JWTs with `golang-jwt` and `keyfunc` and allowlists users with `hewn user add`. | §9 |
| 4 | Litestream streams the database to Cloudflare R2. A snapshot is taken before any migration. | §10 |
| 5 | Programs arrive as canonical markdown. The agent converts other formats into it. The app parses deterministically and keeps the submitted text. | §5.2 |
| 6 | The profile is opaque text apart from units and timezone. Gym equipment lives in the profile; the agent uses it with `search_library`. | §7.4 |
| 7 | Reads return only the library fields the UX spec relies on. The app never suggests a load. | §7.4 |
| 8 | In step 1 every workout answers a session of the active program. Extra work is an *added* performance. Since step 3 a workout may answer none (a one-off). | §5.5 |
| 9 | For unilateral slots, "3 × 8–10" means three sets per side. | §5.5 |
| 10 | Import continues history: a document name that matches a library entry resolves to the user's existing movement linked to it, if there is exactly one. | §5.1 |
| 11 | Programs are immutable and never deleted. Replacing one deactivates it. | §5.3 |
| 12 | Each set's load carries its own unit. "Today" is the current date in the profile's timezone. | §5.8 |
| 13 | Deleting a workout also deletes the bodyweight entry recorded with it. | §5.5 |
| 14 | Six packages organised by role, features as files. A pure domain core (`training`) under an imperative shell (`mcpserver`). Dependencies passed explicitly; no DI framework; no interface until a second implementation exists. | §3 |
| 15 | Hand-written SQL through `database/sql`, all in one `sqlite` package, with a writer handle and a reader pool. No ORM, no sqlc. | §3, §10.3 |
| 16 | `tools/list` is served sorted by name (the SDK's behaviour). | §7.2 |
| 17 | Deploys are a script, not a platform. Only one process ever opens the database. | §10.4 |

---

## 1. Shape

```
Claude / ChatGPT  (web, desktop, mobile)
   │  MCP over HTTPS — Streamable HTTP, stateless
   │  Authorization: Bearer <JWT from AuthKit>  ◄──── OAuth 2.1 sign-in (PKCE, CIMD/DCR) ──── WorkOS AuthKit
   ▼
app.hewn.me ── Caddy (automatic HTTPS; holds requests while hewn restarts) ── DigitalOcean droplet
   │  reverse_proxy 127.0.0.1:8080
   └── hewn.service (systemd, user hewn)
         litestream replicate -exec "/opt/hewn/current/hewn serve"
            │  RequireBearerToken → mcp server (recover/log middleware) → tool handler
            │  handler: db.Read → load → pure training rules → shape output; a write: plan, then save, in one db.Write (§6)
            └── /var/lib/hewn/hewn.db (WAL) ── WAL ──► Cloudflare R2 (hewn-backups)

Deploys: laptop cross-compiles → uploads /opt/hewn/releases/<sha> → switches the `current` symlink
         → systemctl restart hewn → health check. Rollback: `make rollback SHA=<previous>`.
```

---

## 2. Stack and versions

| Concern | Choice |
|---|---|
| Go | `go 1.27.1` in `go.mod`, with `toolchain go1.27.5` for standard-library security fixes govulncheck reported (decision 0019; go1.27.2 until 2026-10-23, bumped for GO-2026-6809 in `crypto/x509`; go1.27.3 until 2026-12-22, bumped for GO-2026-7052 and four others in `net/http` and `encoding/json`). Every build, local or CI (`go-version-file: go.mod`), uses that toolchain; `GOTOOLCHAIN=auto` downloads it. |
| MCP | `github.com/modelcontextprotocol/go-sdk` v1.8.0: packages `mcp`, `auth` and `oauthex`, plus `github.com/google/jsonschema-go` v0.4.3 (already an SDK dependency) for enum schemas. |
| SQLite | `modernc.org/sqlite` v1.60.1 (pure Go, driver name `sqlite`). Requires go ≥ 1.26. |
| JWT | `github.com/golang-jwt/jwt/v5` v5.3.1 (already an SDK dependency) and `github.com/MicahParks/keyfunc/v3` v3.8.2. |
| Test assertions | The standard `testing` package plus `github.com/google/go-cmp` v0.7.0 (already an SDK dependency). No testify. |
| Standard library in use | `uuid` (NewV7), `encoding/json`, ServeMux method and wildcard patterns, `log/slog`, `embed`, `time/tzdata`, `cmp.Or`, `errors.AsType`, `new(expr)`, `strings.Lines`, `sync.OnceValues`, `signal.NotifyContext`, `testing/synctest`, `T.Context`, `T.ArtifactDir`. |
| Tooling (kept out of `go.mod`) | golangci-lint v2.14.0 (binary, or `go run …@v2.14.0`); govulncheck via `go run golang.org/x/vuln/cmd/govulncheck@v1.8.0`; `go fix`; `go mod tidy -diff`; shellcheck in CI. |
| Artifact | A static Linux binary: `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o build/hewn ./cmd/hewn`. Go stamps the commit; `debug.ReadBuildInfo` reads it back for `hewn version` and `/up`. `GOARCH` matches the droplet (amd64; `docs/runbook.md`). |
| Runtime and deploy | systemd on the existing Ubuntu droplet. Caddy 2.11 from its official apt repository. `scripts/provision.sh` (run once) and `scripts/deploy.sh` over SSH. No Docker, registry or Ruby. |
| Backups | Litestream 0.5.17 from its official `.deb`, checksum-verified, supervising the app and streaming to Cloudflare R2. |
| Authorization server | WorkOS AuthKit (hosted). |

**Direct dependencies:** the go-sdk, modernc sqlite and keyfunc. Nothing else is added without a recorded decision.

**SDK v1.8.0 facts, verified in the source and end to end** (decision 0018). Before changing edge code, run `go doc` on the pinned SDK, and implement what it actually does if this list is wrong.

- **Tools**
  - `tools/list` is served **sorted by tool name**.
  - `mcp.AddTool[In,Out]` infers both schemas. The SDK validates input before the handler runs, and a refusal is an `isError` result in the validator's words; Hewn's `checkArguments` middleware checks first against the same schema, so that never shows (decision 0037).
  - A struct field is **required unless tagged `omitempty` or `omitzero`**. The `jsonschema:"…"` tag sets only the description. Structs get `additionalProperties: false`.
  - Enums need `jsonschema.For[T](&jsonschema.ForOptions{TypeSchemas: …})`, set on `Tool.InputSchema` and `Tool.OutputSchema`.
- **Results and errors**
  - `Out` becomes `structuredContent`. If `Content` is unset, the SDK adds a JSON text block.
  - A plain returned `error` becomes `isError: true` text. A returned `*jsonrpc.Error`, or an output-schema validation failure, becomes a **protocol error**. Never return the former; keep output schemas truthful.
  - A nullable enum (pointer to an enum type) must list `null` among its enum values.
- **Annotations:** `ReadOnlyHint` and `IdempotentHint` are `bool`. `DestructiveHint` and `OpenWorldHint` are `*bool`, and **nil means true**.
- **Middleware:** the SDK does **not** recover panics. `Server.AddReceivingMiddleware` wraps every method on the handler's goroutine; use it for recovery and logging.
- **Streamable HTTP:** `mcp.NewStreamableHTTPHandler(getServer, opts)`. With `Stateless: true`: no session id, GET and DELETE return 405. Options `MaxRequestBodyBytes` and `PropagateRequestCancellation`. Its DNS-rebinding guard is on by default and answers 403 to any request on a loopback listener whose `Host` is not loopback, which is every request Caddy proxies; production sets `DisableLocalhostProtection` (the listener is loopback-only behind Caddy), development keeps the guard.
- **Protocol:** the v1.8.0 client speaks 2026-07-28 (`server/discover`, no `initialize`). The server also answers 2025-11-25 clients and bare `tools/list` or `tools/call` POSTs with no handshake; the instructions arrive either way.
- **Auth:** `auth.RequireBearerToken(verifier, opts)` returns 401 **only** for errors wrapping `auth.ErrInvalidToken`; anything else is a 500. It re-checks `exp` with `opts.ClockSkew`. Inside a tool, identity is `req.Extra.TokenInfo` (nil over in-memory transports). `auth.ProtectedResourceMetadataHandler` serves RFC 9728 metadata.

---

## 3. Architecture and layout

**Principles**

- **Packages are architectural roles; features are files inside them.**
- **Functional core, imperative shell.** All product rules are pure functions in `training`. A tool handler loads a snapshot, calls a rule, saves the outcome in one transaction.
- **Explicit wiring.** `main` calls `run(ctx, args, getenv, stdout, stderr) error`, and `mcpserver.New(...)` takes every dependency as an argument. `routes.go` lists every route.
- **Interfaces only at the consumer, only when needed.** The one used is the SDK's `auth.TokenVerifier`. Tests run against real SQLite and real JWTs: no mocks, no repository interfaces.
- **One error type**, `training.Error`, translated at the storage edge (`sql.ErrNoRows` → `not_found`) and rendered at the MCP edge.
- **Standard library first.**

```
hewn/
├── CLAUDE.md                            the agent guide, loaded into every session: index, architecture in a screen, rules, commands, gotchas (under 60 lines)
├── .claude/skills/add-tool/, agent-qa/  procedures loaded on demand: add or change a tool; QA agent behaviour against the manual
├── .claude/rules/testing.md             test style, loaded only when a test file or test package is touched
├── cmd/hewn/                            main.go: main → run(); config.go (§10.1); serve.go (§10.6); admin.go: version | migrate | user add|list|remove
├── internal/
│   ├── training/                        pure domain — imports stdlib only (enforced by internal/arch)
│   │   ├── training.go                  package doc; Profile; the shared vocabulary and JSON tags (§7.3)
│   │   ├── errors.go                    Error{Code, Field, Message, Hint}, codes, constructors
│   │   ├── ids.go                       NewID(kind) = prefix + base32(uuid.NewV7()); CheckID(kind, s)
│   │   ├── names.go                     Key(); MovementRef resolution (§5.1) over loaded snapshots
│   │   ├── planned.go                   the movements a write creates: what each reference means given them, sharing, name clashes, stored ids (§5.1)
│   │   ├── library.go, library.json     embedded library (§5.8): indexes, Search, UsableWith, Brief
│   │   ├── position.go                  completion + next session (§5.4); SessionRef validation; SessionLabel
│   │   ├── programs.go                  import plan, resume point (§5.3); skip rules (§5.6)
│   │   ├── recap.go                     recap normalisation (§5.5) — the hot spot: the deepest tables live here
│   │   ├── correction.go                the rules only a correction has (§5.5): what it keeps, and effects that say only what changes
│   │   ├── profile.go                   replace/append, units, timezone (§5.6)
│   │   ├── next.go                      session-read assembly (§7.4)
│   │   ├── idempotency.go               a write's idempotency key: its form, the arguments' hash, replay or conflict, the 7-day lifetime (§6)
│   │   ├── confirm.go                   a host's confirmation of a write: the signed state, its expiry, the message (§6)
│   │   └── movements.go                 progression, link rules (§5.6)
│   ├── programdoc/                      canonical markdown → Document, line-numbered problems (§5.2); golden + fuzz tests
│   ├── sqlite/                          the only database/sql user
│   │   ├── sqlite.go                    Open (writer + reader pool), DB.Read / DB.Write, Tx, Close
│   │   ├── migrate.go, migrations/      user_version migrator, pre-migration snapshots, 0001_init.sql (the whole §4 schema), CHECKSUMS
│   │   ├── shared.go                    loaders several features use (user, profile, the user's movements)
│   │   ├── programs.go, workouts.go, profile.go, movements.go
│   │   ├── idempotency.go               idempotency keys: read, store, purge by age
│   │   ├── history.go                   last performances, progression
│   │   └── sqlitetest/                  migrated template copied per test (sync.OnceValues + VACUUM INTO); seeders for sqlite's own tests only
│   ├── authn/                           AuthKit verifier (golang-jwt + keyfunc) → *auth.TokenInfo; dev-token guard (§9)
│   │   └── authntest/                   test issuer: JWKS server + token minting
│   ├── mcpserver/
│   │   ├── server.go                    Config; New(cfg, db, lib, verifier, now, log) http.Handler
│   │   ├── routes.go                    every route (§10.2), and the /mcp body limit (limitBody)
│   │   ├── middleware.go                HTTP request log; MCP receiving middleware: recover, log, rate limit
│   │   ├── arguments.go                 checkArguments: the input-schema check in Hewn's words, before the SDK's (decision 0037)
│   │   ├── confirm.go                   confirmWithHost: a write asks a 2026-07-28 host that takes form elicitation, behind a setting (§6)
│   │   ├── tool.go                      addTool (kind → annotations, schemas incl. null-aware enums, user resolution, error rendering);
│   │   │                                addWriteTool (a write from its plan and save: the preview, the commit and its result), keyedWrite (the write's transaction and
│   │   │                                its idempotency key), the preview_write registry and dispatcher (§6)
│   │   ├── manual.go, manual.md         embedded manual (§8), served as the server's instructions and the resource hewn://manual, with its version
│   │   ├── landing.go, landing.html     the landing page at `/` (§10.2): what Hewn is, how to connect; no scripts, no user data
│   │   ├── profile.go                   get_profile, update_profile
│   │   ├── programs.go                  import_program, get_program, skip_session
│   │   ├── workouts.go                  record_workout, get_workout, list_recent_workouts, update_workout, delete_workout
│   │   ├── next.go                      get_next_session
│   │   ├── history.go                   get_progression
│   │   ├── movements.go                 list_movements, search_library, link_movement
│   │   ├── testdata/tools/<name>.json   per-tool contract snapshot; testdata/tools-baseline/ frozen at each tag (§11.3)
│   │   └── mcpservertest/               the protocol driver: production server on httptest + authntest issuer + sqlitetest DB; SDK client with bearer token
│   ├── hewntest/                        the DSL layer (§11.1): Start, User, self-verifying fixtures and builders, one file per area
│   ├── arch/                            guard tests only: import boundaries, and every error's hint (§11.3)
│   └── acceptance/                      black-box scenarios through hewntest, own result structs, one file per feature area:
│                                        edge · programs · workouts · profile · next · movements · journey · sweep
├── testdata/programs/30-training-weeks/       index.md + week-01…30.md: the reference program
├── Makefile, .golangci.yml, .gitignore        `make check` is the definition of done
├── deploy/hewn.service, Caddyfile, litestream.yml, hewn.env   (§10.4)
├── scripts/provision.sh, deploy.sh, remote.sh, smoke.sh, qa-tool.sh, chaos-proxy.mjs, load.mjs
├── .github/workflows/ci.yml
├── README.md
└── docs/
    ├── ux-spec.md, system-design.md, roadmap.md
    ├── movement-schema.md               the library's schema (v1.3.0)
    ├── decisions/                       one record per decision that changed a shape; frozen once written
    ├── runbook.md                       production and local operations, the host
    └── qa-script.md                     the agent QA script and its run log
```

- **Import direction:** `cmd → mcpserver → {sqlite, programdoc, training}`; `sqlite → training`; `authn` and `programdoc` import nothing internal; `training` imports nothing internal; `hewntest → {mcpservertest, sqlitetest, authntest, training}`; `acceptance → hewntest` only. `cmd` hands `authn`'s verifier to `mcpserver` as an `auth.TokenVerifier`. The `arch` guard test (§11.3) fails the build when any of this is violated.

**Reference inputs:** `internal/training/library.json` is the movement library (609 movements, schema v1.3.0, `docs/movement-schema.md`); `testdata/programs/30-training-weeks/` is the reference program. Both were committed before the build and are canonical here.

---

## 4. Data model

The full DDL lives in `internal/sqlite/migrations/0001_init.sql`.

**Conventions**

- **Every table is `STRICT`.** Tables with composite primary keys and small rows are also `WITHOUT ROWID`.
- **Ids** are text: a kind prefix plus 26 characters of lowercase base32 of a UUIDv7 (§7.2).
- **Timestamps** are fixed-width UTC `time.RFC3339`, e.g. `2026-10-01T06:12:00Z`. Every `*_at` column has `CHECK (<col> GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')`.
- **Local dates** are `YYYY-MM-DD`. Every date column has `CHECK (<col> GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]')`.
- **Never bind a `time.Time`.** Format it first.
- **Extensible enums** (measure units, deviation reasons, load units, distance units) are validated in Go, not with `CHECK`. Fixed ones use `CHECK`.
- **Every query filters by user**, directly or through an owned parent. Every exported `sqlite` method takes `userID`.
- **The schema version is `PRAGMA user_version`.** There is no migrations table.
- **Sessions are identified by `(program_id, ordinal)`.** `week` and `day` are labels, present on every session of a weekly program and null in a rotation.
- **A workout's session reference is nullable.** It is null for a one-off workout.

```sql
CREATE TABLE users (
  id           TEXT PRIMARY KEY,               -- usr_
  auth_subject TEXT NOT NULL UNIQUE,           -- AuthKit user id = JWT "sub"
  display_name TEXT NOT NULL,
  created_at   TEXT NOT NULL CHECK (created_at GLOB '…Z')
) STRICT;

CREATE TABLE profiles (                        -- `hewn user add` inserts users + profiles in one transaction
  user_id    TEXT PRIMARY KEY REFERENCES users(id),
  units      TEXT NOT NULL DEFAULT 'kg' CHECK (units IN ('kg','lb')),
  timezone   TEXT NOT NULL DEFAULT 'UTC',      -- IANA zone name, validated in Go
  body       TEXT NOT NULL DEFAULT '',         -- opaque markdown (UX §3 Profile)
  updated_at TEXT NOT NULL CHECK (updated_at GLOB '…Z')
) STRICT;

CREATE TABLE movements (
  id          TEXT PRIMARY KEY,                -- mov_
  user_id     TEXT NOT NULL REFERENCES users(id),
  name        TEXT NOT NULL,
  library_id  TEXT,                            -- library slug; NULL = unlinked; never an identity (UX §9)
  rep_unit    TEXT NOT NULL,                   -- 'reps' | 'seconds' (extensible; Go-validated)
  laterality  TEXT NOT NULL CHECK (laterality IN ('bilateral','unilateral','alternating')),
  merged_into TEXT REFERENCES movements(id),   -- reserved for roadmap step 2 (merge); always NULL in step 1; such rows are hidden everywhere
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
  resume_ordinal  INTEGER NOT NULL CHECK (resume_ordinal > 0),  -- sessions with a lower ordinal are completed
  is_active       INTEGER NOT NULL CHECK (is_active IN (0,1)),
  library_version TEXT NOT NULL,
  created_at      TEXT NOT NULL CHECK (created_at GLOB '…Z')
) STRICT;
CREATE UNIQUE INDEX one_active_program ON programs(user_id) WHERE is_active = 1;

CREATE TABLE program_weeks (                   -- label metadata; only for sessions that carry a week
  program_id TEXT NOT NULL REFERENCES programs(id),
  week       INTEGER NOT NULL CHECK (week > 0),
  title      TEXT,
  notes      TEXT,
  PRIMARY KEY (program_id, week)
) STRICT, WITHOUT ROWID;

CREATE TABLE sessions (
  program_id TEXT NOT NULL REFERENCES programs(id),
  ordinal    INTEGER NOT NULL CHECK (ordinal > 0),   -- 1..N in program order: the identity
  week       INTEGER CHECK (week > 0),               -- labels; NULL only for programs without weeks (roadmap step 6)
  day        INTEGER CHECK (day > 0),
  title      TEXT,
  PRIMARY KEY (program_id, ordinal),
  UNIQUE (program_id, week, day),                    -- NULLs are distinct, so unlabelled sessions don't collide
  CHECK ((week IS NULL) = (day IS NULL)),
  FOREIGN KEY (program_id, week) REFERENCES program_weeks(program_id, week)   -- not enforced while week IS NULL
) STRICT, WITHOUT ROWID;

CREATE TABLE slots (
  program_id    TEXT NOT NULL,
  ordinal       INTEGER NOT NULL,
  position      INTEGER NOT NULL CHECK (position > 0),
  movement_id   TEXT NOT NULL REFERENCES movements(id),
  document_name TEXT NOT NULL,                 -- exercise name as written
  sets          INTEGER NOT NULL CHECK (sets BETWEEN 1 AND 20),
  min_value     INTEGER NOT NULL CHECK (min_value > 0),
  max_value     INTEGER NOT NULL CHECK (max_value >= min_value),
  unit          TEXT NOT NULL,                 -- 'reps' | 'seconds'
  PRIMARY KEY (program_id, ordinal, position),
  FOREIGN KEY (program_id, ordinal) REFERENCES sessions(program_id, ordinal)
) STRICT, WITHOUT ROWID;
CREATE INDEX slots_by_movement ON slots(movement_id);

CREATE TABLE session_skips (
  id         TEXT PRIMARY KEY,                 -- skp_
  program_id TEXT NOT NULL,
  ordinal    INTEGER NOT NULL,
  reason     TEXT,
  created_at TEXT NOT NULL CHECK (created_at GLOB '…Z'),
  UNIQUE (program_id, ordinal),
  FOREIGN KEY (program_id, ordinal) REFERENCES sessions(program_id, ordinal)
) STRICT;

CREATE TABLE workouts (
  id           TEXT PRIMARY KEY,               -- wo_
  user_id      TEXT NOT NULL REFERENCES users(id),
  program_id   TEXT,                           -- nullable pair: a workout that answers no session (roadmap step 3).
  ordinal      INTEGER,                        --   step 1 tools always set both.
  performed_on TEXT NOT NULL CHECK (performed_on GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
  gym          TEXT NOT NULL,
  notes        TEXT,
  created_at   TEXT NOT NULL CHECK (created_at GLOB '…Z'),
  updated_at   TEXT NOT NULL CHECK (updated_at GLOB '…Z'),
  CHECK ((program_id IS NULL) = (ordinal IS NULL)),
  FOREIGN KEY (program_id, ordinal) REFERENCES sessions(program_id, ordinal)   -- SQLite skips the check while either is NULL
) STRICT;
CREATE INDEX workouts_by_user_date ON workouts(user_id, performed_on);
CREATE INDEX workouts_by_session   ON workouts(program_id, ordinal);

CREATE TABLE performances (
  id                     TEXT PRIMARY KEY,     -- prf_
  workout_id             TEXT NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
  position               INTEGER NOT NULL,
  slot_position          INTEGER,              -- NULL for 'added'
  status                 TEXT NOT NULL CHECK (status IN ('done','swapped','dropped','added')),
  movement_id            TEXT REFERENCES movements(id),   -- performed; NULL only for 'dropped'
  prescribed_movement_id TEXT REFERENCES movements(id),   -- slot's movement when recorded; NULL for 'added'
  reason                 TEXT,                 -- optional; NULL for 'done' (validated in Go). 0001's own comment still says it is required, and can't change (decision 0073)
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
CREATE INDEX bodyweight_by_workout ON bodyweight_entries(workout_id);
```

Later migrations, one file each:

```sql
-- 0002_program_repeats.sql
ALTER TABLE programs ADD COLUMN repeats INTEGER NOT NULL DEFAULT 0 CHECK (repeats IN (0,1));   -- 1 = a rotation (§5.4)

-- 0003_rotation_skips.sql: each skip counts for the pass it falls in (§5.4), so there is no unique key
CREATE TABLE rotation_skips (
  id         TEXT PRIMARY KEY,                 -- rsk_
  program_id TEXT NOT NULL,
  ordinal    INTEGER NOT NULL,
  reason     TEXT,
  skipped_on TEXT NOT NULL CHECK (skipped_on GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),   -- today in the profile's timezone, or the rotation's latest event when later (§5.6)
  created_at TEXT NOT NULL CHECK (created_at GLOB '…Z'),
  FOREIGN KEY (program_id, ordinal) REFERENCES sessions(program_id, ordinal)
) STRICT;
CREATE INDEX rotation_skips_by_session ON rotation_skips(program_id, ordinal);

-- 0004_idempotency_keys.sql: a write sent with an idempotency_key stores its result here, in its own
-- transaction (§6, decision 0056). Rows are not small (a result is the write's whole JSON), so not WITHOUT ROWID.
CREATE TABLE idempotency_keys (
  user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,   -- a key is the user's own; removing a user removes their keys
  key         TEXT NOT NULL,                   -- 1–100 of [A-Za-z0-9_-], validated in Go
  tool        TEXT NOT NULL,                   -- the write tool the key was first used with
  args_sha256 TEXT NOT NULL CHECK (length(args_sha256) = 64),   -- hex SHA-256 of that call's arguments, the key left out
  result      TEXT NOT NULL,                   -- that call's structured result, as JSON
  created_at  TEXT NOT NULL CHECK (created_at GLOB '…Z'),
  PRIMARY KEY (user_id, key)
) STRICT;
CREATE INDEX idempotency_keys_by_age ON idempotency_keys(user_id, created_at);   -- the purge: keys over 7 days old

-- 0005_set_distance.sql: how far a set went (§5.5), NULL in every set stored before it
ALTER TABLE sets ADD COLUMN distance REAL CHECK (distance >= 0);   -- as given, in distance_unit; NULL not recorded
ALTER TABLE sets ADD COLUMN distance_unit TEXT CHECK ((distance IS NULL) = (distance_unit IS NULL));   -- 'm' | 'km' | 'mi' (extensible; Go-validated)

-- 0006_session_notes.sql: the text under a day header (§5.2)
ALTER TABLE sessions ADD COLUMN notes TEXT;   -- NULL when there is none, and for a program imported before the column
```

An older binary boots on all five: it never reads `repeats`, `rotation_skips`, `idempotency_keys`, a set's distance or a session's notes, and treats a rotation as a fixed list. A skip it writes for a rotation goes to `session_skips`, which the rotation rule doesn't read, so after rolling forward that skip has no effect and must be made again. It refuses an `idempotency_key` argument as a field its tools don't have, and its `hewn user remove` takes the user's keys with the user (the cascade). This was proved for `0004` with `589e8e4`, the binary in production when it was written: built from that commit, it booted on a database the new binary had migrated and written keyed calls to (warning that the schema is ahead, and carrying on), imported, recorded, corrected the profile, deleted and skipped, and the new binary then replayed the keys it had stored before.

For `0005`, `TestSetsFromBeforeDistance` inserts a set with the column list the older binary has, before the migration and after it, and reads both back with no distance. A correction rewrites a workout's sets, so one made by the older binary drops the distances that workout had.

For `0006`, `TestSessionsFromBeforeNotes` does the same with a session, and both read back with no notes. Nothing is backfilled: a program imported before the column, or by the older binary, has no session notes until it is imported again.

(`'…Z'` abbreviates the RFC3339 GLOB given in the conventions. Write it in full in the DDL.)

---

## 5. Domain rules

All rule functions live in `training` and are **pure**: their inputs are snapshots loaded by `sqlite` plus `now`; their outputs are decisions, normalised records or `*training.Error`; they do no I/O and never call `time.Now()`.

### 5.1 Names, aliases and resolution

**`Key(s)`** normalises a name: map `–` `—` `‐` `−` to `-` and `×` to `x`; lowercase (Unicode-aware); trim; collapse whitespace runs to one space.

Aliases are unique per user by key. A movement's own name is inserted as an alias when it is created.

**Resolving a `MovementRef`** (§7.3) for user U:

- `{id}`: must be U's live movement, else `not_found`. An id of another kind is `invalid_input`.
- `{name}`: alias key match → that movement (status `alias`). Otherwise a **planned movement** with that name, one this same write will create → that one, shared (status `library_new` or `unlinked_new`, as it is linked or not). Otherwise a library entry L whose `Key(name)` or `Key(source_name)` equals the key; then count U's live movements with `library_id = L.id`:
  - exactly one → it (status `library_existing`)
  - none → **plan** a movement named `L.name`, linked to L, with L's `rep_unit` and `laterality` (status `library_new`); if `L.name`'s key is already an alias of another of U's movements (one unlinked from L or relinked away), `conflict` with the hint *pass {id: …}*, in an import and a recap alike
  - more than one → status `ambiguous`; the error lists those movements as candidates with the hint *pass {id: …}*.
  - No alias and no library entry → status `unresolved`. What happens next depends on the caller (§5.3, §5.5).
- `{create: {name?, library_id?, rep_unit?, laterality?}}`: with `library_id`, the name defaults to the library name and `rep_unit`/`laterality` come from the entry (explicit values that contradict it are `invalid_input`); if U already has exactly one live movement linked to that entry, resolve to it instead of creating; if several, `ambiguous`. Without `library_id`, `name` is required and so are `rep_unit` and `laterality` unless the caller can infer them (§5.3). A name over 200 characters is `invalid_input` on `create.name`. A name whose key is already an alias of another movement is `conflict`.

Planned creations happen only on commit, each with its own-name alias.

**Planned movements** (`training/planned.go`, decision 0067). One module settles every reference in a recap or an import, and knows every creation in the write before it settles any name, so a name may come before or after the creation it means. The planned movements a `{name}` can find are those a `{create}` makes and, in an import, the unlinked ones created by default for names that match nothing (§5.3). Only a planned movement's own name counts, not an alias the import will add. References to one planned movement share it; two different creations with one name are `conflict`. A variant linked to a library entry under another name (*Paused Pull Up*) is not what the entry's own name means, so naming *Pull Up* still makes a second movement (decision 0021). A `{create}` that is itself an error creates nothing for a name to find. The caller says whether a name that matches nothing is created (an import) or refused (a recap), and words the errors for a name that is unresolved, already used, or created twice differently.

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

## Day 2 — Easy ride
Conversational pace. 5 min easy first.   ← session notes: any non-table text under a day header
| Exercise | Sets × Reps   |
|----------|---------------|
| Bike     | 1 × 30–45 min |           ← minutes, stored as seconds
```

Parsing (`programdoc.Parse(src string) (Document, []Problem)`, pure):

- **Lines** come from `strings.Lines`, processed in order, tracking the current week and day. A byte-order mark (U+FEFF) at the start of a line is dropped, before the first line or where files were joined; the stored source keeps it.
- **Week header**: `^#{1,3}\s*week\s+0*(\d+)\b(.*)$`, case-insensitive. Title is the trimmed remainder, or `Week N`.
- **Day header**: `^#{1,4}\s*day\s+0*(\d+)\b\s*[—–:-]?\s*(.*)$`, case-insensitive. Session title is the remainder, or null.
- **Week notes**: non-blank, non-table lines between a week header and its first day header, joined with newlines, wrapping `_` and `*` stripped.
- **Session notes**: non-blank, non-table lines between a day header and the next week or day header, before or after the day's tables, cleaned and joined as week notes are; null when there are none. Any other heading, such as `### Mobility`, stays in the notes. A line that is only a divider (three or more `-`, `*` or `_`, with or without spaces between them) is not a note. Supersets, tempo, coach notes, effort cues, rest between rounds, lead-ins and mobility are text here and are not structured (UX §5.1). Extra tables and extra columns are still ignored.
- **Tables** are runs of lines starting with `|`: row 1 header, row 2 separator. Cells split on `|`; an escaped `\|` is a pipe inside its cell. The name column is the first header containing `exercise`, `movement` or `lift`, or equal to `name`. The prescription column is the first header containing `sets`, `reps`, `prescription` or `dose`. A table missing either column, or outside a day section (the index table), is ignored with a warning that gives its line.
- **Name cell**: replace `[text](url)` with `text`, turn the inline HTML tags a pasted document carries into a space (`a`, `b`, `i`, `u`, `em`, `strong`, `span`, `br`, `font`, `sup`, `sub`, `small`, `mark`, `p` and `div`, in either case, opening or closing, with `name=value` attributes or none: `<b>`, `</B>`, `<br />`, `<a href="…">`), strip `*`, `_` and backticks, trim and collapse spaces. Any other angle-bracketed text is part of the name as written (`Curl <3`, `DB Row <bench supported>`, `Press <a little lighter>`), so a note in brackets never makes a name another movement's (decision 0059).
- **Prescription cell**: lowercase and trim, then match `^(\d+)\s*[x×*]\s*(\d+)(?:\s*[-–—]\s*(\d+))?\s*(s|sec|secs|second|seconds|min|mins|minute|minutes)?\.?\s*(?:(?:each|per)\s+(?:side|leg|arm)|/\s*(?:side|leg|arm))?$`. Gives sets, min, max (= min if absent) and unit (seconds if a time suffix is present). A minutes suffix applies to both ends of the range, and min and max are multiplied by 60: `1 × 30–45 min` is one set of 1,800–2,700 seconds, and nothing downstream sees minutes. A bare `m` is not a suffix, since it could mean metres. A distance is not a prescription. A per-side suffix is accepted and ignored; laterality comes from the movement.
- **Rotations**: a document with no week header and at least one day header is a rotation (`Document.Repeats`). Day headers, tables and session notes are as above; there are no week notes.

  ```markdown
  # Freestyle
  ## Day 1 — Push
  | Exercise | Sets × Reps |
  |---|---|
  | Flat BB Bench Press | 3 × 7–8 |
  ## Day 2 — Pull
  …
  ```
- **Errors**, collected in full with line numbers: unparseable prescription (its hint shows a rep range, a seconds range and a minutes example); empty name; duplicate week, or duplicate day within a week or a rotation; week without days or day without slots (when the day's tables were all ignored, the error names each one's line and why, as its warning does); no days (`no days: the document needs at least one "## Day N" header`); in a document with any week header, a day before the first one (today's error with `; a program has weeks throughout or none` appended); sets outside 1–20, reps outside 1–200, seconds outside 1–43,200 (12 hours, the ceiling a recorded set has too, §5.5), checked as seconds however the cell writes them (`1 × 800 min` is `seconds must be between 1 and 43200 (720 min), got 800 min`); an exercise name, week title or day title over 200 characters; document over 1,000,000 bytes (its error's hint says to leave out link-only columns or import a block of weeks with `resume_at`; decision 0036).
- **Warnings**, collected with their lines; they never stop an import. A table ignored, with why. Numbers that skip, which is what a document cut off or pasted short looks like (decision 0036): weeks between the first and the last present (`weeks 2–4 are missing`, `Week 3 is missing`), at the week after the gap, since a block of weeks may start after Week 1; and, within a week, each day number that another week has and this one lacks (`Week 5 has no Day 2`, `Week 5 has no Day 1 or Day 2`), at the week's header. A day number from 1 to the last that no week has is said once for the whole program (`no week has Day 3 (days number a week's sessions from 1; a rest day isn't one)`), at the first week's day after the first gap (decision 0072): a rest day was counted, or a day was lost from every week. The days are stored as the document numbers them. In a rotation, days that skip from Day 1 to the last are missing (`the rotation has no Day 2`), at the day after the first gap.
- **Program order**: sessions sorted by (week, day), or by day in a rotation, and numbered `ordinal` 1..N. A weekly program's sessions carry week and day. A rotation's carry neither, since the schema keeps the two together (§4); the day number only orders them, and outputs label them `Session N`.
- **Reference fixture facts** (assert in the golden test):

  | Fact | Value |
  |---|---|
  | Files | 31 (index.md + 30 weeks), concatenated index first |
  | Weeks / sessions / slots | 30 / 90 / 540 |
  | Unique names | 105, all exact library matches |
  | Seconds-unit slots | 24 |
  | Week notes | Every week reads `Perform in the order listed. Rest 2–3 min after the big lifts, ~90 s after everything else.` |
  | Ordinal 3 = Week 1 Day 3, slot 6 | `Side Plank`, 2 × 30–45 seconds |
  | Index table | ignored with one warning |

- **Fuzz targets** `FuzzParse` and `FuzzPrescription`, seeded with the 31 fixture files, a rotation fixture and every error case: no panics; deterministic; every problem's line lies within the document; accepted documents respect the bounds; ordinals run 1..N; `Repeats` holds exactly when there are no weeks.

### 5.3 Import (`import_program`, one call, previewable)

**Normalise** (pure; used by `preview_write` and by the commit):

1. Parse (§5.2). Any error → `invalid_input` listing every problem with its line. The title (the `title` input, else the document's, else *Untitled program*) is at most 200 characters.
2. Resolve each unique document name (§5.1 `{name}`), after applying `resolutions`: an entry `{name, movement}` replaces the default resolution of that document name with the given `MovementRef`. Then:
   - A `{name}`, whether a resolution's or the document's own, finds a movement this import creates before the library's entry, wherever each is in the document (§5.1, A86). If one name's resolution creates an unlinked *Pull Up*, the document's own *Pull Up* means it too. Such a name counts under the planned movement's status, and is listed under `unlinked` when that movement is, but it has no entry under `candidates` and raises no warning.
   - `unresolved` names, which match no planned movement either, are **planned as unlinked movements**, named as written, with `rep_unit` taken from the name's slots (if the slots disagree, `invalid_input` asking for a resolution) and `laterality` `bilateral`. They are listed under `unlinked` in the plan and raise a warning. Each also has an entry under `candidates`: what `training.Closest` finds for it, the user's movements as `{id, name}` and library entries as `{id, name, equipment, laterality}`, so the agent can re-preview with resolutions from the preview alone, search the library for a name none fits, or ask the user (decision 0064, A83). A name a resolution makes unlinked has no entry.
   - `ambiguous` names are `invalid_input`, listing candidates. The agent asks the user and passes `{id}`.
   - A resolution that points a name at movement B when the name's key already aliases movement A is `conflict` (*the name already means A; pass {id: A} or omit the resolution*).
3. `resume_at` (a `SessionRef`) must name a session in the document; default ordinal 1. A rotation's sessions have no labels, so only `{ordinal}` finds one (by week and day, the error's hint gives the ordinal of the day with that number: `a rotation's sessions go by ordinal: pass {ordinal: 2}`), and the sessions before it count as done in the first pass only (§5.4).
4. **Plan**: whether it is a rotation (`repeats`; `weeks` is 0); counts by status (`alias`, `library_existing`, `library_new`, `unlinked_new`); the `unlinked` names and the `candidates` of those nobody resolved; aliases to add (every document name → its movement, skipping keys already pointing there); the active program being replaced, with its completed count; the resume point and how many sessions it marks complete.
5. **Warnings**: a slot's unit differs from its movement's `rep_unit`; unlinked movements planned.

**Commit**, in one `db.Write`: create planned movements (each with its own-name alias); add document-name aliases; deactivate the old active program; insert the program (with `repeats`), weeks, sessions and slots with `library_version`; return the committed record.

**A session joins a rotation by re-import** (decision 0039). The agent fetches the active rotation's source (`get_program` with `include_source_document`), appends a day and imports the whole document. That is a new program replacing the old one, so its first pass starts empty. Workouts against the old program keep their history.

**Size in practice** (decision 0036). The whole document travels in one tool call, and the agent writes it twice (the preview, then the import), so the real ceiling is how much an agent can write in one reply, not the 1 MB limit. Measured on 2026-10-19 with the reference program: thirty weeks with a demo-link column (77 KB of arguments, about 21,000 tokens) was cut off mid-reply three times and never reached the server; the same program without the link column (36 KB, about 10,000 tokens) imported. Link-only columns carry nothing Hewn keeps, because demo links come from the library, so the manual and the tool description say to leave them out, and to import a longer program a block of weeks at a time with `resume_at`. A staged import that takes a long program in pieces is roadmap step 2.

### 5.4 Position (UX §6)

- **Active program**: the user's program with `is_active = 1`. At most one.
- **Completed session**: a workout by the user references `(program_id, ordinal)`; or a skip exists; or `ordinal < resume_ordinal`.
- **Overview status** precedence: `completed` (has a workout), `skipped`, `before_resume`, `pending`.
- **Next**: the uncompleted session with the lowest ordinal. None → the program is complete.
- **Labels**: `SessionLabel` renders `Week 3 Day 2` when week and day are present, else `Session 8`. Effects use it.
- No date, calendar or elapsed time affects position.

**Rotations** (`programs.repeats = 1`) never complete. A pure function takes the sessions, the resume ordinal and the rotation's events (its workouts and `rotation_skips`, each with ordinal, date, `created_at` and id), and returns the position and each session's status:

- **Walk** the events in order of (date, `created_at`, id), where a workout's date is `performed_on` and a skip's is `skipped_on`, and the id compared is its time-ordered part after the kind prefix, so a workout and a skip made in the same second go by which came first (decision 0041). Each event marks its session done in the current pass. When every session is done, the pass number goes up and the next pass starts empty. Pass 1 starts with the sessions before the resume ordinal done.
- **Next**: the first session in order not done in the current pass. Never null, so `program_complete` is always false.
- **`completed_sessions`**: the sessions done in the current pass. **`pass`**: the current pass, from 1.
- **Status**, per current pass: `completed` (a workout this pass), `skipped` (a skip this pass), `before_resume` (pass 1 only), `pending`. `get_next_session`'s `completed` is the same.

Example, sessions 1 Push, 2 Pull, 3 Legs:

| Event | Done this pass | Pass | Next |
|---|---|---|---|
| import | {} | 1 | 1 |
| workout on 1 | {1} | 1 | 2 |
| workout on 3 | {1, 3} | 1 | 2 |
| skip 2 | {} | 2 | 1 |
| workout on 2 | {2} | 2 | 1 |

Dates only order events; elapsed time still moves nothing. A backdated workout lands in the pass its date falls in, and every write recomputes from the events.

### 5.5 Workouts: normalising a recap (`record_workout`, `update_workout`)

The input is a `WorkoutIn` (§7.3), normalised in this order:

1. **Session**: when given, it must be in the active program; otherwise `no_active_program` or `not_found`. A recap may name that program with `program_id`, as the preview's `record.program_id` shows it (decision 0047): another program is `conflict` (`program_id: the active program is now "Freestyle" (prg_…), not prg_…`, hint *preview again*), checked before the session, so a session the new program lacks reads as the conflict and not as `not_found`. A `program_id` on a one-off is `invalid_input`. When absent, the workout is a **one-off**, with or without an active program: every performance must be `added` (otherwise `invalid_input` on `performances[i].status`, saying a one-off has no slots), a performance that leaves `status` out is `added` (decision 0065), and position does not move. A recap without a session loads no program, in the preview or the commit: a one-off needs none, and a correction that drops its workout's session is refused before one is needed. The commit's echo reads the position it left alone (A67).
2. **Date**: `performed_on` defaults to today in the profile's timezone (in `update_workout`, to the workout's stored date: decision 0029); must be on or before today, except that a correction may keep the date its workout already has, which can be after today once the profile's timezone moves west.
3. **Gym**: required, non-empty after trimming. It is wherever the workout was done, in the user's words: a gym, a road, a park, home.
4. **Performances**, in input order (`position` = index + 1):

   | status | slot | movement | reason | sets |
   |---|---|---|---|---|
   | `done` | required | optional; if given it must be the slot's movement | must be absent | any number; none when not recorded |
   | `swapped` | required | required, and different from the slot's movement | optional | any number; none when not recorded |
   | `dropped` | required | must be absent | optional | must be absent |
   | `added` | must be absent | required | optional, against a session as in a one-off (decision 0044) | any number; none when not recorded |

   - **Status** is required against a session. One left out is `invalid_input: performances[i].status: a performance against a session needs its status`, whose hint lists the statuses; in a one-off it means `added` (step 1, decision 0065).
   - Each slot appears at most once. **Every slot of the session must appear.** The error lists each missing slot by position and document name.
   - **No reason** (decision 0073): a deviation without one is stored with a null reason, and its effects leave out the brackets (`training.reasoned`).
   - **No sets** (decision 0073): a `done`, `swapped` or `added` performance with none, `sets` empty or left out, is work that was done and whose numbers weren't recorded. It completes its slot and the session as any other does, and no warning about sets or loads applies to it. It reads back with `sets: []`. The session read leaves it out, and `get_progression` and `list_movements` count it (§7.4). A correction can add its sets later.
   - **Size** (decision 0044): at least one performance and at most 50 (`MaxPerformances`), otherwise `invalid_input` on `performances`: `a workout needs at least one performance`, or `the workout has 2000 performances; the limit is 50`. A session's recap with none is refused first, for its missing slots.
   - **Movement refs** resolve per §5.1. A `{name}` may be that of a movement another performance creates, before or after it (A85). In a recap an `unresolved` `{name}`, one that matches no planned movement either, is `invalid_input`, and so is a resolution's in an import. Its hint names what the name most likely means (`training.Closest`, decision 0063): up to three of the user's movements by name or alias, with their ids, then up to three library entries, each sharing more than half the words of the name, or of another reading of it (§7.2, decision 0071), as matching reads them. It reads *maybe your Flat DB Press (mov_…), or the library's … : pass the one meant as {id} or its exact {name}, or {create: …} for a new movement*. When nothing is close, the hint is *search_library may know it by another name; or use {create: …} or a movement id*. An import's unlinked-names warning puts the same suggestions after each name, as *Squats (maybe Goblet Squat, Hack Squat, Barbell Back Squat)* (A81), and its plan's `candidates` carry them with ids (§5.3, decision 0064). A `{create}` is planned and validated here, created only on commit.
   - **Reasons**: `equipment_busy | equipment_unavailable | time | pain | preference | fatigue | other`, validated in Go, extensible.
5. **Sets**, each at position index + 1, at most 50 per performance (`MaxSets`; `the performance has 5000 sets; the limit is 50`): `unit` defaults to the movement's `rep_unit` and must equal it. Reps are whole numbers 0–1000; seconds 0–43,200 (12 hours, the ceiling a prescription has too, §5.2). A continuous effort is one set, and each round of intervals is a set. A unilateral movement must give `side` `left` or `right` (error: *record left and right sets separately*); other movements use `none` or omit it. `load` is optional; null means not recorded. If present, `load_unit` defaults to the profile's units. `load_unit` without `load` is invalid. Negative load means assisted.
   - **Distance** (decision 0069) is optional on any set, whatever its movement counts; null means not recorded. It is a number, 0 or more, and `distance_unit` is `m`, `km` or `mi`. A distance needs its unit and a unit needs a distance, each `invalid_input` on `distance_unit` when alone: unlike a load's, the unit has no default, because a rower reads metres and a bike kilometres. Both are stored as given; the server never converts or totals. A distance over its unit's limit (`maxDistance`: 1,000,000 m, 1,000 km or 620 mi, compared as given) is refused as a runaway value, and nothing below that warns: `a distance in km runs from 0 to 1000, not 1000.1`. Each refusal is `invalid_input` on `distance` or `distance_unit`, with a hint.
6. **Bodyweight**: optional `{value > 0, unit = profile units by default}`; becomes a `bodyweight_entries` row dated `performed_on` and linked to the workout.
7. **Notes**: trimmed; empty becomes null.
8. **Warnings** (non-blocking): the session is already completed, or in a rotation already done in the pass the workout lands in (`Session 1 is already done in pass 2, so this one is a repeat`); a workout for the same session on the same date exists (possible duplicate); a one-off on the same date that shares a movement with this one exists (`there is already a one-off workout on <date> (<id>); this may be a duplicate`; one-offs of different movements on a day are no duplicate, decision 0060). Either warns once however many there are: with more than one it counts them and names the latest (`there are already 3 one-off workouts on <date> (the latest <id>); this may be a duplicate`), so a day with many workouts can't flood a preview; a swapped-in movement's rep unit differs from the slot's; a load unit differs from the profile's. Values that are possible but unlikely are stored with a warning (decision 0044): a date more than a year before today, unless a correction keeps its workout's date (`the workout is dated 1900-01-01, more than a year before today (2026-10-24); the date may be a mistake`); a load over 500 kg or 1100 lb (`Flat BB Bench Press has a load over 500 kg; the value or its unit may be a mistake`); a bodyweight outside 30–300 kg or 66–660 lb (`bodyweight 1000 kg is outside 30–300 kg; the value or its unit may be a mistake`). Three more need data beyond the recap (decision 0049): a workout against a session dated before its program was imported, as a local date, unless the date is more than a year back, which says only that, or a correction keeps it (`the workout is dated 2026-10-20, before this program was added to Hewn on 2026-10-24`, decision 0065); a negative load on a movement linked to a library entry whose equipment has none of `bodyweight`, `band`, `machine`, `pull_up_bar`, `dip_station` or `trx` (`Flat BB Bench Press has an assisted (negative) load, but it isn't a bodyweight or machine movement`); and, last, a load over 3× the movement's heaviest load above 0 in the user's other workouts, compared in kg, for a load not already over the 500 kg bound (`Flat BB Bench Press has a load of 250 kg, over 3× your heaviest recorded (80 kg); check the unit`). The first comes with the program's snapshot and the second from the library in memory. The third needs one indexed query (`HeaviestLoads`, the heaviest per movement and unit, leaving out a correction's own workout), made after planning because only the plan knows which movements the recap does.
9. **Effects**, human-readable strings: `Records Week 3 Day 2 on 2026-10-01 at Home`, or `Records a one-off workout on 2026-10-01 at Home`; `Completes Week 3 Day 2` or `Repeats Week 3 Day 2` (in a rotation, `Completes Session 1 in pass 1` when a backdated workout lands in an earlier pass than the rotation is in); `Swaps slot 1 Pull Up for Chin Up (equipment_busy)`; `Drops slot 5 Hip Adduction Machine (time)`; `Adds Plank (preference)`; each without the brackets when it has no reason, as `Adds Plank`; when the work's sets aren't recorded, `Records slot 3 Flat BB Bench Press as done, sets not recorded`, and a swap or an addition ends `, sets not recorded` too; `Creates movement Landmine Press (linked to library landmine-press)`, which names any of the user's movements in the same library family, as `Creates movement Reverse Lunge (linked to library reverse-lunge), in the lunge family with your Reverse Lunge Off Step (mov_…)` (`training.familyNote`, decision 0063, A82): a fact in the effect, not a warning, since a program of many movements covers most families; `Records bodyweight 82 kg`; `Next session becomes Week 3 Day 3`, or in a rotation when the pass ends, `Starts pass 2: next session becomes Session 1`.

`update_workout` takes the same input plus `workout_id`. **It keeps the workout's kind**: on a one-off, a given `session` is `invalid_input` (a one-off can't be moved to a session); on a workout against a session, an absent `session` is `invalid_input` (give its session), and the session must be in the workout's own program (decision 0023), as must a given `program_id` (`invalid_input`, naming the workout's program). In one transaction it replaces all performances, sets and the linked bodyweight entry, keeps `id` and `created_at`, updates `updated_at`. Its effects say when the date changes (`Changes the date from 2026-10-10 to 2026-10-09`) and when an omitted bodyweight removes the stored one (`Removes the bodyweight recorded with it (82.5 kg)`) (decision 0029). In the same session they say only what the correction changes (decision 0032): `Changes the gym from Home to City Gym`, `Changes slot 3 Flat BB Bench Press: set 3 8 → 7`, `Changes slot 6 EZ Bar Preacher Curl: dropped (time) → dropped (preference)`, a reason added or removed (`dropped → dropped (time)`), work recorded without its sets (`dropped (time) → done, sets not recorded`), whose sets a later correction adds (`adds set 1 8 at 80 kg`), a distance added, changed or removed as a load is (`Changes slot 1 Bike: set 1 no distance → 18.4 km`, `set 1 18.4 km → 19.2 km`, `set 1 18.4 km → no distance`; a new unit is a change, since nothing is converted; when more of the set changes than its distance, the whole set is given (`set 1 2700 s over 18.4 km → 2400 s over 16 km`), and there, as in a set added or removed, a distance recorded follows the load), `Removes added Plank (preference)`, `Changes bodyweight from 82.5 kg to 83 kg`; an unchanged bodyweight is `Keeps bodyweight 82.5 kg`, and nothing changed is `Changes nothing: the recap matches the stored workout`. A move to another session keeps the recap's effects.

**A correction or a delete may name the version it was made from** (decision 0048): `expected_updated_at`, the workout's `updated_at` as `get_workout` returned it, in any offset. When it is given and the stored `updated_at` differs, the write is `conflict: expected_updated_at: wo_… was last changed at 2026-10-12T18:01:00Z, not 2026-10-12T18:00:00Z. Nothing was changed. Next: get_workout shows it now; preview the correction again` (for a delete, *the delete*), in the preview and the commit, so a stale correction can't revert an edit made elsewhere. A value that isn't an RFC 3339 time is `invalid_input`. `updated_at` has whole seconds, so two writes within one second are one version.

`delete_workout` cascades to performances, sets and the linked bodyweight entry. If nothing else completes that session, the effects include `Week 3 Day 2 becomes incomplete again`; in a rotation only when the session was done in the current pass and the pass doesn't change, the same rule a correction that moves a workout follows.

### 5.6 Maintenance (UX §5.6)

- **`link_movement(movement_id, library_id | null)`**
  - `null` unlinks.
  - If the movement has **no performances**, linking adopts the entry's `rep_unit` and `laterality` (this is how an import-created unlinked movement gets corrected). If it has history, they are kept and a warning says they differ from the entry.
  - Linking to an entry already linked by another of the user's movements is allowed with a warning (*two movements now share this entry; names matching it will be ambiguous*).
- **`skip_session(session, skipped=true, reason?)`**: active program only. With `skipped=true`, a session that has a workout is `conflict`; a `before_resume` or already-skipped session is `conflict`. With `skipped=false`, the skip is removed; none → `not_found`. The effects are `Skips <session>[ (<reason>)]` or `Unskips <session>`, then the next session only when it changes, as for the other writes (decision 0034).
  - **In a rotation** the skip is a `rotation_skips` row and counts for the current pass only (§5.4). It is dated today in the profile's timezone, or the date of the rotation's latest event (workout or skip) when that is later, as it can be after the timezone moves west; an earlier date would put it in a pass already walked (decision 0070). `skipped_on` only orders events, and no tool returns it. A session done or skipped in the current pass is `conflict`. With `skipped=false`, every skip of the session in the current pass is removed, or, while the current pass is still empty, the skip of it that finished the last pass, which returns the rotation to that pass (`Returns to pass N: …`); none → `not_found`, with a hint saying which skips can be removed. The skip's position is read back after the write.
- **`update_profile(mode?, body?, units?, timezone?)`**: `replace` sets body to the input (required, may be empty); `append` sets body to trimmed old + `\n\n` + trimmed input. `units` ∈ {kg, lb}; `timezone` must be accepted by `time.LoadLocation`. `mode` is needed only with a body: without one, only the units and timezone change. A body without a mode is `invalid_input: mode: give replace or append with a body`, and a call with nothing to change is `invalid_input` on `arguments` (A61, decision 0046).

### 5.7 Dates, units, bodyweight

- `now func() time.Time` is passed explicitly; `nil` means `time.Now`. Handlers call it once per request and pass the result down.
- Today = `now.In(profileLoc).Format(time.DateOnly)`. Stored timestamps are `now.UTC().Format(time.RFC3339)`.
- Units come from the profile and default to kg.
- The latest bodyweight entry (by `measured_on`, then `created_at`) is returned by the session read; none → null.

### 5.8 Library

- Loaded once from the embedded `library.json` with `sync.OnceValues`.
- Loading fails if `schema_version` is not `1.x`; an `id` is duplicated; two entries share a `Key(name)` or `Key(source_name)`; or an `equipment`, `laterality` or `rep_unit` value is unknown.
- Version string `<schema_version>+<generated>`, now `1.3.0+2026-12-28`. A minor version adds values, entries or fixes data; ids and names stay.
- 609 entries, in 40 movement patterns and 72 families. 588 are the owner's export, each with its demo link byte-identical to the source; 1.2.0 added seven beginner staples with an empty `client_demo`, so a brief's `demo_url` is empty for them too (decision 0066). 1.3.0 added fourteen cardio entries, also without a demo, in one family and one pattern, both `cardio`; each counts seconds and lists no muscles (decision 0071).
- Equipment vocabulary (29): `air_bike back_extension_bench band barbell bench bicycle bodyweight box cable dip_station dumbbell elliptical ez_bar ghd jump_rope kettlebell machine pool preacher_bench pull_up_bar rack rower ski_erg smith_machine stair_climber stationary_bike trap_bar treadmill trx`. `bench` and `rack` came in 1.1.0 (decision 0043); a bench-press station is both. 1.3.0 added the ten for cardio: `air_bike bicycle elliptical jump_rope pool rower ski_erg stair_climber stationary_bike treadmill`.
- `UsableWith(m, available)` is true when every value in `m.equipment` is in `available ∪ {bodyweight}`.

---

## 6. Write protocol: preview, then commit

UX §2.4 says "confirm before every write, echo after". In step 1 the **agent** owns the confirmation, the **app** makes it easy to do well, and the **host** prompts once, on the commit.

- **`preview_write`** — Read.
  - In: `{tool: <one of the 7 write tool names>, arguments: object}`. `arguments` holds exactly what the write tool would receive.
  - Steps: check `arguments` against the target tool's inferred input schema, as `checkArguments` does before a direct call, so a refusal reads the same either way; decode into the tool's `In`; run the tool's plan on a read snapshot (`db.Read`).
  - Out: `{mode: "preview", tool, record, effects, warnings, idempotency_key}`. `idempotency_key` is fresh with every preview (`ik_` and 26 characters, as an id is) and stores nothing (decision 0056).
  - **Never writes.** Planned movement creations are only described.
- **Write tools** take the same arguments, and every one also takes an optional `idempotency_key`, which the commit adds from the preview (decision 0056). A recap against a session adds one more: the preview's `record.program_id` as `program_id`, which stores nothing new and refuses the commit if another program became active since the preview (decision 0047). A correction or a delete binds to the version the agent fetched with `expected_updated_at` instead, passed to the preview and the commit alike (decision 0048). Inside one `db.Write`: plan again against current state; save; return `{mode: "committed", record, effects, warnings}` plus any tool-specific extras. Because the commit plans again, the stored record is what the preview showed unless state changed in between, in which case the echo shows the difference.
- **Plan and save.** Each write tool gives `addWriteTool` two functions. *Plan* takes a transaction, the call and the input, loads what the rule needs, runs it, and returns the record to show, the effects, the warnings and what the tool's save needs; it never writes. *Save* takes the write transaction, the call, the input and what the plan gave it, stores it, and returns the record (read back where the tool does so: a recap, a correction, a profile, a link) and, where the tool has one, the position. `addWriteTool` does the rest: a preview, for `preview_write` or the host's confirmation, is plan in a read transaction; a commit is plan and then save in the write's one transaction. It sets the commit's `mode`, `effects` and `warnings` itself (`Committed.Report`), from the plan that commit ran and before the result is stored under its key, so no tool can report anything else and a replay carries them too (A84).
- **No token.** The agent calls the write tool with the arguments it previewed after the user says yes. The manual says so, every write tool's description says so, and the echo closes the loop.
- **Idempotency keys** (decision 0056, which amends 0004). A write sent with an `idempotency_key` runs as any write does, and stores its structured result under the key in the same transaction (`idempotency_keys`, §4). The same key sent again with the same arguments, the key left out (a SHA-256 of the arguments as sent, in key order), returns that stored result with one warning added, `this replays the result of the call made at <created_at> with idempotency_key <key>; nothing new was changed`, and writes nothing. It does so before the write's rules run, so a replay is the stored result even where the call itself would now be refused: a correction whose `expected_updated_at` the first call moved on, a delete of the workout it deleted, a recap whose program is no longer active. The same key with other arguments is `conflict: idempotency_key: already used at <created_at> for different arguments. Nothing was changed. Next: the write sent with this key at <created_at> was stored: if this is that write sent again, send it exactly as first sent (every argument, program_id included) or read it back with list_recent_workouts or get_program; for a different write, preview again for a new key`: only a write that landed stores its key, so other arguments with it are most likely that write sent again, changed (a `program_id` left out, a note re-worded), and a new key would store it twice (decision 0058). With another write tool it is `… for record_workout. Nothing was changed. Next: preview again for a new key`. A write that fails rolls back, so it spends no key. A key is 1–100 letters, digits, `_` or `-` (`training.CheckIdempotencyKey`, in the commit and the preview alike), and the user's own. Every write first deletes the user's keys created more than 7 days before it (`training.KeyLifetime`), so after that the same key writes again. `addWriteTool` adds `idempotency_key` to every write's input schema and runs the commit in `keyedWrite`, which owns the transaction; no write's `In` type carries it.
- **Retries.** A write sent with its preview's key whose result is lost can be sent again without a read, exactly as first sent: the same key and every argument, `program_id` included. If the first landed, the replay returns its result. A write sent without a key that times out may have committed. Before retrying, the agent reads (`list_recent_workouts`, `get_program`, `list_movements`) and only then re-sends. The manual says both. A write that returns an error committed nothing, and the error says so (§7.2), so it needs no read. One that is `busy` waited 5 s for the writer behind other writes and never ran; the same call can go again after a few seconds (decision 0050). `update_workout`, `delete_workout` and `link_movement` are idempotent, and their annotations say so, so a host may re-send them (A58).
- **The host may confirm** (decision 0057), behind `Config.ConfirmWithHost` (`HEWN_CONFIRM_WITH_HOST=1`, §10.1), which is off by default and off in production until the owner turns it on. It replaces nothing here; it adds a path. With it on, a write's `tools/call` from a client whose request is 2026-07-28 or later and whose capabilities take form elicitation first has its `idempotency_key`, if it has one, looked up in a read transaction: stored for the same tool and arguments, the call replays without asking, as a replay comes before the write's rules; stored for another call, its conflict is the answer, unasked (decision 0058). Otherwise it is previewed: a refusal is the answer, as the commit would give it; otherwise the answer is `input_required` with one form elicitation, id `confirm`, whose message is `Confirm this write to Hewn (<tool>):` with a line per effect and, after `Worth checking first:`, per warning, and whose schema is `{confirm: boolean}`. Its `requestState` is `v1.<expiry>.<HMAC-SHA256>`, signed with a key made at start over the user, the tool, the arguments' hash (the key-excluded one), the `idempotency_key` (empty without one) and an expiry 10 minutes on (`training.ConfirmState`), so a yes sent again under another key asks again: one yes, at most one write. The retry with `confirm: true` and a valid state commits as any write does; a decline, a dismissal or `confirm: false` is `declined: the user declined this write in the host. Nothing was changed. Next: ask the user what to change, then preview it again`; an invalid or expired state asks again. Every other call writes as it always has: the setting off, an older client (the SDK would send it a server-to-client request a stateless server can't make), a client without elicitation, and every read and `preview_write`. It lives in the write's handler, because the SDK marks a result `input_required` inside every middleware (`confirmWithHost`, `mcpserver/confirm.go`; A77).

---

## 7. MCP surface

### 7.1 Server

```go
srv := mcp.NewServer(&mcp.Implementation{Name: "hewn", Version: version},
	&mcp.ServerOptions{Instructions: manualText, Logger: log, SetCacheable: cacheable}) // an hour on tools/list, resources/list, server/discover
srv.AddReceivingMiddleware(recoverMiddleware(log), describeErrors, logMiddleware(log), s.rateLimit, s.checkArguments) // first = outermost
// cfg.ConfirmWithHost (off by default): a write may answer a 2026-07-28 host that takes form elicitation with input_required (§6)
mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv },
	&mcp.StreamableHTTPOptions{Stateless: true, MaxRequestBodyBytes: 2 << 20, PropagateRequestCancellation: true,
		DisableLocalhostProtection: !cfg.LocalhostProtection}) // off in production behind Caddy (§2, decision 0018)
mux.Handle("/mcp", auth.RequireBearerToken(verifier, &auth.RequireBearerTokenOptions{
	ResourceMetadataURL: publicURL + "/.well-known/oauth-protected-resource/mcp", ClockSkew: 60 * time.Second})(limitBody(2<<20, mcpHandler)))
```

- One shared server serves every request.
- One resource, `hewn://manual` (`text/markdown`): the manual, listed with its version in the description and read with a cache hint of an hour for anyone (`ttlMs` 3,600,000, `cacheScope` public), since it is fixed for the life of the binary. The resources capability is inferred from it, as the tools capability is from the tools (decision 0053).
- Recovery turns a panic into an `internal` tool error with a request id, logged with its stack. The server keeps serving.
- `rateLimit` refuses a `tools/call` over its account's rate before any work: a token bucket per token subject, `Config.RateBurst` calls at once (60) regaining `Config.RatePerSecond` a second (10). The refusal is `rate_limited: too many calls from this account (more than 60 at once, or 10 a second) Next: wait a few seconds, then retry`, with both numbers from `Config` and `Nothing was changed.` for a write (decisions 0051, 0059).
- `checkArguments` validates a `tools/call`'s arguments against the tool's resolved input schema before the SDK does, and answers a refusal with an `invalid_input` tool error naming the field (decision 0037). A call to a tool Hewn doesn't have stays the protocol error the SDK would give, JSON-RPC −32602, but names the tools there are: `unknown tool "log_workout"; Hewn's tools are delete_workout, get_next_session, …` (the name cut to 40 characters, the tools in name order; decision 0054).
- `cacheable` (`ServerOptions.SetCacheable`) gives `tools/list`, `resources/list` and `server/discover` `ttlMs` 3,600,000 and `cacheScope` public: each is fixed for the life of the binary and the same for everyone, and a 2026-07-28 host otherwise re-fetches about 30 KB of tool definitions every time. `resources/read` keeps the manual's own hint (decision 0054).
- `limitBody` reads a `/mcp` body up to 2 MB, inside the bearer check and before the SDK, which reads it whole anyway. One over it is HTTP 413 with a JSON-RPC error body, `application/json`: `{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"the request is over 2 MB. A program document may be 1,000,000 bytes: leave out link-only columns, or import a block of weeks with resume_at"}}`. The SDK's own limit, which answers plain text, stays as a backstop. A document between 1,000,000 bytes and the body limit reaches the import, whose refusal has the same hint (A09).

### 7.2 Conventions

- **Tool order**: `tools/list` is served sorted by name. A per-tool contract snapshot (name, title, annotations, description, input and output schemas) is checked against `internal/mcpserver/testdata/tools/<name>.json`. Regenerate with `HEWN_UPDATE_GOLDEN=1` (`make golden`).
- **Results**: typed `Out` structs. The SDK fills `structuredContent` and the JSON text block; a test asserts `content[0].text` decodes to `structuredContent`.
- **Errors**: handlers return `*training.Error`; `addTool` renders it with `errors.AsType` as `<code>: <message>`, appending ` Next: <hint>` when there is one. A call whose arguments the input schema refuses gets the same shape, naming the field and what it takes, e.g. `invalid_input: history: must be an integer, not the string "two" Next: give an integer: how many last performances…` (decision 0037). Codes: `invalid_input` (message includes the field path), `not_found`, `conflict`, `no_active_program`, `forbidden`, `declined` (the user declined, dismissed or left unticked the host's confirmation of a write, §6: `declined: the user declined this write in the host. Nothing was changed. Next: ask the user what to change, then preview it again`; not retryable, decision 0057), `busy` (a write that couldn't have the writer within `Config.WriteWait`, 5 s by default: `busy: the server is busy with other writes. Nothing was changed. Next: retry in a few seconds`; the same call may be sent again unchanged, decision 0050), `rate_limited` (a call over its account's rate, §7.1; sent again unchanged once the account has waited, decision 0051), `internal` (message includes a request id that is also logged). A code is added here first and never removed. The request log has one more, `cancelled`, for a call whose client gave up: its request's context ended, so it is logged at info as `request cancelled by the client`, never as an error or `internal` (decision 0051). Other users' ids are `not_found`. Never return a `*jsonrpc.Error`; the one exception is an unknown tool's −32602 (§7.1, decision 0054), which is about the call's name, not a tool's answer.
  Every error a write tool returns ends its message with `Nothing was changed.`, before any hint: `invalid_input: performed_on: 2999-01-01 is in the future: today is 2026-10-24 in UTC. Nothing was changed. Next: give the date it was done; if that is today where the user is, the profile's timezone (UTC) is behind, and update_profile sets it`. That covers the commit (`render`, from the tool's kind), a refusal by its schema (`checkArguments`), and its preview (`preview_write` says what the write would, as decision 0037 requires). It is always true, because a commit's error comes from before or inside its one `db.Write`, which then rolls back, and a preview never writes. So an agent never has to read back to see whether a failed write landed. A panic's `internal` error doesn't carry it, because the recovery middleware also catches a panic after the commit (in shaping the output). A read's errors don't carry it, and neither does `preview_write`'s refusal of its own `tool` (A57, decision 0045).
- **An error's `_meta` says what kind it is.** Every `isError` result carries `_meta["me.hewn/error"]`: `{code, field?, retryable, changed?}`, for a host or a harness to act on without parsing the text, which stays the model's interface. `code` and `field` are the error's. `retryable` is true for `busy`, `rate_limited` and `internal`, whose call may be sent again unchanged (`training.Code.Retryable`), and false for the codes that say the call must change. `changed` is `false` exactly when the message says `Nothing was changed.` (a write's error, and `preview_write`'s for a write's arguments), and absent otherwise: on a read's error, and on a panic's `internal`, which may come after a commit. `checkArguments`, `rateLimit` and the recovery build their results with `toolError`, which sets it; `describeErrors`, second in the chain, sets it on the results the SDK builds from a handler's error, which it keeps for the middleware (`CallToolResult.GetError`). The SDK adds its own `_meta` keys beside Hewn's (A74, decision 0055).
- **Every error says what will work.** An error an agent can see ends in a `Next:` hint unless its message already names the fix, such as an enum's values (`"stone" is not kg or lb`) or what a field needs. A range names the range and the hint what to give (`reps are whole numbers from 0 to 1000, not 1001 … Next: give the reps done in the set, a whole number; a part rep goes in the set's notes`); a format gives an example (`Next: write it as YYYY-MM-DD, such as today's 2026-10-24, or leave it out for today`, and in a correction, which keeps its date when given none, `… or leave it out to keep the workout's date (2026-10-20)`); a choice says what each choice is for. A hint never tells the agent to change what the user said happened when the server's rule is the obstacle: the future date names the profile's timezone, not an earlier date, and a note over 2,000 characters says where else a note can go. `TestEveryErrorSaysWhatWillWork` (§11.3) holds every error built in `training` and `mcpserver` to this (A75, decision 0055).
- **JSON tags**: every optional input is tagged `omitzero` (otherwise the SDK marks it required). Optional outputs that may be absent use `omitzero`. Outputs always present but possibly null are pointers without omit, and their enum schemas include `null`.
- **Zero is not absent where numbering starts at 1.** An `omitzero` integer reads 0 as left out, so the argument check refuses an explicit 0 in a `SessionRef`'s `ordinal`, `week` or `day`, wherever one appears (`session`, `resume_at`), and in a performance's `slot`, once the schema has accepted the call: `invalid_input: performances[0].slot: slots start at 1, not 0 Next: give the slot's position as get_next_session lists it; an added performance has no slot`. The call and its preview say the same. Where 0 has always meant the default (`history`, every `limit`, `get_program`'s `week`), it still does, which is the contract-safe reading, and each of those fields' descriptions says `0 or omitted: …` (A62, decision 0046).
- **No control characters in text.** Once the schema has accepted a call, the argument check refuses a C0 control character other than tab, newline and carriage return in any string argument the schema names: notes at every level, `gym`, a skip's `reason`, a profile `body`, titles, created names, ids, dates and queries alike, so reads refuse them too. `invalid_input: notes: contains a control character (U+0000) Next: remove it`. A carriage return is allowed everywhere tab and newline are, because text pasted from Windows ends its lines in `\r\n` (decision 0059). `import_program`'s `markdown` refuses only NUL, because the document is kept byte for byte (A08); what the parser takes from it (names, titles, week and session notes) is not checked again. The check follows the schema's properties, so `preview_write`'s `arguments` object is checked by the previewed tool's schema, and a call and its preview say the same (A63).
- **Annotations** come from the tool's Kind and, for a write, its `idempotent` flag. Every tool has a `Title`:

  | Kind | ToolAnnotations |
  |---|---|
  | Read | `{ReadOnlyHint: true, OpenWorldHint: new(false)}` |
  | Write | `{DestructiveHint: new(false), IdempotentHint: idempotent, OpenWorldHint: new(false)}` |
  | WriteDestructive | `{DestructiveHint: new(true), IdempotentHint: idempotent, OpenWorldHint: new(false)}` |

  A write is `idempotent` when repeating it with the same arguments changes nothing further, so a host may re-send it after a lost result. That holds for `update_workout` (the repeat stores the same record; only its `updated_at` and its performances' ids are new, and no tool takes a performance id; a repeat that names `expected_updated_at` is refused as a `conflict` instead, since the first moved `updated_at` on, which changes nothing either), `delete_workout` (the repeat is `not_found`, and says the workout may have been deleted) and `link_movement`. It does not hold for `record_workout` or `import_program`, which store again, or for `update_profile`, which appends again. Nor does it hold for `skip_session`: in a rotation, the skip that finished a pass, sent again, skips the session in the next pass (A58, decision 0045).

- **Identity**: `req.Extra.TokenInfo.UserID` holds the JWT `sub`; nil `Extra` is `forbidden`. Look up `users.auth_subject`. Unknown subject → `forbidden` with the enabling command (§9).
- **Ids**: `<prefix>_<26 chars>`, prefixes `usr mov prg wo prf set bw skp`. The 26 characters are lowercase base32 (`0123456789abcdefghjkmnpqrstvwxyz`, unpadded) of `uuid.NewV7()`; they sort by creation time. `CheckID` verifies prefix, decoding and the version-7 nibble. Wrong kind → `invalid_input`: `expected a workout id (wo_…), got mov_…`.
- **Descriptions describe; the manual instructs** (decision 0015). The first sentence says what the tool is for and when to call it; a second may say what it is *not* for ("Not for …"), because both directories reward precision on negative cases. A description never tells the model how to behave, when to call another tool, or what to say to the user: the Claude review criteria and the ChatGPT plugin guidelines both reject descriptions that steer the model, and the behavioural rules already live in the manual (§8) and, later, the skill. Every write tool's description contains the **WRITE sentence**, which is descriptive: `Commits a write. preview_write takes the same name and arguments and returns the normalised record and effects without writing, so the user can confirm first. The result echoes what was stored.` Every field has a `jsonschema` description. Enums are declared through `TypeSchemas`.
- **Sizes**: nothing returns the whole library; capped lists always report a `total`. `list_movements` returns at most 100 of the user's movements, 50 by default (decision 0052).
- **Queries need a word.** A `query` matches names by their words (`MatchesQuery`): runs of letters and digits. One with none, such as `"💪"`, would match everything, so `list_movements` and `search_library` refuse it: `invalid_input: query: "💪" has no letters or digits to match Next: give a word from the name, or omit query` (`training.CheckQuery`, A71). An empty query is no query.
- **A novice's words match** (decision 0063). Words are compared singular (`squats` is `squat`, `crunches` is `crunch`), with the library's spelling for five words (dumbbell → DB, barbell → BB, lateral → Lat, kb → Kettlebell, flye → fly). Two adjacent words of either side may read as one (`pull down` matches `Pulldown`). A query is also tried with a few phrases renamed (romanian deadlift → RDL, overhead or military press → shoulder press, db or dumbbell bench (press) → DB press) as well as as typed, so a user's own "Romanian Deadlift" still matches itself. `search_library` sorts an exact name first, as matching reads both, then the fewest words, then by name, so the plain entry leads its variants (A80). Everyday words for cardio (`everydayWords`, decision 0071) are renamed in one more reading of the query, as whole words, so "cycle" finds Stationary Bike and leaves "bicycle" alone; a word two entries share, such as "jog", finds both (A91).

### 7.3 Vocabulary (`internal/training/training.go`; JSON names in snake_case)

```ts
type ID = string; type LocalDate = string                       // "YYYY-MM-DD"
type SessionRef = { ordinal?: number, week?: number, day?: number }   // give ordinal, or week + day; both forms together is invalid_input; each from 1, and an explicit 0 is invalid_input
type SessionOut = { ordinal: number, week: number | null, day: number | null, title: string | null }
type MeasureUnit = "reps" | "seconds"; type LoadUnit = "kg" | "lb"; type DistanceUnit = "m" | "km" | "mi"; type Side = "left" | "right" | "none"
type Laterality = "bilateral" | "unilateral" | "alternating"; type Status = "done" | "swapped" | "dropped" | "added"
type Reason = "equipment_busy" | "equipment_unavailable" | "time" | "pain" | "preference" | "fatigue" | "other"
type Equipment = /* 29 values, §5.8 */ string

type LibraryBrief  = { id, name, family, equipment: Equipment[], demo_url, load_progression, caution_tags: string[] }  // demo_url is "" when the entry has none (decision 0066)
type MovementBrief = { id: ID, name, laterality: Laterality, rep_unit: MeasureUnit, library: LibraryBrief | null }  // id is "" only in a preview, for a movement the write would create (decision 0033)
type MovementRef   = { id?: ID, name?: string, create?: { name?, library_id?, rep_unit?, laterality? } }  // exactly one
type Prescription  = { sets, min, max, unit: MeasureUnit }   // seconds up to 43,200, never minutes; never a load, distance or pace
type SetIn  = { side?: Side, value: number, unit?: MeasureUnit, load?: number | null, load_unit?: LoadUnit,
                distance?: number | null, distance_unit?: DistanceUnit, notes?: string }  // load: the weight the working limb or limbs move (decision 0062); distance: how far the set went, given with its unit (decision 0069); seconds up to 43,200
type SetOut = { position, side: Side, value, unit: MeasureUnit, load: number | null, load_unit: LoadUnit | null,
                distance: number | null, distance_unit: DistanceUnit | null, notes: string | null }   // both null when not recorded
type PerformanceIn  = { slot?: number, status?: Status, movement?: MovementRef, reason?: Reason, notes?: string, sets?: SetIn[] }  // reason always optional, absent when done; sets absent or empty: none when dropped, not recorded otherwise (decision 0073); status required against a session, and absent in a one-off means added (decision 0065)
type PerformanceOut = { id?: ID, position, slot: number | null, status: Status, movement: MovementBrief | null,
                        prescribed: MovementBrief | null, reason: Reason | null, notes: string | null, sets: SetOut[] }
type WorkoutIn  = { session?: SessionRef, performed_on?: LocalDate, gym: string, notes?: string,   // no session: a one-off. gym: wherever it was done, in the user's words (a gym, a road, a park, home), here and in every output
                    bodyweight?: { value, unit?: LoadUnit }, performances: PerformanceIn[],
                    program_id?: ID }   // the session's program, as the preview showed it; another is refused (decision 0047)
type WorkoutOut = { id?: ID, program_id: ID | null, session: SessionOut | null, performed_on: LocalDate,   // both null for a one-off
                    gym, notes: string | null, bodyweight: { value, unit: LoadUnit } | null, performances: PerformanceOut[],
                    created_at?, updated_at? }   // UTC RFC 3339; present wherever a stored workout is returned (decisions 0022, 0048)
type PastPerformance = { workout_id: ID, performed_on: LocalDate, gym, program_id: ID | null, session: SessionOut | null,
                         status: Status, movement: { id: ID, name },
                         prescribed: { id: ID, name } | null,   // the slot's movement, only when swapped (decision 0031)
                         reason: Reason | null,                  // why it was swapped or added; null when done, or when none was given
                         sets: SetOut[], notes: string | null }   // sets: [] for work done without its numbers; never so in last_performances
type Position  = { next: SessionOut | null, completed_sessions, total_sessions, program_complete: boolean,
                   pass: number | null }   // a rotation's current pass, from 1; null for a weekly program. In a rotation, completed_sessions counts this pass and next is never null
type Profile   = { units: LoadUnit, timezone, body, updated_at }
type ImportPlan = { title, repeats: boolean, weeks, sessions, slots, unique_names,   // repeats: a rotation (weeks is 0)
                    resolved: { alias, library_existing, library_new, unlinked_new },
                    unlinked: string[],                                  // names that will become unlinked movements
                    candidates: { name, movements: { id: ID, name }[],   // per unmatched name with no resolution (decision 0064)
                                  library: { id, name, equipment: Equipment[], laterality: Laterality }[] }[],
                    aliases_to_add, resume_at: SessionOut, sessions_marked_complete,
                    replaces: { id: ID, title, completed_sessions } | null }
type Committed<T> = { mode: "committed", record: T, effects: string[], warnings: string[] }   // embedded in write outputs
```

`?` means an optional input (tagged `omitzero`) or an absent output; `| null` means always present but possibly null. Outputs never return a bare `SessionRef`; they return `SessionOut`, so the agent always sees the ordinal and the labels together. `program_id` and `session` on workout outputs were typed nullable from day one so that step 3's one-off workouts added no output change.

### 7.4 Tool catalogue (16 tools, served in name order)

**Edge**

- **`preview_write`** — Read (§6). In: `{tool: "import_program" | "skip_session" | "record_workout" | "update_workout" | "delete_workout" | "link_movement" | "update_profile", arguments: object}`. Out: `{mode: "preview", tool, record: object, effects, warnings, idempotency_key}`.
- **Every write tool** also takes `idempotency_key?: string` (1–100 letters, digits, `_` or `-`; §6, decision 0056). The inputs below leave it out.

**Programs**

- **`import_program`** — Write. Description carries the grammar summary from §8 and the WRITE sentence. After the prescriptions sentence it says, verbatim: "Text under a day header, before or after its table, is kept as the session's notes. Without week headers, the days form a rotation that repeats in day order and never completes."
  - In: `{markdown, title?, resolutions?: [{name, movement: MovementRef}], resume_at?: SessionRef}`
  - Out: `Committed<ImportPlan & {program: {id, title, library_version}, movements_created: {linked, unlinked}, aliases_added}> & {position}`
  - Preview `record` is the `ImportPlan`. There is no slot listing in either.
- **`get_program`** — Read.
  - In: `{week?: number (0 or omitted: the overview alone), include_source_document?: boolean}`
  - Out:
    ```ts
    { status: "ok" | "no_active_program",
      program: {id, title, created_at, library_version, resume_at: SessionOut, repeats: boolean} | null, position: Position | null,
      weeks: [{week: number | null, title, notes, sessions: [{ordinal, day: number | null, title, slot_count, status, workout_count, last_performed_on}]}],
      week_detail?: {week, title, notes, sessions: [{ordinal, day, title, notes: string | null, status, slots: [{position, document_name, movement: MovementBrief, prescription}]}]},
      previous_programs: [{id, title, created_at}], source_document?: string }
    ```
    A rotation's sessions are grouped under `week: null`, and each `status` is for the current pass. `week_detail` gives each session's notes; the overview leaves them out.
- **`skip_session`** — Write. In: `{session: SessionRef, skipped?: boolean (default true), reason?}`. Out: `Committed<{session: SessionOut, status}> & {position}`. Its description says that in a rotation a skip counts for the current pass only.

**Workouts**

- **`record_workout`** — Write. Description, verbatim:

  > Post-workout recap. Records what the user did, against one session of the active program or as a one-off workout that answers no session. Against a session: one performance per slot (done, swapped or dropped, with a reason if one was given) plus any added work. A one-off: added work only, and the position does not move. Each performance has sets of actual reps or seconds, with external load and distance where recorded, left and right sets for unilateral movements; work done without its numbers has no sets. Warm-ups are not recorded; RPE and RIR belong in notes. Not for choosing loads or writing programs. Commits a write. preview_write takes the same name and arguments and returns the normalised record and effects without writing, so the user can confirm first. The result echoes what was stored.

  - In: `WorkoutIn`. Out: `Committed<WorkoutOut> & {position}`.
- **`update_workout`** — WriteDestructive. In: `WorkoutIn & {workout_id, expected_updated_at?}`. Out: as `record_workout`. A one-off stays a one-off, and a workout against a session keeps one (§5.5).
- **`delete_workout`** — WriteDestructive. In: `{workout_id, expected_updated_at?}`. Out: `Committed<WorkoutOut> & {position}`.
- **`get_workout`** — Read. In: `{workout_id}`. Out: `WorkoutOut`.
- **`list_recent_workouts`** — Read. In: `{limit?: 1..20 (0 or omitted: 5)}`. Out: `{total, workouts: [{id, performed_on, gym, program_id: ID | null, session: SessionOut | null, notes, performances: [{slot, status, movement_name, set_count}]}]}`.

**Session read and history**

- **`get_next_session`** — Read. Description, verbatim:

  > Session read. Returns the next session to train (or a requested one) with each slot's movement, sets and rep/seconds range, demo link, and the last performances per side with the gym they were done at, plus the user's profile and the Hewn manual, whose text is left out when known_manual_version is its version. Returns facts only and never suggests loads. It does not check equipment against a gym; search_library filters the library by available_equipment and family for that. Not for building or editing programs.

  - In: `{session?: SessionRef, history?: 1..5 (0 or omitted: 2), known_manual_version?: string}`
  - Out:
    ```ts
    { status: "ok" | "no_active_program" | "program_complete",
      program: {id, title, library_version} | null, position: Position | null,
      session: {ordinal, week, day, title, notes: string | null, week_title, week_notes, completed, times_completed,
                slots: [{position, document_name, movement: MovementBrief, prescription: Prescription,
                         last_performances: PastPerformance[]}]} | null,
      bodyweight: {value, unit, measured_on} | null, profile: Profile, manual: {version, text} }
    ```
  - `manual.version` is the title's edition and the first 8 hex digits of the text's SHA-256 (`v3.` and 8 hex digits), so it changes whenever the text does. When `known_manual_version` is that version, `manual.text` is `""`; the field is still there. Any other value, `"v3"` included, returns the text (decision 0053).
  - `last_performances` holds the slot movement's history across any program and one-offs (`session: null`), newest first, at most `history` entries; a swapped-in entry names the movement it replaced and why. A performance with no sets is left out (`tx.LastPerformances`, decision 0073): it would push out one with numbers. No target or suggestion fields anywhere.
  - `session.notes` is the text under the session's day header (§5.2), null when there is none or when the program was imported before session notes were kept. A rotation's session has it too.
  - A rotation is never `program_complete`. Its session's `completed` is for the current pass.
- **`get_progression`** — Read (UX §5.5). In: `{movement_id?: ID, name?: string, family?: string, limit?: 1..100 (0 or omitted: 10), since?: LocalDate}`, exactly one of the first three; a name resolves by alias. Out: `{scope: "movement" | "family", family: string | null, movements: MovementBrief[], total, performances: PastPerformance[]}`. Newest first, across programs and gyms, dropped performances excluded. Work done without its numbers is included, with no sets, and counts in `total`. A family covers the user's live movements linked to it; unlinked movements are excluded.

**Movements and library**

- **`list_movements`** — Read. In: `{query?, limit?: 1..100 (0 or omitted: 50), offset?: ≥ 0 (0 or omitted: none)}`. Out: `{total, movements: [{id, name, aliases, laterality, rep_unit, library: LibraryBrief | null, performance_count, last_performed_on: LocalDate | null}]}`. `performance_count` and `last_performed_on` count work done without its numbers. The first `limit` in name order from `offset`; `total` counts every match (decisions 0052, 0060). An offset past the matches is an empty page with the total; a negative one is `invalid_input`.
- **`search_library`** — Read. In: `{query?, family?, movement_pattern?, uses_equipment?: Equipment, available_equipment?: Equipment[], limit?: 1..50 (0 or omitted: 20), offset?: ≥ 0 (0 or omitted: none)}`. Out: `{library_version, total, results: [<full library record> & {user_movements: [{id, name}]}]}`, an exact name first, then the fewest words, then by name. The first `limit` in that order from `offset`; `total` counts every match. An offset past the matches is an empty page with the total; a negative one is `invalid_input`, as in `list_movements` (decision 0065).
- **`link_movement`** — Write. In: `{movement_id, library_id: string | null}`. Out: `Committed<MovementBrief & {aliases}>`.

**Profile**

- **`get_profile`** — Read. In: `{}`. Out: `Profile`.
- **`update_profile`** — WriteDestructive. Its description notes that the profile holds standing rules only and is kept condensed; the manual carries the rule. In: `{mode?: "replace" | "append" (needed with body), body?, units?, timezone?}`. Out: `Committed<Profile>`.

---

## 8. The manual (`internal/mcpserver/manual.md`, embedded; v3)

Final copy. It is the server's `instructions`, the resource `hewn://manual`, and part of `get_next_session` until the caller names its version (§7.4). The behavioural rules live here and nowhere else: tool descriptions describe (decision 0015), and roadmap step 7 ships this text as the plugin skill on both platforms.

**The first 2,048 bytes stand alone** (A53). On 2026-10-23 Claude Code was seen cutting the server instructions at 2,048 characters; v1 lost everything after "Record unilateral movements per side (sep…", the program format included. `get_next_session` returns the full text, even with no active program, and so does the resource `hewn://manual`. So the manual opens with the line that names both, then the confirm-before-every-write rule, the rule that one yes covers several previews shown together, the never-advise rule, what a commit adds, the rule for a write whose result was lost and the correction rule, and the guidance that only matters for a program or an off-plan workout comes after. A test keeps that line, the whole confirm rule, the several-previews rule (decision 0065) and the whole lost-write rule (a keyed write sent again exactly, the read-back for one without a key, and an error that says nothing was changed) inside the first 2,048 bytes (decision 0058). The recap rules that follow are in every session read's `manual.text`, which a recap against a session always has.

```markdown
# Hewn — manual for agents (v3)

Some hosts cut these instructions short. The full manual is the resource hewn://manual, and every
get_next_session result holds it as manual.text: read it there before you import or build a program, or
record a workout that isn't the session in context. Then pass manual.version as known_manual_version to
leave the text out.

Hewn stores the user's training program, their movements, and what they actually did. You are the
interface: render everything yourself. Hewn returns facts. It never suggests loads or progression.

## Rules
- Confirm before every write: call preview_write with the write tool's name and the exact arguments,
  show the user the returned record and effects, and only after a clear yes call the write tool with the
  same arguments. A yes given before you showed the preview is not that confirmation, and if the
  arguments change after a preview, preview again and show it. Then read back what was stored, with its
  id. Zero silent writes.
- When one answer needs several writes (a profile change and a workout, say), preview them all and show them
  together, so that one yes covers them; a write that needs another to land first is previewed after it. A yes
  covers only the previews already shown.
- Never volunteer load targets or progression advice. Show history; the user decides. Advise only if asked.
- At the commit add only the preview's idempotency_key and, for a recap against a session, its
  record.program_id as program_id.
- If a write sent with a key times out or its result never comes back, send again exactly the call you
  sent: its key and every argument, program_id included. If it landed you get its result; nothing is
  written twice. A write sent without a key may have landed: check (list_recent_workouts, get_program,
  list_movements) before sending it again. A write whose error says nothing was changed did not land.
- To correct a workout, fetch it with get_workout and change only what the user corrected: update_workout
  replaces the whole record. Pass its updated_at as expected_updated_at, to delete_workout too.
- Never record warm-ups. RPE and RIR are not fields; put them in a note if mentioned.
- Record unilateral movements per side (separate left and right sets). Alternating movements are not per side.
- A set the user can't remember: record it with no load and a note.
- Don't ask why a slot was swapped or dropped. Record a reason if the user gave one, and leave it out if not.
- If the user did some work but gave no numbers, ask for them, unless they've said they don't have them. If they
  can't or won't give them, record it as done (or swapped, or added) with no sets: never as dropped, and never
  with made-up numbers.
- Bodyweight movements: load is external load — omit or 0 when unloaded, positive when added, negative
  when assisted. If no bodyweight entry exists, record the load anyway and tell the user.
- A load is a weight, never a count of plates or a pin number: the weight the working limb or limbs move.
  One dumbbell's weight when each arm moves its own ("db bench with the 20s" is 20), every dumbbell together
  when the legs or hips move them ("lunges with the 10s" is 20). A barbell load is the bar and its plates, and
  a plate count on a bar is per side, as gyms say it: "two plates" on a 20 kg bar with 20 kg plates is 100. A
  plate-loaded machine's load is the plates added. If the user speaks in plates or pins, ask once what they
  weigh, and offer to keep it in the profile under that gym.
- Workout notes stay on the workout. Only standing rules belong in the profile. Keep the profile condensed:
  rewrite it rather than appending indefinitely. If a note recurs across workouts, ask whether it belongs
  in the profile.
- If the user keeps swapping the same movement for the same substitute, say so and offer to re-import the
  program with the substitute written in. Hewn does not edit programs yet.
- Ask before skipping a session.
- Hewn has no calendar: a week is a set of sessions, done in any order over however many days it takes. Unless
  asked, never bring up rest days, an import's preview included, and never say which day a session is due or
  that the user is behind. Asked whether today is a rest day, say Hewn doesn't plan rest, and what is next.
- Each preview has a new idempotency_key: commit with the one from the preview the user said yes to.
- A recap sent with program_id is refused if another program became active since its preview: preview
  again. A correction or delete sent with expected_updated_at is refused if the workout changed since you
  fetched it: fetch it again and preview again.

## Cardio
- Hewn tracks cardio: a cardio day is a session, and a ride, a run or a row is a movement. Nutrition is still out,
  and so is anything measured in none of reps, time or distance.
- Record time in seconds. A continuous effort is one set, and each round is a set: 45 minutes on the bike is one
  set of 2700. Never record the easy lead-in or the rest between rounds.
- Record a distance when the user gives it, on its set, with the unit they said (m, km or mi). Never convert it or
  work one out. If they know only the total over several rounds, put it in the performance's note. Any set may
  have a distance, a loaded carry included.
- Heart rate, calories, pace and how it felt are notes. A machine setting (resistance, incline, damper) goes in
  the set's note, written the same way each time ("resistance 8"), so that last performances compare.
- Cut short is done, with the seconds actually done. Fewer rounds is fewer sets. A different cardio movement from
  the slot's is swapped. A cardio day done with no time to give is done with no sets. A missed cardio day stays
  next until it is done or skipped.
- Never volunteer pace, distance or duration targets. Show last time's time and distance; the user decides.
- The gym is the place, in the user's words: a road, a park or home counts. When you keep a gym's equipment in
  the profile, include its cardio machines.

## First use
- If the profile body is empty and its timezone is UTC, the user is probably new. Say in a sentence or two what
  Hewn does: they ask you for the next session before training and tell you how it went after, and you record it
  once they confirm. Then, before the first write, ask for their units, their timezone and where they train,
  and keep them in the profile. Until then loads default to kg, and dates to today in UTC, which is already
  tomorrow during an evening in the Americas.

## The two moments
1. Session read — call get_next_session. Show the session notes, and the week notes if any: for cardio they
   say how hard to go. Render each slot: movement, sets and rep/seconds range, demo link, and the last
   performance per side with the gym it was done at and any distance. Render long times in minutes (2700
   seconds is 45 min), in previews and read-backs too. If the user says where they're training, compare each
   slot's equipment with that gym's equipment in their profile; for anything the gym can't support, call
   search_library with available_equipment and the slot's family and offer those.
2. Recap — after training the user describes what happened, often as a voice note. Structure it against
   the session still in context: one performance per slot (done, swapped or dropped) plus
   any added work, with actual reps or seconds, external load and any distance, per side for unilateral movements.
   If anything is ambiguous, ask before showing a record. Then preview, show, confirm, write, read back.
   When a preview creates a movement, its effect names any of the user's movements in the same library family;
   if the user's words could mean one of those, ask which, and preview again with its id if so.
   If what they did doesn't answer that session, it is an off-plan workout.

## Off-plan workouts
- A workout that answers no session (the user freestyled, or did a one-off you built) is a one-off:
  record_workout with no session. Every performance is added; a reason is optional.
- With no active program, log it as a one-off without asking first. After the read-back, say it can also be
  kept as a repeating session.
- If a program is active, say that only one program can be active, and offer two choices: log it as a
  one-off, or keep it as a session. Write nothing until they choose.
- To keep it: if the active program is a rotation, ask whether to add the session to it or start a new
  rotation; otherwise a new rotation replaces the active program, as the import preview's replaces shows.
  Then two writes, each previewed and confirmed: import_program with the rotation, then record_workout
  against the new session (the last ordinal), which counts as its first run.
- A new rotation is one day. To add a session, fetch the rotation with get_program and
  include_source_document, append a day, and import the whole document; its pass starts over.
- Write each slot from what was done: sets × a range spanning the reps done (8, 8, 7 → 3 × 7–8), counting a
  per-side movement's sets once, and let the user edit it. Never put a load in a slot. Title the day with
  the user's word, or propose one.
- A logged one-off can't be moved to a session later. To keep it anyway, import a rotation built from it and
  don't record it again: its history is already on the movements.

## Rotations
- A program without weeks is a rotation: its sessions repeat in passes and it never completes. The
  position's pass says which pass the user is on.
- The next session is a suggestion. If the user wants another, read it with get_next_session and its
  ordinal, and record against it; the earlier one stays next.
- A skip counts for the current pass only. Ask first, as always.

## Building a program or a one-off
- Only when the user asks, and only for strength, hypertrophy or cardio. Losing weight or toning up are fine
  reasons for one. Hewn doesn't build or track other goals, such as nutrition: say so plainly, and help with them
  in chat without Hewn if the user wants.
- Use library movements only. Find them with search_library (movement_pattern, family, uses_equipment, and
  available_equipment from the gym in the profile) and write each name exactly as the library does. The
  import preview's unlinked list must be empty before you show it.
- Respect the profile: each gym's equipment, injuries and standing rules. Read each entry's caution_tags.
- Prescribe sets × a rep or seconds range; the entry's rep_range_fit is a guide. Never loads.
- Cardio is a library name and a time in the slot, with an effort cue ("conversational", "near all-out") in the
  session notes. Never a pace, distance or heart-rate target.
- Build a rotation (no week headers) unless the user asks for a number of weeks.
- A one-off: build it in chat with each movement's last performance where there is one (get_progression),
  and after training log the recap as a one-off.

## Formats
- Programs: convert any document (PDF, spreadsheet, CSV, notes) into Hewn program markdown, then call
  preview_write for import_program: "# Week N", optional week notes, "## Day N — Title", optional session
  notes, then a table with Exercise and "Sets × Reps" columns. Prescriptions look like "3 × 8–10",
  "2 × 30–45 s" or "1 × 30–45 min". Session notes are the plain text under a day header, before or after its
  table; Hewn shows them whenever that session is read. Without week headers, the days form a rotation in day
  order. Keep exercise names exactly as written. Leave out link-only columns such as demo videos: each
  movement's demo link comes from the library. The preview lists names that would become unlinked movements,
  and its candidates give each one's closest movements and library entries with their ids: pass the one meant
  as a resolution, search the library only for a name whose candidates don't fit, or ask the user.
- A day is a session's number, never a day of the calendar. Number the days of each week, or of a rotation, from
  1 without gaps, in the program's order: if its Day 3 is rest, its Day 4 becomes Day 3. Leave out rest days, and
  leave weekdays and dates out of titles and notes, unless the user says their days are fixed. If they name a
  weekday later ("Wednesday's session") and it isn't clear which session that is, ask.
- A program that mixes lifting, cardio and mobility is one program:
  - A cardio day is a session whose slots are sets × a time: "1 × 45 min", or "10 × 30 s" for rounds. A session
    may hold both lifting and cardio slots. A slot never holds a distance or a pace: for "run 5 km", ask how
    long it takes the user and write that time.
  - An either-or slot ("rower or run") names one movement: the program's default, or the one the user says they
    use. Doing the other is a swap.
  - The effort cue, the rest between rounds, the easy lead-in and that day's mobility go in the session notes,
    in the program's own words.
  - Mobility is never a session or a slot, so never put it in a table. What a rest day asks for goes in the week
    notes with no day named ("on a day off"). A rotation has no week notes: use its sessions' notes.
- The whole program goes into one tool call, twice (the preview, then the import), so it must fit in one
  reply. Thirty weeks of three sessions is about 35 KB without link columns and twice that with them. If a
  program is too long, import a block of weeks now and the next block later, with resume_at at that block's
  first session; history carries across imports.
- Dates are the user's local dates (YYYY-MM-DD) and default to today. Sessions are identified by week
  and day, or by ordinal (a rotation's by ordinal only); outputs give the ordinal, and the week and day
  when there are any.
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
- **JWKS**: `keyfunc.NewDefaultOverrideCtx(ctx, []string{jwksURL}, keyfunc.Override{RefreshInterval: 15*time.Minute, HTTPTimeout: 5*time.Second, RateLimitWaitMax: 2*time.Second})`. Refreshes on an unknown `kid`, rate-limited (at most one such refresh per 5 minutes). The first fetch happens at startup, bounded by `HTTPTimeout`; a failure is logged and startup carries on (decision 0018).
- **Middleware**: `auth.RequireBearerToken(verifier, &auth.RequireBearerTokenOptions{ResourceMetadataURL: "https://app.hewn.me/.well-known/oauth-protected-resource/mcp", ClockSkew: 60*time.Second})`. A missing or invalid token gets `401` with `WWW-Authenticate: Bearer resource_metadata="…"`.
- **Metadata**: `auth.ProtectedResourceMetadataHandler` at `GET /.well-known/oauth-protected-resource/mcp` (Claude probes this first) and `GET /.well-known/oauth-protected-resource`. Body: `{"resource":"https://app.hewn.me/mcp","authorization_servers":["<OAUTH_ISSUER>"],"bearer_methods_supported":["header"],"resource_name":"Hewn"}`. `resource` is exactly the MCP URL; exactly one authorization server.
- **Allowlist**: a valid token for an unknown subject passes HTTP auth, but every tool returns
  `forbidden: this account isn't enabled on this server (subject <sub>). Next: the user sends this id to the person who invited them; once it is enabled, the same request works, with nothing to reconnect`,
  and the server logs `unknown subject <sub>` at **warn** once per subject per hour (it remembers only the last hour's subjects), so the owner can enable it from the journal (`make logs`) without asking the user to read the id off a screen. A subject is not a secret.
- **Never** log tokens, `Authorization` headers, profile bodies or notes.
- **Dev auth** only when `HEWN_ENV=development`: `HEWN_DEV_TOKEN` is accepted for `HEWN_DEV_SUBJECT` (default `dev`). The process refuses to start if `HEWN_DEV_TOKEN` is set while `HEWN_ENV=production`.
- **WorkOS configuration** (owner): issuer `https://<subdomain>.authkit.app`, no trailing slash; JWKS at `<issuer>/oauth2/jwks`. Under Connect → Configuration enable **Client ID Metadata Document** and **Dynamic Client Registration**. Add the Resource Indicator `https://app.hewn.me/mcp` and set it as the **default**. Restrict sign-ups if the dashboard allows.

---

## 10. Operations

### 10.1 Configuration

Read through an injected `getenv`, defaults from `cmp.Or`. Invalid configuration exits with a clear message. In production systemd supplies values from `/etc/hewn/hewn.env`. Validation is per subcommand: `serve` needs everything; `migrate`, `user` and `version` need only `HEWN_DB_PATH`.

| Variable | Default | Notes |
|---|---|---|
| `HEWN_ENV` | `production` | `production` or `development` |
| `HEWN_ADDR` | `127.0.0.1:8080` | Loopback only. Caddy is the only way in. |
| `HEWN_DB_PATH` | `/var/lib/hewn/hewn.db` | Inside systemd's `StateDirectory`. Snapshots go in `<dir>/snapshots/`. |
| `HEWN_PUBLIC_URL` | `https://app.hewn.me` | |
| `OAUTH_ISSUER` | — | required in production |
| `OAUTH_AUDIENCE` | `$HEWN_PUBLIC_URL/mcp` | |
| `OAUTH_JWKS_URL` | `$OAUTH_ISSUER/oauth2/jwks` | |
| `HEWN_DEV_TOKEN`, `HEWN_DEV_SUBJECT` | — | development only |
| `HEWN_LOG_LEVEL` | `info` | |
| `HEWN_RATE_BURST`, `HEWN_RATE_PER_SECOND` | 60, 10 | The per-account rate limit (§7.1, decision 0051): calls at once (a whole number, at least 1) and regained a second (above 0). Unset in production; a load run raises both. |
| `HEWN_CONFIRM_WITH_HOST` | off | `1` lets a write ask a 2026-07-28 host that takes form elicitation to confirm it (§6, decision 0057); `0` or unset is off, anything else refuses to start. `deploy/hewn.env` doesn't set it: turning it on in production is the owner's. The start-up log line says `confirm_with_host`. |

### 10.2 HTTP (`routes.go`)

| Route | Auth | Behaviour |
|---|---|---|
| `/mcp` (any method; the SDK answers GET and DELETE with 405 in stateless mode) | bearer | MCP. A body over 2 MB is 413 with a JSON-RPC error body (§7.1, decision 0054). |
| `GET /.well-known/oauth-protected-resource/mcp`, `GET /.well-known/oauth-protected-resource` | none | §9 |
| `GET /up` | none | `SELECT 1` on the reader and a library check. 200 `ok <version>` (the VCS revision from `debug.ReadBuildInfo`, or `dev`); otherwise 503. |
| `GET /{$}` | none | 200 `text/html`: the embedded `landing.html`, rendered once at startup with the MCP URL (decision 0020). What Hewn is, the MCP URL, what any assistant needs to connect to it, links to each host's own guide for where to click (decision 0068), a link to the repo. No scripts, no user data; cached for an hour. It is documentation at the front door, not a UI (decision 0014). |

- `http.Server` timeouts: ReadHeader 10s, Read 30s, Write 30s, Idle 120s.
- The request log is `slog` JSON: method, path, status, duration, user id, tool, code and request id. A call the client cancelled is coded `cancelled` and logged at info, never as an error (decision 0051).

### 10.3 SQLite

```go
base := "file:" + path + "?_pragma=busy_timeout(10000)&_pragma=foreign_keys(1)&_pragma=temp_store(MEMORY)"
writer, _ := sql.Open("sqlite", base+"&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_txlock=immediate")
writer.SetMaxOpenConns(1); writer.SetMaxIdleConns(1)
reader, _ := sql.Open("sqlite", base+"&_pragma=query_only(1)")
reader.SetMaxOpenConns(4); reader.SetMaxIdleConns(4)
```

- **API**: `sqlite.DB` exports `Read(ctx, func(*Tx) error)` (read-only transaction on the reader pool) and `Write(ctx, func(*Tx) error)` (`BEGIN IMMEDIATE` on the writer). Never a bare `*sql.DB`. `Write` refuses to nest. All queries are `*Tx` methods that take `userID`.
- **The writer's wait is bounded at the edge**: `WriteWithin(ctx, wait, fn)` takes the writer's one connection within `wait`, else returns `training.Busy()` without running `fn`, then runs the transaction under `ctx`, so only the queue is cut short, never a write in progress. Every write tool goes through `server.write`, which passes `Config.WriteWait` (5 s by default); `Write` is `WriteWithin` with no bound, for the CLI and tests (decision 0050).
- **Migrations** (`Migrate(ctx, snapshotDir)`): embedded `migrations/NNNN_name.sql`, each applied on a dedicated `*sql.Conn` from the writer: optional `-- hewn:foreign_keys=off` header → `PRAGMA foreign_keys=OFF`; `BEGIN IMMEDIATE`; re-read `user_version`; apply; `PRAGMA foreign_key_check` must return no rows; `PRAGMA user_version = N`; `COMMIT`. Before applying any pending migration to a non-empty database, `VACUUM INTO '<snapshotDir>/pre-migrate-<from>-to-<to>-<UTC>.db'` and keep the newest 5. `PRAGMA optimize` after migrating. If `user_version` is ahead of the binary, `serve` warns and carries on (so a rollback can boot); `migrate` refuses.
- **Migrations are additive** (roadmap rule 1): the previous binary must still work against the new schema. They run at startup, before the listener opens, and must be quick.
- **Query plans**: there are no `ANALYZE` statistics, so a query's plan follows from the schema alone and can be pinned. The two reads every session read makes, and every recap's echo repeats, must not cost more with each workout the user records (stress test finding 12, S08): the session states join a session's workouts by the session, through `workouts_by_session` (a subquery for the last date alone let SQLite walk every workout the user has by date, for each of 90 sessions: 18.2 ms with 600 one-offs, now 0.32 ms); and a movement's performance count starts from `performances_by_movement` (a `CROSS JOIN` keeps it the outer loop), and when it is 0 nothing else is read (1.3 ms for a slot movement with no history among 600 workouts, now 0.02 ms). The session read's count leaves out performances with no sets, as its walk does, so a movement with only those walks nothing either (decision 0073). `TestHotQueriesReadOnlyWhatTheyNeed` reads both plans with `EXPLAIN QUERY PLAN`; `BenchmarkProgramSessions` and `BenchmarkPastPerformances` measure them on the stress test's shape (a 90-session program, 600 one-offs of one slot movement). An index is added only when it makes a benchmark at least twice as fast: none of `workouts(user_id, performed_on, created_at, id)` or `performances(movement_id, workout_id)` did for `PastPerformances` (1.04×, and slower), so there is none.
- **One process at a time**: `systemctl restart` stops the old process before the new one starts.
- **Litestream rules for the app**: never run `wal_checkpoint(RESTART|TRUNCATE)`; never delete `-wal` or `-shm`; keep the default `wal_autocheckpoint`; every process opening the file runs as `hewn` (the unit runs both Litestream and the app as `hewn`; CLI commands run with `sudo -u hewn`). The database lives on local disk.

### 10.4 Server, systemd and deploys

No containers. One systemd unit runs Litestream, which supervises the app as a child process and replicates its database. Caddy terminates HTTPS. Every file that configures the server lives under `deploy/` and is installed by `scripts/provision.sh`. SSH runs as `aaron` with `~/.ssh/spotr` to `165.227.236.140`; the Makefile variables `HOST` and `SSH_KEY` hold these. The key is passphrase-protected and must be in ssh-agent; every script passes `-o BatchMode=yes` so a missing key fails fast. `aaron` has passwordless sudo. The host's facts, and how the legacy install was wiped from it, are in `docs/runbook.md`.

**Layout on the droplet**

| Path | Owner and mode | Contents |
|---|---|---|
| `/opt/hewn/releases/<sha>/hewn` | `root:root 0755` | One directory per deployed commit |
| `/opt/hewn/current` | symlink | The live release, switched atomically |
| `/var/lib/hewn/` | `hewn:hewn 0700` (systemd `StateDirectory`) | `hewn.db`, `-wal`, `-shm`, `snapshots/`, Litestream's `.hewn.db-litestream/` |
| `/etc/hewn/hewn.env` | `root:root 0640` | Non-secret config (§10.1), from `deploy/hewn.env` |
| `/etc/hewn/litestream.env` | `root:root 0600` | The two R2 keys. systemd reads it as root before dropping privileges. |
| `/etc/litestream.yml` | `root:root 0644` | From `deploy/litestream.yml`; no secrets |
| `/etc/caddy/Caddyfile` | `root:root 0644` | From `deploy/Caddyfile` |

`hewn` is a system user with no login shell. The binary belongs to root, so the service can't modify its own code.

**`deploy/hewn.service`**

```ini
[Unit]
Description=Hewn MCP server (Litestream supervises and replicates)
After=network-online.target
Wants=network-online.target

[Service]
Type=exec
User=hewn
Group=hewn
EnvironmentFile=/etc/hewn/hewn.env
EnvironmentFile=/etc/hewn/litestream.env
ExecStart=/usr/bin/litestream replicate -exec "/opt/hewn/current/hewn serve"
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
ProtectControlGroups=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
RestrictNamespaces=yes
RestrictRealtime=yes
RestrictSUIDSGID=yes
LockPersonality=yes
SystemCallArchitectures=native
CapabilityBoundingSet=

[Install]
WantedBy=multi-user.target
```

- Litestream forwards SIGTERM to the child and exits when it exits, so one unit gives one lifecycle. A missing database at first start is fine: Litestream waits for the file and the app creates it when it migrates.
- `ProtectSystem=strict` makes the filesystem read-only except `/var/lib/hewn`. Outbound HTTPS (JWKS, R2) uses the system CA bundle and DNS, both readable.
- The packaged `litestream.service` is disabled by `provision.sh`; this unit is the only replicator.
- After provisioning, run `systemd-analyze security hewn.service` once and record the score in the runbook.

**`deploy/Caddyfile`**

```caddyfile
app.hewn.me {
	reverse_proxy 127.0.0.1:8080 {
		lb_try_duration 15s
		lb_try_interval 250ms
	}
}
```

Caddy obtains and renews the certificate and redirects HTTP to HTTPS. While hewn restarts, Caddy retries refused connections for up to 15s, so a deploy is a pause of a second or two. Caddy's apt origin is added to unattended-upgrades so security releases apply themselves.

**`scripts/provision.sh`** (`make provision`) — run once to set a server up; safe to re-run to push changed config. Runs over SSH as `aaron` with sudo. It is short and linear; it does not detect changes or dry-run.

1. Refuse to run while `deploy/hewn.env` or `deploy/litestream.yml` still contains a `<…>` placeholder.
2. Refuse to run if anything other than Caddy listens on 80 or 443 (`ss -ltnp`), so a leftover kamal-proxy is caught before Caddy tries to bind.
3. `apt-get install` `sqlite3` and `curl`; add Caddy's apt repository and install Caddy; add its origin to unattended-upgrades.
4. Create the `hewn` system user and the directories in the layout table.
5. Install Litestream: download the pinned `.deb` (0.5.17), verify its SHA-256 against the constant in the script (copied from the release's `checksums.txt`), install it, then `systemctl disable --now litestream` (the packaged unit).
6. Install `/etc/litestream.yml`, `/etc/caddy/Caddyfile`, `/etc/hewn/hewn.env` and `/etc/systemd/system/hewn.service` from `deploy/`.
7. Install `/etc/hewn/litestream.env` from the laptop file `~/.config/hewn/litestream.env` (two lines, `LITESTREAM_ACCESS_KEY_ID=…` and `LITESTREAM_SECRET_ACCESS_KEY=…`, mode 0600), streamed over SSH stdin into `install -m 0600 /dev/stdin …`. The script aborts if the file is missing and never prints its contents.
8. Validate on the host: `caddy validate --config /etc/caddy/Caddyfile` and `systemd-analyze verify /etc/systemd/system/hewn.service`. Then `systemctl daemon-reload`, `systemctl reload caddy`, `systemctl enable hewn`. It does not start hewn; the first deploy does.

It leaves the firewall, SSH configuration and every other account alone.

**`scripts/deploy.sh`** (`make deploy`)

1. Refuse a dirty working tree.
2. Build: `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o build/hewn ./cmd/hewn`.
3. Upload to a temporary path, then `install -o root -g root -m 0755` into `/opt/hewn/releases/<sha>/hewn`.
4. Switch `current` atomically (`ln -sfn` to a temporary name, `mv -T` over `current`), remembering the previous target.
5. `systemctl restart hewn`. `serve` snapshots and migrates before it listens.
6. Poll `http://127.0.0.1:8080/up` over SSH for up to 30s until it answers `ok <sha>`.
7. On failure: print the last 50 lines of `journalctl -u hewn`, print `make rollback SHA=<previous>` and exit non-zero. On success: remove all but the newest 5 releases.

**`make rollback SHA=<sha>`** points `current` at that release and restarts. A migration that already ran stays applied; the previous binary starts against it (§10.3).

**Who deploys.** Every change that lands on `main` green is deployed with `make deploy`. On a failed health check, `make rollback SHA=<previous>` first, then find out why. `provision` and `user-add` are the owner's, run deliberately, never as part of a change.

**Other targets** go through `scripts/remote.sh <command>`: `make user-add SUBJECT=… NAME=…` (`sudo -u hewn /opt/hewn/current/hewn user add …`), `make logs` (`journalctl -u hewn -f -o cat`), `make restore-check` (§10.5).

**Scripts** are bash with `set -euo pipefail`, shellchecked in CI. `deploy.sh` and `provision.sh` run on the laptop, so they avoid bash 4 features (no associative arrays, `mapfile`, `${var,,}`); that is the whole portability rule. The Makefile is plain.

**Secrets**: only the two R2 keys, in `~/.config/hewn/litestream.env` on the laptop and `/etc/hewn/litestream.env` on the server. Hewn itself holds none.

### 10.5 Litestream

```yaml
# deploy/litestream.yml  →  /etc/litestream.yml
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

- Exactly one replicator: the `hewn.service` process. Litestream adds `_litestream_seq` and `_litestream_lock` tables; exclude them from row counts.
- **Restore** (runbook): `systemctl stop hewn`; move aside `hewn.db`, `-wal`, `-shm` and `.hewn.db-litestream/` in `/var/lib/hewn`; `sudo systemd-run --wait --pty --uid=hewn --gid=hewn -p EnvironmentFile=/etc/hewn/litestream.env /usr/bin/litestream restore -config /etc/litestream.yml /var/lib/hewn/hewn.db` (`-timestamp` for point-in-time); `sudo -u hewn sqlite3 /var/lib/hewn/hewn.db 'PRAGMA integrity_check'`; `systemctl start hewn`.
- **`make restore-check`**: restores the latest replica to `/var/lib/hewn/restore-check.db` with `-o`, runs `integrity_check`, prints per-table row counts next to the live database's (excluding `_litestream_*`), deletes the copy. Run it once at go-live and whenever you want reassurance.

### 10.6 Shutdown and runtime

`run()` uses `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)`. On signal: call `stop()` so a second signal kills immediately; log `context.Cause(ctx)`; `srv.Shutdown` with a 10s budget; close the database handles. systemd waits `TimeoutStopSec=15s`. GOMAXPROCS and GOMEMLIMIT stay default.

### 10.7 Checks, CI, local QA

**`make check`** is the definition of done for every phase: `gofmt -l .` reports nothing; `go mod tidy -diff`; `go vet ./...`; `go fix -diff ./...` (any suggested change fails; `go fix ./...` applies them); `go test -race -shuffle=on ./...`; `go run golang.org/x/vuln/cmd/govulncheck@v1.8.0 ./...`.

**Other targets**: `make lint` (golangci-lint v2.14.0; `.golangci.yml` sets `version: "2"`, `linters.default: standard` plus bodyclose, errorlint, exhaustive, gosec, modernize, noctx, nolintlint, rowserrcheck, sqlclosecheck, thelper, usetesting and sloglint; gofmt and goimports as formatters; falls back to `go run …@v2.14.0`); `make fuzz` (30s per target); `make golden`; `make build`; `make run-dev`; `make smoke`; `make migrate`; `make provision`, `make deploy`, `make rollback`, `make user-add`, `make logs`, `make restore-check`; `make baseline` (copies `testdata/tools/` into `testdata/tools-baseline/`, run at each tag).

**`make smoke`** (`scripts/smoke.sh`): build the binary; start `hewn serve` with `HEWN_ENV=development`, a dev token, a database in a temporary directory and a free loopback port; check `/up` answers `ok <version>`, `/` serves the landing page with the MCP URL in it, both metadata documents work, `/mcp` without a token gets 401; send `tools/list` as a plain JSON-RPC POST and expect exactly as many tools as there are snapshot files under `internal/mcpserver/testdata/tools/` (16 when complete); run `hewn user add` and `user list` against the same database; SIGTERM and expect exit 0 within 10s.

**Commits and pushes.** Commit only in green, and commit on every green. Push after every commit; the repo on GitHub is the checkpoint, not the session. A red CI is fixed before anything else.

**CI** (`.github/workflows/ci.yml`; push to main, pull requests, weekly; `permissions: contents: read`): one job on `ubuntu-24.04`: `actions/setup-go` with `go-version-file: go.mod`, `make check`, `golangci/golangci-lint-action` pinned to v2.14.0, `npm run typecheck` over the factory's scripts in `.sandcastle/`, `shellcheck scripts/*.sh`, `systemd-analyze verify deploy/hewn.service` (with stub executables at `/opt/hewn/current/hewn` and `/usr/bin/litestream`), `make smoke`.

**Local agent QA** (runbook): `make run-dev` starts the server on `127.0.0.1:8080` with `HEWN_ENV=development` and a printed dev token. Add it to Claude Code as an HTTP MCP server with header `Authorization: Bearer <dev token>` and run `docs/qa-script.md` against it before any deploy. This is how agent-level behaviour is checked without touching the droplet. Under failure: `scripts/chaos-proxy.mjs` sits in front of it on `127.0.0.1:8090` and, by a mode file, passes, drops a call's response after the server has answered it, or answers 502 (the script's part 9); `scripts/load.mjs` is a raw JSON-RPC client for what the MCP Inspector can't send (top-level type errors, arguments over about 1 MB, the 2026-07-28 headers) and for load bursts reported as p50/p95/max per tool and outcome.

**Monitoring**: an external uptime check on `https://app.hewn.me/up`, set up by the owner.

---

## 11. Testing and acceptance

### 11.1 Layers

The shape is **double-loop TDD** (brain: `essentialist-2#double-loop-tdd`). For every change: write its acceptance scenarios first, through the real edge, and watch them fail for the right reason; then drive the pure rule with unit tables from the inside until the scenarios pass; then refactor only what the examples revealed; then commit. The outer loop catches regressions for the life of the project; the inner loop measures progress and shapes the design.

| Layer | How |
|---|---|
| Rules (`training`) | Table-driven subtests with `t.Parallel()`, one table per rule, assert with `cmp.Diff`. No database, no mocks. Effort concentrates where defects do: recap normalisation (§5.5), the parser and position get the deepest tables; the hot-spot rule is that every row of the §5.5 table and every error message in §5.5 and §5.3 has an example. |
| Parser (`programdoc`) | Golden test on the fixture (§5.2 facts) plus a golden output file, `T.ArtifactDir` for diffs, `FuzzParse` and `FuzzPrescription`. Failing inputs the fuzzer finds are committed as seeds. |
| Storage (`sqlite`) | Each test copies the migrated template into `t.TempDir()` and opens it with the production `Open`. A golden `sqlite_schema` test, `foreign_key_check` after seeding, every query exercised. Raw seeders live here and nowhere else: every other layer reaches a state through the real tools. The hot reads' plans are pinned and benchmarked on a long history (§10.3). |
| Edge (`mcpserver`) | `mcpservertest.Start` runs the production handler on httptest with the `authntest` issuer and the SDK client over Streamable HTTP. Per-tool contract snapshots, manual golden. `TestInputSchemasUseOnlyKeywordsHewnExplains` and `FuzzExplainAgreesWithTheValidator` keep the argument check's wording complete (decision 0037). The auth middleware is tested directly over HTTP, because it runs on every request (A38). Token expiry and JWKS refresh run in `synctest` bubbles. |
| DSL (`hewntest`) | The layer that lets a scenario say *what* without *how*. `Start(t)` gives a server; `User(t, name)` an enabled user with a client. **Fixtures go through the real tools, never SQL, and are self-verifying**: `ImportFixtureProgram` imports the 30-week program and asserts the counts and that next is ordinal 1 before returning; `RecordWorkout` previews, commits, asserts the echo equals the stored record, and returns it. **Builders** compose inputs: `Program().Week(1).Day(1, …).Slot("Pull Up", "3 × 5–8")…Markdown()`, `Workout().Session(3, 2).Gym("Home").Done(1, Sets(3, 8, 80)).Dropped(5, "time")…Build()`. `RowCounts(t)` for A24. A fixture is added when a second scenario would otherwise repeat setup, not before. |
| Acceptance (`acceptance`) | Named scenarios `TestA<NN>_<Behaviour>` with Given / When / Then comments, through `hewntest`, decoding into their own structs. One file per feature area. Readability over DRY: duplication in a test is fine; a helper more complex than the behaviour under test is not. A scenario is written **before** the code it proves and is committed with it. A later change may extend an earlier scenario when it adds what the scenario needs. |
| Journey (`acceptance/journey_test.go`) | One multi-step user-journey test mirroring the QA script: import the fixture → session read → record Week 1 Day 1 with a swap and a drop → correct a set → progression for the swapped movement → skip Day 2 → next is Day 3 → re-import with `resume_at` → history still visible. The top of the pyramid, and the template for `docs/qa-script.md`. |
| Guards (§11.3) | Migration immutability, import boundaries, tool-contract compatibility. They turn roadmap §3 from prose into failing tests. |
| CLI | `run(ctx, args, getenv, stdout, stderr)` in-process; tests pass `getenv` and never use `t.Setenv`. |
| Binary smoke | `scripts/smoke.sh`, locally and in CI. |
| Agents | `docs/qa-script.md`, run locally against `make run-dev` through Claude Code before deploy, and against production after. Includes prompts that must *not* call a tool. |

### 11.2 Acceptance matrix

| ID | UX ref | Behaviour |
|---|---|---|
| A01 | §5.1, §1 | Importing the 30-week fixture for a fresh user: 30 weeks, 90 sessions, 540 slots, 105 names all `library_new`, 0 unlinked, 0 ambiguous; creates 105 linked movements; next is ordinal 1 = Week 1 Day 1. |
| A02 | §5.1.3 | Preview and commit return a summary with no slot listing. |
| A03 | §5.1.4 | `resume_at` Week 3 Day 1 (ordinal 7) marks ordinals 1–6 `before_resume`; next is W3D1. |
| A04 | §7 | An unresolved name becomes an unlinked movement with `rep_unit` from its slot and `bilateral`, with a warning; `{create:{library_id}}` makes it linked instead; `{create:{laterality:"unilateral"}}` is honoured; `link_movement` afterwards adopts the entry's metadata because there is no history. |
| A05 | §5.1.2 | A name is `ambiguous` when two linked movements share a library entry: `invalid_input` names both; `{id}` resolution works; the name becomes an alias; re-importing resolves it as `alias`. |
| A06 | §5.1.5, §1 | History survives a different program: program-1 performances appear in program 2's session read and in `get_progression`. |
| A07 | §7 | Re-uploading mid-way with `resume_at` marks earlier sessions complete; the old program becomes inactive; its workouts stay visible. |
| A08 | §9 | `get_program(include_source_document)` returns the submitted markdown byte-for-byte. |
| A09 | §5.1 | A bad prescription, or a name or label over 200 characters, is `invalid_input` with its line number (a `{create}` name, with its field); nothing is stored (row counts unchanged). |
| A10 | §5.2 | The session read returns week notes, titles, ordered slots, prescriptions, library brief, profile and manual. |
| A11 | §5.2, §7 | Last performances: at most `history` per slot movement, newest first, with date, gym and sides. |
| A12 | §2.2 | No load-target or suggestion field appears in any read output. |
| A13 | §5.2 | The `session` parameter returns a completed session with `completed: true` and `times_completed`. |
| A14 | §6 | Status is `no_active_program` before any import and `program_complete` when every session is complete. |
| A15 | §5.3 | "8, 8, 7 at 80 kg" stores three sets with the actual reps. |
| A16 | §5.3, §7 | A unilateral set without a side is invalid; left and right sets are stored and read back. |
| A17 | §5.3 | The swapped, dropped and added rules (the §5.5 table): a done performance with a reason and a dropped one with sets are refused. Added work against a session needs no reason, as in a one-off. |
| A18 | §5.3, §7 | A slot missing from the recap is `invalid_input` naming its position and name. |
| A19 | §5.3, §7 | An unremembered set (`load: null` plus a note) is accepted. |
| A20 | §5.3 | Recap bodyweight creates an entry, appears in the session read, and is deleted with the workout. |
| A21 | §5.3, §7 | `performed_on` defaults to today in the profile timezone (`now` = 23:30 UTC, Pacific/Auckland gives the next day). Backdating works; a future date is invalid. |
| A22 | §5.3, §6 | Dropped slots still complete the session. A repeat is allowed, with a warning, and so is a workout against a session that is skipped or before the resume point. |
| A23 | §5.3 | An inline `{create}` movement exists only after the commit; the preview describes it and creates nothing. A `{name}` that would create a movement under a name the user already has is `conflict` in the preview and the commit. |
| A24 | §2.4 | `preview_write` writes nothing for every write tool. Row counts (excluding `_litestream_*`) are unchanged. |
| A25 | §2.4 | The commit echoes the stored record with ids, and `get_workout` returns it identically. |
| A26 | §5.4 | `update_workout` replaces the record by id; `created_at` is kept and `updated_at` changes. A next-day correction without a date keeps the workout's date, even when the profile's timezone has since moved west so that date is after today there; the effects say when the date changes or the bodyweight goes, and otherwise only what changed (per slot, set and added performance; the bodyweight kept). |
| A27 | §7 | A duplicate preview warns, and so does a correction to the date of another workout for the same session. `delete_workout` removes the duplicate, completion is recomputed, and the effects say so. |
| A28 | §5.5 | `get_progression` by movement or name respects the limit, includes sides, date and gym, spans programs and excludes drops. |
| A29 | §5.5, §7 | `get_progression(family)` aggregates two movements linked to the same family and excludes unlinked movements. |
| A30 | §5.5 | `list_recent_workouts` and `list_movements` work (the first 50 movements, with the total). `search_library` filters by query, family, `uses_equipment`, `available_equipment` and `movement_pattern`, and reports a `total`. |
| A31 | §5.6 | Link, relink and unlink. Metadata is adopted only when the movement has no history; otherwise a warning. |
| A32 | §5.6, §6 | Skip and unskip. Skipping a session that has a workout, or is `before_resume`, is `conflict`. The effects name the next session only when it changes. |
| A33 | §6 | Recording Day 3 before Day 2 leaves Day 2 as next. |
| A34 | §5.6 | `update_profile` replace and append work; units and timezone are validated; `get_profile` and the session read reflect them. |
| A35 | §7 | Negative and zero loads are stored. The load unit is defaulted, and a unit without a load is invalid. |
| A36 | §7 | A timed hold stores seconds; `unit: "reps"` on a seconds movement is invalid. |
| A37 | §9 | User B gets `not_found` for user A's ids, and B's lists exclude A's data. |
| A38 | auth | No token gives 401 with `resource_metadata`. Wrong `aud`, wrong `iss`, expired, `alg` HS256, missing `exp`, unknown `kid` (after refresh) all give **401, never 500**. An unknown subject gets `forbidden` naming the subject, and a warn log line carries it. |
| A39 | auth | Both metadata paths return the exact `resource` and a single authorization server. |
| A40 | §8 | The manual is in the server instructions and in `get_next_session`. Every write tool's description contains the WRITE sentence. |
| A41 | §7.2 | `content[0].text` decodes to `structuredContent`. Every tool matches its contract snapshot (title, annotations with explicit pointer values, description, schemas). |
| A42 | — | A handler panic gives an `internal` tool error with a request id, and the server keeps serving. |
| A43 | — | Outputs whose enum fields are null (a set with no load, a performance with no reason) pass the SDK's output-schema validation. |
| A44 | §6, §9 | `SessionRef` accepts `{ordinal}` and `{week, day}` for the same session; outputs always carry ordinal, week and day; giving both forms, or neither, is `invalid_input`. |
| A45 | §5.5, §7 | History (`last_performances`, `get_progression`) says what a swap replaced (`prescribed`) and why (`reason`); a performance done as prescribed has both null, and an added one has no `prescribed`. `reason` is null too when none was given (decision 0073). |
| A46 | §7 | Arguments the input schema refuses (a wrong type, a value outside an enum, an unknown field, a missing required one, arguments that are not an object) are an `isError` result reading `invalid_input: <field path>: …` with a `Next:` hint, never a protocol error, and no long value is echoed whole; every tool names an unknown field and the fields it has, and previewing a write says exactly what calling it says. |

| A47 | §5.3 | A one-off (`record_workout` without `session`) records with and without an active program: every performance `added`, `reason` optional, `session` and `program_id` null, position unchanged. It appears in `get_progression` and in the session read's `last_performances` with `session: null`. A second one-off on the same date with a movement in common warns, once however many there are; one of other movements doesn't (decision 0060). A one-off corrected to the date of another that shares a movement warns too. A one-off's performances may leave `status` out, in the preview, the commit and a correction, and are stored as `added`; a recap against a session that leaves one out is `invalid_input` on its `status`, with a hint listing them, in the preview, the call and a correction (decision 0065). |
| A48 | §5.4 | A correction keeps the workout's kind: a one-off given a `session`, and a workout against a session given none, are both `invalid_input` on `session`; a one-off's update replaces its performances. |
| A49 | §5.1, §6 | A document without weeks previews and imports with `repeats: true` and `weeks: 0`, sessions in day order labelled `Session N` with their titles. A document mixing a day before its first week is `invalid_input` naming the line. `get_program` shows `repeats` and the sessions under `week: null`. |
| A50 | §6 | Rotation position follows §5.4's example step by step. A rotation is never `program_complete`; a backdated workout lands in its date's pass; `resume_at` counts in pass 1 only; a second workout against a session done this pass warns that it is a repeat; deleting a workout recomputes the position; a correction that finishes the pass says it starts the next. |
| A51 | §5.6, §6 | In a rotation a skip counts for the current pass only, and the session is next again in the following pass. A session done or skipped this pass can't be skipped (`conflict`); `skipped: false` removes this pass's skip. That holds when the profile's timezone has moved west and today is the day before the pass's last workout. Skips in a weekly program are unchanged. |
| A52 | §5.7 | Keeping a session, end to end: with a weekly program active, a one-day rotation's import plan names it under `replaces`; a workout against Session 1 leaves Session 1 next in pass 2; re-importing with a second day appended and a workout against Session 2 leaves both workouts in history. |
| A53 | §8 | The manual is `v3`, its version `v3.` and a hash (A72), and its first 2,048 bytes hold the line pointing to the full text in the resource `hewn://manual` and in `get_next_session`, the confirm-before-every-write rule, the rule that one yes covers several previews only when they were shown together (decision 0065), and the whole lost-write rule: a write sent with a key is sent again as exactly the call sent, `program_id` included; one sent without a key is checked first (`list_recent_workouts`, `get_program`, `list_movements`); one whose error says nothing was changed did not land. |
| A54 | §5.8 | `search_library` with `available_equipment` keeps the bench press and the hip thrust for a gym with a bench and drops them without one, and drops every barbell squat without a rack. The bench press lists `barbell`, `bench` and `rack`; the goblet squat lists `dumbbell`. |
| A55 | §5.3 | A recap with no performances (`[]` or `null`), a correction that empties a one-off, more than 50 performances, or a performance with more than 50 sets is `invalid_input` naming the field, in the preview and the commit; nothing is stored. |
| A56 | §5.3 | A date more than a year back, a load over 500 kg (1100 lb) and a bodyweight outside 30–300 kg (66–660 lb) each warn in the preview and the commit, and the workout is stored as given. |
| A57 | §2.4 | Every write tool's error, whether its schema or its rules refuse the call, ends its message with `Nothing was changed.` exactly once, before `Next:`, and its `_meta` says `changed: false` and `retryable: false` (A74). No row changes, and previewing with the same arguments says the same. A read's error and `preview_write`'s refusal of its own `tool` don't say it, and their `_meta` has no `changed`. |
| A58 | §2.4 | `idempotentHint` is true on exactly `update_workout`, `delete_workout` and `link_movement`. Each one, sent again with the same arguments, changes nothing a user reads (apart from a correction's `updated_at` and performance ids), and the repeated delete says the workout may have been deleted. `record_workout`, `import_program` and `update_profile` write again. `skip_session`, in a one-day rotation, skips again in the next pass. |
| A59 | §5.1 | An import whose week numbers skip, whose weeks lack a day that another week has, or whose rotation skips a day, warns in the preview and the commit (`weeks 2–4 are missing`, `Week 1 has no Day 3`, `Week 5 has no Day 1`, with the line) and still imports. A day that no week has is one more warning, once (`no week has Day 2 …`). A day whose only table was ignored is `invalid_input` saying which table and why (`no prescription column …`). `resume_at` by week and day on a rotation is `invalid_input` whose hint gives the session's ordinal. |
| A60 | §5.1 | A byte-order mark before the title, inline HTML tags around a name in either case (`<b>`, `<STRONG>`, `<br/>`) and an escaped `\|` inside one are read as written: the document's title, the name without its tags, and one cell `Curl \| Hammer`. Angle brackets that aren't one of those tags stay in the name: `DB Row <bench supported>` is unlinked as written, not a DB Row. The source is still kept byte for byte, mark and all. |
| A61 | §5.6 | `update_profile` without `mode` changes only the units or timezone, in the preview and the commit, and leaves the body. A body without a mode is `invalid_input: mode: give replace or append with a body`; nothing to change is `invalid_input` on `arguments`. |
| A62 | §7.2 | An explicit 0 where numbering starts at 1 (`performances[].slot`; a `session`'s or `resume_at`'s `ordinal`, `week` or `day`) is `invalid_input` saying it starts at 1, not 0, through the call and `preview_write` alike. A 0 in `history`, a `limit` or `get_program`'s `week` answers as the field left out does, and each of those fields' descriptions says `0 or omitted: …`. |
| A63 | §7.2 | A C0 control character other than tab, newline and carriage return in a write's free text (a workout's, performance's or set's notes, the gym, a created name, a skip reason, a profile body, a program's title) is `invalid_input: <field>: contains a control character (U+0000) Next: remove it`, in the call and the preview, and nothing is stored; a vertical tab is refused too. Tabs, newlines and carriage returns are stored as given, in a workout's notes, a correction's and a profile body alike, and a program document refuses only NUL and is kept byte for byte. |
| A64 | §5.3, §7 | A recap naming the program it was previewed against (`program_id`, from the preview's `record.program_id`) is `conflict` once another program is active, saying which is, in the preview and the commit; nothing is stored, and a recap naming the active program records. A `program_id` on a one-off, or on a one-off's correction, is `invalid_input`. A correction names its workout's own program, active or not; another is `invalid_input`. |
| A65 | §5.4, §7 | A correction or a delete naming the workout's `updated_at` as it was fetched (`expected_updated_at`) is `conflict` once the workout has changed since, saying when, in the preview and the commit; the other edit stays and nothing is stored. Naming the current version, in any offset, writes; a value that isn't a time is `invalid_input`. `updated_at` is present wherever a stored workout is returned (the echo, `get_workout`, a delete's preview) and absent in a preview of a new one. |
| A66 | §5.3 | A load over 3× the movement's heaviest recorded load warns, naming it, and 3× exactly doesn't; a one-off, a recap against a session and a correction are each compared, a correction with the user's other workouts and not with the load it corrects. A workout against a session dated before its program was imported warns, recorded or corrected to that date, and a one-off doesn't. A negative load on the bench press warns that it can't be assisted, and on a pull-up it doesn't. Each in the preview and the commit, and the workout is stored as given. |
| A67 | §5.3, §6 | A one-off's commit, and its correction's and delete's, carries the active program's position exactly as the session read gives it, unmoved, in a weekly program (a session done, one skipped) and in a rotation; the commit says what the preview did. A one-off loads no program to plan it (§5.5 step 1). |
| A68 | §2.4, §7.2 | While another write holds the writer past `Config.WriteWait`, a one-off, a session's recap, a skip and a profile change are each `busy: the server is busy with other writes. Nothing was changed. Next: retry in a few seconds`, logged with code `busy`, never `internal`; their previews still answer, and no row changes. Once the writer is free, the same call commits. |
| A69 | §7.1 | An account that has made its burst of calls is refused, `rate_limited: too many calls from this account (more than 3 at once, or 2 a second) Next: wait a few seconds, then retry` (the test server's burst and rate) for a read and a preview, with `Nothing was changed.` before `Next:` for a write; nothing is stored, the request line is coded `rate_limited`, `tools/list` still answers, and another account isn't limited. After waiting, its calls answer again. |
| A70 | §10.2 | A write whose client gives up while it waits for the writer is logged at info as `request cancelled by the client` with its tool and request id, its request line is coded `cancelled`, nothing is logged at ERROR, and nothing is stored. |
| A71 | §5.5, §7.2 | `list_movements` returns the first 50 movements in name order without a limit or with 0, and the first 100 with `limit: 100`; `total` counts every match, a query's too, not the page. A limit outside 1–100 is `invalid_input`. A query with no letters or digits (`"💪"`, `"?!"`, spaces) is `invalid_input: query: … has no letters or digits to match Next: give a word from the name, or omit query` in `list_movements` and `search_library`; an empty query is none. |
| A72 | §8 | The server advertises resources, and lists one, `hewn://manual`, as `text/markdown`, with the manual's size and its version in the description. Reading it gives the manual word for word with `ttlMs` 3,600,000 and `cacheScope` public. `get_next_session`'s `manual.version` is `v3.` and the first 8 hex digits of the text's SHA-256; with that version as `known_manual_version`, `manual.text` is `""` and still present, and with any other (`"v3"`) it is the full text. The manual's opening names the resource, `get_next_session` and `known_manual_version`. |
| A73 | §7.1, §10.2 | `tools/list`, `resources/list` and a 2026-07-28 `server/discover` carry `ttlMs` 3,600,000 and `cacheScope` public. A call to `log_workout` is JSON-RPC −32602 `unknown tool "log_workout"; Hewn's tools are …`, every served tool in name order, and a 100-character name is cut to 40. A body over 2 MB is 413, `application/json`, with `{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"the request is over 2 MB. A program document may be 1,000,000 bytes: …"}}`; nothing is stored, and the next call answers. |
| A74 | §7.2 | Every tool error carries `_meta["me.hewn/error"]` with its code, its field when it has one, `retryable`, and `changed: false` exactly when the text says nothing was changed: a read's rules (`not_found` on `workout_id`) and schema refusals, a write's rules and schema refusals, a refused write's preview, `preview_write`'s refusal of its own `tool`, `forbidden` on a read and on a write, a panic (`internal`, retryable, no `changed`), `busy` (retryable, unchanged), and `rate_limited` on a read and a write (retryable). A call that succeeds has none. |
| A75 | §7.2 | The errors an agent meets most end with a hint naming what will work: reps and seconds out of range, a slot the session doesn't have, a date that isn't one (`performed_on` with today's date as the example, and in a correction the workout's own date as what leaving it out keeps, `since`), a `resume_at` the document doesn't have (its first and last sessions), unskipping a session that isn't skipped, `give exactly one of …` for a progression and a movement ref, and a future date, whose hint names the profile's timezone and `update_profile` rather than an earlier date. |
| A76 | §2.4, §7 | Every write tool's preview returns a fresh `idempotency_key` (`ik_` and 26 characters), and previewing with the key added still previews. Every write, committed with its preview's key and sent again with the same key and arguments a minute later, changes nothing a user reads and no row, and returns the first call's result with one warning added: `this replays the result of the call made at <ts> with idempotency_key <key>; nothing new was changed`. The same key with other arguments, or with another write tool, is `conflict: idempotency_key: already used at <ts> for …`, with `_meta` naming the field, and nothing is stored; another user's same key records. A recap sent again with its key but without the `program_id` its commit added, or with its notes re-worded, is told its write was stored (`Next: the write sent with this key at <ts> was stored: if this is that write sent again, send it exactly as first sent …`); sent exactly as first sent, it replays, and one workout is stored. A write refused with a key spends none. A replay is the stored result even when the call would now be refused (a stale `expected_updated_at`, a deleted workout). A key is kept 7 days and then purged as writes happen, so the same call writes again. A key with a space, or over 100 characters, is `invalid_input` in the call and the preview alike; 100 is taken. |
| A77 | §2.4, §7 | With `ConfirmWithHost` on, a write from a 2026-07-28 host that takes form elicitation (the SDK client with an `ElicitationHandler`) asks once before it commits: the message `Confirm this write to Hewn (record_workout):` and the preview's effects and warnings, the schema one required boolean `confirm`; after the yes it commits once, as the preview showed. A read or a preview asks nothing. A decline, a dismissal or `confirm: false` is `declined: the user declined this write in the host. Nothing was changed. Next: …`, `_meta` `{code: declined, changed: false, retryable: false}`, and no row changes. A confirmation answered after 10 minutes asks again, and so does a yes with a state Hewn didn't sign; on the wire the answer is `resultType: input_required` with one `elicitation/create` form and a `requestState`. With the setting off, from a 2025-11-25 host, or from a client without elicitation, the write commits as before and no host is asked; a write its rules refuse is refused as before, unasked. A write sent again with its key and the same arguments after the yes replays the first call's result without asking again, and the key with other arguments is its conflict, unasked. A yes and its state sent again under another key asks again, and nothing more is stored; under the first key it is that write's result again. |
| A78 | §5.5 | `list_movements` pages with `offset`: offset 100 with limit 100 returns the last 5 of 105 in name order, the two pages hold every movement once, offset 0 is the first page, an offset past the end is an empty page with the total, and a negative one is `invalid_input` (decision 0060). `search_library` pages the same way: the entries that dumbbells alone allow, more than 50, come back in two pages of 50 that hold each match once, with the same `total` (decision 0065). |
| A79 | §7.3, §8 | A set's `load` says what it weighs in every tool that takes or returns sets: the weight the working limb or limbs move, one dumbbell or kettlebell when each arm moves its own, every one together when the legs or hips move them, a barbell with its bar and plates, a plate-loaded machine's plates (decision 0062). The manual says a load is never a count of plates or a pin number, that a plate count on a bar is per side, and to offer to keep a gym's plates in the profile. |
| A80 | §7.4 | A novice's words find the library's names, the plain entry first: "pull ups", "goblet squats", "leg extensions", "lat pull down", "squats", "skull crushers", "dumbbell curl", "lateral raises", "romanian deadlift", "overhead press", "barbell row", "crunches", "db bench", and since 0066 "tricep pushdown", "pec deck", "assisted pull up", "glute bridge", "walking lunge", "dead bug" and "bird dog"; "db split" still finds what it did, and `list_movements` matches the same way (decision 0063). |
| A81 | §5.5, §5.1 | A name that matches nothing says what it may mean: the hint names the user's own movement with its id first, then the library's closest, or points at `search_library` when nothing is close; an import's unlinked warning puts the same after each name (decision 0063). |
| A82 | §5.5 | A movement a recap creates names, in its effect, the user's movements in the same library family with their ids, and one in a family they don't train names none (decision 0063). |
| A83 | §5.3 | An import's preview lists, under `candidates` and in the document's order, each name that matches nothing: the user's own Flat DB Press by id for "Dumbbell Bench Press", then library entries with id, equipment and laterality (Goblet Squat, Hack Squat, Barbell Back Squat for "Squats"), and empty lists for "Mystery Lift". A second preview whose resolutions use only those ids links every name, and a name made unlinked on purpose leaves `candidates` empty and no warning (decision 0064). |
| A84 | §2.4 | Every write tool, previewed and then committed with the same arguments, returns the preview's effects and warnings, and a record with every field the preview's has at the same value, apart from `id`, `created_at` and `updated_at` at any depth; the commit's record may have more fields (§6). |
| A85 | §5.1, §5.5 | A recap that creates a movement in one performance and names it in another, in either order, previews one creation and stores one movement with both performances, and a later recap finds it by name; so does an unlinked movement whose name the library also has, and a correction (decision 0067). |
| A86 | §5.1, §5.3 | An import of two new names, one resolved to the other's name, makes one movement with the other name as its alias, in either document order; importing the document again without resolutions finds both as aliases (decision 0067). |
| A87 | §5.2, §5.3, §5.4, §5.5 | A ride recorded as one set of 2,700 s with `18.4 km` reads back with both from `record_workout`, `get_workout`, `get_progression` and the session read's `last_performances`. Ten rounds keep ten distances, a set of reps may have one, and a set without one has both fields null. A distance without a unit, a unit without a distance, an unknown unit, a negative distance and one over 1,000 km are each `invalid_input` on the field with a hint, in the preview and the commit, and nothing is stored. A correction that only adds, changes or removes a distance names it in its effects. |
| A88 | §5.1, §5.3 | A program with `1 × 45 min`, `1 × 30–45 min`, `1 × 90 min` and `10 × 30 s` imports, and `get_program` reads them back as 2,700–2,700, 1,800–2,700, 5,400–5,400 and 30–30 seconds. `1 × 800 min` is `invalid_input` at its line, with the 43,200-second limit, and so is `1 × 45 m`, unparseable, with a minutes example; nothing is stored. A set of 10,800 seconds records and reads back; one of 46,800 is `invalid_input` with the limit in the message and the hint, in the preview and the commit. |
| A89 | §5.1, §5.2 | A program with text before and after a day's table, a `### Mobility` heading and a `---` imports, and `get_next_session` returns both parts and the heading, without the divider, in `session.notes` beside `week_notes`; `get_program`'s week view returns the same, a day without text has null notes in both, and the source document is byte for byte what was submitted. A rotation's session returns its notes too. |
| A90 | §5.1 | Six weeks of Days 1 to 6 preview with no warning. Six weeks of Days 1, 2, 4, 5, 6 and 7 warn once, at Week 1's Day 4: `no week has Day 3 (days number a week's sessions from 1; a rest day isn't one)`, and still have all 36 sessions. Without Week 5's Day 2, either also warns `Week 5 has no Day 2`, at the week's line (decision 0072). |
| A91 | §5.3, §5.5, §5.6 | `search_library` with family `cardio` returns the fourteen entries, and with a gym's `available_equipment` only what that gym supports, Outdoor Run and Outdoor Walk always among them. "run" and "jog" find both Treadmill Run and Outdoor Run, and "erg", "spin bike", "stepper" and "skip ropes" the entries they mean. An unlinked movement that counts seconds links to Stationary Bike without a warning, and its history is in the family's progression. A recap that names Outdoor Run creates a movement linked to it, and one that names "Cross Trainer" is `invalid_input` with Elliptical in its hint (decision 0071). |
| A92 | §5.3, §5.4 | A recap with a swapped slot and a dropped slot and no reasons previews, commits and reads back null, with no brackets in any effect, and `get_progression` says what the swap replaced with a null reason. A correction that adds the reasons, and one that removes them, says so (decision 0073). |
| A93 | §5.2, §5.3, §5.4, §5.5, §7 | A slot done, a slot swapped and work added, all with no sets, complete the session, warn of nothing, and read back with their status and `sets: []`; each effect says `sets not recorded`. The next session read shows the performance before each, with its numbers, at any `history`; `get_progression` shows and counts both, as `list_movements` does; and a correction then adds the sets, set by set in its effects. A cardio day stored as dropped is corrected to done with no sets, and its slot has an empty `last_performances` (decision 0073). |

### 11.3 Guard tests: the roadmap's rules as code

Rules that live only in documents decay; these fail the build instead.

- **`TestMigrationsImmutable`** (`sqlite`). `migrations/CHECKSUMS` lists the SHA-256 of every migration file. The test fails if any listed file's hash differs. New files are appended with `HEWN_UPDATE_GOLDEN=1`; an existing entry is never rewritten, even with the flag. Roadmap rule 1 in practice: once a migration is committed, the only way forward is a new file.
- **`TestImportBoundaries`** (`arch`). Parses the imports of every package under `internal/` with `go/parser` and checks them against the table in §3: `training` imports only the standard library; `programdoc` and `authn` import nothing internal; `sqlite` imports only `training`; `mcpserver` never imports `authn`; `acceptance` imports only `hewntest`. The test's table *is* the import-direction rule, so changing the rule means changing the test in the same commit.
- **`TestEveryErrorSaysWhatWillWork`** (`arch`). Parses `training` and `mcpserver` with `go/parser` and finds every call to `Invalid`, `NotFound`, `Conflict` or `Forbidden` that isn't given a `WithHint` in the same expression. Each must be listed in the test's `namesItsFix` table, by its message's first string literal, with why it needs no hint; a listed message that no error has any more fails too. §7.2's hint rule in practice (decision 0055).
- **`TestPrescribedAndRecordedTimeShareOneCeiling`** (`mcpserver`). `programdoc.MaxSeconds` equals `training.MaxSeconds` (§5.2, §5.5). Neither package may import the other, so the ceiling is two constants.
- **`TestToolContractsCompatible`** (`mcpserver`). When `testdata/tools-baseline/` is non-empty, every baseline tool still exists; no output property has been removed or has stopped being always present (decision 0033); no input has become required; no enum value has been removed. `make baseline` copies the current snapshots into the baseline at each tag, starting with `v0.1.0`. Roadmap rule 2 in practice. Descriptions may change; the ordinary snapshot test still shows the diff for review.

---

## 12. Out of scope for step 1

Everything in UX §10, plus the deferred rows of §0.2 (see `docs/roadmap.md` for when each arrives). Also: any UI beyond the static landing page at `/` (host-rendered widgets are roadmap step 8, an account page step 7; forms that write data are never built, decision 0014); an OAuth authorization server; rate limiting, metrics endpoints, multi-region, staging; containers or any deploy platform; RPE or RIR fields; MCP prompts, resources other than the manual (decision 0053), or elicitation other than a write's confirmation by the host behind a setting that is off (decision 0057); program generation by the app, or advice of any kind (the agent may build a program from the library when asked, under the manual's rules: decision 0038).

---

## 13. Research basis

- Distribution (2026-10-04): the Claude connector review criteria, directory and authentication docs, the ChatGPT plugin guidelines, metadata and review docs, and the MCP extensions matrix; summarised with links in `docs/roadmap.md` §6.
- Build method: the owner's brain at `~/code/morning-club/brain` — `workflow-walking-skeleton#walking-skeleton-workflow`, `workflow-tdd#tdd-workflow`, `essentialist-2#double-loop-tdd`, `essentialist-2#acceptance-test-rig`, `essentialist-3#self-verifying-fixtures`, `human-centered-code#knowledge-in-head-vs-world`, `full-stack-tao#culture-and-process` (ADRs), `laws#effort-concentrates`, `tao-of-node#ops-and-delivery`.
- Layout: [go.dev module layout](https://go.dev/doc/modules/layout); Google Go style guide on [package names](https://google.github.io/styleguide/go/decisions#package-names) and [package size](https://google.github.io/styleguide/go/best-practices#package-size); [Ryer 2024](https://grafana.com/blog/2024/02/09/how-i-write-http-services-in-go-after-13-years/); [Edwards 2025](https://www.alexedwards.net/blog/11-tips-for-structuring-your-go-projects); [mcp-grafana](https://github.com/grafana/mcp-grafana).
- Go [1.26](https://go.dev/doc/go1.26) and [1.27](https://go.dev/doc/go1.27) release notes; [toolchain](https://go.dev/doc/toolchain); [go fix](https://go.dev/blog/gofix).
- SQLite: [modernc changelog](https://gitlab.com/cznic/sqlite/-/blob/master/CHANGELOG.md); [STRICT](https://www.sqlite.org/stricttables.html); [foreign keys](https://www.sqlite.org/foreignkeys.html) (a composite FK is not checked while any child column is NULL); Litestream [tips](https://litestream.io/tips/), [`replicate -exec`](https://litestream.io/reference/replicate/) and the [v0.5.17 release](https://github.com/benbjohnson/litestream/releases/tag/v0.5.17). sqlc was rejected (unreleased parser fixes [#4523](https://github.com/sqlc-dev/sqlc/issues/4523), tool weight).
- MCP and auth: go-sdk v1.8.0 [features.go](https://github.com/modelcontextprotocol/go-sdk/blob/v1.8.0/mcp/features.go), [auth.go](https://github.com/modelcontextprotocol/go-sdk/blob/v1.8.0/auth/auth.go), [server.go](https://github.com/modelcontextprotocol/go-sdk/blob/v1.8.0/mcp/server.go), [auth example](https://github.com/modelcontextprotocol/go-sdk/tree/v1.8.0/examples/server/auth-middleware); github-mcp-server [toolsnaps](https://github.com/github/github-mcp-server/blob/main/internal/toolsnaps/toolsnaps.go); Claude connector [review criteria](https://claude.com/docs/connectors/building/review-criteria) and [authentication](https://claude.com/docs/connectors/building/authentication); [WorkOS AuthKit MCP](https://workos.com/docs/authkit/mcp).
- Deploy: Caddy [`lb_try_duration`](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy#lb_try_duration) and [`lb_retry_match`](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy#lb_retry_match) ("if the connection to the upstream failed, a retry is always allowed"). Kamal, Dokku, Coolify, Dokploy, Compose and managed hosts were evaluated in rev 2 and dropped: for one static binary with one or two users, systemd plus Caddy has fewer parts.
