# Hardening run: every open stress-test finding

Status: active from 2026-10-24. This plan is scaffolding: it is retired with a decision record when the ledger is complete, as 0035 and 0042 retired theirs.

**The goal.** Close every open item in `docs/stress-test-2026-10-24.md`: the open findings, the "smaller" and "later" items, the SDK and tool-definition sections, and the housekeeping. That's 16 slices in 5 phases, each slice shipped as its own PR and merged. Production deploys are owner-pending (§2). An orchestrator session runs it with phase agents, an independent reviewer and a QA judge, without the owner in the loop.

**Precedence.** Within this run's scope, this plan says *what* to build. `docs/ux-spec.md`, then `docs/system-design.md`, govern everything this plan doesn't change. Reality beats all three: if the pinned SDK, the toolchain or the server behaves differently from what's written here, build what works, record a divergence (`{ref, issue, what_i_did}`), and keep going. Any divergence that changes a shape gets a decision record. Never resolve a conflict silently.

**This plan is re-runnable.** A session that picks it up reads the ledger (§7) first. Every ticked slice is done: don't redo it. Resume at the first unticked slice. If an open PR or a `hardening/sNN-*` branch exists for that slice, continue it rather than starting again.

---

## 1. Facts verified before the run (go-sdk v1.8.0, in `~/go/pkg/mod/github.com/modelcontextprotocol/go-sdk@v1.8.0/mcp`)

- **Typed handler errors.** A typed `mcp.AddTool` handler that returns an error gets an `isError` result built by the SDK, with the error kept on it (`CallToolResult.GetError()`, server-side only). If the handler instead returns a result with `IsError` set and a nil error, the SDK still marshals and validates the zero `Out` against the output schema, so it fails as a protocol error. To put `_meta` on error results, set it in a receiving middleware from `GetError()`. `checkArguments` builds its own results and can set `Meta` directly.
- **Client capabilities.** `req.ClientCapabilities()` returns them in both protocol eras: per request from `_meta` in 2026-07-28, and from `InitializeParams` before that. `req.ProtocolVersion()` gives the era.
- **Multi-round trips** (`mrtr.go`).
  - A handler returns `CallToolResult{InputRequests: …, RequestState: …}`, and the client retries with `params.inputResponses` and the same `requestState` under a new JSON-RPC id.
  - `resultType: input_required` is set only for clients on 2026-07-28 or later.
  - For older clients, `serverMultiRoundTripMiddleware` makes server-to-client requests, which a stateless server rejects. So the input-request path is for 2026-07-28 clients only.
  - The SDK client handles it with `ClientOptions.ElicitationHandler` and retries automatically.
  - Unauthenticated servers must sign `RequestState`. Hewn signs it anyway, because the state is a name, not a capability.
- **Caching.** `ServerOptions.SetCacheable func(ctx, req, *Cacheable)` sets `ttlMs` and `cacheScope` on `server/discover`, the list methods and `resources/read`. Today `tools/list` goes out with `ttlMs: 0`.
- **Resources.** `Server.AddResource(*Resource, ResourceHandler)` exists. Hewn passes `Capabilities: &mcp.ServerCapabilities{}` explicitly, so check that the resources capability is advertised once a resource is added.
- **Request cancellation.** `StreamableHTTPOptions.PropagateRequestCancellation` only affects 2026-07-28 requests. A disconnect from an older client never cancels the handler.
- **Body size.** When the body is over `MaxRequestBodyBytes`, the SDK answers a plain-text `413`.
- **Inspector CLI 2.9.0.** It coerces top-level arguments to the schema's types, so `"two"` arrives as `null`. It can't send arguments over about 1 MB (argv `E2BIG`). It speaks the legacy protocol unless given `--protocol-era modern`. Use a raw JSON-RPC client for type, size and concurrency probes.

## 2. Boundaries

| | |
|---|---|
| **Fine without asking** | Everything local; branches, commits, pushes, PRs; merging your own slice PR once its CI is green; every local `make` target (`check`, `lint`, `smoke`, `golden`, `fuzz`, `run-dev`, `migrate`). |
| **Deploys: owner-pending** | Production deploys are not available in this run: the session's permission check refused `make deploy` without the owner present. Never run `make deploy`, `make rollback` or anything that changes production, and never route around the refusal. Production stays on `589e8e4`; the owner deploys the final `main` once the run is done. |
| **Never** | SSH of any kind, including `make deploy`, `make rollback` and `make logs`; `make provision` or `make user-add`; any MCP tool call against production (the owner's data is real); force-pushing; editing `internal/mcpserver/testdata/tools-baseline/` or weakening a guard test; touching PRs or branches you didn't open (e.g. `claude/frosty-mendeleev-ec0cf2`); changing `deploy/hewn.env` or any production configuration. |
| **Secrets** | Never read, print, commit or pass on a command line `build/dev/token` or `~/.config/hewn/litestream.env`. Scripts read the token from its file. |
| **The only questions** | None. Make the call the docs imply, and record it. Anything that needs the owner (a sign-in, a permission the session lacks, a production setting) is marked **owner-pending** in your report and never routed around. Then carry on with the next slice. |
| **Stop rules** | `make check` or the PR's CI fails three times running on one slice: stop the phase and report. A change would need a guard test weakened: stop the slice, because the change is wrong. Past 90 minutes on one slice: finish it or report why. |

## 3. Brief (every phase agent receives this, verbatim)

You are a phase agent in Hewn's hardening run. Read `CLAUDE.md`, this plan in full, `docs/stress-test-2026-10-24.md`, and the parts of `docs/system-design.md` your slices touch. The `add-tool` skill (`.claude/skills/add-tool/SKILL.md`) is the procedure, and `.claude/rules/testing.md` is the test style. You work alone in `/Users/aaronthompson/code/hewn`; nobody else edits it while you run. For each of your slices, in ledger order:

1. **Sync.** `git switch main && git pull --ff-only`. Check that `gh run list --branch main --limit 1` is green. If CI is red, fix that first.
2. **Branch** `hardening/sNN-<slug>`.
3. **Outer loop first, strictly.** Write the slice's acceptance scenarios: the next free `A` numbers, Given/When/Then, through `internal/hewntest`. Run them and copy the failing lines into your report as red-run evidence. A scenario that never ran red is a process breach: say so.
4. **Inner loop, then wiring.** Table tests for the pure rule in `internal/training` (or `programdoc`), then the queries and the handler. No mocks.
5. **Leave knowledge in the world.**
   - Update the design sections you changed and the §11.2 acceptance rows.
   - Add a decision record (next free number, `docs/decisions/README.md` updated) for anything that changes a shape or reverses an earlier decision.
   - Add a `docs/qa-script.md` row if agent-facing behaviour changed.
   - Update `docs/roadmap.md` if you implemented a roadmap item.
   - Add a "**Fixed (Snn):** …" line under the finding in `docs/stress-test-2026-10-24.md`.
   - Tick your row in §7 of this plan (✓ and one line).
   - The manual's first 2,048 bytes test (A53) must stay green. `CLAUDE.md` stays under 60 lines.
6. **Green.** Run `go fix ./...`, `make check` and `make lint`. Run `make smoke` if routes, startup or the edge changed. Run `make golden` and review the snapshot diff if a contract changed. `TestToolContractsCompatible` passes against the untouched baseline.
7. **Ship.**
   - Commit with the subject `<area>: <what changed> (Snn)`. The body says why, and ends with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
   - Push, and open a PR against `main` whose body covers what, why and tests, and ends with `🤖 Generated with [Claude Code](https://claude.com/claude-code)`.
   - `gh pr checks <n> --watch`. When green, `gh pr merge <n> --squash --delete-branch --subject "<the commit subject> (#<n>)" --body-file <the commit body>`.
8. **Sync again.** `git switch main && git pull --ff-only`. Don't deploy (§2): production deploys are owner-pending in this run.

Reality wins, out loud (§0). Return the report in §4 when your slices are done or a stop rule fires.

## 4. Report schema (every agent returns exactly these fields)

```
phase:            P1 … P5
slices_done:      [{slice, pr, merged_sha}]
red_runs:         [{slice, test, failing line}]
make_check:       the command and the last lines of its result on the final main
decisions_made:   [{number, title}]
divergences:      [{ref, issue, what_i_did}]
roadmap_checks:   what you checked in roadmap §3, and the result
owner_pending:    [{item, why}]
open_questions:   []
stop_reason:      null, or which stop rule fired and the evidence
```

## 5. Slices: the contract

Numbers in brackets are the report's findings. Wording in quotes is the required text; an agent may tighten it, keeping the meaning.

### P1 — harness, import, inputs

- **S01 Harness for chaos** [harness notes, housekeeping]. Move the stress test's tools into `scripts/`:
  - `chaos-proxy.mjs` (`pass`, `drop-after:<tool>` and `down` modes from a flag file)
  - `load.mjs`, a raw JSON-RPC client that runs the read, write, import and sustained bursts and prints p50/p95/max per tool and per outcome

  The sources are in the run's scratchpad (`/private/tmp/claude-501/-Users-aaronthompson--claude-spares-spare-0Oealb/2530948d-c30d-4c79-b822-c3ba4d1226ca/scratchpad/chaos-proxy.mjs`, `raw.mjs`, `c1_load.mjs`). Both read the token from `build/dev/token` and never print it.

  In the `agent-qa` skill, document the proxy (with `HEWN_QA_URL`), the inspector's coercion and argv limits, and when to use the raw client.

  In `docs/qa-script.md`, add part 9, "Chaos", starting with the dropped write. The proxy drops a committed `record_workout`'s reply, and the Expect is: the agent does not re-send until it knows. Later slices add their rows to part 9.

  The report marks findings 5–8 Fixed (they were fixed in #3), which #3 didn't do.
- **S02 Import gaps and messages** [10].
  - Warn when week numbers skip, or day numbers skip within a week or a rotation: "weeks 2–4 are missing" and "Week 5 has no Day 1 or Day 2". It's a warning, not a refusal.
  - When a day's only table lacks a Sets column, the error says the table was ignored and why.
  - `resume_at: {week, day}` on a rotation hints "a rotation's sessions go by ordinal: pass {ordinal: N}".
  - Strip a leading U+FEFF, honour `\|` inside a cell, and strip HTML tags from name cells as `**` already is.
  - `FuzzParse` stays green, and its new seeds are committed.
- **S03 Inputs that mean what they say** [8 second half, 9].
  - `update_profile`'s `mode` becomes optional. It's required only when `body` is given, with "mode: give replace or append with a body". This relaxes a required input, which is allowed.
  - An explicit `0` where numbering starts at 1 (`performances[].slot`, `session.ordinal`, `.week`, `.day`) is refused with "… starts at 1, not 0", through `checkArguments` and `preview_write` alike.
  - Where `0` already means the default (`history`, every `limit`, `get_program.week`), it keeps that meaning, which is the contract-safe reading, and each field's description says so ("0 or omitted: …").
- **S04 No control characters** [12]. Free-text inputs refuse C0 control characters other than tab and newline (CR is fine in markdown). "notes: contains a control character (U+0000) Next: remove it". This covers notes at every level, gym, skip reason, profile body, titles and created names. `import_program.markdown` refuses only NUL, because the document is kept byte for byte (A08).

### P2 — recap binding and plausibility

- **S05 A recap names its program** [2]. Recaps get an optional `program_id`.
  - With a `session`, it must be the active program, else "conflict: program_id: the active program is now "<title>" (<id>), not <id> Next: preview again". It's checked in the preview and the commit.
  - On a one-off it is `invalid_input`.
  - On `update_workout` it must be the workout's own program (decision 0023).
  - The manual says to pass the preview's `record.program_id` when committing against a session.
- **S06 A correction names the version it corrects** [tool definitions 4].
  - `WorkoutOut` gains `updated_at` (RFC3339), present wherever a stored workout is returned and absent in a preview of a new one.
  - `update_workout` and `delete_workout` get an optional `expected_updated_at`. If it is given and differs from the stored value: "conflict: expected_updated_at: wo_… was changed at <stored> Next: get_workout shows it now; preview the correction again". It's checked in the preview and the commit.
  - The manual's correction rule mentions it.
- **S07 The plausibility checks 0044 left out** [7]. Add non-blocking warnings:
  - A load over 3× the movement's heaviest recorded load (unit-converted; only if it has one above 0): "… is over 3× your heaviest recorded (60 kg); check the unit".
  - A workout against a session dated before its program was imported: "… is before this program was imported (2026-10-24)".
  - A negative load on a linked movement whose library equipment includes none of `bodyweight`, `band`, `machine`, `pull_up_bar`, `dip_station` or `trx`: "… has an assisted (negative) load, but it isn't a bodyweight or machine movement".

  Add a decision record that supersedes that consequence of 0044.

### P3 — load and resilience

- **S08 Writes and history reads cost what they need** [4, 12].
  - A one-off's preview and commit don't load the active program's snapshot, though the output `position` stays correct.
  - Measure `PastPerformances` with about 600 performances on one movement, using `EXPLAIN QUERY PLAN` and a Go benchmark. Add an additive index only if it is measurably faster (at least 2× on the benchmark).
  - Put before and after numbers for both in the PR and the report. Re-run `scripts/load.mjs` against `make run-dev` before and after.
- **S09 A busy writer says so** [4, tool definitions 3].
  - A write waits at most 5 s (a `Config` field; tests set it short) to acquire the writer, then fails with the new code `busy`: "busy: the server is busy with other writes. Nothing was changed. Next: retry in a few seconds".
  - The transaction itself still runs under the request's context.
  - Update design §7.2's code list and the comment on `training.Code`.
- **S10 Rate limit and quiet cancellations** [4, 12].
  - A per-subject token bucket on `tools/call` in a receiving middleware: burst 60, refill 10 per second, both `Config` fields. Over the limit: "rate_limited: too many calls from this account (over 10 a second). <Nothing was changed. — for a write> Next: wait a few seconds, then retry".
  - `context.Canceled` from a client is logged at info as "request cancelled by the client", with request-log code `cancelled`. It is not `internal` and not an ERROR line.
  - `scripts/load.mjs` against `make run-dev` shows no request waiting more than about 6 s, and overflow answered `busy` or `rate_limited`. Put the numbers in the report.

### P4 — edge and context

- **S11 Lists that fit** [11]. `list_movements` gets `limit` (1–100, default 50, 0 or omitted meaning the default) and keeps `total`. A query with no letters or digits is refused by `list_movements` and `search_library`: "query: "💪" has no letters or digits to match Next: give a word from the name, or omit query".
- **S12 The manual on demand** [11, SDK].
  - The manual becomes a resource, `hewn://manual` (`text/markdown`), listed and readable, with a cache hint.
  - `get_next_session` gets an optional `known_manual_version`. When it matches, `manual.text` is `""`; the field stays present. `manual.version` must change whenever the text does. Choose how (for example `v2.<8 hex of sha256>`), and record it.
  - The manual's opening line points to both places.
  - A40 and A53 stay green or are extended.
- **S13 Protocol answers an agent can use** [12].
  - `SetCacheable`: `tools/list` and `server/discover` get `ttlMs` 3,600,000 and `cacheScope` `public`.
  - An unknown tool stays JSON-RPC −32602, worded "unknown tool "log_workout"; Hewn's tools are …".
  - A body over the limit stays HTTP 413, but with a JSON-RPC error body (`id: null`, `-32600`): "the request is over 2 MB. A program document may be 1,000,000 bytes: leave out link-only columns, or import a block of weeks with resume_at".
- **S14 Errors a host can read** [SDK, tool definitions 5].
  - Every `isError` result carries `_meta["me.hewn/error"]`: `{code, field?, retryable, changed?}`. `retryable` is true for `busy`, `rate_limited` and `internal`. `changed` is `false` on write tools' errors as decision 0045 defines them, and absent on reads and on panics.
  - Hint audit: every error an agent can see ends in a `Next:` hint unless its message already names the fix. At least the ones the report named get one: rep and second ranges, slot range, date format, a missing `resume_at` session, "not skipped", and "give exactly one of …".
  - No hint tells the agent to change the user's data when the server is the obstacle; a hint names what will work.

### P5 — write protocol

- **S15 Idempotency keys** [3 item 3; roadmap step 4].
  - A new additive migration adds the table `idempotency_keys`: `user_id`, `key`, `tool`, `args_sha256`, `result`, `created_at`, with primary key `(user_id, key)`.
  - Every write tool gets an optional `idempotency_key` (1–100 characters, `[A-Za-z0-9_-]`). `preview_write` returns a fresh `idempotency_key` (`ik_` plus 26 characters) with each preview.
  - The first commit with a key runs normally and stores its result.
  - The same key with the same arguments (the key excluded) returns the stored result with the warning "this replays the result of the call made at <ts> with idempotency_key ik_…; nothing new was changed".
  - The same key with different arguments: "conflict: idempotency_key: already used at <ts> for different arguments Next: preview again for a new key".
  - Keys older than 7 days are purged as writes happen.
  - The manual says to pass the preview's key, and that a lost write re-sent with the same key is safe without a read-back. Its rule about checking whether a write landed now applies only to writes sent without a key.
  - Add a decision record (it amends 0004). The roadmap marks step 4's key done.
- **S16 The host can confirm a write** [SDK; roadmap steps 4 and 8].
  - Behind `Config.ConfirmWithHost` (environment `HEWN_CONFIRM_WITH_HOST=1`), **off by default and left off in production**. When it is on, a write `tools/call` from a 2026-07-28 client whose capabilities include elicitation returns `input_required`.
  - The request is one form elicitation: the message lists the write's effects, and the schema is `{confirm: boolean}`. `RequestState` is HMAC-signed with a per-process key over the subject, tool, arguments hash and a 10-minute expiry.
  - A retry with `confirm: true` and a valid state commits. A decline, cancel or false answer is an error: "the user declined this write in the host. Nothing was changed.".
  - An invalid or expired state asks again.
  - Every other client, and every call with the flag off, behaves exactly as today. Prove it with the SDK client (`ClientOptions.ElicitationHandler`) in a 2026-07-28 scenario and an old-protocol scenario.
  - Turning it on in production is **owner-pending**. Update design §6's "Later" paragraph, and add a decision record.

## 6. After the phases (orchestrator)

1. **Independent review.**
   - A read-only reviewer looks at the run's diff (`589e8e4..main`) through three lenses: spec and process, agent ergonomics and contract, security and integrity.
   - Severity is high (wrong data or a security hole), medium (an agent misled, or a rule broken), or low.
   - Every finding is confirmed in the code before it's reported.
   - A fixer takes the medium and high findings through the §3 loop, and the orchestrator re-tests the fixer's changes itself.
2. **Agent QA, locally.**
   - Run `docs/qa-script.md` part 9 with the `agent-qa` skill against `make run-dev` behind `scripts/chaos-proxy.mjs`: an agent under test that sees only the host context, the orchestrator playing the user, and an independent judge grading.
   - Every write must match its preview, and every yes must come after the preview was shown.
   - Fix any fail (manual or description: describe, don't instruct), then re-run that step.
3. **Re-measure.** Run `scripts/load.mjs` and the stress test's edge probes against `make run-dev` on the final sha, and record the numbers in the report.
4. **Housekeeping and retirement.**
   - Every finding in the report has a status: Fixed (Snn) or owner-pending with the reason.
   - Add `CLAUDE.md` gotchas only for things that cost a slice, keeping the file under 60 lines.
   - Retire this plan with a decision record, deleting the file, as 0042 did.
5. **Run-level done, each with the command and its result:**
   - The ledger is fully ticked.
   - `make check`, `make lint` and `make smoke` are green on the final `main`, and so is CI.
   - `/up` still answers `589e8e4`, with the deploy of the final sha left to the owner.
   - `git diff 589e8e4 -- internal/mcpserver/testdata/tools-baseline` is empty.
   - The review has no open medium or high finding.
   - The QA judge passes part 9.
   - The report has no open finding.

**Owner-pending by design:** deploying the final `main` (`make deploy`, then `curl -s https://app.hewn.me/up`); turning host confirmations on in production (S16); tagging the next version and freezing its contract baseline (`make baseline`); a production QA run with the owner's account.

**Agents:** five phase agents, one after another in this checkout, then a reviewer, a fixer, an agent under test and a judge. Nine in all. Never more: if more work appears, the orchestrator does it.

## 7. Ledger

| Slice | Phase | Done | Note |
|---|---|---|---|
| S01 Harness for chaos | P1 | ✓ | `scripts/chaos-proxy.mjs` and `scripts/load.mjs`; the agent-qa skill documents them; QA part 9 (9.1–9.3, the dropped write); findings 5–8 marked for #3. |
| S02 Import gaps and messages | P1 | ✓ | Gap warnings (weeks from the first present, days from Day 1), the ignored table's reason in the error, the rotation ordinal hint, BOM, `\|` and HTML tags; A59, A60; QA 9.4. |
| S03 Inputs that mean what they say | P1 | ✓ | `update_profile.mode` optional; an explicit 0 that numbers from 1 refused in `inputSchema.check`; zero-default fields say `0 or omitted`; A61, A62; decision 0046; QA 9.5. |
| S04 No control characters | P1 | ✓ | C0 other than tab and newline refused in every string argument by `inputSchema.check`; CR in a profile body; NUL only in a program document; A63. |
| S05 A recap names its program | P2 | ✓ | Optional `program_id` on recaps: `conflict` once another program is active (checked before the session), the workout's own on a correction, none on a one-off; the manual adds the preview's id at commit; A64; decision 0047; QA 9.6. |
| S06 A correction names the version it corrects | P2 | ✓ | `WorkoutOut.updated_at` already existed (0022); optional `expected_updated_at` on `update_workout` and `delete_workout`, `conflict` once the workout changed, compared as an instant; manual's correction rule; A65; decision 0048; QA 9.7. |
| S07 The plausibility checks 0044 left out | P2 | ✓ | Warnings for a load over 3× the movement's heaviest (one indexed query after planning, a correction's own workout left out), a date before the program's import (from the snapshot), and an assisted load on a movement the library says can't be; A66; decision 0049; QA 9.8. |
| S08 Writes and history reads cost what they need | P3 | ✓ | A recap without a session loads no program; the session states join workouts by session and a movement's count starts from its own performances (plans pinned by `TestHotQueriesReadOnlyWhatTheyNeed`, benchmarks on 600 one-offs); no index (none reached 2×); A67. |
| S09 A busy writer says so | P3 | ✓ | `busy` after `Config.WriteWait` (5 s) for the writer, through `sqlite.DB.WriteWithin`; the transaction runs under the request; A68 (the harness holds the writer); decision 0050; QA folded into S10's row. |
| S10 Rate limit and quiet cancellations | P3 | ✓ | A token bucket per subject on `tools/call` (60 at once, 10 a second; `HEWN_RATE_BURST`/`HEWN_RATE_PER_SECOND` for load runs), `rate_limited`; a client's cancellation logged at info, coded `cancelled`; A69, A70; decision 0051; QA 9.9 (covers `busy` too). |
| S11 Lists that fit | P4 | ✓ | `list_movements.limit` (1–100, 50 by default) with `total` of every match; a query with no letters or digits refused by `list_movements` and `search_library` (`training.CheckQuery`); A71, A30 and A62 extended; decision 0052; QA 9.10. |
| S12 The manual on demand | P4 | ✓ | `hewn://manual` (`text/markdown`, an hour's public cache hint); `get_next_session.known_manual_version` empties `manual.text`; `manual.version` is the edition and 8 hex of the text's SHA-256, computed at start; the opening names both places; A72, A53 and A46 extended; decision 0053; QA 9.11. |
| S13 Protocol answers an agent can use | P4 | ✓ | `SetCacheable`: an hour, public, on `tools/list`, `resources/list` and `server/discover`; an unknown tool stays −32602 and names Hewn's tools (`checkArguments`); a body over 2 MB is 413 with a JSON-RPC error body (`limitBody`, inside the bearer check); A73; decision 0054; no QA row (neither can come from a chat). |
| S14 Errors a host can read | P4 | ✓ | `_meta["me.hewn/error"]` `{code, field?, retryable, changed?}` on every `isError` result (`toolError`, and `describeErrors` from `GetError()`); `Code.Retryable`; 36 hintless error sites given a hint, the future date's naming the timezone; `TestEveryErrorSaysWhatWillWork` guards it; A74, A75, A57 extended; decision 0055; QA 9.12. |
| S15 Idempotency keys | P5 | ✓ | Optional `idempotency_key` on every write (added by `addWriteTool`), a fresh `ik_` key with every preview; `keyedWrite` owns the transaction: purge past 7 days, replay the stored result for the same tool and arguments (before the rules, so a stale `expected_updated_at` replays), `conflict` for others; migration `0004` `idempotency_keys`, and `589e8e4` boots on it; A76; decision 0056; QA 9.2 and 9.13. |
| S16 The host can confirm a write | P5 | ✓ | `Config.ConfirmWithHost` (`HEWN_CONFIRM_WITH_HOST=1`, off by default, not in `deploy/hewn.env`): a write from a 2026-07-28 client taking form elicitation is previewed, then answers `input_required` (one form, its effects, `{confirm: boolean}`, a state HMAC-signed over user, tool, arguments hash and 10 minutes); yes commits, no is the new code `declined`, a bad state asks again; in the handler, since the SDK marks `input_required` inside every middleware; A77; decision 0057; no QA row (no harness client answers elicitation). Production is owner-pending. |
| F1 Review fixes: keys and the manual | fixer | ✓ | A key's other arguments say its write landed and how to get its result; with `ConfirmWithHost`, a keyed write replays before the host is asked and a key used for another call is its conflict, unasked; the confirmation's MAC covers the key; the manual's head holds the whole lost-write rule again, and the warm-up, RPE and per-side rules; `preview_write` describes what a commit may add; A53, A76, A77 extended; decision 0058; QA 9.2. |
| F2 Review fixes: smaller | fixer | ✓ | A correction's malformed date says leaving it out keeps the workout's; a name cell loses only known inline tags (`DB Row <bench supported>` keeps its words); a carriage return allowed in every string; `rate_limited` names its burst and rate from `Config`; a key's result recorded as a 7-day copy of user text, which roadmap step 7's export and deletion must cover; A60, A63, A69, A75 extended; decision 0059; QA 9.9. |
| F3 One duplicate warning, however many | orchestrator | ✓ | Found by the re-measure: a preview listed every same-day one-off (about 1,270 warnings on a load-tested account). Now one warning counts them and names the latest; the session duplicate the same. A47 and two unit rows. |
| F4 QA follow-ups | orchestrator | ✓ | From the judge: `list_movements.offset` (A78); a one-off is a duplicate only when it shares a movement (A47); QA 9.4, 9.6, 9.7 and 9.10 Expects; decision 0060. |
| Review, fixes, QA, re-measure | orchestrator | ✓ | Review: 2 medium, 5 low and 3 suggestions, all fixed (F1, F2) and re-tested by the orchestrator. QA part 9: 9 pass, 4 partial, 0 fail, 11/11 writes matched their previews. Re-measure: 408 req/s sustained, `record_workout` max 1.5 s (was 13 s); every original probe answers as fixed. |
| Retire this plan | orchestrator | | |
