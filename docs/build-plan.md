# Hewn — Build Plan (rev 4)

Status: ready to execute, rev 4, 2026-10-04. Companion to `docs/system-design.md` rev 4, which is the contract. The UX spec is `docs/ux-spec.md`; the roadmap is `docs/roadmap.md`; the agent guide is `CLAUDE.md`; the resume point is `docs/progress.md`.

Rev 4 changes how step 1 is built, not what. Three grains: a **slice** is about an hour of work that ends in a green, pushed, deployed commit; a **phase** is three or four slices and one agent; the **progress ledger** is ticked in the same commit that finishes a slice, so any session, with or without memory of the last one, resumes at the first unticked slice.

## 1. Goal and definition of done

Build Hewn step 1 exactly as the system design specifies, in `~/code/hewn`, and leave it live. Done means:

1. `make check` passes on `main`: gofmt, tidy-diff, vet, the `go fix` diff, `go test -race -shuffle=on` and govulncheck, including the acceptance suite with a scenario for every row of design §11.2 (A01–A44), the journey test, and the three guard tests (§11.3).
2. `make lint` (golangci-lint v2.14.0) is clean.
3. `make smoke` passes against the real binary: `/up` answers `ok <version>`, both metadata documents work, `/mcp` without a token gets 401, `tools/list` returns all 16 tools, `hewn user add` and `user list` work, SIGTERM gives a clean exit.
4. The review phase ends with no surviving high or medium findings.
5. `CLAUDE.md`, `docs/runbook.md`, `docs/qa-script.md` and `README.md` match the code. Every decision that changed a shape has a record in `docs/decisions/`. Every slice in `docs/progress.md` is ticked with its commit.
6. Every commit is on `origin/main` and CI is green.
7. The droplet was wiped to a clean base and provisioned from the repo; the final `main` is deployed and verified (`/up` by sha, metadata, 401, Litestream replicating, `make restore-check` clean); the owner's account is enabled; `v0.1.0` is tagged and the tool-contract baseline is frozen. Anything that needed the owner and didn't happen is in a short, exact checklist at the end of the report.
8. Every migration is additive and no roadmap step is precluded (roadmap §3), and the guard tests prove it.

## 2. Phase −1: prepare (owner, before the build session)

Already done: the legacy repo is renamed and archived; `~/code/hewn` has `docs/`, `internal/training/library.json`, `testdata/programs/30-training-weeks/`, and the rev 4 docs, `CLAUDE.md`, `docs/decisions/` and `docs/progress.md` committed on `main`.

**Prerequisites, not optional.** The skeleton must deploy for real to prove anything, so before launching:

1. WorkOS AuthKit configured (design §9) and the issuer URL known.
2. Cloudflare R2 bucket `hewn-backups`, an S3 token scoped to it, the two keys in `~/.config/hewn/litestream.env` (mode 0600), and the account id known.
3. `ssh-add --apple-use-keychain ~/.ssh/spotr` run, so the passphrase-protected key is in the agent.
4. The `MY INPUTS` block at the top of the handover prompt filled in.

The master copies stay in `~/code/specs/hewn/`. The repo copies are canonical; edit those.

## 3. Orchestration overview

```
P    Preflight         toolchain, pins, repo created and pushed, droplet inventory, wipe, baseline      orchestrator (§4)
K    Skeleton          K1 scaffold · K2 storage · K3 edge + get_profile · K4 ops                          1 agent
D1   Skeleton live     provision, deploy, verify, owner signs in from Claude, enable, call get_profile     orchestrator (§8.1)
A    Programs          A1 parser · A2 domain core · A3 import + preview · A4 skip                          1 agent
W    Workouts          W1 recap rules · W2 record + read · W3 corrections · W4 profile update              1 agent
T    Session read & desk  T1 session read · T2 progression + movements · T3 hardening + journey · T4 docs     1 agent
R    Review            three lenses, read-only → findings                                                1 agent
F    Fix               surviving findings → make check                                                   1 agent (≤2 rounds)
D2   Final             deploy, restore-check, QA with the owner, tag v0.1.0, freeze the baseline          orchestrator (§8.3)
```

- **Sequential, on `main`.** Each slice starts from the previous slice's commit. No worktrees, no file ownership protocol, no merge step. Six or seven agents.
- **The skeleton walks before any feature exists.** K builds no domain rules and no preview dispatcher. One tool, one end-to-end test with nothing stubbed, then it ships.
- **Every slice ends the same way** (§6): acceptance scenarios written first and red, rule driven green from the inside, `make check` green, commit, push, `make deploy` (after D1), tick `docs/progress.md`, note anything that changed a shape in `docs/decisions/`, grow `CLAUDE.md` if the slice taught the codebase something.
- **Resume.** A session that starts cold reads `docs/progress.md`, skips every ticked slice, and briefs the next phase agent with only its remaining slices. Preflight is skipped if `docs/droplet-inventory.md` is committed. The Workflow tool's own resume covers a crash within one session; the ledger covers everything else.
- **Stop rule.** A phase that fails `make check` three times running on one slice stops and reports. So does a run that passes nine agents.

## 4. Preflight (orchestrator, before K)

Skip this whole section if `docs/droplet-inventory.md` is already committed; then only re-check §4.1.

### 4.0 What to expect on the droplet (from the legacy repo's `config/deploy.yml`, `scripts/provision` and rebrand checklist)

The droplet was provisioned by legacy Hewn's Ruby script on Ubuntu 24 LTS and deployed with Kamal 2 under the service name `hewn`, after a rebrand from `spotr` that deliberately kept several internal names.

**Base, keep.** `aaron` with `NOPASSWD` sudo via `/etc/sudoers.d/aaron`; root SSH and password authentication disabled; `ClientAlive*` tweaks in `sshd_config`; `ufw` allowing 22, 80 and 443 with default deny; `fail2ban`; `unattended-upgrades` with `/etc/apt/apt.conf.d/20auto-upgrades`; a 2 GB `/swapfile` in `/etc/fstab`; `/etc/sysctl.d/99-security.conf`.

**Legacy Hewn, remove.** Docker from Ubuntu's `docker.io` package (with `containerd` and `runc`), `/etc/docker/daemon.json`, `/var/lib/docker`, `/var/lib/containerd`, and `aaron`'s `docker` group membership. Containers: `kamal-proxy` (its `kamal-proxy-config` volume holds the Let's Encrypt certificates for `app.hewn.me` and `app.spotr.coach`), app containers `hewn-web-<sha>` and possibly older `spotr-web-<sha>`, and the Postgres accessory `spotr-db` (a `hewn-db` may also exist). Docker network `kamal`. Images: `aarondthompson/spotr:*` (**every one contains the Firebase admin key**), `postgres:15`, `basecamp/kamal-proxy`. Data: `~aaron/spotr-db/data` (and `~aaron/hewn-db/data` if present); `/storage`, created by provisioning and never used. **Secrets on disk:** Kamal 2 writes the env files it injects under `~aaron/.kamal/` (`.kamal/apps/<service>/env/…`); they hold `DB_PASSWORD`, `HEWN_JWT_SECRET`, `HEWN_INTERNAL_API_KEY`, `AIRTABLE_API_KEY` and the Firebase credentials. The inventory records paths only; the wipe `shred -u`s them. Database: `spotr_prod`, user `spotr`.

Anything on the box in neither list goes under *Not legacy Hewn, to be kept* in the inventory and triggers the stop rule in §4.5.

### 4.1 Laptop

- `go version` (1.27.1 downloads automatically); `make --version` (GNU Make 3.81 is fine; an Xcode licence message means stop and tell the owner); `gh auth status`.
- `ssh-add -l` lists the spotr key, and `ssh -o BatchMode=yes -i ~/.ssh/spotr aaron@165.227.236.140 true` succeeds. If not, the owner runs `ssh-add --apple-use-keychain ~/.ssh/spotr`; nobody else can type the passphrase. Every SSH call in the scripts uses `-o BatchMode=yes`.
- Every pin resolves: in a scratch module, `go get` the three direct dependencies at the design's versions, and check `proxy.golang.org` lists golangci-lint/v2 v2.14.0.
- `git status` clean on `main`. `MY INPUTS` all filled; `test -s ~/.config/hewn/litestream.env` succeeds (never read it).
- **The repo exists**: `thompson-ad/hewn`, private, with `origin` set and `main` tracking it (ledger item P-repo). Confirm `git fetch origin && git status -sb` shows `main...origin/main` with nothing behind. From here, every commit is pushed as it is made.

### 4.2 Droplet inventory (read-only, redacted)

Over SSH, collect and write `docs/droplet-inventory.md` with these sections:

- **Host**: `/etc/os-release`, `uname -mr`, `free -h`, `df -h /`, `swapon --show`, `timedatectl status`, the SSH port (`sudo ss -ltnp | grep sshd`), `sudo -n true && echo sudo-ok`.
- **Network**: `sudo ss -ltnp`; `sudo ufw status verbose`; from the laptop `dig +short app.hewn.me A` and `AAAA`.
- **Services**: `systemctl list-units --type=service,timer --state=running,active --no-pager`; `sudo ls /etc/cron.d /var/spool/cron/crontabs`; `systemctl is-enabled unattended-upgrades`.
- **Docker**: `docker ps -a --format '{{.Names}}\t{{.Image}}\t{{.Status}}\t{{.Ports}}'`; `docker images --format '{{.Repository}}:{{.Tag}}\t{{.Size}}'`; `docker volume ls`; `docker inspect <each container> --format '{{json .Mounts}}'`. **Never** a bare `docker inspect` and never `.Config.Env`.
- **Files**: `ls -la /opt /storage /var/lib | head`, `ls -la ~` and `~/.kamal` if present, env and config file **paths with variable names only** (`grep -o '^[A-Z_]*=' file`). Values are never recorded.
- **Attribution**: the two lists from §4.0 as found.
- **Facts for K4**: architecture, OS release, SSH port, sudo result, firewall state, DNS result, free disk after the wipe.

### 4.3 Gates

- **Architecture** must be amd64; if arm64, record a divergence and carry the build target and Litestream package into K's brief.
- **`sudo -n true` must succeed.** It should. If not, the owner runs once: `echo 'aaron ALL=(ALL) NOPASSWD:ALL' | sudo tee /etc/sudoers.d/aaron >/dev/null && sudo chmod 440 /etc/sudoers.d/aaron`.
- **DNS** returns the droplet's IP for `app.hewn.me` with no AAAA record. Cloudflare proxy addresses mean the record is proxied; the owner sets it to DNS-only.
- **Time sync** active. Fix in §4.6 if not.

### 4.4 Legacy backup (courtesy, not a gate)

`docker exec spotr-db pg_dump -U spotr spotr_prod | gzip > ~/code/hewn-legacy/archive/spotr-<date>.sql.gz` on the laptop (confirm names from the inventory), then `gunzip -t`. Copy the Kamal config and env files to the same archive directory with `scp`; it is outside the repo and never committed. If the dump fails, record why and continue: legacy Hewn has zero users.

### 4.5 Wipe (authorised in the prompt; guarded by §4.2's stop rule)

Write `scripts/wipe-legacy.sh`, shellcheck it, run it once over SSH, commit and push it. It is a record of what was done. It must: stop and remove every container, image, volume and network, and `systemctl disable --now docker containerd` if present; `apt-get purge -y` the Docker and containerd packages and `rm -rf /var/lib/docker /var/lib/containerd /etc/docker`; `shred -u` every file under `~/.kamal/apps/*/env/` then remove `~/.kamal`; remove the legacy data directories the inventory listed and any legacy units, timers or cron entries; `gpasswd -d aaron docker` if the group exists; `apt-get autoremove --purge -y`; verify `ss -ltnp` shows nothing on 80 or 443 and `docker` is gone. Print before and after. It never touches `sshd`, `aaron`, or the firewall's SSH rule.

### 4.6 Clean baseline

`apt-get update && apt-get -y upgrade`; ensure `unattended-upgrades` enabled; ensure time sync active; ensure `ufw` allows the real SSH port, 80 and 443 and is enabled (allow SSH **before** enabling); leave `fail2ban`, the swapfile, the sysctl file and `sshd_config` alone; if `/var/run/reboot-required` exists, `reboot`, wait, reconnect, confirm.

### 4.7 Commit and push

`preflight: droplet inventory, legacy wipe, clean baseline`, containing `docs/droplet-inventory.md` and `scripts/wipe-legacy.sh`. Nothing from the archive directory.

## 5. Phases and slices

Each phase agent receives the common brief (§6) plus its section below, plus the list of its slices that `docs/progress.md` shows unticked. Rows are design §11.2.

### K — the walking skeleton (no interesting logic)

The skeleton's job is to prove the seams: Claude → AuthKit → Caddy → `hewn` → SQLite → Litestream → R2, and the deploy path. It writes one real row (`hewn user add`) and reads it back through one tool. Nothing in it is worth polishing (brain: `workflow-walking-skeleton`).

- **K1 Scaffold.** `go.mod`/`go.sum` (go 1.27.1, go-sdk v1.8.0, modernc sqlite v1.60.1, keyfunc v3.8.2); `.gitignore` (incl. `build/`); `.golangci.yml`; the `Makefile` with every target in design §10.7 (ops targets call scripts K4 writes); `cmd/hewn` with `run(ctx, args, getenv, stdout, stderr)`, config (§10.1) and `version`. Confirm the commands block in `CLAUDE.md` matches the Makefile's targets. *Proves:* `make check` and `make lint` green on an empty tree; `hewn version` prints `dev`.
- **K2 Storage.** `training/{training,errors,ids}.go` (Profile, the error type, ids); `sqlite/{sqlite,migrate,shared}.go`, `migrations/0001_init.sql` holding the **whole** §4 schema, `migrations/CHECKSUMS`, `TestMigrationsImmutable`, `sqlitetest/` with the template and a user+profile seeder; `cmd/hewn migrate`, `user add|list|remove` (`user add` inserts `users` and `profiles` in one transaction). *Proves:* fresh migrate; re-run no-op; snapshot before a pending migration; database ahead handled; `foreign_key_check`; golden `sqlite_schema` with the nullable session columns exactly as §4; `Read`/`Write` semantics; ids prefixed, sortable, kind-checked; CLI tests in-process.
- **K3 Edge + the one tool.** `authn` + `authntest`; `mcpserver/{server,routes,middleware,tool,manual}.go` + `manual.md` with `addTool` only; `mcpserver/profile.go` with `get_profile`; `testdata/tools/get_profile.json`; `mcpservertest/`; `hewntest/` with `Start` and `User`; `arch/` with `TestImportBoundaries`; `acceptance/edge_test.go`; `cmd/hewn serve` with shutdown (§10.6). *Proves, end to end with real JWTs, real SQLite and the SDK client over HTTP, nothing stubbed:* `tools/list` shows `get_profile`; it returns the default profile for an enabled user; `content[0].text` equals `structuredContent`; A38, A39, A40 (instructions half), A41 (for `get_profile`), A42 via a test-only tool; the unknown-subject warn log fires once per hour per subject; expiry and JWKS refresh in `synctest`; the dev-token refusal in production.
- **K4 Ops + the front door.** `deploy/hewn.service`, `deploy/Caddyfile`, `deploy/litestream.yml`, `deploy/hewn.env`; `scripts/provision.sh`, `deploy.sh`, `remote.sh`, `smoke.sh`; `.github/workflows/ci.yml`; `README.md`; `docs/runbook.md` (provision, deploy, rollback, restore, restore-check, user-add, logs, local agent QA, the inventory link); `internal/mcpserver/landing.html` embedded and served at `GET /` (design §10.2): what Hewn is, how to add the connector in Claude and ChatGPT, the MCP URL, a repo link; plain HTML, no scripts, no user data. Reads *Facts for K4* in the inventory first. *Proves:* `/` returns 200 HTML containing the MCP URL; `make smoke` green with one tool; `shellcheck` clean; the Litestream SHA-256 is the real one for the inventory's architecture; `provision.sh` refuses placeholders and occupied ports, installs the single unit, disables the packaged Litestream unit, streams the secrets file over stdin and never echoes it, validates Caddy and the unit on the host; `deploy.sh` refuses a dirty tree, switches atomically, health-checks by sha, prints the rollback command on failure; `make rollback` works; CI runs `make check`, lint, shellcheck, `systemd-analyze verify` with stubs, `make smoke`.

Then the orchestrator runs §8.1. **K does not deploy**; the first deploy is D1.

### A — programs

- **A1 Parser.** `programdoc` (§5.2): `Parse`, every grammar rule and error with its line, the golden fixture facts, a golden output file, `FuzzParse` and `FuzzPrescription` seeded with the fixture and every error case. Pure; inner loop only. No tool yet.
- **A2 Domain core.** `training/{names,library,position}.go`, the embedded library, the rest of the §7.3 vocabulary (`SessionRef`, `SessionOut`, `MovementRef`, `MovementBrief`, `LibraryBrief`, `Prescription`, `Position`). *Proves:* 588 movements, 71 families, 17 equipment values load and validate; `Key`; `MovementRef` resolution with all four statuses including `ambiguous` and `library_existing`; position over ordinals; `SessionRef` validation (A44's rules); `SessionLabel` both forms. All tables. No tool yet.
- **A3 Import + preview.** `addWriteTool`, the `preview_write` registry and dispatcher (§6) with its snapshot; `training/programs.go` (the import plan, resolutions, resume point); `sqlite/programs.go`; `mcpserver/programs.go` (`import_program`, `get_program`); `hewntest` gains `ImportFixtureProgram` (self-verifying: counts and next = ordinal 1), `ImportProgram`, and the `Program()` builder; `acceptance/programs_test.go`. **Rows:** A01, A02, A03, A04 (import half), A05, A07, A08, A09, A14 (`no_active_program`), A24 (import), A44.
- **A4 Skip.** `skip_session` across the same files. **Rows:** A32 (except the has-a-workout conflict), A24 (skip).

### W — workouts

- **W1 Recap rules.** `training/recap.go`: the §5.5 normalisation as pure functions, with the deepest tables in the codebase: every row of the status table, every set rule, every warning, every effect string, every error message. Fuzz the set normaliser if it is cheap. No tool yet.
- **W2 Record + read.** `sqlite/workouts.go`; `mcpserver/workouts.go` (`record_workout`, `get_workout`, `list_recent_workouts`); `hewntest` gains `Workout()`, `Sets()`, `Movement()` builders and the self-verifying `RecordWorkout` (preview → commit → echo equals stored); `acceptance/workouts_test.go`. **Rows:** A15–A25, A33, A35, A36, A43; complete A14 (`program_complete`) and A32 (has-a-workout conflict).
- **W3 Corrections.** `update_workout`, `delete_workout`. **Rows:** A26, A27, A24 (both).
- **W4 Profile update.** `training/profile.go`, `sqlite/profile.go`, `update_profile`; `acceptance/profile_test.go`. **Rows:** A34, A24 (profile).

### T — session read and desk

- **T1 Session read.** `training/next.go`, `sqlite/history.go` (last performances), `mcpserver/next.go` (`get_next_session`); `acceptance/next_test.go`. **Rows:** A06, A10, A11, A12, A13, A20 (in the read), A40 (manual in the read).
- **T2 Progression + movements.** `training/movements.go`, `sqlite/movements.go`, `mcpserver/{history,movements}.go` (`get_progression`, `list_movements`, `search_library`, `link_movement`); `acceptance/movements_test.go`. **Rows:** A28, A29, A30, A31, A04 (link half), A24 (link).
- **T3 Hardening + journey.** `acceptance/sweep_test.go`: A24 as one parametrised scenario over every write tool; A37 isolation over every tool; A40 WRITE sentence on all seven write tools; A41 every snapshot; A12 no target fields in any read. `acceptance/journey_test.go` (§11.1). `TestToolContractsCompatible` with an empty `testdata/tools-baseline/` and `make baseline`. `make smoke` finds 16 tools. `make golden` produces no diff.
- **T4 Docs.** `docs/qa-script.md` written from the journey test: the UX §4 day end to end, at least 3 prompts that must not call a tool, a redeploy mid-conversation, an import with names not in the library. `docs/runbook.md` and `README.md` brought to final; `docs/decisions/` checked against every `decisions_made` entry in the phase reports. Run `/doctor prompt-audit` over `CLAUDE.md`, `.claude/rules/` and `.claude/skills/`, and prune anything the code now makes derivable, so the always-on context is only what every session needs.

## 6. The common brief (every phase agent receives this, then its §5 section, then its unticked slices)

> You are building Hewn step 1, working on `main` in `~/code/hewn`, one slice at a time. Earlier slices are committed and pushed; the server may already be live with them deployed.
>
> Read first: `CLAUDE.md` (the agent guide), then `docs/ux-spec.md` (behaviour; authoritative), `docs/system-design.md` (every technical decision; §0.2 says what is in step 1), `docs/roadmap.md` §3 (the three rules), your phase in `docs/build-plan.md` §5, `docs/progress.md` (what is done), and `go doc -all` on the packages that exist.
>
> **Every slice runs the same loop:**
> 1. **Outer loop first.** Write the slice's acceptance scenarios in `internal/acceptance/<area>_test.go` as `TestA<NN>_<Behaviour>` with Given / When / Then comments, through `hewntest`, from the UX spec and the design. Run them. They must fail for the right reason (a tool or field missing), not for a harness reason.
> 2. **Inner loop.** Drive the pure rule in `training` with table tests, inside out, smallest transformation each step, until the scenarios pass. Fake it, then triangulate with the next example. If you cannot add the next test without rewriting what passed the last, revert to the last green commit and take a cheaper step. (Brain: `workflow-tdd#tdd-workflow`.)
> 3. **Wire thin.** SQL as `*Tx` methods taking `userID`, parameterised, explicit columns. Handlers: `db.Read`/`db.Write` → load → rule → save → shape. Register through `addTool`/`addWriteTool` with exactly the names, kinds, inputs and outputs of design §7.4; optional inputs `omitzero`; write tools carry the WRITE sentence and join the preview registry. `make golden`, review the diff.
> 4. **Refactor only what the examples revealed.** Rule of three. Tests stay simpler than the code they test; duplication in tests is fine.
> 5. **Green, commit, push.** `make check` green. Commit on every green along the way, `<slice>: <summary>`, ending with the co-author line. Push after every commit.
> 6. **Deploy.** Once the skeleton is live (`docs/progress.md` shows D1 ticked), run `make deploy`. On a failed health check run `make rollback SHA=<previous>`, record it under `open_questions`, and continue. Never SSH to the server for any other reason; never run `provision`, `user-add` or `wipe-legacy`.
> 7. **Leave knowledge in the world.** Tick your slice in `docs/progress.md` with the commit sha, in that commit. If a decision changed a shape (a type, a table, a tool contract, a rule the design was silent on), add a record under `docs/decisions/` using the template. If the slice taught the codebase something a future agent needs, put it where Claude Code loads it at the right time: a gotcha is one line in `CLAUDE.md` (the list is capped at fifteen); a procedure is a skill under `.claude/skills/`; guidance that matters for one part of the codebase is a path-scoped rule under `.claude/rules/`. `CLAUDE.md` stays under 60 lines. Check CI for your previous push; red CI is fixed before anything else.
>
> Rules:
> - **Replace stubs; don't rename or move files.** Small necessary changes to earlier files are fine and are recorded. A schema change is a **new additive migration**; `0001_init.sql` is immutable once committed, and `TestMigrationsImmutable` will tell you.
> - **Fixtures go through the real tools, never SQL**, and prove their own state before returning. Add a fixture when a second scenario would otherwise repeat setup, not before.
> - **No mocks.** Real SQLite from `sqlitetest`, real JWTs from `authntest`, the real edge through `mcpservertest`.
> - **Errors** are `*training.Error` with a field path and a `Next:` hint an agent can act on.
> - **Reality beats the document.** If the pinned SDK, a fixture or the toolchain behaves differently from the design, implement what works, record a divergence, keep going. Where the design is silent, choose the simplest behaviour consistent with the UX spec and record it. Never resolve a conflict silently.
> - **Don't preclude the roadmap.** Before touching a shared type, a table or a tool schema, check `docs/roadmap.md` §3; the guard tests enforce it. List what you checked under `roadmap_checks`.
> - **Never log** tokens, `Authorization` headers, profile bodies or notes. Never print `~/.config/hewn/litestream.env`.
> - **Don't use the morning-club-mentor skill.**
>
> You're done when every slice in your section is ticked in `docs/progress.md`, `make check` is green, and `origin/main` has your last commit. Return the structured report.

### Phase report schema

```json
{"type":"object","properties":{
  "phase":{"type":"string"},"slices_done":{"type":"array","items":{"type":"string"}},"head_sha":{"type":"string"},"pushed":{"type":"boolean"},
  "deployed_sha":{"type":"string"},"tools_implemented":{"type":"array","items":{"type":"string"}},
  "acceptance_rows":{"type":"array","items":{"type":"string"}},"tests_added":{"type":"integer"},"make_check_passed":{"type":"boolean"},
  "decisions_made":{"type":"array","items":{"type":"string"}},"decision_records_added":{"type":"array","items":{"type":"string"}},
  "divergences":{"type":"array","items":{"type":"object","properties":{"ref":{"type":"string"},"issue":{"type":"string"},"what_i_did":{"type":"string"}},"required":["ref","issue","what_i_did"]}},
  "roadmap_checks":{"type":"array","items":{"type":"string"}},"claude_md_changes":{"type":"array","items":{"type":"string"}},
  "open_questions":{"type":"array","items":{"type":"string"}}},
 "required":["phase","slices_done","head_sha","pushed","make_check_passed","decisions_made","divergences","roadmap_checks"]}
```

## 7. Review, then fix (≤2 rounds)

One read-only reviewer with three lenses, then one fixer. A second round only if a high or medium finding survives the first fix.

| Lens | What to check |
|---|---|
| Spec conformance and process | Walk UX §4–§9 against design §0.2: for every rule in step 1, find the scenario and the code. For every deferred rule, confirm nothing half-built it. Walk roadmap §3 and the guard tests. Check `docs/progress.md` against `git log`: every slice ticked with a real sha, every commit pushed. Check `docs/decisions/` against every `decisions_made` entry. Check `CLAUDE.md`, `.claude/skills/add-tool/SKILL.md` and `.claude/rules/testing.md` describe the code and the design as they are, and that `CLAUDE.md` is under 60 lines. Check scenarios landed with or before the code they prove. |
| Agent ergonomics and contract | `tools/list` and snapshots against design §7: titles, annotation pointer values, verbatim descriptions, the WRITE sentence on every write tool, no description that instructs the model or tells it to call another tool (decision 0015), `omitzero` on optional inputs, null-aware enums, `SessionOut` everywhere a session is returned. Error text: field paths, hints, wrong-kind ids. The manual and descriptions agree. Output sizes. The journey test reads like the QA script. |
| Security and integrity | Auth (`ErrInvalidToken`, RS256 only, iss/aud/exp/sub, `ClockSkew`, JWKS refresh, dev-auth guard, no token logging, the unknown-subject log carries only the subject). Every SQL statement: user-scoped, parameterised, explicit columns. Transactions. `preview_write` has no side effects on every write path (the sweep). Input limits; panics. The unit file matches §10.4; `provision.sh` and `wipe-legacy.sh` never put secrets on a command line; `docs/droplet-inventory.md` contains no values. |

**Process**: findings have a severity and a file. The fixer takes every high and medium finding, fixes with the smallest spec-faithful change, re-runs `make check`, `make lint`, `make smoke`, commits `fix: review round <n>`, pushes, deploys. Low findings are listed in the report, not fixed.

## 8. Deploys (the orchestrator, with the owner)

### 8.1 D1: the skeleton walks (right after K)

1. Put the issuer in `deploy/hewn.env` and the account id in `deploy/litestream.yml`; commit `ops: production config`; push; wait for CI.
2. `make provision`. On the server, `systemd-analyze security hewn.service`; record the score in the runbook; commit; push.
3. `make deploy`. Verify over the public URL: `/up` answers `ok <sha>`; both metadata documents are correct; `/mcp` without a token returns 401 with `resource_metadata`. Over SSH, `journalctl -u hewn` shows Litestream replicating to R2. `make restore-check` passes on the empty database.
4. Ask the owner to connect Claude to `https://app.hewn.me/mcp` as a custom connector and sign in once. Watch `make logs` for `unknown subject <sub>`; `make user-add SUBJECT=<sub> NAME=Aaron`; the owner retries and asks for their profile. `get_profile` answering through Claude is the skeleton walking: every seam proven, nothing stubbed.
5. Tick D1 in `docs/progress.md`; commit; push. If the owner isn't around for step 4, tick D1 as "deployed, sign-in pending", continue to A, and finish step 4 at the first chance.

### 8.2 Between phases

Nothing: slices deploy themselves (§6 step 6). The orchestrator checks after each phase that `origin/main` has the phase's commits, CI is green, the live `/up` sha matches, and `docs/progress.md` is ticked. If a deploy was rolled back during the phase, the orchestrator investigates over SSH, fixes as a normal commit, and redeploys before the next phase.

### 8.3 D2: final

1. After review and fix: `make deploy` from a clean `main`; verify as in §8.1 step 3. `make restore-check`; row counts match the live database.
2. Run `docs/qa-script.md` with the owner in Claude (and ChatGPT if used), including the redeploy mid-conversation. Fix anything found as a normal commit, push, deploy.
3. `make baseline` to freeze `testdata/tools-baseline/`; commit `release: v0.1.0 contract baseline`; tag `v0.1.0`; push with tags. From here `TestToolContractsCompatible` guards roadmap rule 2.
4. Tick D2 in `docs/progress.md`.

### 8.4 Owner, afterwards (listed in the final report)

- **First: revoke the Firebase admin service-account key**, then delete or disable the project. It is baked into every `aarondthompson/spotr` image on Docker Hub and sits in the legacy working tree under `gcp/` (gitignored). The wipe removed the copies on the droplet, not these.
- Delete the Docker Hub repo `aarondthompson/spotr`.
- Add a free uptime monitor on `https://app.hewn.me/up`.
- Withdraw the ChatGPT app if it was submitted.
- Remove the `app.spotr.coach` DNS record.
- Decide whether to keep `~/code/hewn-legacy/archive/` or move the dump and configs somewhere safer.

## 9. Risks and mitigations

| Risk | Mitigation |
|---|---|
| Credits run out mid-build | Every slice is a pushed green commit and a ticked ledger row; a cold session resumes at the first unticked slice with no memory of the last one. At worst one slice, about an hour, is redone. |
| A phase agent loses the thread across four slices | Slices are sequential and each ends in the same loop; `docs/progress.md` and the git log are the thread. The brief tells the agent to re-read them if unsure. |
| An SDK behaviour differs from the design's facts | K3 reads the pinned source first and locks behaviour down end to end. Builders implement reality and record the divergence. |
| The skeleton deploys but the Claude ↔ AuthKit flow fails | Found at D1, within the first hours, with one tool deployed and a whole build's worth of time to fix the WorkOS setting. |
| A later slice needs a schema change | A new additive migration; `TestMigrationsImmutable` makes the alternative impossible. |
| A tool contract drifts in a way agents would feel | Snapshots show every change; after `v0.1.0` the compatibility test refuses removals and new required inputs. |
| Future agents re-learn or violate the architecture | `CLAUDE.md`, `docs/decisions/` and `TestImportBoundaries` carry it; the review phase checks the guide matches the code. |
| A fixture sets up a state the app could never reach | Fixtures go through the tools, never SQL, and assert their own result. |
| The droplet holds something that isn't legacy Hewn | §4.2's attribution and stop rule. |
| A deploy breaks mid-phase | Health check by sha; the agent rolls back and continues; the orchestrator fixes between phases. |
| The owner is away | Only the sign-in waits for them, and it waits without blocking. §8.4 is a checklist. |

## 10. Orchestration sketch (authored as the Workflow script at launch)

```js
// Preflight (§4) and D1/D2 (§8) run in the orchestrator session. The script runs the agents.
// PHASES is built from docs/progress.md: phases whose slices are all ticked are omitted;
// a partly done phase is briefed with only its unticked slices.
phase('Build')
let prev = null
for (const p of PHASES) {                                   // e.g. ['K', 'A', 'W', 'T']
  prev = await agent(COMMON_BRIEF + SECTION[p] + UNTICKED[p] + (prev ? SUMMARY(prev) : ''),
                     { label: p, phase: 'Build', schema: PHASE_REPORT, effort: 'high' })
  if (!prev.make_check_passed || !prev.pushed) return { stopped_at: p, report: prev }
  // after K the orchestrator runs §8.1 outside the script before A starts (two script runs, or a pause)
}

phase('Review')
let findings = null, fixes = []
for (let round = 0; round < 2; round++) {
  findings = await agent(REVIEW_BRIEF, { label: `R${round + 1}`, phase: 'Review', schema: FINDINGS, effort: 'high' })
  const real = findings.findings.filter(f => f.severity !== 'low')
  if (!real.length) break
  fixes.push(await agent(FIX_BRIEF(real), { label: `F${round + 1}`, phase: 'Review', schema: PHASE_REPORT, effort: 'high' }))
}
return { phases: PHASES, findings, fixes }
```

The simplest way to honour the D1 pause is two scripts: one that runs K, then the orchestrator does §8.1, then one that runs A, W, T, R, F. Both are driven from the ledger, so either can be re-run.
