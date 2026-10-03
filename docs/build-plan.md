# Hewn v1 — Build Plan (agent swarm, rev 2.1)

Status: ready to execute, rev 2.1, 2026-10-02. Companion to `hewn-system-design.md` rev 2.1, which is the contract. The UX spec is `track-any-program-ux-spec.md`. Rev 2.1 deploys with systemd and Caddy instead of Kamal and containers.

## 1. Goal and definition of done

Build Hewn v1 exactly as `docs/system-design.md` specifies, in a new repo at `~/code/hewn`, in one orchestrated run. Done means:

1. `make check` passes on the merged tree. That covers gofmt, tidy-diff, vet, the `go fix` diff, `go test -race -shuffle=on` and govulncheck. It includes the acceptance suite, which has a test for every row of system-design §11.2, run under both protocol versions.
2. `make lint` (golangci-lint v2.14.0) is clean.
3. `make smoke` passes against the real binary: `/up` answers `ok <version>`, both metadata documents work, `/mcp` without a token gets 401, `tools/list` returns all 24 tools, `hewn user add` and `user list` work, and SIGTERM gives a clean exit.
4. `make ops-check` passes: shellcheck, `caddy validate`, `systemd-analyze verify` for both units, and `--dry-run` passes of `provision.sh` and `deploy.sh`.
5. Phase 3 ends with no surviving high or medium findings.
6. `docs/runbook.md` and `docs/qa-script.md` match the code.
7. **Nothing is pushed, deployed or changed outside `~/code/hewn`.** Go-live (§8) needs your go-ahead.

## 2. Phase −1: prepare (the owner runs this before the build session starts)

```bash
gh repo rename hewn-legacy --repo thompson-ad/hewn --yes
gh repo archive thompson-ad/hewn-legacy --yes
mv ~/code/hewn ~/code/hewn-legacy
git -C ~/code/hewn-legacy remote set-url origin git@github.com:thompson-ad/hewn-legacy.git
mkdir ~/code/hewn && git -C ~/code/hewn init -b main
cd ~/code/hewn && mkdir -p docs internal/training testdata/programs
cp ~/code/specs/hewn/track-any-program-ux-spec.md docs/ux-spec.md
cp ~/code/specs/hewn/hewn-system-design.md docs/system-design.md
cp ~/code/specs/hewn/hewn-build-plan.md docs/build-plan.md
cp ~/code/specs/hewn/movement_schema.md docs/movement-schema.md
cp ~/code/specs/hewn/movement_library.json internal/training/library.json
cp -R ~/code/specs/hewn/30-training-weeks testdata/programs/
git add -A && git commit -m "Add UX spec, system design, build plan and reference inputs"
```

- The legacy tree has one uncommitted change, a README typo fix. Commit and push it before archiving if you want to keep it.
- The master copies stay in `~/code/specs/hewn/`. Once committed, the copies in the repo are canonical; edit those from then on.
- The build session starts in the new `~/code/hewn`. The worktrees branch from these commits, so this commit must exist first.

## 3. Orchestration overview

```
Phase 0  Foundation     P0a domain & storage ──► P0b edge skeleton           (sequential, 2 agents, main tree)
Phase 1  Slices         S1–S7 in parallel, each in its own git worktree       (7 agents)
Phase 2  Integrate      merge slice branches → dedupe → goldens → make check  (1 agent, ≤3 passes, main tree)
Phase 3  Verify         R1–R4 reviewers → 2 refuters per finding → fixers → Phase 2 again   (≤2 rounds)
Phase 4  Report         me: summary, decisions and divergences for your review
```

- Expect about 25–40 agents. Most of the variation comes from Phase 3.
- Phase 0, the integrator and the reviewers run at high effort; refuters run at medium.
- The orchestrator commits on `main` at each phase boundary (`foundation`, `integrated`, `verified`), and every commit message ends with the co-author line.

**What makes the parallel phase safe**
- **Phase 0 freezes the shared core**: the schema, the vocabulary types, the error type, ids, the library, name resolution, position, proposals, the database handles and migrator, the confirm protocol, auth, the tool wrapper with `preview_write`, and the test harnesses.
- **Phase 0 also commits a compiling stub for every file a slice will own.** The whole tree builds from the first commit.
- **Each slice agent works in its own worktree**, branched from `foundation`. The other slices are still stubs there, so each agent can run the **full** `make check` without seeing anyone's half-finished code.
- **Ownership is by file, across packages.** For example, S3 owns `training/recap.go`, `sqlite/workouts.go` and `mcpserver/workouts.go`, plus their tests and tool snapshots.
  - File sets are disjoint, so merges produce no text conflicts.
  - The prefix rule (design §3) prevents "redeclared" errors after a merge.
  - Contract snapshots are one file per tool, so they can't conflict either.

## 4. Phase 0: foundation (sequential, main tree)

### P0a: domain and storage foundation

- **Owns**:
  - `go.mod` and `go.sum`: `go 1.27.1`, go-sdk v1.8.0, modernc sqlite v1.60.1, keyfunc v3.8.2
  - `.gitignore` (including `build/`), `.golangci.yml`, and the `Makefile` with every target in design §10.7. The ops targets (`smoke`, `ops-check`, `provision`, `deploy`, `user-add`, `logs`, `restore-drill`) only call S6's scripts, so S6 never needs to edit the Makefile. The Makefile must work with GNU Make 3.81 as well as 4.x (design §10.7, Portability).
  - verifying the sources committed in Phase −1 (design §3): present, and identical to `~/code/specs/hewn/` if that folder is readable; never re-copied
  - in `internal/training`: `training.go`, `errors.go`, `ids.go`, `names.go`, `library.go` and `library.json`, `position.go`, `proposals.go`, with tests
  - in `internal/sqlite`: `sqlite.go`, `migrate.go`, `migrations/0001_init.sql`, `shared.go` and `sqlitetest/`, with tests
- **Stubs** (compile, contain nothing):
  - `training/{movements,programs,recap,today,profile}.go`
  - `sqlite/{movements,programs,workouts,history,profile}.go`
  - `programdoc/programdoc.go`, with `Parse` returning a zero `Document`
- **Must prove**:
  - The library loads and validates: 588 movements, 71 families, 17 equipment values.
  - `Key`, resolution and candidates follow §5.1, with table tests.
  - Position (§5.4) and proposals (§5.6) are correct as pure functions.
  - Ids are prefixed, sortable and kind-checked.
  - The migrator: fresh database; re-run is a no-op; the snapshot is taken before a pending migration; the database being ahead is handled; `foreign_key_check` passes; there is a golden `sqlite_schema`.
  - `Read` and `Write`: a write refuses to nest, a read-only transaction rejects writes, and `BEGIN IMMEDIATE` is used.
  - `sqlitetest` copies the template, and each seeder passes `foreign_key_check`.
- **Exit**: `make check` is green.

### P0b: edge skeleton (walking skeleton)

- **Owns**:
  - `internal/confirm`, `internal/authn` and `authntest`
  - in `internal/mcpserver`: `server.go`, `routes.go`, `middleware.go`, `tool.go`, `manual.go` and `manual.md`, the snapshot test, `testdata/tools/{get_manual,preview_write}.json`, and `mcpservertest/`
  - `cmd/hewn`
- **Stubs**:
  - `mcpserver/{movements,programs,workouts,today,history,profile}.go`. Each holds an empty `add…Tools` method that `server.go` already calls.
  - `acceptance/doc.go`
- **Steps**:
  1. Read the pinned SDK with `go doc` for `mcp` and `auth`.
  2. Implement design §7.1–§7.2 and §6 exactly:
     - `addTool`, `addWriteTool` (which registers the commit tool and wires it into `preview_write`), the Kind → annotations mapping, null-aware enum schemas, user resolution from `req.Extra.TokenInfo`, and `training.Error` rendering
     - the receiving middleware for recovery and logging
     - the `confirmations` replay
  3. Implement design §9 (`authn`, with `ErrInvalidToken` wrapping and `ClockSkew`).
  4. Implement design §10.1, §10.2 and §10.6 (`cmd/hewn`: `run`, subcommands, shutdown).
- **End-to-end tests must prove** (real JWTs, real SQLite, the SDK client, nothing stubbed):
  - `tools/list` and `get_manual` work under protocol versions 2025-11-25 and 2026-07-28.
  - `content[0].text` equals `structuredContent`.
  - The contract snapshots for `get_manual` and `preview_write` match.
  - Auth (A45, A46): 401 with the correct header; wrong `aud`, wrong `iss`, expired, HS256, missing `exp` and unknown `kid` all give 401, never 500. An unknown subject gets `forbidden`.
  - Using test-only tools registered through an unexported constructor:
    - users are isolated
    - a panic becomes an `internal` error and the server survives (A51)
    - null enum outputs validate (A52)
    - `preview_write` → commit → replay is idempotent (A49)
    - a mismatched or expired token is rejected (A26)
  - Token expiry and JWKS refresh are tested inside `synctest` bubbles using `httptest.NewTestServer`.
  - The CLI works: `user add`, `user list`, `migrate` and `version`, including the dev-token refusal in production.
- **Exit**: `make check` is green. The orchestrator commits and tags `foundation`.

## 5. Phase 1: slices (parallel, one worktree each)

| Agent | Owns (plus each file's `_test.go`) | Tools (snapshot files `mcpserver/testdata/tools/<name>.json`) | Design refs |
|---|---|---|---|
| **S1 Movements** | `training/movements.go`, `sqlite/movements.go`, `mcpserver/movements.go` | `list_movements`, `search_library`, `create_movement`, `link_movement`, `add_alias`, `merge_movements` | §5.1, §5.7, §7.4 |
| **S2 Programs** | `programdoc/**`, `training/programs.go`, `sqlite/programs.go`, `mcpserver/programs.go` | `stage_program_import`, `import_program`, `get_program`, `skip_session`, `promote_swap` | §5.2–5.4, §5.7, §7.4 |
| **S3 Workouts** | `training/recap.go`, `sqlite/workouts.go`, `mcpserver/workouts.go` | `record_workout`, `update_workout`, `delete_workout`, `get_workout`, `list_recent_workouts`, `record_bodyweight` | §5.5, §5.8, §6, §7.4 |
| **S4 Today & history** | `training/today.go`, `sqlite/history.go`, `mcpserver/today.go`, `mcpserver/history.go` | `get_next_session`, `get_progression` | §5.4, §5.6, §7.4 |
| **S5 Profile** | `training/profile.go`, `sqlite/profile.go`, `mcpserver/profile.go` | `get_profile`, `update_profile`, `dismiss_proposal` | §5.6, §5.7, §7.4 |
| **S6 Ops & docs** | `deploy/hewn.service`, `deploy/litestream-override.conf`, `deploy/Caddyfile`, `deploy/litestream.yml`, `deploy/hewn.env`, `scripts/provision.sh`, `scripts/deploy.sh`, `scripts/remote.sh`, `scripts/smoke.sh`, `scripts/ops-check.sh`, `.github/workflows/ci.yml`, `README.md`, `docs/runbook.md`, `docs/qa-script.md` | — | §10, §11.1 |
| **S7 Acceptance** | `internal/acceptance/*_test.go` | — | §11.2 |

**What each slice's tests must cover:**

- **S1**: merge re-pointing (performances, prescribed refs, slots, aliases); link adoption; conflicts; unlinked creation; every search filter and `total`.
- **S2**:
  - the golden fixture facts, plus `FuzzParse` and `FuzzPrescription`
  - every grammar rule and every error, with its line number
  - all five resolution statuses
  - the resume point; replacing a program keeps the old one
  - promote touches only uncompleted sessions; skip, unskip and their conflicts
- **S3**:
  - the full §5.5 table; the missing-slot error
  - sides, units, loads, dates and timezone
  - repeat and duplicate warnings
  - an inline create happens only on commit
  - triggered proposals
  - update and delete semantics
- **S4**:
  - the no-program and program-complete states
  - last performances per side, with gym, across programs
  - the equipment check: missing, ok and unlinked
  - alternatives: ordering, cap of 8, `total`, and the empty-family note
  - bodyweight, proposals and the manual
  - movement versus family progression
  - no target fields anywhere
- **S5**: replace and append; units and timezone validation; dismissal keys and idempotence.
- **S6**:
  - **`make ops-check` passes**: shellcheck, `caddy validate`, `systemd-analyze verify` for `hewn.service` and for Litestream's unit with the drop-in, and `--dry-run` passes of `provision.sh` and `deploy.sh`. Every directive is checked against the systemd and Caddy docs.
  - **The pinned checksum is right.** The Litestream SHA-256 in `provision.sh` matches the v0.5.17 release's `checksums.txt`; fetch it once while building.
  - **`make smoke` passes in your worktree.** It finds as many tools as there are snapshot files, which is only the foundation's in your tree.
  - **The scripts hold the line:**
    - `provision.sh` refuses placeholders and occupied ports 80 and 443, and never puts secrets on a command line.
    - It installs Litestream's config and drop-in before the package, so Litestream never runs as root, and it leaves Litestream stopped until the database exists.
    - Re-running it restarts only the services whose config changed.
    - Every script runs under bash 3.2 as well as bash 5 (design §10.7, Portability). The local `--dry-run` passes prove the 3.2 side.
    - `deploy.sh` refuses dirty trees and commits without green CI, switches atomically, rolls back on a failed health check, and starts Litestream only after the first healthy deploy.
  - **The runbook covers §8 step by step**, including the restore procedure and the restore drill.
  - **The QA script** covers the UX §4 day end to end, with at least 3 prompts that must not call a tool, plus a deliberate redeploy mid-conversation.
- **S7**: `TestA01` to `TestA52` through `mcpservertest`, decoding into its own structs. It may read the database only for row counts, excluding `_litestream_*`. It is written **from the UX spec and design only**; it never reads slice code. In its worktree the other slices are stubs, so it verifies with `go vet ./...` and a compile-only `go test -run '^$' ./internal/acceptance/...`.

### Builder brief (the common preamble every Phase 1 agent receives)

> You are a builder on Hewn v1, working in **your own git worktree**, branched from the `foundation` commit. Other slices are built in parallel in other worktrees; in yours they are compiling stubs.
>
> Read first:
> - `docs/ux-spec.md`: what the product does. It is authoritative.
> - `docs/system-design.md`: every technical decision. Follow it exactly.
> - Your row in `docs/build-plan.md` §5.
> - The foundation code: `go doc -all` on `./internal/training`, `./internal/sqlite`, `./internal/confirm`, `./internal/mcpserver`, `./internal/mcpserver/mcpservertest` and `./internal/sqlite/sqlitetest`.
>
> Rules:
> 1. **Edit only the files you own.** Replace the stub contents; don't rename or move stub files. Never edit foundation files, the schema (`migrations/`), `go.mod`, `go.sum`, `Makefile` or `.golangci.yml`. If you need one of those changed, work around it inside your own files if that's trivial, and list it under `foundation_change_requests`.
> 2. **The prefix rule**: unexported identifiers and test names in your files carry your feature prefix (`recap…`, `TestRecap…`). Use the shared loaders in `sqlite/shared.go` rather than writing your own.
> 3. **Keep rules pure.** Product rules go in your `training` file as pure functions: no I/O, and `now` is passed in. SQL goes in your `sqlite` file as `*Tx` methods that take `userID`, with parameterised queries and an explicit column list (no `SELECT *`). Tool handlers in your `mcpserver` file are thin: `db.Read`/`db.Write` → load → rule → (confirm) → save → shape the output.
> 4. **Register tools only through `addTool`/`addWriteTool`**, with exactly the names, kinds, inputs and outputs in design §7.4. Tag optional inputs `omitzero`. Use the verbatim descriptions where the design gives them. Write tools require `confirm_token`, and their descriptions contain the WRITE sentence. Regenerate your tools' snapshots with `HEWN_UPDATE_GOLDEN=1 go test ./internal/mcpserver -run TestToolSnapshots` and review the diff.
> 5. **Errors** are `*training.Error` with a field path and a `Next:` hint an agent can act on.
> 6. **Tests**: table-driven, with `t.Parallel()`, the standard library plus `cmp.Diff`, a real SQLite file from `sqlitetest`, and the real edge through `mcpservertest`. No mocks.
> 7. **Gaps and conflicts**: where the design is silent, choose the simplest behaviour consistent with the UX spec and list it under `decisions_made`. Where the design contradicts the UX spec or reality, implement the closest faithful version and list it under `divergences`; never resolve it silently.
> 8. **Never log** tokens, `Authorization` headers, profile bodies or notes.
>
> You're done when every tool and rule assigned to you is implemented and tested, and `make check` passes in your worktree (S7: vet plus compile-only). Then run `git add -A && git commit -m "<slice>: <summary>"` on your worktree branch, and return the structured report with your branch name and HEAD sha.

### Builder report schema

```json
{"type":"object","properties":{
  "slice":{"type":"string"},"branch":{"type":"string"},"head_sha":{"type":"string"},
  "files_changed":{"type":"array","items":{"type":"string"}},
  "tools_implemented":{"type":"array","items":{"type":"string"}},
  "tests_added":{"type":"integer"},"make_check_passed":{"type":"boolean"},
  "decisions_made":{"type":"array","items":{"type":"string"}},
  "divergences":{"type":"array","items":{"type":"object","properties":{
    "ref":{"type":"string"},"issue":{"type":"string"},"what_i_did":{"type":"string"}},"required":["ref","issue","what_i_did"]}},
  "foundation_change_requests":{"type":"array","items":{"type":"object","properties":{
    "file":{"type":"string"},"change":{"type":"string"},"why":{"type":"string"}},"required":["file","change","why"]}},
  "open_questions":{"type":"array","items":{"type":"string"}}},
 "required":["slice","branch","head_sha","files_changed","make_check_passed","decisions_made","divergences","foundation_change_requests"]}
```

## 6. Phase 2: integrate (main tree)

The orchestrator re-runs this up to 3 times until everything is green.

1. Merge each slice branch with `git merge --no-ff`, in the order S6, S1, S5, S2, S3, S4, S7. The file sets are disjoint, so a text conflict means a slice broke ownership: report it and resolve it in favour of the owner.
2. Apply or reject every foundation change request, recording why. A schema change becomes a **new** migration file and must be additive.
3. Remove duplicate helpers. Run `make golden` and review every snapshot diff against design §7.4.
4. Run `make check`, then `make lint` (`go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0` if the binary isn't installed), then `make smoke` (expect all 24 tools), then `make ops-check`.
5. Fix failures with the smallest spec-faithful change, recording each fix and the reason. When a test and the code disagree, the precedence is: UX spec, then system design, then the test.
6. Report. The orchestrator commits `integrated`.

## 7. Phase 3: verify, then fix (up to 2 rounds)

| Reviewer (read-only) | Lens |
|---|---|
| R1 Spec conformance | Walk UX §4–§9 line by line. For each rule, find the code and the test that cover it. |
| R2 Agent ergonomics and contract | Check `tools/list` and the snapshots against design §7: titles, annotation pointers, verbatim descriptions, the WRITE sentence, required `confirm_token`, `omitzero` on optional inputs, null-aware enums. Also error text (field paths, hints, flags wrong-kind ids), output sizes, and that the manual and descriptions agree. |
| R3 Security and integrity | Auth (`ErrInvalidToken`, RS256 only, iss/aud/exp/sub, `ClockSkew`, JWKS refresh, dev-auth guard, no token logging). Enumerate every SQL statement: user-scoped, parameterised, explicit columns. Transactions. Show that `preview_write` has no side effects on every write path. The single-use tokens and replay. Input limits; panics. |
| R4 Ops and idiom | Check against design §3 and §10:<br>• **systemd units:** hardening directives, `StateDirectory`, `TimeoutStopSec`, and the Litestream drop-in running as `hewn` with its environment file.<br>• **Caddyfile:** the retry settings.<br>• **`provision.sh`:** idempotence, the pinned checksum, secrets on stdin, the port and placeholder refusals, the drop-in installed before the package, and restarts only on change.<br>• **`deploy.sh`:** the clean-tree and CI gate, the atomic symlink, the version-checked health probe, automatic rollback, starting Litestream, pruning, `--dry-run`.<br>• **Permissions:** match the layout table.<br>• **Portability:** the Makefile works with GNU Make 3.81, and the scripts with bash 3.2 (design §10.7).<br>• **Code:** the migrator rules, shutdown, and the design §2 idioms (`omitzero`, `errors.AsType`, `new(expr)`, ServeMux patterns, `run()`, no service locator).<br>• **Docs:** runbook accuracy and QA coverage. |

**Process**:
1. Every high or medium finding goes to 2 independent refuters, each prompted to disprove it.
2. A finding survives unless both refute it. Up to 12 findings are verified per round; anything over that is logged, not dropped silently.
3. Surviving findings are grouped by owning file set. Fixers run in parallel worktrees, and Phase 2 runs again.
4. The orchestrator commits `verified`.

## 8. Go-live: after the build, needs your go-ahead

I can run the server and GitHub commands once you say so. The account steps (WorkOS, Cloudflare, Firebase, Docker Hub) are yours, because they involve sign-ins and credentials.

### 1. Legacy teardown on the droplet

Inspect first: the config and docs disagree with the live state.

```bash
ssh -i ~/.ssh/spotr aaron@165.227.236.140
docker ps -a --format '{{.Names}}\t{{.Image}}\t{{.Status}}'
docker inspect spotr-db --format '{{json .Mounts}}'
sudo ss -ltnp
```

Then:
- Optionally take a final `pg_dump` from `spotr-db` and download it to the archive.
- Remove every container, including kamal-proxy and `spotr-db`. Then remove Docker itself:
  - purge the Docker packages
  - delete `/var/lib/docker` and `/var/lib/containerd`
  - take `aaron` out of the `docker` group, which was effectively root
- Once the dump is safe, delete the old data directory the inspect showed (expected `~/spotr-db`) and the unused `/storage`.
- Confirm with `sudo ss -ltnp` that nothing listens on ports 80 or 443. `provision.sh` refuses to run otherwise.

### 2. Legacy accounts

- Revoke the Firebase admin service-account key, then delete or disable the project.
- **Delete the Docker Hub repo `aarondthompson/spotr`.** Its images contain that key, and Hewn doesn't use Docker Hub.
- Withdraw the ChatGPT app if it was submitted.
- Remove the `app.spotr.coach` DNS record. Keep `app.hewn.me`, which already points at the droplet.

### 3. WorkOS AuthKit

- Note the production issuer, `https://<subdomain>.authkit.app`.
- Under Connect → Configuration, turn on Client ID Metadata Document and Dynamic Client Registration.
- Add the Resource Indicator `https://app.hewn.me/mcp` and set it as the default.
- Choose sign-in methods, and restrict sign-ups if the dashboard offers that.

### 4. Cloudflare R2

- Create bucket `hewn-backups` and an S3 API token scoped to it with object read and write.
- Note the account id for the endpoint.

### 5. Fill in the config and publish the repo

1. Put the AuthKit issuer in `deploy/hewn.env` (`OAUTH_ISSUER`) and the R2 account id in `deploy/litestream.yml`, then commit. These are not secrets.
2. Run `gh repo create thompson-ad/hewn --private --source ~/code/hewn --push`, then wait for CI to go green. `deploy.sh` only deploys commits that passed CI.

### 6. Provision the server

1. Export `LITESTREAM_ACCESS_KEY_ID` and `LITESTREAM_SECRET_ACCESS_KEY` in your shell, from your password manager.
2. Run `make provision`. If you want to see what it will do first, run `scripts/provision.sh --dry-run`. It installs:
   - the `hewn` user and directories
   - Caddy and the Caddyfile
   - Litestream, checksum-verified, with its config and drop-in
   - both env files and `hewn.service`

   It doesn't start the service yet.
3. On the server, run `systemd-analyze security hewn.service` and record the score in the runbook.

### 7. First deploy

1. Run `make deploy`. It builds, uploads, switches, restarts and health-checks. Once the database exists, it also starts Litestream.
2. Check that `https://app.hewn.me/up` answers `ok <sha>`, that both metadata documents work, and that `/mcp` without a token returns 401.
3. On the server, check that `systemctl status litestream` shows it replicating to R2.

### 8. Enable yourself

1. In Claude: Settings → Connectors → Add custom connector, with URL `https://app.hewn.me/mcp`. Sign in through AuthKit.
2. Ask for your next session. The reply says the account isn't enabled and shows your subject.
3. Run `make user-add SUBJECT=<sub> NAME=Aaron`.
4. Allow Hewn's tools. Reads and `preview_write` are read-only, so only commits ask for approval.

### 9. Prove it

- Run `docs/qa-script.md` in Claude, including on your phone, and in ChatGPT if you use it.
- Redeploy once in the middle of a conversation. The agent should notice nothing, because Caddy holds requests while hewn restarts.
- Add a free uptime monitor on `https://app.hewn.me/up`.
- Run `make restore-drill` once.

## 9. Risks and mitigations

| Risk | Mitigation |
|---|---|
| An SDK behaviour differs from the design | P0b reads the pinned source and docs, and its end-to-end tests lock behaviour down (A45–A52). Builders report divergences rather than improvise. |
| A merge breaks the build after parallel work | Disjoint file ownership, compiling stubs, the prefix rule, per-tool snapshot files, a full `make check` per worktree, and an integrator that merges in a fixed order. |
| The `preview_write` dispatcher validates generic `arguments` | It validates against the target tool's own inferred schema (A25, A26, A47), so errors read the same as the SDK's. |
| The Claude/ChatGPT ↔ AuthKit flow is first exercised at go-live | It's isolated in `authn` and the WorkOS config. QA script step 1 tests it, and the allowlist error makes onboarding self-explanatory. |
| Large program payloads (~60 KB with demo links) | The manual allows dropping link-only columns. Staging means the document is sent once. |
| Litestream and the app clash (file ownership, checkpoints, two replicators) | Litestream's packaged unit runs as root; the drop-in runs it as `hewn`, and `make ops-check` verifies the drop-in. There's exactly one replicator, and the app never runs TRUNCATE or RESTART checkpoints (design §10.3–§10.4). |
| Legacy kamal-proxy or Docker still holds ports 80 and 443 | Teardown removes Docker entirely, and `provision.sh` refuses to run while anything other than Caddy listens on 80 or 443. |
| A restart drops an agent's request | Graceful shutdown finishes in-flight requests, and Caddy holds new ones for up to 15s (design §10.4). Go-live step 9 tests this deliberately. |
| The deploy and provision scripts are ours to maintain | They're short, shellchecked, and exercised with `--dry-run` in `make ops-check`. A failed health check rolls back automatically, and every step is in the runbook. |
| A migration breaks a deploy | Migrations run before the listener opens, and a failed health check rolls the binary back automatically. Additive migrations keep the old binary working, and a snapshot is taken first (design §10.3). |
| Server config drifts from the repo | Everything lives in `deploy/`, and `make provision` is idempotent. Re-running it is how config changes ship. |
| Caddy or Litestream needs a security fix | Caddy's apt origin is added to unattended-upgrades. Litestream is pinned with its checksum; bumping the pin and re-running `make provision` upgrades it. |
| golangci-lint isn't installed locally | `make lint` falls back to `go run …@v2.14.0`; CI uses the official action. |

## 10. Orchestration sketch (authored as the Workflow script at launch)

```js
phase('Foundation')
const p0a = await agent(BRIEF_P0A, { label: 'P0a domain & storage', schema: REPORT, effort: 'high' })
const p0b = await agent(BRIEF_P0B(p0a), { label: 'P0b edge skeleton', schema: REPORT, effort: 'high' })
// orchestrator step between phases: commit + tag `foundation` (done by p0b's final instruction)

phase('Slices')   // each in its own git worktree branched from `foundation`
const slices = await parallel(['S1','S2','S3','S4','S5','S6','S7'].map(s => () =>
  agent(BUILDER_BRIEF + ROW[s], { label: s, phase: 'Slices', schema: REPORT, isolation: 'worktree' })))

phase('Integrate')
let integ = await agent(INTEGRATOR_BRIEF(slices.filter(Boolean)), { label: 'Integrate', schema: INTEGRATION, effort: 'high' })
for (let i = 0; i < 2 && !integ.all_green; i++)
  integ = await agent(INTEGRATOR_RETRY(integ), { label: `Integrate ${i + 2}`, schema: INTEGRATION, effort: 'high' })

phase('Verify')
for (let round = 0; round < 2; round++) {
  const found = (await parallel(REVIEWERS.map(r => () =>
    agent(r.prompt, { label: r.id, phase: 'Verify', schema: FINDINGS, effort: 'high' }))))
    .filter(Boolean).flatMap(x => x.findings).filter(f => f.severity !== 'low')
  if (!found.length) break
  if (found.length > 12) log(`verifying 12 of ${found.length} findings; remainder carried to the report`)
  const checked = await pipeline(found.slice(0, 12), f =>
    parallel([0, 1].map(k => () => agent(REFUTE(f, k), { phase: 'Verify', schema: VERDICT, effort: 'medium' })))
      .then(v => ({ f, survives: v.filter(Boolean).some(x => !x.refuted) })))
  const real = checked.filter(c => c && c.survives).map(c => c.f)
  if (!real.length) break
  const fixes = await parallel(groupByOwner(real).map(g => () =>
    agent(FIX(g), { label: `fix ${g.owner}`, phase: 'Verify', schema: REPORT, isolation: 'worktree' })))
  integ = await agent(INTEGRATOR_RETRY(integ, fixes.filter(Boolean)), { label: `Re-integrate ${round + 1}`, schema: INTEGRATION, effort: 'high' })
}
return { slices, integ }
```
