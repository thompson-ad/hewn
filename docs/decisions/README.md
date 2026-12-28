# Decision records

One file per decision that shaped the code. Frozen once written: a reversed decision gets a new record that supersedes the old one, never an edit. The *why* is the part that cannot be recovered later, so it is the part that matters most.

Records written during the step-1 build cite `docs/build-plan.md`, `docs/progress.md`, `docs/droplet-inventory.md` and `scripts/wipe-legacy.sh`, which were retired after `v0.1.0`; read them at that tag (`git show v0.1.0:docs/build-plan.md`). Records 0038–0041, written during the step-3 build, cite its own `docs/build-plan.md`, retired after `v0.2.0` (decision 0042); read it at that tag (`git show v0.2.0:docs/build-plan.md`).

Add a record whenever a decision changes a shape: a type, a table, a tool contract, a rule the design was silent on, or a departure from the design because reality disagreed. Report-only decisions (naming, test layout) do not need one.

## Template

```markdown
# NNNN — Title in the imperative or as a fact

- **Status:** accepted | superseded by NNNN
- **Date:** YYYY-MM-DD
- **Context:** the situation and the forces, in two or three sentences.
- **Decision:** what we chose, in one or two sentences.
- **Consequences:** what this makes easy, what it makes hard, what it rules out.
- **Links:** design sections, roadmap steps, brain units.
```

## Index

| # | Decision |
|---|---|
| [0001](0001-go-single-binary-sqlite-on-the-droplet.md) | One Go binary with SQLite on the existing droplet; no containers, no platform |
| [0002](0002-workos-authkit-resource-server.md) | WorkOS AuthKit is the authorization server; Hewn is a resource server with an allowlist |
| [0003](0003-the-agent-is-the-interface.md) | The agent is the interface; MCP tools and the manual are the whole UX |
| [0004](0004-preview-without-a-confirm-token.md) | `preview_write` is read-only and binds nothing; write tools take the same arguments |
| [0005](0005-sessions-keyed-by-ordinal.md) | Sessions are keyed by ordinal; week and day are labels |
| [0006](0006-workout-session-reference-nullable.md) | A workout's session reference is nullable from day one |
| [0007](0007-packages-by-role-features-as-files.md) | Packages are architectural roles; features are files |
| [0008](0008-functional-core-imperative-shell.md) | Pure rules in `training` take `now`; the shell does I/O |
| [0009](0009-tests-use-real-infrastructure.md) | Tests use real SQLite and real JWTs; no mocks; outer loop first |
| [0010](0010-hand-written-sql-additive-migrations.md) | Hand-written SQL, STRICT tables, additive and immutable migrations |
| [0011](0011-litestream-supervises-the-app.md) | Litestream supervises the app in one systemd unit |
| [0012](0012-programs-arrive-as-canonical-markdown.md) | Programs arrive as canonical markdown that the agent produces |
| [0013](0013-build-in-pushed-slices-with-a-ledger.md) | Step 1 is built in hour-sized slices, each a pushed green commit, tracked in a ledger |
| [0014](0014-tools-are-the-only-way-data-changes.md) | The tools are the only way data changes; pages may explain or render |
| [0015](0015-descriptions-describe-the-manual-instructs.md) | Tool descriptions describe; the manual and the skill instruct |
| [0016](0016-where-agent-knowledge-lives.md) | `CLAUDE.md` is an index and rules; procedures are skills; scoped guidance is rules |
| [0017](0017-operator-cli-never-migrates-or-deletes-history.md) | The operator CLI enables and disables accounts; it never migrates or deletes history |
| [0018](0018-the-edge-as-the-pinned-sdk-runs-it.md) | The edge as go-sdk v1.8.0 actually runs it: rebinding guard, protocol, request log, JWKS, test seams |
| [0019](0019-toolchain-go1272-for-standard-library-fixes.md) | Build with toolchain go1.27.2 for standard-library security fixes |
| [0020](0020-ops-as-built-for-the-skeleton.md) | Operations as built for the skeleton: landing template, Litestream asset, shared switch path |
| [0021](0021-programs-as-built.md) | Programs as built: the parser's edges, the import rules the design left open, preview_write's tool list |
| [0022](0022-recaps-as-built.md) | Recaps as built: the normalisation's edges, WorkoutOut's timestamps, the echo read back |
| [0023](0023-corrections-as-built.md) | Corrections as built: an update stays in its workout's program; a delete previews what goes |
| [0024](0024-profile-update-as-built.md) | Profile update as built: replace is exact, append trims, and the body has a ceiling |
| [0025](0025-session-read-as-built.md) | Session read as built: what a status means, what counts as history, and in what order |
| [0026](0026-history-and-movements-as-built.md) | History and movements as built: how names match, what a family is, and what a link adopts |
| [0027](0027-contract-guard-and-sweep-as-built.md) | The contract guard and the sweep as built: what counts as a break, and every tool has a case |
| [0028](0028-reconciled-phase-decisions.md) | Reconciled: phase decisions that changed a rule but had no record |
| [0029](0029-a-correction-keeps-its-date-and-says-what-it-removes.md) | A correction keeps its workout's date and says what it changes; a recap's library name cannot take a used name |
| [0030](0030-confirmation-is-a-yes-to-the-shown-preview.md) | The confirmation is a yes to the preview the user was shown; corrections start from the stored workout |
| [0031](0031-history-says-what-a-swap-replaced-and-why.md) | History says what a swap replaced and why |
| [0032](0032-a-correction-says-what-it-changes.md) | A correction's effects say what it changes, and only that |
| [0033](0033-a-planned-movement-keeps-an-empty-id.md) | A planned movement's id stays an empty string, and an output that was always present stays so |
| [0034](0034-a-skip-names-the-next-session-only-when-it-changes.md) | A skip names the next session only when it changes |
| [0035](0035-step-1-build-scaffolding-retired.md) | The step-1 build scaffolding is retired; the repo describes the product, not how it was built |
| [0036](0036-long-programs-import-in-blocks.md) | A program's size limit is the agent's reply, so Hewn says so up front and in its error |
| [0037](0037-hewn-words-the-schemas-refusals.md) | Hewn checks a call's arguments against the input schema before the SDK, and words the refusal as its own |
| [0038](0038-the-agent-builds-programs-from-the-library.md) | The agent may build a program or a one-off from the library when asked; Hewn never generates one or prescribes a load |
| [0039](0039-one-offs-and-rotations.md) | A one-off workout answers no session; a program without weeks is a rotation counted in passes; a session joins a rotation by re-import |
| [0040](0040-the-manuals-head-stands-alone.md) | The manual's first 2,048 bytes stand alone, and point to the full text |
| [0041](0041-rotations-as-reviewed.md) | Rotations as reviewed: a finishing skip can be undone, a workout reports the pass it lands in, and same-second events go by when they were made |
| [0042](0042-step-3-build-plan-retired.md) | The step-3 build plan is retired at v0.2.0 |
| [0043](0043-the-library-says-when-a-movement-needs-a-bench-or-a-rack.md) | The library says when a movement needs a bench or a rack |
| [0044](0044-recaps-are-bounded-and-warn-on-unlikely-values.md) | Recaps are bounded and warn on unlikely values; added work needs no reason |
| [0045](0045-a-failed-write-says-nothing-changed.md) | A failed write says nothing was changed, and the writes that are safe to repeat say so |
| [0046](0046-inputs-mean-what-they-say.md) | Inputs mean what they say: a mode only with a body, and a 0 that numbers from 1 is not absent |
| [0047](0047-a-recap-names-its-program.md) | A recap may name its program, and is refused once another is active |
| [0048](0048-a-correction-names-the-version-it-corrects.md) | A correction or a delete may name the version it was made from |
| [0049](0049-a-recap-warns-on-what-needs-more-data.md) | A recap also warns on a load far over the movement's heaviest, a date before its program, and an assisted load that can't be |
| [0050](0050-a-busy-writer-says-so.md) | A write that can't have the writer within 5 s is busy |
| [0051](0051-calls-are-rate-limited-and-cancellations-are-quiet.md) | Each account's tool calls are rate-limited, and a client's cancellation is not a server failure |
| [0052](0052-movement-lists-are-capped-and-a-query-needs-a-word.md) | A list of the user's movements is capped, and a query needs a word |
| [0053](0053-the-manual-is-a-resource-and-its-version-follows-its-text.md) | The manual is a resource, and its version follows its text |
| [0054](0054-protocol-answers-say-what-to-do.md) | Protocol answers say what to do: cache hints, unknown tools and oversized bodies |
| [0055](0055-an-errors-meta-says-what-kind-it-is-and-its-hint-what-will-work.md) | An error's `_meta` says what kind it is, and its hint says what will work |
| [0056](0056-a-write-may-carry-an-idempotency-key.md) | A write may carry an idempotency key, and the same key replays its result |
| [0057](0057-a-host-that-can-show-a-form-may-confirm-a-write.md) | A host that can show a form may confirm a write, behind a setting that is off |
| [0058](0058-keys-and-confirmations-as-reviewed.md) | Keys and confirmations as reviewed: a key's other arguments say its write landed, a replay comes before the host, and a confirmation signs its key |
| [0059](0059-smaller-review-fixes.md) | Smaller review fixes: free text may hold a carriage return, an import strips only known tags, and a key's result is a 7-day copy |
| [0060](0060-lists-page-and-a-duplicate-shares-a-movement.md) | The movement list pages with an offset, and a one-off is a duplicate only when it shares a movement |
| [0061](0061-hardening-plan-retired.md) | The hardening plan is retired, its ledger complete |
| [0062](0062-a-load-is-what-the-working-limb-moves.md) | A load is the weight the working limb or limbs move, and a new user is asked the basics first |
| [0063](0063-a-novices-words-find-the-librarys-names.md) | A novice's words find the library's names, a name that matches nothing says what it may mean, and a new movement names its family |
| [0064](0064-an-imports-unmatched-names-carry-their-candidates.md) | An import's unmatched names carry their candidates, with ids |
| [0065](0065-a-first-log-is-a-one-off-and-one-yes-covers-previews-shown-together.md) | A first log with no program is a one-off, one yes covers previews shown together, and smaller novice fixes |
| [0066](0066-the-library-adds-beginner-staples-without-demos.md) | The library adds the beginner staples a commercial gym starts with, without demo videos |
| [0067](0067-a-name-finds-the-movement-the-same-write-creates.md) | A name finds the movement the same write creates, wherever it comes in the write, before the library |
| [0068](0068-the-landing-page-leaves-where-to-click-to-each-host.md) | The landing page says what Hewn needs and leaves where to click to each host's guide |
| [0069](0069-hewn-tracks-cardio-and-carries-mobility-as-text.md) | Hewn tracks cardio as movements and sessions, distance is a result on a set, and mobility is text |
| [0070](0070-a-rotations-skip-is-never-dated-before-its-latest-event.md) | A rotation's skip is dated today, or the date of the rotation's latest event when that is later |
| [0071](0071-the-library-has-cardio-entries-found-by-everyday-words.md) | The library has cardio entries, found by everyday words matched whole |
| [0072](0072-a-day-is-a-sessions-number-not-a-calendar-day.md) | A day is a session's number, not a calendar day, and Hewn knows nothing of rest days |
| [0073](0073-a-deviation-needs-no-reason-and-work-can-be-done-without-its-sets.md) | A deviation needs no reason, and work can be done without its sets |
