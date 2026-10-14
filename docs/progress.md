# Progress — the slice ledger

The resume point for any session. Tick a slice in the same commit that finishes it, with that commit's short sha. A session that starts cold reads this file, skips everything ticked, and continues at the first unticked line. Phases, slices and rows are defined in `docs/build-plan.md` §5; rows are `docs/system-design.md` §11.2.

Status values: `todo` · `done <sha>` · `done <sha> (note)`.

## Preflight (orchestrator)

| Item | Status |
|---|---|
| P-laptop: toolchain, pins, ssh-agent key, inputs present | done 4d3cc22 (go1.27.1, make 3.81, gh ok, spotr key in agent, pins resolve, golangci-lint v2.14.0 on proxy, inputs present) |
| P-repo: `thompson-ad/hewn` created, first commit pushed | done d5589fd (private; origin = git@github.com:thompson-ad/hewn.git; main tracks origin/main) |
| P-inventory: `docs/droplet-inventory.md` committed | done 4d3cc22 |
| P-backup: legacy dump + configs in `~/code/hewn-legacy/archive/` | done 4d3cc22 (spotr_prod dump 28 tables, gunzip -t ok; ~/.kamal, init sql, daemon.json) |
| P-wipe: `scripts/wipe-legacy.sh` run and committed | done 4d3cc22 (exit 0; nothing on 80/443/5432; docker gone) |
| P-baseline: updates, ufw, time sync, reboot if required | done 4d3cc22 (upgraded, rebooted to 6.8.0-146; fstab swap line repaired, see inventory) |

## K — skeleton (one agent)

| Slice | What | Rows | Status |
|---|---|---|---|
| K1 | scaffold: go.mod, Makefile, lint, cmd/hewn run()+config+version | — | done 8423a55 (deps added when first imported; go fix -diff) |
| K2 | storage: types/errors/ids, sqlite Open/Read/Write, migrator, 0001 whole schema, CHECKSUMS guard, sqlitetest, CLI migrate/user | — | done f5dd88e (decision 0017) |
| K3 | edge: authn, mcpserver skeleton, get_profile, mcpservertest, hewntest Start/User, arch guard, edge scenarios | A38 A39 A40a A41 A42 | done 8a7c7b0 (decisions 0018, 0019: toolchain go1.27.2) |
| K4 | ops: deploy/, scripts/, CI, README, runbook; landing page at / | — | done 4115088 (2fc8c2e + CI action bump; flaky log test fixed in fc5b6c9; smoke and CI green; decision 0020) |

## D1 — skeleton live (orchestrator)

| Item | Status |
|---|---|
| D1-config: issuer + R2 account id committed | done d7569a0 (CI green) |
| D1-provision: `make provision`, security score in runbook | done bb88891 (Caddy 2.11.7, Litestream 0.5.17 deb checksum ok; systemd-analyze security 3.3 OK) |
| D1-deploy: `/up` by sha, metadata, 401, Litestream replicating, restore-check | done bb88891 (/up ok bb88891; both metadata exact; 401 + resource_metadata; Litestream snapshot to R2; restore-check integrity ok, counts match) |
| D1-signin: owner connected Claude, account enabled, `get_profile` answered | done 2026-10-12 19:08Z (Claude custom connector via CIMD; unknown subject logged once, enabled with make user-add as usr_06gk31246hsmh55b3h7d80880g; get_profile answered in the owner's Claude chat; restore-check users 1/1) |

## A — programs (one agent)

| Slice | What | Rows | Status |
|---|---|---|---|
| A1 | parser: programdoc, golden, fuzz | — | done b0f7b7b |
| A2 | domain core: library, Key, MovementRef resolution, position, SessionRef, vocabulary | — | done 5660678 (library in mcpserver.New and /up) |
| A3 | import + preview: addWriteTool, preview_write, import_program, get_program, fixtures | A01 A02 A03 A04a A05 A07 A08 A09 A14a A24 A44 | done ea4a70b (decision 0021) |
| A4 | skip_session | A32a | done 28735ac |

## W — workouts (one agent)

| Slice | What | Rows | Status |
|---|---|---|---|
| W1 | recap rules: training/recap.go, the deepest tables | — | done 281803b (FuzzNormaliseSet; update and move effects in the same rule) |
| W2 | record_workout, get_workout, list_recent_workouts, Workout builders, RecordWorkout fixture | A15–A25 A33 A35 A36 A43 A14b A32b | done a773135 (decision 0022; A20 delete and session read wait for W3/T1; A21 Auckland waits for W4; A30 list_recent_workouts part) |
| W3 | update_workout, delete_workout | A26 A27 | done c35e63a (decision 0023; also A24 update/delete, A20 delete) |
| W4 | update_profile | A34 | done 3398988 (decision 0024; also A24 profile, A21 Pacific/Auckland) |

## T — session read and desk (one agent)

| Slice | What | Rows | Status |
|---|---|---|---|
| T1 | get_next_session, last performances | A06 A10 A11 A12 A13 A20 A40b | done 7fb4d27 (decision 0025; also A14 in the read; A06 progression half in T2) |
| T2 | get_progression, list_movements, search_library, link_movement | A28 A29 A30 A31 A04b | done 4cd4f04 (decision 0026; also A06 progression half, A24 link) |
| T3 | sweep (A24 all writes, A37 all tools, A40 WRITE sentence, A41 all snapshots, A12 all reads), journey test, contract-compat guard + `make baseline`, smoke = 16 | sweep | done 58c849a (decision 0027; baseline empty until D2; smoke finds 16; make golden no diff) |
| T4 | docs: qa-script, runbook, README, CLAUDE.md final, decisions reconciled | — | done 5eee7f3 (decision 0028; prompt audit by hand, /doctor not available to the agent) |

## R / F — review and fix

| Item | Status |
|---|---|
| R1 findings | done (2 medium, 8 low; reviewed at fd8ffd1) |
| F1 fixes | done fb2c9bf (2 fixed: R1 runbook restore under sudo, R2 testing-rule time bullet; 8 low deferred) |
| R2 / F2 (only if needed) | done 602528c (2 fixed: F1 recap {name} under a taken name is conflict, F2 update keeps the stored date and names a date change or removed bodyweight; 3 low deferred) |

## D2 — final (orchestrator)

| Item | Status |
|---|---|
| D2-deploy: final sha live, restore-check | done da69361 (/up ok da69361; metadata exact; 401 + resource_metadata; Litestream replicating; restore-check integrity ok, every table live = restored) |
| D2-qa: qa-script run with the owner, incl. redeploy mid-conversation | done 2e99e58 (run locally by the orchestrator at the owner's request: MCP Inspector CLI, an agent under test, an independent judge; production redeploy checked through the owner's connector; 3 agent-behaviour fails fixed by decision 0030 and re-run green; see the run log in docs/qa-script.md) |
| D2-tag: `make baseline`, `v0.1.0` tagged and pushed | done v0.1.0 (this release commit is the tag; 16 tool contracts frozen in testdata/tools-baseline; TestToolContractsCompatible green against them) |
| D2-report: final report delivered; §8.4 checklist handed over | done 2026-10-15 (live = v0.1.0 d6aa87b; review queue and §8.4 checklist delivered to the owner) |

## Post-v0.1.0

Work after the tag, one row per item. Contracts only widen from here (`TestToolContractsCompatible` against `testdata/tools-baseline`).

| Item | Status |
|---|---|
| R3: names, week and day titles, and `{create}` names capped at 200 characters | done 9fbdf5c (parse error at the line on `markdown`; `create.name` in an import or a recap; an over-long document title too; A09 extended) |
| R8: unknown-subject warn-log map pruned | done 9fbdf5c (entries an hour old dropped whenever a subject is logged) |
| R4: A34 asserts the session read's profile | done 9fbdf5c (units, timezone, body, updated_at in `get_next_session` after `update_profile`) |
| R5: journey test runs qa-script part 2 | done 9fbdf5c (accessory block, resolutions, Belt Squat link; part 3's counts follow from it) |
| R6: CLAUDE.md's `SessionOut` rule made true | done 9fbdf5c (`get_program`'s overview named as the exception; still 59 lines) |
| R9: inventory names the real Litestream asset | done 9fbdf5c (`litestream-0.5.17-linux-x86_64.deb`) |
| L1: manual restore sets files aside in a timestamped directory | done 9fbdf5c |
| R10/L2: runbook baseline and tag steps match build plan §8.3 | done 9fbdf5c |
| Design §10.7 describes `go fix -diff` | done 9fbdf5c |
| Decision 0030 links the 0021 it narrows | done 9fbdf5c (README has no partial-supersession convention, so 0030's Links line only) |
| Deploy of 9fbdf5c | done b4cdc99 (deployed with O1–O4 by the outputs session; /up ok b4cdc99. 9fbdf5c alone is red: it swept in O2's unfinished A26 scenario, which b347e02 made green) |
| O1: history (`last_performances`, `get_progression`) says what a swap replaced and why | done 58e3c4a (`PastPerformance` gains nullable `prescribed: {id, name}` and `reason`; decision 0031; A45; get_progression description; qa-script 4.7 and the journey check them) |
| O2: `update_workout` effects say what changed | done b347e02 (per slot, set and added performance; gym and note; `Keeps bodyweight …`; `Changes nothing …`; 0029's date and removed-bodyweight effects kept; a move still restates; decision 0032; A26; qa-script 4.6 and the journey) |
| O3: a planned movement's empty `id` in previews | done 9ba718a (stays `""`: absent or null breaks roadmap §3 rules 2–3; description says so; A23 asserts it; the contract guard now refuses an output that stops being always present; decision 0033) |
| O4: `skip_session` names the next session only when it changes | done b4cdc99 (as recaps and deletes; supersedes 0028's "always"; decision 0034; A32) |
| Deploy of O1–O4 | done b4cdc99 (`make deploy`; /up ok b4cdc99, 401 + metadata exact; the release also carries f0b4382 and 9fbdf5c) |
