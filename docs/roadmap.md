# Hewn — Roadmap

Status: rev 5, 2026-10-23 (step 3 widened with rotations from step 6 and programs the agent builds from the library; decisions 0038, 0039). Companion to `docs/system-design.md`. Step 1 shipped as `v0.1.0` on 2026-10-14, step 3 as `v0.2.0` on 2026-10-24. This document exists so that step 1 can be small without becoming debt: every deferred part of the UX spec and the wider vision is placed in a later step, and each step is checked for being **additive** against what step 1 builds.

## 1. The vision and the first step

**Vision.** An agent-first workout tracker that can track *any* program or workout through the user's own agent. People create a workout on the fly in chat, paste or type a program they already have, or upload a PDF, a folder of markdown, a spreadsheet or a CSV. The app stores; the agent interprets; history lives on the user's movements and survives every program change.

**Step 1 (this build).** One user, one active program at a time, fixed-list strength programs in canonical markdown, two hero operations (the session read and the post-workout recap), corrections, progression history, a profile. Sixteen tools, thirteen tables, one binary, one systemd unit. Design §0.2 maps it to the UX spec line by line.

**Why this is the step.** It is the smallest build that lets the author use Hewn every training day with the 30-week program already in `testdata/`, and it exercises every structural decision that would be expensive to get wrong later: movement identity, session identity, the write protocol's shape, the auth boundary, the storage and deploy model. Everything it leaves out is a feature on top, not a change underneath.

## 2. Steps

Each step lists what the user gets, what changes in the schema and the tool surface, and the additivity check. "Additive" means the three rules in §3 hold. A step may be split or reordered; the checks are what matter.

### Step 2 — Import ergonomics and movement maintenance

*UX refs:* §5.1 step 2 (candidate matches), §5.6 merge / create / add alias / record bodyweight, §7 "Two movements turn out to be the same lift".

- **User gets:** a staged import that proposes ranked matches for unfamiliar names before anything is written; the ability to merge duplicate movements, add aliases, create a movement without importing, record bodyweight on a rest day.
- **Schema:** new table `program_imports` (staged documents with expiry). `movements.merged_into` already exists and is reserved for merge. No column changes.
- **Tools, new:** `stage_program_import`, `create_movement`, `add_alias`, `merge_movements`, `record_bodyweight`. (`get_manual` is no longer needed: the manual is the resource `hewn://manual`, decision 0053.)
- **Tools, changed:** `import_program` gains an optional `import_id` that may be given instead of `markdown`. Candidate ranking (Jaccard over key tokens, as rev 2.1 specified) is a pure function added to `training/names.go`; `import_program`'s `invalid_input` for ambiguous names may list ranked candidates in its message. Unmatched names already carry candidates with ids in the plan (`ImportPlan.candidates`, from `training.Closest`, decision 0064): the new ranking replaces `Closest`'s behind the same shape, and a staged import returns the same plan.
- **Evidence (2026-10-19, decision 0036):** a 30-week program with a demo-link column (about 21,000 tokens of arguments) is more than an agent can write into one tool call; without the links (about 10,000 tokens) it imports. Until staging exists, long programs import a block of weeks at a time with `resume_at`. The owner judges programs this long rare, so staging stays here rather than moving earlier.
- **Check:** one new table; one optional input; new tools only. ✅

### Step 3 — Workouts beyond the program, rotations, and programs from the library

*Vision:* "create a workout on the fly via chat". *Moved ahead of proposals in rev 4 because it is the distribution enabler (§6). Widened in rev 5 (decisions 0038, 0039). Shipped as `v0.2.0` (decisions 0040, 0041).*

- **User gets:**
  - **One-off workouts.** A workout that answers no session: a leg day the agent has just composed in chat, a session at a friend's gym with no plan, a one-off test day. History still lands on movements, so progression and the session read's "last performance" include it. This is what lets the agent say, right after writing a plan, "want me to save this to Hewn so you can log it afterwards and see it next time?" That sentence is the moment a host would recommend Hewn.
  - **Rotations**, moved here from step 6. A program without weeks repeats in passes and never completes. Uploaded "Day A / Day B" programs import as one. A freestyled session the user liked becomes a rotation's session, and a session joins the rotation by re-importing it with the day appended.
  - **Programs and one-offs built from the library.** The agent builds them when asked, under the manual's rules: library names only, strength and hypertrophy, never loads. The server is unchanged.
- **Schema:** `programs.repeats` (a column with a default) and a new table `rotation_skips`. `workouts.program_id` and `workouts.ordinal` were already nullable. A one-off's performances are all status `added` (slot and prescribed are null, as the CHECKs already allow).
- **Tools, changed:** `record_workout` and `update_workout` make `session` optional. `WorkoutOut.session`, `PastPerformance.session` and `list_recent_workouts` rows were already typed `SessionOut | null` and `program_id: ID | null`; step 3 returns null there. `Position` gains `pass`, and `ImportPlan` and `get_program` gain `repeats`. The parser accepts documents without weeks.
- **Not in this step:** an `add_session` tool (re-import is enough until the pass restart bites), attaching a logged one-off to a session, reactivating a replaced program, and the `compose_session` read tool, which would save a one-off plan before the workout so it can be logged against later.
- **Check:** one column with a default and one new table; one required input relaxed to optional; output fields added; the grammar widened, not changed. ✅

### Step 4 — Write hardening

*UX refs:* §2 principle 4, §7 "Accidental double write".

- **User gets:** safe retries. A write that times out can be re-sent without risk of a duplicate.
- **Schema:** new table `confirmations` (or `idempotency_keys`) with a 7-day purge. Optionally `app_secrets` if tokens are signed.
- **Tools, changed:** every write tool gains an **optional** `idempotency_key` (or `confirm_token`); `preview_write` may return one. Replaying a key returns the original result with a warning.
- **Done, the key (hardening run S15, decision 0056):** table `idempotency_keys` (migration `0004`), purged after 7 days as writes happen; every write tool takes an optional `idempotency_key`, `preview_write` returns a fresh one with every preview, and the same key with the same arguments returns the stored result with a warning. No `app_secrets`: nothing is signed.
- **Done, the host's confirmation, behind a setting that is off (hardening run S16, decision 0057):** with `HEWN_CONFIRM_WITH_HOST=1`, a write from a 2026-07-28 client that takes form elicitation answers `input_required` with one form listing its effects, and commits on the user's yes with a state signed by a per-process key (no table, no `app_secrets`); a no is the new code `declined`. Every other client writes as before. Turning it on in production waits for a host the owner uses to support multi-round trips (owner-pending). When hosts support MCP elicitation, a write tool may ask the host to confirm instead of relying on the manual; that is a new code path behind a capability check, not a change to any tool's schema.
- **Check:** new table; optional fields only. ✅ Rev 2.1's token design can be lifted almost verbatim.

### Step 5 — Proposals and equipment awareness

*UX refs:* §5.2 equipment flags and pending proposals, §5.3 triggered proposals, §5.6 promote a swap, §7 "Same swap recurring", "Equipment busy or missing", "Note that sounds durable", §8 proposal rules.

- **User gets:** the app counts recurring swaps and surfaces them; one call promotes a swap into every uncompleted session; the session read flags slots the stated gym can't support and lists same-family alternatives; recurring notes are offered for the profile; declined proposals stay declined.
- **Schema:** new table `proposal_dismissals`.
- **Tools, new:** `promote_swap`, `dismiss_proposal`.
- **Tools, changed:** `get_next_session` gains optional input `gym: {name, equipment?}` and optional outputs `proposals` and per-slot `equipment_check`. `record_workout` and `update_workout` gain optional output `triggered_proposals`. `get_program` session rows may gain `swap_counts`.
- **Check:** one new table; optional fields only; new tools only. ✅ (Promote is the first program *edit*; it changes `slots.movement_id` in uncompleted sessions only, which is a data change, not a schema change.)

### Step 6 — Any program shape

*UX refs:* §1 scope "rule-based or cyclical programs" (out), §10. *Vision:* "track any program".

- **User gets:** programs with prescribed loads or percentages, weekly blocks that repeat, and a place for the agent to keep its reading of rule-based schemes. (Programs without weeks moved to step 3 in rev 5.)
- **Schema:** `slots` gains nullable `prescribed_load`, `prescribed_load_unit`, `prescribed_pct` (and `pct_of`, e.g. a training max stored in the profile or a new `maxes` table). `programs` may gain a nullable `rules` text column where the agent stores its interpretation of "repeat until stall" so it survives context loss. A weekly block that repeats sets step 3's `programs.repeats`.
- **Parser:** the grammar accepts a load column (`Sets × Reps @ Load`).
- **Tools, changed:** `Prescription` gains optional load fields.
- **Check:** nullable columns; optional fields; grammar widened not changed. ✅
- **Concurrent programs** (UX §1 out of scope) would be a later sub-step: replace the `one_active_program` unique index with a `programs.status` column. That is the first change that is **not rollback-safe** for the previous binary (it assumes one active program), so it ships as two deploys: a binary that tolerates both shapes, then the migration. Record that decision when it comes.

### Step 7 — A second user, and the directories

*UX refs:* §1 scope, §9 "a second user is a sign-in problem". *Distribution:* §6.

- **User gets:** a friend signs in through AuthKit and is enabled; later, anyone can. Hewn is listed in the Claude directory and the ChatGPT plugin directory, which is the only way either host can recommend it.
- **Schema:** none. Every table is user-scoped already. The library stays shared and read-only.
- **Enabling:** AuthKit sign-ups opened or invite-only; `hewn user add --from-log` enables the most recent unknown subject, or first sign-in enables automatically behind an invite code.
- **Lazy authentication:** Claude lets a server answer public tool calls before sign-in and raise a `401` only when a protected tool is called, then shows an inline Connect card and retries the call. `search_library` and the manual become public, so a recommended Hewn can show value before asking for an account. This changes the auth gate from "require a token on `/mcp`" to "gate by tool name before the SDK", so the go-sdk's `RequireBearerToken` is replaced by a small gate of our own that reads the JSON-RPC body. ChatGPT's per-tool `securitySchemes` serve the same purpose.
- **Account page (the first HTML beyond the landing page):** sign in through AuthKit, see what Hewn holds about you, export it, delete the account. It exists for trust and obligations once someone other than the owner signs up, not for workouts. It is a thin client of the same read tools plus one `delete_account` tool; it never writes training data (decision 0014). Export and deletion cover `idempotency_keys` too: for 7 days each key's stored result is a copy of what the write returned, user text included, even after the user has changed or deleted it (decision 0059).
- **Listing paperwork, both directories:** a privacy policy that discloses personal health data (workout logs and bodyweight count), terms and support pages served next to the landing page; public docs; a reviewer test account pre-enabled in AuthKit. For Claude: name, a 200-character one-liner, a 2,000-character description, one to five categories, use cases, icon, and for an MCP App three to five carousel screenshots. For ChatGPT: organisation verification in the OpenAI dashboard, the four URLs (website, support, privacy, terms), the domain challenge served by the binary at `/.well-known/openai-apps-challenge`, five positive and three negative test cases, a video walkthrough, release notes. Positioning text per §6.
- **The plugin bundle:** a small public repo (`thompson-ad/hewn-plugin`) holding the manual as `SKILL.md` with the trigger phrases from §6, plus a connector reference to `https://app.hewn.me/mcp`. Submitted to Claude as a plugin bundle paired with the connector listing; the same skill goes in the ChatGPT plugin package. One `SKILL.md`, written once.
- **Check:** no schema change; descriptions may gain "not for" sentences (decision 0015); one new tool; the auth gate changes shape but no contract does. ✅

### Step 8 — Richer inputs and host features

*Vision:* PDF, markdown folders, CSV, spreadsheets. *Distribution:* §6.

- Today the agent converts any format into canonical markdown (design decision 5), which is why no parser work is needed for new formats. This step adds only what hosts make possible: accepting an attachment reference when hosts pass files to tools; exposing the manual and the active program as MCP **resources** (the manual is one since the hardening run, `hewn://manual`, decision 0053; the active program is not yet); **elicitation** for confirms (step 4; built behind a setting that is off, decision 0057); a `program_sources` table if several source files per program are worth keeping separately (additive).
- **Host-rendered UI for the dense views.** Agents render text well and charts badly. Where the session read, a thirty-week progression or a review of a hundred movement links wants a picture or a table, the server returns HTML that the host renders inside the conversation through the MCP Apps extension, which Claude, ChatGPT, Copilot and Cursor support. The agent stays the interface; the data path stays the tools; nothing is built as a separate web app. Legacy Hewn already prototyped this.
- **Skills over MCP.** The server implements `skills/list`, `skills/get` and `resources/read` for the manual skill (the MCP Skills extension, Final since September 2026). ChatGPT imports a static snapshot of up to five skills at submission; Claude reads skills from plugin bundles today and may read them over MCP later. One source, every path.
- **ChatGPT plugin extensions** where they earn their keep: a conversation panel for the session read; `_meta["openai/profile"]: true` on `get_profile` so multi-account users are told apart.
- **Events.** The MCP Triggers and Events working group has no shipped specification. Hewn stays non-proactive (UX §10) until there is one and a reason.
- **Check:** new optional inputs, new resources, one optional table, UI payloads and skill resources on existing tools. ✅

## 3. The three rules

These are what every builder and reviewer checks. They are what keep each step above a feature rather than a rewrite.

1. **Migrations are additive.** New tables, new nullable columns (or columns with a default), new indexes. Never rename, drop or retype a column or table; never tighten a `CHECK`; never add `NOT NULL` to an existing column. The previous binary must boot and run against the new schema. If a step truly needs a breaking change (step 6's concurrent programs), it ships as two deploys with a recorded decision, and the rollback path is written down first.
2. **Tools are never renamed or removed, and their contracts only widen.** Inputs: add optional fields, or relax a required field to optional. Outputs: add fields, or widen a type to nullable where the design already said it may be null. Never remove or retype a field, never make an optional input required. A contract that must change shape gets a new tool name; the old one stays until nothing calls it.
3. **The shared vocabulary (design §7.3) only grows.** `SessionRef`, `SessionOut`, `MovementRef`, `WorkoutIn/Out`, `PastPerformance`, `Position`, `Profile`, `Committed<T>` gain fields; they never lose or rename one. Every output that returns a session returns `SessionOut`, so labels can be absent later without a shape change.

**Enforced by** (design §11.3), so the rules do not depend on anyone remembering them:

| Rule | Guard |
|---|---|
| 1. Migrations additive | `TestMigrationsImmutable`: a committed migration file whose hash changes fails the build; only new files can be added. |
| 2. Tool contracts widen only | `TestToolContractsCompatible`: against the baseline frozen at the last tag, no tool removed, no output field removed or made optional, no input made required, no enum value removed. |
| 3. Vocabulary only grows | The per-tool contract snapshots show every shape change for review; rule 2's guard refuses the breaking ones. |
| Import direction (design §3) | `TestImportBoundaries`: `training` imports only the standard library; the rest of the table in design §3 is the test's table. |

A builder's check before touching a shared type, a table or a tool schema: find it in this document; if the step that touches it says "optional" or "nullable", make it so now; if your change would break a later step, stop and record the question. Record the outcome in `docs/decisions/` if it changed a shape.

## 4. Known simplifications in step 1, and when each is paid

| Simplification | Consequence today | Paid in |
|---|---|---|
| No server-side idempotency on writes | A retried timed-out write can duplicate a workout; the second preview warns; `delete_workout` fixes it | Paid: a write sent with its preview's `idempotency_key` replays instead (decision 0056); one sent without a key still can |
| Unresolved import names default to `bilateral` | An unlinked unilateral movement must be linked (`link_movement` adopts the entry's laterality while it has no history) or resolved at import | Step 2 (ranked candidates make it rarer) |
| Equipment awareness is agent-side | The agent compares profile equipment to slot equipment itself and calls `search_library`; the app flags nothing | Step 5 |
| No program edits | A recurring swap means re-importing with the substitute written in | Step 5 |
| Deploy has no automatic rollback | `make rollback SHA=` is one command; the health check tells you to run it | Only if deploys become frequent |
| Ops config is validated on the host, not in CI | A bad Caddyfile or unit fails at `make provision`, which is run by a person watching | Only if a second server appears |
| `WorkoutOut.session` is typed nullable but never null | Agents see a nullable field that is always set | Step 3 (a one-off's is null) |

## 5. What Hewn will not do

As UX §10: rest timers, notifications or anything proactive, program generation by the app (decision 0038: the agent may build a program from the library when asked; Hewn never generates one or prescribes a load), history import from other apps, measures beyond reps, seconds and distance (decision 0069: Hewn tracks cardio by time, with distance as an optional result on a set; heart rate, calories, pace and machine settings are notes, and step 6's load prescriptions are still reps and seconds *done*), distance or pace as a prescription, tracking mobility (it is text the program carries), hand-editing raw data, any user-facing rendering of training data outside an agent host. The precise form of the last one is decision 0014: **the tools are the only way data changes.** A landing page explains; a host-rendered widget displays tool output; an account page reads and deletes; none of them is a second write path for training data. And the constant across every step: **the app never advises.** It stores facts and returns them; the agent and the user decide.

## 6. Distribution: how hosts recommend Hewn

Researched 2026-10-04 against the primary developer documentation of both platforms and the MCP site. Re-check before step 7; both platforms moved fast in 2026.

**The goal.** Someone asks their agent for a leg day plan. The agent writes one, then offers Hewn: "want me to save this so you can log it afterwards and see it next time?" That offer needs a workout that belongs to no program, which is step 3 and why step 3 comes before proposals.

**Claude.** Only directory connectors are discoverable inside Claude; the open MCP Registry surfaces nothing there. Every directory entry is automatically eligible for *Suggested Connectors*, in-chat recommendations shown when relevant to the user's task, and ranking is usage-based like an app store. Once a plugin is installed, Claude loads its skills when the task matches. The path is: pass review, list both the connector and the plugin bundle, write the listing in the words users type, earn usage.

**ChatGPT.** One plugin directory shared with Codex. Discovery is by name mention, the tools menu, directory search where the name carries most weight, and in-conversation recommendations. Proactive suggestion of a plugin the user has not installed is earned: plugins "that demonstrate strong real-world utility and high user satisfaction may be eligible for enhanced distribution opportunities, such as directory placement or proactive suggestions." The developer's lever is metadata: descriptions that start with "Use this when" and name the cases the tool is not for; truthful annotations; a golden set of direct, indirect and negative prompts run in developer mode, with precision on negatives before recall; weekly review of tool-call analytics for drift.

**What both reward**, and step 1 already does: one server on the product's own domain; read and write tools separated; `title` plus `readOnlyHint` or `destructiveHint` on every tool; narrow, accurate descriptions that describe rather than steer the model (decision 0015); minimal data; no reading of conversation history; actionable errors; OAuth with PKCE, resource indicators, DCR and CIMD.

**Positioning vocabulary** for the listing, the skill's description and the "not for" sentences. For: log a workout · track a program · what did I lift last time · save this plan · keep this session · leg day, push day, a session for today · log a ride, a run or a row · how far did I go last time · a program with lifting and cardio · build me a program from the library · remember my PRs. Not for: choosing loads, paces or distances, coaching advice, nutrition, tracking mobility. (Rev 5 dropped "writing programs", decision 0038; decision 0069 moved cardio from "not for" to "for".) The manual states the philosophy; the listing needs the words.

**Sign in with ChatGPT** is a limited trial for selected commercial partners and, inside a plugin, sits inside the connector's own OAuth rather than replacing it: two transactions, with the plugin still issuing its own tokens. Not a dependency. If it opens up, AuthKit can add it as an upstream identity provider so ChatGPT users skip a second account.

**MCP Apps** is supported by Claude, ChatGPT, Copilot and Cursor and is what both hosts build their rich surfaces on; **Skills over MCP** is Final and partially supported by ChatGPT; **Events** has no shipped spec. Step 8 stands as written.

Sources: [Claude connectors directory](https://claude.com/docs/connectors/directory) · [Directory vs custom connectors](https://claude.com/docs/connectors/building/directory-vs-custom) · [Connector pre-submission checklist](https://claude.com/docs/connectors/building/review-criteria) · [Submit a connector](https://claude.com/docs/connectors/building/submission) · [Publish to the directory](https://claude.com/docs/directory/publish) · [Decide what to include in your plugin](https://claude.com/docs/connectors/building/what-to-build) · [Lazy authentication](https://claude.com/docs/connectors/building/lazy-authentication) · [Authentication for connectors](https://claude.com/docs/connectors/building/authentication) · [ChatGPT plugin architecture](https://developers.openai.com/plugins/concepts/plugins) · [Optimize Metadata](https://developers.openai.com/plugins/guides/optimize-metadata) · [Plugin guidelines](https://developers.openai.com/plugins/plugin-guidelines) · [Upload and submit your plugin](https://developers.openai.com/plugins/deploy/submission) · [Remote MCP server review requirements](https://developers.openai.com/plugins/deploy/app-review) · [Authentication for plugin MCP servers](https://developers.openai.com/plugins/build/auth) · [Plugin extensions](https://developers.openai.com/plugins/build/extensions) · [Importing skills from the MCP server](https://developers.openai.com/plugins/build/mcp-server) · [Sign in with ChatGPT in a plugin](https://developers.openai.com/siwc/chatgpt-plugin) · [MCP Apps overview](https://modelcontextprotocol.io/extensions/apps/overview) · [Skills extension](https://modelcontextprotocol.io/extensions/skills/overview) · [Extension support matrix](https://modelcontextprotocol.io/extensions/client-matrix) · [Triggers and Events working group](https://modelcontextprotocol.io/community/working-groups/triggers-events)
