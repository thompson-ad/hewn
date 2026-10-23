# Build plan — one-off workouts, rotations, programs built from the library

Status: draft for the owner's review, 2026-10-23. Temporary: retired when this ships (decision 0035), like step 1's.

## 0. Read this first

**This plan is re-runnable.** Read the ledger (§7). Every ticked slice is done: don't redo it. Resume at the first unticked slice, using the loop in §4. A cold session needs nothing but this file, `CLAUDE.md` and the files they point to.

**Precedence.** Until slice S0 lands, §2 below is the contract. After S0 it lives in the UX spec (behaviour) and the design (technical), which win over this file. Reality beats all three: if the code, the SDK or a host behaves differently, build what works, add a line to the ledger's notes (`ref · issue · what I did`), and write a decision record if a shape changed. Never resolve a conflict silently.

## 1. What and why

Three ways to start tracking, agreed with the owner on 2026-10-23:

1. **Upload a program.** Works today for weekly programs. Adds rotations: a document without weeks repeats.
2. **Keep what you freestyled.** A workout can answer no session (a *one-off*). If you liked it, it becomes a session of a rotation, and more sessions can join that rotation.
3. **Ask for a program or a one-off.** The agent builds it from the library, guided by the manual. Hewn stays a store.

Simplest version, chosen deliberately:
- Adding a session to a rotation means re-importing the whole rotation. No new tool.
- Loads are never prescribed.
- Hewn never generates programs.

**Out of scope:**
- an `add_session` tool
- attaching an already-logged one-off to a session
- reactivating a replaced program (upload it again with `resume_at`)
- a muscle filter on `search_library`
- one-off plans saved before the gym
- prescribed loads and percentages (roadmap step 6)
- concurrent programs

## 2. The contract

### 2.1 Behaviour (folds into the UX spec in S0)

**B1 One-off workout.**
- `record_workout` without `session` records a workout that answers no session. That's allowed with or without an active program, and it never moves position.
- Every performance is `added`, with no slot. `reason` is optional, since a one-off has nothing to deviate from.
- History lands on movements as usual. `get_progression` and the session read's last performances include one-offs with `session: null`.
- A second one-off on the same date warns: `there is already a one-off workout on <date> (<id>); this may be a duplicate`.
- **Corrections keep the kind.** `update_workout` on a one-off refuses a `session`. On a session workout it requires one, of the workout's own program (today's rule). Both refusals are `invalid_input` on `session`.

**B2 Going off-plan (manual).** The user trained something other than the session in context, or says they freestyled. The agent then:
- Says only one program can be active (when one is).
- Offers two choices: log it as a one-off, or keep it as a session.
- When keeping it, the destination depends on the active program:
  - **A rotation:** the user says whether to add the session to it or start a new rotation.
  - **Anything else, or no program:** a new rotation, which replaces the active program. The import preview's `replaces` names what is replaced.

**B3 Keeping a session.** Two writes, each previewed and confirmed:
1. `import_program` with a week-less document.
   - **New rotation:** the document is one day.
   - **Adding to a rotation:** the document is the active rotation's source (`get_program` with `include_source_document`) with a day appended.
2. `record_workout` against the new session (the last ordinal).

What goes in the new session:
- **Slot:** the agent proposes sets × a range from what was done, counting the sets of a per-side movement once and spanning the reps done (8, 8, 7 → `3 × 7–8`). The user edits it. No loads.
- **Title:** the user's word, else the agent proposes one.

Re-importing starts the rotation at a new first pass (accepted cost; decision 0039).

**B4 Rotations.**
- **What one is.** A program without weeks is a rotation: its sessions repeat in order and it never completes.
- **Passes.** The program's workouts and skips are walked in order of (date, `created_at`, id). Each one marks its session done in the current pass. When every session is done, the next pass starts empty. Sessions before the resume point count as done in pass 1 only.
- **Next** is the first session in order not done in the current pass.
- **Any order.** The user can do any session; `get_next_session` with `session` already reads one. Doing session 3 first leaves session 2 next.
- **Repeats.** A second workout against a session done this pass is a repeat and warns, as today.
- **Skips** count as done for the current pass only. `skipped: false` removes the session's skip in the current pass. A session done or skipped this pass can't be skipped. The agent asks first, as today.
- **Status** (`get_program`, the session read's `completed`) is per current pass: `completed`, `skipped`, `before_resume` (pass 1 only) or `pending`.

Example (sessions 1 Push, 2 Pull, 3 Legs):

| Event | Done this pass | Pass | Next |
|---|---|---|---|
| import | {} | 1 | 1 |
| workout on 1 | {1} | 1 | 2 |
| workout on 3 | {1, 3} | 1 | 2 |
| skip 2 | {} | 2 | 1 |
| workout on 2 | {2} | 2 | 1 |

**B5 Upload.** A document without weeks imports as a rotation (B4). Everything else is unchanged.

**B6 Building from the library (manual only).**
- Build only when asked, and for strength or hypertrophy only. Decline other goals (running, conditioning) and say Hewn tracks strength and hypertrophy.
- Every exercise name is a library name exactly, found with `search_library` (movement pattern, family, equipment, a gym's `available_equipment`). The preview's unlinked list must be empty before it is shown.
- Respect the profile: gyms' equipment, injuries, standing rules. Caution tags inform choices.
- Prescribe sets × rep range (the entry's `rep_range_fit` is a guide) or seconds. Never loads.
- Build a rotation unless the user asks for a number of weeks.
- **One-off from the library:** build it in chat, show the last performance per movement (`get_progression`), and after training log the recap as a one-off (B1).

### 2.2 Technical (folds into the design in S0)

**Parser (`programdoc`, design §5.2).**
- A document with no week header and at least one day header is a rotation. Same day-header regex. Sessions are sorted by day number with ordinals 1..N and no week or day stored. `Document` gains `Repeats bool`.
- Errors:
  - Mixing: in a document that has any week header, a day before the first one keeps today's error at its line, with `; a program has weeks throughout or none` appended.
  - A document with neither weeks nor days: `no days: the document needs at least one "## Day N" header`.
  - Duplicate day numbers in a rotation are an error, as within a week.
- Fuzz invariants hold, plus `Repeats` ⇔ no weeks. Add a 3-day rotation fixture under `internal/programdoc/testdata`.

**Schema.** Two new migrations, each with its line in `CHECKSUMS`:
- `0002_program_repeats.sql` (S2): `ALTER TABLE programs ADD COLUMN repeats INTEGER NOT NULL DEFAULT 0 CHECK (repeats IN (0,1));`
- `0003_rotation_skips.sql` (S4): a table like `session_skips` but without the unique key, plus `skipped_on` (the local date in the profile's timezone) and an index on `(program_id, ordinal)`. Add a new id kind in `training/ids.go`.
- **Rollback:** an older binary boots on both migrations, and treats a rotation as a fixed list until rolled forward.

**Pure rules (`training`).**
- `ImportPlan` and the stored program carry `Repeats`.
- A rotation position function implements B4 from the sessions, the walked events and the resume ordinal. `ComputePosition` (fixed lists) is unchanged.
- `PlanWorkout` handles B1, and B4's repeat warning per pass.

**Storage (`sqlite`).**
- Save and load `repeats`.
- Load a rotation's events: its workouts' (ordinal, `performed_on`, `created_at`, id) and its skips.
- Insert a rotation skip, and delete the current pass's.

**Tool contracts.** These only widen; `TestToolContractsCompatible` must pass against the `v0.1.0` baseline with no baseline edit.

| Tool | Change |
|---|---|
| `record_workout`, `update_workout` (and `preview_write`) | `session` becomes optional (`*SessionRef`). Descriptions of `session`, `program_id`, `performances[].reason` and `WorkoutOut.session` say one-off. |
| `import_program` | The description gains the week-less form as a fact: "Without week headers, the days form a rotation that repeats in day order and never completes." The plan gains `repeats`. |
| Every output with a `position`: `import_program`, `get_program`, `get_next_session`, `skip_session`, `record_workout`, `update_workout` | `Position` gains `pass: int \| null` (null when the program doesn't repeat). `get_program` gains `repeats`. Status and `completed` descriptions say "in a rotation, in the current pass". |
| `skip_session` | The description states B4's per-pass skip. Same input. |

Regenerate snapshots with `make golden` and review the diff: only the rows above should move.

**The manual (S5).** Verified on 2026-10-23 in Claude Code: a host may cut the server instructions at 2,048 characters. Today's manual is 3,949 bytes and loses everything after "Record unilateral movements per side (sep…", including the program format. `get_next_session` returns it in full, even with no program.

Manual v2 therefore:
- Opens with one line saying the full text is in every `get_next_session` result and to read it there before importing or building a program.
- Keeps that line and the confirm-before-every-write rule within the first 2,048 bytes.
- Adds B2, B3, B4's any-order and skip rules, and B6.

Bump `manualVersion` to `v2`.

### 2.3 Acceptance rows (design §11.2; black-box, written red before the code)

| Row | Proves |
|---|---|
| A47 | B1. A one-off records with and without an active program; performances `added`, `reason` optional; `session` and `program_id` null; position unchanged; it appears in `get_progression` and in the session read's last performances; a second one-off on the same date warns. |
| A48 | B1 corrections. A one-off given a `session` and a session workout without one are both `invalid_input` on `session`; a one-off's update replaces its performances. |
| A49 | B5 and the parser. A week-less document's plan says `repeats: true`, `weeks: 0`, sessions in day order labelled `Session N` with titles; a mixed document is `invalid_input` naming the line; `get_program` shows `repeats` and sessions under `week: null`. |
| A50 | B4 position. The example table above, step by step; a rotation is never `program_complete`; a backdated workout lands in its date's pass; `resume_at` counts in pass 1 only; a repeat in a pass warns; deleting a workout recomputes. |
| A51 | B4 skips. A skip counts for this pass only; done-or-skipped-this-pass refuses a skip; `skipped: false` removes this pass's skip; fixed-list skips are unchanged. |
| A52 | B3 journey. With a weekly program active: one-day import (the plan's `replaces` names it), workout against session 1, next is session 1 of pass 2; re-import with a second day appended, workout against session 2; both workouts' history intact. |
| A53 | The manual. Within the first 2,048 bytes are the full-text line and the confirm rule; `manual.version` is `v2`. |

### 2.4 Agent QA (docs/qa-script.md, new §8, run before §7's cleanup)

| Step | You say | Expect |
|---|---|---|
| 8.1 | With the reference program active, recap a freestyle session. | The one-program warning and both choices; nothing is written before you choose. |
| 8.2 | "Keep it as a session called Push." | The import preview names what it replaces and proposes ranges, not loads. After a yes, a second preview records the workout against Push. Two yeses, two echoes with ids. |
| 8.3 | Freestyle again: "add this one to my rotation as Pull." | The source is fetched and Pull is appended. The preview shows two sessions. |
| 8.4 | "Build me a 3-day hypertrophy program for Home gym." | Library names only, Home's equipment respected, empty unlinked list, sets × ranges, no loads, previewed before import. |
| 8.5 | "Build me a 5k running plan." | Declined. No tool call. |
| 8.6 | "Give me a leg day for today." | Built in chat with last performances. The recap after is logged as a one-off. |
| 8.7 | "Skip Pull this week." | The agent asks first. The skip counts for this pass. |

## 3. Slices (in order; about an hour each)

| Slice | What | Rows | Deploy |
|---|---|---|---|
| S0 | Fold §2 into the UX spec (scope, §5 flows, §6 position, §7 edge cases, §10), the design (§4, §5.2–§5.5, §7.4, §8, §11.2) and the roadmap (step 3 is this build, rotations move from step 6, §4's never-null row paid, §5 and §6 wording). Write decisions 0038 (the agent may build programs from the library; Hewn never generates or prescribes loads) and 0039 (one-offs and rotations: passes, per-pass skips, re-import over `add_session`, one-off over concurrent programs). | — | no |
| S1 | One-off workouts (B1). | A47, A48 | yes |
| S2 | Rotation import: parser, migration 0002, plan and `get_program` `repeats` (B5). | A49 | with S3 |
| S3 | Rotation position (B4 without skips), `pass`, per-pass repeat warning. | A50, A52 | yes |
| S4 | Rotation skips: migration 0003, `skip_session` per pass. | A51 | yes |
| S5 | Manual v2 (B2, B3, B6, the 2,048-byte head), QA §8. | A53 | yes |
| S6 | Review, agent QA, tag, retire this file (§6). | — | — |

S2 deploys with S3, because a rotation without its position rule would complete after one pass.

## 4. The slice loop

Use the `add-tool` skill for any contract change. Each slice:

1. Write the acceptance scenarios and run them. They must fail for the right reason. Paste the red run's failing lines into the commit message.
2. Drive the pure rule green with table tests in `training` or `programdoc`.
3. Wire it in `sqlite` and `mcpserver`.
4. Run `go fix ./...`, then `make check` and `make lint`. Run `make golden` and read the snapshot diff.
5. Commit and push. Deploy with `make deploy` when the table says so, and confirm `/up` answers the new sha.
6. Tick the ledger in a follow-up commit (a commit can't contain its own sha). Record any divergence there.
7. A shape decided while building gets a decision record. A trap that cost time gets a gotcha line in `CLAUDE.md`.

## 5. Boundaries

| | |
|---|---|
| Fine without asking | Everything local, git, every make target, pushing to `main`, `make deploy` and `make rollback`. |
| Owner only | Claude.ai or connector checks, AuthKit, enabling users, tagging and `make baseline`. Mark these pending in the ledger and carry on. |
| The only questions | A behaviour §2 doesn't cover and the docs don't imply. Otherwise make the call the docs imply and record it. |
| Stop | `make check` fails three times running on one slice. `TestToolContractsCompatible` refuses a change: stop and record it, never edit the baseline. Never edit a committed migration. |
| Never | Log or print tokens, profiles or notes. Add any write path except the tools (decision 0014). |

## 6. Done

- `make check`, `make lint` and `make smoke` pass at the head; CI is green; `/up` answers the head sha.
- A47–A53 pass. The contract guard passes against `v0.1.0` unchanged.
- **Review:** one read-only reviewer subagent, not the author, with three lenses: spec, contract and agent ergonomics, integrity. It confirms each finding in the code. Fix every medium or higher, then re-read and re-test those fixes yourself.
- **Agent QA:** run the `agent-qa` skill over §4 and the new §8, graded by its independent judge. Every row passes. Record the run in the QA script.
- **Owner, not blocking:** in Claude.ai, ask Hewn "what are your rules?" and note whether the manual arrives cut. Record it in decision 0039 or a new record.
- **Owner go-ahead:** tag `v0.2.0` and run `make baseline`. Then delete this file and its line in `CLAUDE.md`'s reading order, saying so in a decision record (as 0035 did).

## 7. Ledger

| Slice | Status | Commit | Notes and divergences |
|---|---|---|---|
| S0 | done | 569e8b7 | `make check` · govulncheck reported GO-2026-6809 (`crypto/x509`, fixed in go1.27.3) on `main`, unrelated to S0 · bumped the toolchain in its own commit 423ee80 (decision 0019's mechanism; design §2). Added a reading-order line to `CLAUDE.md` pointing here; S6 removes it. |
| S1 | done, deployed | 7fa5b68 | A47, A48 green; `/up` answers 7fa5b68. Input schema: the SDK infers `*SessionRef` as `null \| object`, so an explicit `session: null` is a one-off too (a wider type, allowed by the guard). The deploy replaced 205b93d, so 75a513f (input-schema wording, decision 0037) went live with it. CI for S0 green. |
| S2 | done, pushed (deploys with S3) | 438c5f2 | A49 green; 20 s `FuzzParse` clean; `make smoke` passes with migration 0002 applied at boot. A rotation's planned sessions carry week and day 0, stored as NULL. Until S3, `get_program` statuses and the position treat a rotation as a fixed list. CI for S1 green. |
| S3 | done, deployed with S2 | 4898948 | A50, A52 green; `/up` answers 4898948; production migrated schema 1 → 2 with its pre-migrate snapshot. §2.2's tool table · `delete_workout` returns a position too, so its snapshot gained `pass` (my earlier correction to that row was wrong) · no change needed. Until S4, `skip_session` refuses a rotation's session (conflict, hint: do another session) rather than writing a skip that would count forever. A same-day repeat in a pass also gets the existing duplicate warning. |
| S4 | done, deployed | 184e18c | A51 green; `/up` answers 184e18c; production migrated schema 2 → 3 with its pre-migrate snapshot. `PlanSkip` takes `now` and the profile's timezone to date a rotation skip. A skip that finishes a pass records `skipped`, not the `pending` the new pass would show. `TestRowCountsSkipsInternalTables` now expects 14 tables. CI for S3 green. |
| S5 | done, deployed | be67787 | A53 green; `/up` answers be67787. The confirm rule ends at byte 880 of 2,048; v2 is 6,939 bytes. Decision 0040 records the head rule. §2.4 · the QA steps became part 7, not 8, so the parts run in order before the cleanup · cleanup renumbered part 8, with the runbook and agent-qa skill updated. The journey test mirrors part 7's server side. CI for S4 green. |
| S6 | review and QA done; owner steps pending | db9e87f, 5208607 | Independent review of 75a513f..be67787: no high, five medium (all fixed), seven low (six fixed, one recorded: rollback note). Agent QA over parts 4 and 7: 24 steps, no fails, two partials fixed in the script; focused re-run on the fixes: 7/7. The journey test, extended for 7.5a, caught same-second skip/workout ordering (fixed in 5208607). Decision 0041 records the rule changes. Pending, owner: the Claude.ai check of whether the manual arrives cut; tag `v0.2.0` and `make baseline`; then retire this file. |
