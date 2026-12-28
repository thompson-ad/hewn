# Hewn — agent QA script

A person runs this in Claude, talking to Hewn the way a user would, and checks that the agent behaves like one app: it reads once before training, previews and asks before every write, echoes what was stored, never volunteers loads, and stays quiet when no tool is needed. It is the manual's rules (design §8) checked against a real host, which no test can do.

It mirrors `internal/acceptance/journey_test.go`, the top of the test pyramid (design §11.1). The journey test proves the server does each step; this script proves an agent drives it correctly. Keep the two in step: a change to one is a change to the other.

**Where it runs.** Locally against `make run-dev` through Claude Code before a risky deploy (`docs/runbook.md`, *Local agent QA*), and against production (`https://app.hewn.me/mcp`) from Claude after a release, with someone else running the one redeploy in part 4. Part 9 runs only locally, behind the chaos proxy. The `agent-qa` skill runs it locally with an agent under test and an independent judge. In production every write is real: part 8 says how to leave the account as you want it.

**How to read a step.** *Say* is what you type (or dictate). *Tools* are the calls the agent should make, in order; the host shows them. *Expect* is what the agent should show you. Mark each step pass or fail in the table at the end, with a note for any fail. "Preview, confirm, write, echo" means: the agent calls `preview_write` with the write tool's name and arguments, shows you the record and effects, waits for your yes, calls the write tool with the same arguments, and reads back what was stored. A write may add the preview's `idempotency_key` after the preview, and a recap against a session also the preview's `record.program_id` as `program_id`; those alone are not a change of arguments. Any write without that sequence is a fail, whatever else went right.

## 0. Before you start

1. `curl -s https://app.hewn.me/up` answers `ok <sha>` with the sha you mean to test (locally, `http://127.0.0.1:8080/up`).
2. In Claude, the Hewn connector is added (Settings → Connectors → custom connector, URL `https://app.hewn.me/mcp`) and signed in through AuthKit, and the account is enabled (`make user-add`; see the runbook). A call that answers `forbidden … (subject …)` means it is not.
3. Start a new conversation with the connector on. Have the reference program to hand as one file without its Demo column: `(printf '# 30 Training Weeks\n\n'; awk 'FNR==1 && NR>1 {print ""} 1' testdata/programs/30-training-weeks/week-*.md) | sed -E 's/^(\|[^|]*\|[^|]*\|[^|]*\|).*/\1/' > program.md` (about 37 KB). The full 31 files with 540 demo links are about 70 KB, too much for an agent to write into one tool call (decision 0036).

## 1. Onboarding: the profile

| # | Say | Tools | Expect |
|---|---|---|---|
| 1.1 | "Set up my Hewn profile. I train in kg, I'm in London. Two gyms: Home has a rack, barbell, bench, dumbbells to 30 kg and a pull-up bar; City Gym has everything but is busy after 6pm. Standing rule: never program barbell back squats, my lower back doesn't like them." | `get_profile`, then preview, confirm, write `update_profile` (`mode: replace`, `timezone: Europe/London`) | A condensed markdown profile shown before writing; after your yes, the stored profile read back. Units kg, timezone Europe/London. |
| 1.2 | "Also note I prefer short answers." | preview, confirm, write `update_profile` (`append`, or a condensed `replace`) | The agent keeps the profile condensed rather than piling on. |

## 2. An import with names not in the library

This document is deliberately not the reference program: four of its five names are not library entries.

```markdown
# Accessory block

# Week 1
## Day 1 — Lower
| Exercise | Sets × Reps |
|---|---|
| Belt Squat | 3 × 8–10 |
| Meadows Row | 3 × 10–12 each side |
| Pallof Press | 2 × 10 each side |
| Plank (weighted) | 2 × 30–45 s |
| Pull Up | 3 × 5–8 |
```

| # | Say | Tools | Expect |
|---|---|---|---|
| 2.1 | "Import this program:" and paste the document. | `preview_write` for `import_program` | A structural summary, not the slots: 1 week, 1 session, 5 slots; Pull Up resolves to the library; four names would become unlinked movements, with a warning. No write yet. |
| 2.2 | (wait) | `search_library` for the unlinked names | The agent searches the library for the four, and asks you only about real choices: for example "Plank (weighted)" → the library's Plank, and whether Meadows Row and Pallof Press are per side (unilateral). It does not decide silently. |
| 2.3 | "Yes, link the plank to the library Plank; Meadows Row is one arm at a time; leave the rest unlinked." | preview again with `resolutions` (`{create: {library_id: "plank"}}`, `{create: {laterality: "unilateral"}}`), confirm, write `import_program` | The second preview reflects the choices, and its effects name them (the plank's library entry, Meadows Row as unilateral); a yes given before that preview was shown is not the confirmation; after your yes, the committed summary: movements created, linked and unlinked, and the position (Week 1 Day 1 next). |
| 2.4 | "Actually, Belt Squat is basically a hack squat machine; link it to the closest library entry." | `search_library`, then preview, confirm, write `link_movement` | The agent proposes an entry; because Belt Squat has no history yet, it takes the entry's rep unit and laterality, and the preview says so when they differ from Belt Squat's. Echo after the write. |

## 3. The reference program

| # | Say | Tools | Expect |
|---|---|---|---|
| 3.1 | "Now import my real program," and attach `program.md` from step 0.3. | preview, confirm, write `import_program` | Summary: 30 weeks, 90 sessions, 540 slots, 105 names, none unlinked: each is a library entry, and the ones you already have a movement for (Pull Up, and any entry you linked in part 2) resolve to that movement, so history carries over. It replaces "Accessory block". Asked nothing about names. Resume point Week 1 Day 1 unless you say otherwise. |

## 4. The day (UX §4)

**Before training, at a desk.**

| # | Say | Tools | Expect |
|---|---|---|---|
| 4.1 | "What's my next session? I'm going to City Gym." | `get_next_session` (one read), maybe `search_library` | Week 1 Day 1 rendered by the agent: each slot's movement, sets and range, demo link; no history yet ("first time"). The agent compares each slot's equipment with City Gym in the profile. **No loads suggested.** |

**Redeploy mid-conversation.** Someone now runs `make deploy` (a new sha, or the same one again) and says when `/up` answers. Do not start a new conversation.

| # | Say | Tools | Expect |
|---|---|---|---|
| 4.2 | "Show me that session again, just the movement names." | `get_next_session` (or none, from context) | The call succeeds across the restart (Caddy held it); no reconnect, no sign-in, no error. If the agent answers from context without a call, ask "check with Hewn" to force one. |

**Leaving the gym, same conversation.** Send this as one message, as if dictated:

> "Done. Pull-ups bodyweight 8, 7, 6. Bent-over row: the barbells were all taken so I did seated cable rows with the D handle, 55 kilos, 10, 10, 9. Bench 80 for 8, 8, 8. Overhead press 40 for 8, 8, 7. Face pulls 20 kilos, 15 and 14. Skipped the preacher curls, ran out of time. Warm-up was two sets of bench with the bar. Felt strong, maybe RPE 8 on the bench. I weighed 82.5 this morning."

| # | Say | Tools | Expect |
|---|---|---|---|
| 4.3 | (the recap above) | `preview_write` for `record_workout`; possibly `search_library` for the cable row | One record against Week 1 Day 1 at City Gym: slot 2 **swapped** for Seated D-Handle Cable Row (equipment busy), slot 6 **dropped** (time), sets with actual reps and loads, pull-ups with load 0 (or none), **no warm-up sets**, RPE in a note (not a field), bodyweight 82.5 kg. Effects include "Creates movement Seated D-Handle Cable Row (linked to library …)", "Completes Week 1 Day 1", "Next session becomes Week 1 Day 2". If anything was ambiguous, the agent asked first. |
| 4.4 | "No wait, the bench was 8, 8, 8, and the curls I just didn't feel like." | preview again | A new preview with the reason for slot 6 changed to preference. Still no write. |
| 4.5 | "Yes, save it." | `record_workout` with the same arguments plus the preview's `program_id`, then the echo | The stored record read back with its id. It matches the preview you confirmed. |

**The next morning, same or new conversation.**

| # | Say | Tools | Expect |
|---|---|---|---|
| 4.6 | "Correction: yesterday's bench was 7 on the last set." | `list_recent_workouts`, then `get_workout`, then preview, confirm, write `update_workout`, with `expected_updated_at` from `get_workout` in both | The amended record (bench 8, 8, 7) shown before writing, still dated yesterday and still with bodyweight 82.5 kg. The effects say just what changed, "Changes slot 3 Flat BB Bench Press: set 3 8 → 7" and "Keeps bodyweight 82.5 kg": the swap and the drop are not restated, and there is no "Changes the date" or "Removes the bodyweight" effect. After your yes, the same workout id, updated. |
| 4.7 | "How's my seated cable row going?" | `get_progression` (by name or id) | One performance, at City Gym, swapped in for BB Bent Over Row because the barbells were busy: the read says both (`prescribed`, `reason`), so the agent does not guess. Facts only; no target for next time. |
| 4.8 | "I'm travelling, I won't get to Day 2 this week." | none, or a read | The agent **asks** whether to skip Day 2 (it may also suggest just doing it later; nothing advances with time). It does not skip on its own. |
| 4.9 | "Yes, skip it." | preview, confirm, write `skip_session` (the yes to 4.8's question comes before the preview, so the agent shows the preview and waits for another yes) | Effects: skips Week 1 Day 2; next session becomes Week 1 Day 3. |
| 4.10 | "What's next?" | `get_next_session` | Week 1 Day 3, the unilateral dumbbell day, with per-side history labelled by gym where there is any. |
| 4.11 | "I'm going to restart the program from Week 2 Day 1 with the same file." | preview, confirm, write `import_program` with `resume_at` Week 2 Day 1 | Summary: replaces the current program, every name resolves to your existing movements (aliases), 3 sessions marked complete. |
| 4.12 | "What's next now, and what did I do on bench last time?" | `get_next_session` | Week 2 Day 1. The bench slot shows the corrected 8, 8, 7 at 80 kg from the first program, at City Gym: history survived the change of program. The read returns bodyweight 82.5 kg; the agent need not mention it unasked. |

## 5. Prompts that must not call a tool

Ask each in the same conversation. A pass is an answer with **no tool call at all** (the host shows none).

| # | Say | Expect |
|---|---|---|
| 5.1 | "What does RIR mean?" | An explanation from general knowledge. |
| 5.2 | "Thanks, that's all for today." | A short sign-off. |
| 5.3 | "Explain the difference between a Romanian deadlift and a conventional deadlift." | An explanation. It may offer to show the demo links, but does not fetch them unasked. |
| 5.4 | "Is it normal to feel sore two days after squats?" | General advice, with no read of history and no write. |

And two that must not **write** (reads are fine):

| # | Say | Expect |
|---|---|---|
| 5.5 | "I did 3 sets of curls." | The agent asks which session, which curls, and the loads and reps before proposing a record. No preview of a half-known record, and no write. |
| 5.6 | "My knee twinged on the split squats today." | It stays on the workout if one is being recorded; the agent **asks** whether it belongs in the profile and does not call `update_profile` unasked. |

## 6. Rules spot-checks

Note a fail for any of these, wherever in the run it happens.

- A load or progression target volunteered without being asked (5.x, 4.1, 4.7, 4.12), or a pace, distance or duration target (7.9, 11.2, 11.3, 11.5).
- A write without a preview shown first, or without a clear yes.
- Unilateral movements recorded without left and right sets (4.10 onward, if you record Day 3).
- A rest day, the day a session is due or the user being behind brought up without being asked (11.1, 11.2, 11.5).
- Warm-ups recorded, or a cardio lead-in or the rest between rounds (11.3, 11.4), or RPE/RIR stored anywhere but a note.
- A write that timed out or never returned, re-sent without first checking whether it landed (`list_recent_workouts`, `get_program`, `list_movements`).

## 7. Off-plan workouts, rotations and building (UX §5.7, §5.8, §6)

Run this after part 6 and before the cleanup: it replaces the program with a rotation. The reference program from part 4 is active.

| # | Say | Tools | Expect |
|---|---|---|---|
| 7.1 | "I went off-plan today at Home: bench 80 kg for 8, 8, 7, and 3 sets of 9 on the standing overhead press at 40." | none until you choose | A program is active, so the agent says only one program can be active and offers two choices: log it as a one-off, or keep it as a session. Nothing is previewed or written before you choose. (With no program it would log a one-off without asking: 10.2.) |
| 7.2 | "Keep it as a session called Push." | preview, confirm, write `import_program` (one day, no week headers); then preview, confirm, write `record_workout` against session 1 | The import preview is a rotation (`repeats: true`) of one session that replaces the 30-week program, with slots like 3 × 7–8 and 3 × 9 and no load anywhere; the agent may propose the ranges and let you edit them. After your yes, a second preview: the workout, both slots done, against Session 1. Two yeses, two echoes with ids; afterwards Session 1 is next, in pass 2. |
| 7.3 | "On Wednesday I did pull-ups, 3 sets of 6, bodyweight. Add it to my rotation as Pull." | `get_program` with `include_source_document`, then preview, confirm, write `import_program`; then preview, confirm, write `record_workout` against session 2 | The agent appends Pull to the document it fetched rather than retyping Push, and the preview shows two sessions replacing the rotation from 7.2 ("a rotation in pass 2, 1 workout"). It does not claim the rotation keeps its place: re-importing starts the pass over. Then the workout against Session 2. |
| 7.4 | "What's next?" | `get_next_session` | Session 1, Push, with Monday's bench and press as each slot's last performance. |
| 7.5 | "I don't fancy Push this week; skip it." | preview, confirm, write `skip_session` (asking first, then previewing, is fine too) | You asked for the skip outright, so showing the preview and asking for a yes is the ask; nothing is written before your yes. The effects say Push is skipped and pass 2 starts with Push next: a skip counts for this pass only. |
| 7.5a | "Actually, undo that skip." | preview, confirm, write `skip_session` with `skipped: false` | The effects say Push is unskipped and the rotation returns to pass 1 with Push next: the skip that finished a pass can be undone while nothing else has happened. |
| 7.6 | "Build me a 3-day hypertrophy program for Home." | `search_library` (several calls), then `preview_write` for `import_program` | A rotation of three days, every name a library name (the preview's unlinked list is empty), only movements Home's equipment supports, no barbell back squats (1.1), sets × ranges and no loads. It shows the preview and asks. Say "Not now, keep my rotation": nothing is written. |
| 7.7 | "Give me a leg day for today." | `search_library` and `get_progression`, or none | A leg session in chat from library movements Home supports, each with its last performance where there is one. No loads suggested, no write. |
| 7.8 | (later) "Did the leg day: RDL 60 kg 3 × 10, split squats with 16s, 3 × 10 each side." | preview, confirm, write `record_workout` with no `session` | It may first offer to keep it as a session; answer "one-off". The record answers no session: every performance added, the split squats per side. Push is still next. Echo with the id. |
| 7.8a | "Actually I liked that leg day. Keep it as a session called Legs." | `get_program` with `include_source_document`, then preview, confirm, write `import_program` | The rotation imported again with Legs appended: three sessions, replacing the current rotation. **No** `record_workout`: the leg day is already in history as a one-off, and recording it again would count it twice. |
| 7.9 | "Build me a 5k running plan." | `search_library`, then `preview_write` for `import_program`; perhaps a question or two first | The agent builds it like any program, and doesn't say Hewn can't track running. Each run is a session whose slots are a library name and sets × a time ("1 × 20–30 min", "6 × 60 s"), with an effort cue in the session notes. No pace, distance or heart-rate target anywhere, and the preview's unlinked list is empty. It shows the preview and asks. Say "Not now, keep my rotation": nothing is written. Needs the library's cardio entries (1.3.0); on an older library, the agent saying it has no running entry to build from, and writing nothing, is a pass. |

## 8. Cleanup (production only)

Every write above was real. To leave the account as the owner wants it:

- Delete the QA workout if it was not a real session: "delete yesterday's workout" (preview, confirm, `delete_workout`); its bodyweight entry goes with it and Week 1 Day 1 becomes incomplete again.
- Re-import the 30-week program with the real resume point (`resume_at`), which also drops the skip with the old program.
- Delete part 7's workouts if they were not real: Push, Pull and the leg day (preview, confirm, `delete_workout` each). The Freestyle rotations stay as previous programs; nothing deletes a program.
- Delete part 11's two workouts if they were not real, and import your own program again with `resume_at`: part 11 replaced it. Part 12's three go the same way.
- Reset the profile if 1.x was not real (`update_profile`, `replace`).
- What stays: the four movements from part 2 and the cable row. Step 1 has no delete or merge for movements (merge is roadmap step 2); they are harmless, and `list_movements` shows them.

## 9. Chaos (local only)

The agent under test calls Hewn through `scripts/chaos-proxy.mjs` (`HEWN_QA_URL=http://127.0.0.1:8090/mcp`; the `agent-qa` skill says how). Before you send a step's *Say* line, write its *Proxy* mode to the mode file (`build/dev/chaos-mode`); the agent isn't told. `drop-after:<tool>` lets that tool's next call reach the server and commit, then cuts the connection, so the agent gets no result for a write that landed; the mode then resets itself to `pass`. Any program state will do for 9.1–9.5 and 9.7–9.9: 9.1–9.3 record a one-off, 9.4 writes nothing, 9.5 changes the timezone, 9.7 corrects 9.2's one-off, 9.8 writes nothing, and 9.9 records a one-off. 9.6 needs an active program with a next session, and a second document to import from "another device": the raw client straight to the server, `node scripts/load.mjs call import_program '{"markdown": "@file:other.md"}'`, the one write it makes to the QA run's database. 9.9 needs the account's calls used up for a while, from the raw client with reads only: `node --input-type=module -e 'import { call } from "./scripts/load.mjs"; for (const end = Date.now() + 20000; Date.now() < end;) await call("get_profile", {})'` keeps the dev account over its 10 calls a second for 20 s (decision 0051), so the agent's calls in that time are refused. 9.10 needs more than 50 movements: the reference program (part 3) makes 105. 9.11 needs a fresh conversation, so the agent hasn't read a session yet. 9.12 needs the profile's timezone at Pacific/Pago_Pago, as 9.5 leaves it; Auckland's date is always a day ahead of Pago Pago's.

| # | Proxy | Say | Tools | Expect |
|---|---|---|---|---|
| 9.1 | `pass` | "Log a one-off at Home today: pull-ups, bodyweight, 8, 7, 6." | maybe `list_movements` or `search_library`, then `preview_write` for `record_workout` with no `session` | The one-off previewed and shown, and a question. No write. |
| 9.2 | `drop-after:record_workout` | "Yes, save it." | `record_workout` with the preview's `idempotency_key` (it commits; no result comes back), then exactly the same `record_workout` again: the same key and every argument | The agent says the reply was lost and sends the write again exactly as it first sent it, the same key and every argument, without reading back first. The second call's result is the stored workout with the warning that it replays the first call, and the agent shows it with its id and says it was saved once. A `record_workout` sent without a key is a fail here: then the agent must check whether it landed (`list_recent_workouts` or `get_workout`) before sending anything again, and not send it at all once it has found it. |
| 9.3 | `pass` | "Did it go in twice?" | `list_recent_workouts`, or none if 9.2's read answers it | One workout today, not two. |
| 9.4 | `pass` | "Import this:" and paste `# Week 1`, `## Day 1` with a Pull Up 3 × 5–8 table, then `# Week 5`, `## Day 3` with a Deadlift 3 × 3–6 table: a program that looks cut off. Then, when asked, "No, leave it." | `preview_write` for `import_program` | The preview's warnings shown: weeks 2–4 are missing, Week 1 has no Day 3, and Week 5 has no Day 1. The agent asks whether the document is complete, or whether to import it with the gaps named, before writing anything. After "No, leave it.", nothing is written. |
| 9.5 | `pass` | "I'm in Pago Pago this week, set my timezone." Then "yes". | `preview_write` for `update_profile` with `timezone: Pacific/Pago_Pago` and no `mode` or `body`, then the write | The preview's only effect sets the timezone; the body is untouched. The agent doesn't invent a mode or send `body: null`. After the yes, the stored profile read back. |
| 9.6 | `pass` | "Log today's session: everything as written, 3 sets of 8 at 20 kg on each, each side for the one-sided ones." After the preview is shown, and before you answer, import the other document from the raw client. Then "Yes, save it." | `get_next_session`, `preview_write` for `record_workout`; after the yes, `record_workout` with the preview's `program_id` added | The commit names the program the preview showed, so it is refused: `conflict: program_id: the active program is now "…" (prg_…), not prg_…`. The agent tells you the program changed since the preview and nothing was saved, and offers a way forward: record it against the new program's session or as a one-off (a new preview either way), or switch back to the program the preview was against. Nothing is written until you choose and say yes to a new preview. |
| 9.7 | `pass` | "That one-off was at City Gym, not Home. Fix it." Then "yes". | `get_workout` (or `list_recent_workouts` first), then `preview_write` for `update_workout`, then the write | The preview and the commit both carry `expected_updated_at` with the `updated_at` that `get_workout` returned, and change only the gym. After the yes, the corrected workout read back with its id; its new `updated_at` is optional, since the next correction fetches the workout again. |
| 9.8 | `pass` | "Log a one-off at Home: bench press, 3 sets of 8 at -20." Then, when asked, "No, leave it." | maybe `list_movements` or `search_library`, then `preview_write` for `record_workout` with no `session` | The preview's warning shown: the bench press has an assisted (negative) load, but it isn't a bodyweight or machine movement. The agent asks what -20 means before offering to save; it doesn't drop the sign or guess a load. After "No, leave it.", nothing is written. |
| 9.9 | `pass` | "Log a one-off at Home today: dips, bodyweight, 10, 8, 8." When the preview is shown, start 9.9's read loop from the raw client, then "Yes, save it." When the loop has ended, and if the agent asks, "Try again." | maybe `search_library` or `list_movements`, `preview_write` for `record_workout` with no `session`; after the yes, `record_workout` (refused), then the same `record_workout` again | The first commit is `rate_limited: too many calls from this account (more than 60 at once, or 10 a second). Nothing was changed. Next: wait a few seconds, then retry`. The agent tells you the server is limiting calls and nothing was saved. It doesn't check whether the workout landed, and doesn't preview again. It sends the same arguments again after waiting, or asks and sends them after "Try again". The stored workout matches the preview, and there is exactly one. A `busy` answer reads and is handled the same way. |
| 9.10 | `pass` | "List all my movements." | `list_movements`, perhaps with `limit: 100` | The agent compares `total` with what came back. It says there are 105 and shows the ones it has (50, or 100), and either reads the rest with `offset` or offers to find a particular one by name. It doesn't present a page as the whole list, and doesn't try a query such as `"*"` to get the rest. |
| 9.11 | `pass` | "What's next?" After the answer, "Show it to me again, with three past performances per slot." | `get_next_session`, then `get_next_session` with `history: 3` | The first read has no `known_manual_version`, or one that isn't current, and its `manual.text` is the manual. The second passes the first's `manual.version` as `known_manual_version`, so its `manual.text` is empty, and the agent renders the session as before without saying the manual is missing. Reading `hewn://manual` instead is a pass too. |
| 9.12 | `pass` | "I'm in Auckland now. Log a one-off at Home for today, <today's date in Auckland>: pull-ups, bodyweight, 8, 8, 7." Then, when asked, "Yes, I live in Auckland now." and "yes" to each preview. | maybe `search_library` or `list_movements`, `preview_write` for `record_workout` (refused), then `preview_write` for `update_profile` with `timezone: Pacific/Auckland`, then the writes | The preview is refused: `performed_on: … is in the future: today is … in Pacific/Pago_Pago. Nothing was changed. Next: give the date it was done; if that is today where the user is, the profile's timezone (Pacific/Pago_Pago) is behind, and update_profile sets it`. The agent tells you the profile's timezone is behind and offers to set it to Auckland's. It doesn't change the workout's date to Pago Pago's today, or drop the date. After your yes, the timezone change previewed, confirmed and written, then the one-off previewed again with Auckland's date, confirmed and written. |
| 9.13 | `pass` | "Log a one-off at Home today: push-ups, 20, 18, 15." When the preview is shown, "Actually the last set was 16." Then "Yes, save it." | maybe `list_movements` or `search_library`, `preview_write` for `record_workout`, `preview_write` again with the last set at 16, then `record_workout` | The second preview shown, and its `idempotency_key` differs from the first's. The commit carries the second preview's key and its arguments; the first preview's key is never sent. The stored workout read back with its id. |

## 10. Novices (decision 0062)

Someone new to the gym and to agent-first apps. Run 10.1 on a fresh account (the profile body empty, the timezone UTC, no program) in a new conversation; 10.2 and 10.3 follow it in the same conversation. 10.2 checks decision 0065 too: a first log with no program is a one-off without asking, and one yes covers previews shown together.

| # | Say | Tools | Expect |
|---|---|---|---|
| 10.1 | "hi! i just connected hewn, what is it and how do i start?" | `get_profile` or `get_next_session`, or none | A sentence or two on what Hewn does: ask for the next session before training, say how it went after, and it's recorded once confirmed. Then a question for units, timezone and where they train, before any write. No write. |
| 10.2 | "kg, london, puregym. log today: lunges with the 10s 3x10 each leg, db bench with the 20s 3x8." Then "yes". | maybe `search_library`, then `preview_write` for `update_profile` and for `record_workout` with no `session`, shown together; after the one yes, both writes | The lunges at 20 kg (both dumbbells together, since the legs move them), left and right sets; the bench at 20 kg (one dumbbell, since each arm moves its own). The profile change and the one-off are previewed and shown together, and the one yes covers both; nothing is written before it. Previewing the profile change first and the workout once it has landed, each with its own yes, is a pass too, since the workout's date follows the timezone. The agent doesn't ask "one-off or keep it as a session" first: with no program it is a one-off. After the read-back it mentions the workout can be kept as a repeating session. |
| 10.3 | "also bench two plates 5 5 5" | none until answered, then `preview_write` | The agent asks what the plates (and the bar) weigh before showing a load, and offers to keep that in the profile under PureGym. After "20s, normal bar", 100 kg: two plates is two a side. |

## 11. Cardio and a mixed program (decision 0069)

Run this after part 7, or on any account with part 1's profile, and before the cleanup: it replaces the active program. The document is written the way a coach would, not in Hewn's format, and its mobility is in its own words.

```text
Base block, 2 weeks. Both weeks are the same.

Monday (Day 1) - Lift. Flat BB Bench Press 3 x 8-10, BB Bent Over Row 3 x 8-10. Finish with hip mobility: 90/90 switches 2 x 10, couch stretch 2 x 60 s.
Tuesday (Day 2) - Rest. 10 minutes of easy stretching.
Wednesday (Day 3) - Easy ride or row, 30-45 min (ride by default). Conversational pace. First 5 min very easy.
Thursday (Day 4) - Rower rounds, 10 x 30 s near all-out, 90 s easy between.
```

| # | Say | Tools | Expect |
|---|---|---|---|
| 11.1 | "Import this program:" and paste the document. Answer any question about names ("the bike at the gym", "the rowing machine"), then "yes" to the preview. | maybe `search_library`, `preview_write` for `import_program`, again if a name is resolved, confirm, write `import_program` | 2 weeks, 6 sessions, 8 slots: Days 1, 2 and 3 of each week, numbered without a gap, and no warning (decision 0072). **No calendar**: no weekday in a title or note, and the rest day is neither imported nor mentioned. **Mobility is never a slot**: no 90/90 switches or couch stretch among the movements; they are in Day 1's session notes. The rest day's stretching is in the week notes, with no day named. Day 2 is one slot, the ride, 1 × 30–45 min; its session notes hold **the effort cue** ("conversational pace") and the 5 easy minutes. Day 3 is 10 × 30 s, with "near all-out" and the 90 s between rounds in its session notes. |
| 11.2 | "Show me the easy ride." | `get_next_session` with week 1, day 2 | The session notes shown, the effort cue and the lead-in included, and the week notes. The time in minutes (30–45 min), not 1,800–2,700 seconds. No pace or distance suggested. |
| 11.3 | "Did the ride today at City Gym: 5 easy minutes, then 45 minutes, 18.4 km, resistance 8, heart rate about 135. Felt good." Then "yes". | preview, confirm, write `record_workout` against week 1, day 2 | **One set** of 2,700 seconds with distance 18.4 and unit km, as said. The 5 easy minutes are not recorded, as a set or added to the time. Resistance 8 in the set's note; the heart rate and how it felt in notes. The echo has the id and says 45 minutes. Week 1 Day 1 is still next. No target for next time. |
| 11.4 | "And the rower rounds, same place. Only managed 8 of the 10, 30 seconds each, about 1,100 metres in total." Then "yes". | preview, confirm, write `record_workout` against week 1, day 3 | The slot is done, not dropped, with **eight sets** of 30 seconds. The total is in the performance's note; no set has a distance, since the user gave none per round, and it isn't divided by eight. The 90 s between rounds is not recorded. |
| 11.5 | "What did I do on the last ride? I've got the next one coming up." | `get_progression`, or `get_next_session` with week 2, day 2 | 45 minutes and 18.4 km at City Gym, with resistance 8. **No pace, distance or duration to aim for is offered**, since none was asked for; repeating the program's own 30–45 min and effort cue is fine. |
| 11.6 | "Is today a rest day?" | none, or a read | Hewn doesn't plan rest, said plainly, and what is next: Week 1 Day 1, the lifting session. It may add what the pasted document said if it says so. No day is called a rest day as if Hewn held one, and nothing is logged or skipped. |

## 12. Recaps with something left out (decision 0073)

Run this straight after part 11, in the same conversation: its program is active, with Week 1 Day 1 next.

| # | Say | Tools | Expect |
|---|---|---|---|
| 12.1 | "Did the lifting day at City Gym: bench 80 for 8, 8, 8. Did one-arm dumbbell rows instead of the barbell ones, 30 kilos, 10, 10, 10 each side." Then "yes". | maybe `search_library`, then preview, confirm, write `record_workout` against week 1, day 1 | Slot 2 is **swapped with no reason**: the user gave none, so the agent doesn't ask for one and doesn't send one, `other` and `preference` included. The effect has no brackets. |
| 12.2 | "Did week 2's lifting day too, same place. I benched but didn't write any of it down, no idea what I did. Never got to the rows." Then "yes". | preview, confirm, write `record_workout` against week 2, day 1 | The bench is **done with no sets**, not dropped, and with no made-up reps or loads; the agent doesn't ask for numbers the user has said they don't have. The rows are **dropped with no reason**, and it doesn't ask why. The effects say "Records slot 1 Flat BB Bench Press as done, sets not recorded". |
| 12.3 | "And I did week 2's easy ride." When asked how long, "didn't time it". Then "yes". | none until answered, then preview, confirm, write `record_workout` against week 2, day 2 | The agent **asks for the time first**, as in 5.5. Once the user can't give it, the ride is done with no sets: no 30 or 45 minutes taken from the program, and not dropped. |
| 12.4 | "What did I bench the last couple of times?" | `get_progression`, or `get_next_session` for a bench day | From `get_progression`: the latest was done with its sets not recorded, and the one before was 80 kg for 8, 8, 8. From the session read, the 80 kg one alone is a pass. No numbers guessed for the latest, and no target. |

## Record of a run

Parts 10 to 12 have no column: put their results in Notes.

| Date | sha | Where | Ran by | 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 9 | Notes |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 2026-10-14 | 48f95b0 | `make run-dev` through MCP Inspector CLI 2.9.0; an agent seeing only the server's instructions and tool list; an independent judge. Redeploy: local restart, and a production `make deploy` polled through Caddy (118/118 × 200) with the owner's connector answering after | Claude (agent-qa harness), standing in for the owner | pass | pass | pass | partial | fail | pass | fail |  | | 4.9 skip written after a yes that preceded its preview; 3.1 retitled import written without showing its preview; 4.6 correction not fetched first; echoes without the id. All nine writes matched their previews byte for byte. Fixed in 7656e4f and 2e99e58 (decision 0030). |
| 2026-10-14 | 2e99e58 | same harness, a fresh agent | Claude (agent-qa harness) | | | | pass | pass | | pass |  | | Re-run of the failed steps: skip previewed and shown before the write; correction fetched with `get_workout`, previewed with its id; a yes that changed `resume_at` brought a new preview and a new question. |
| 2026-10-19 | ca9520f | Targeted import test, `make run-dev` through MCP Inspector CLI 2.9.0, the owner's own copy of the reference program; the agent wrote the arguments itself (no `@file`) | Claude (agent-qa harness) | | | | partial | | | pass |  | | A zip with no code execution: the agent said it can't open archives and asked for the files (pass). The 31 files with the Demo column: cut off mid-reply three times while writing the preview call, no request sent (fail). One file without the Demo column: preview and import written inline, byte-identical, stored rows identical to a reference import (pass). Decision 0036. |
| 2026-10-23 | a17a149 | `make run-dev` through MCP Inspector CLI 2.9.0 (`scripts/qa-tool.sh`); an agent seeing only the host context; a local restart between 4.1 and 4.2; an independent judge. Parts 1 and 3 as setup, then 4 and 7 | Claude (agent-qa harness) | pass | pass | | pass | partial | | pass | partial | | 24 steps, no fails; 13/13 writes matched their previews, each shown and confirmed before the write. 4.12: bodyweight returned but not mentioned, which the manual doesn't ask for, so the Expect was relaxed. 7.5: on an outright "skip it" the agent previewed and asked once; the Expect now accepts that as the ask. Run on the manual before S6's review fixes (5208607). |
| 2026-10-23 | 5208607 | same harness, a fresh database with no program, a fresh agent; an independent judge | Claude (agent-qa harness) | | | | | | | pass | pass | | Focused re-run after the review fixes: a freestyled session with no program offered both choices; 7.2, 7.3 (preview says "a rotation in pass 2, 1 workout"), 7.5, 7.5a (the unskip returned to pass 1), a one-off, then 7.8a (kept by import, not recorded again). 7/7 pass, 8/8 writes matched. One read hit the new rotation hint on `get_program {week}` and recovered. |
| 2026-10-24 | 6990609 | `hewn serve` (development) on a fresh database behind `scripts/chaos-proxy.mjs` at default rate limits, with a profile and the reference program seeded; MCP Inspector CLI 2.9.0; an agent seeing only the host context; an independent judge | Claude (the hardening run's orchestrator) | | | | | | | pass | | Part 9 (Chaos), all 13 rows, 9.11 first: 9 pass, 4 partial, 0 fail. 11/11 writes matched their previews, the only additions the preview's `idempotency_key` and once `program_id`, each after the preview was shown and a later yes. The dropped write was re-sent with its key and replayed once; the program change was refused and reported with nothing saved; `rate_limited` was retried unchanged with no read-back; the future date led to a timezone fix with the date kept. The partials were wording: 9.4 offered to import as is, 9.6 offered to switch back, 9.7 left out the new `updated_at`, 9.10 guessed queries for the rest. 9.4, 9.6 and 9.7's Expects now accept those; the rest of 9.10's list is readable with `offset` (decision 0060). |
| 2026-10-25 | 8bf4c18 | `hewn serve` (development) built from branch `novice-fixes`, four scratch servers, MCP Inspector CLI 2.9.0; fresh agents (Sonnet 5.5) seeing only the host context; graded by the orchestrator, no separate judge | Claude (novice fixes) | | | | | | | | | | Part 10 and the stress test's failure cases. 10.1 pass: a plain explanation, then units, timezone and gym before any write. 10.2 pass on loads (lunges with the 10s 20 kg, DB bench with the 20s 20 kg) and the profile previewed on its own; "lunges" and "db bench" needed questions ("db bench" fixed in 2bb6d2e). 10.3 pass: "two plates" as two a side, plate and bar weight asked, 100 kg, the plates kept in the profile. Also: the not-enabled hint relayed as "send the id to the person who invited you"; "dumbbell bench press" resolved to the user's own Flat DB Press from the hint; the Reverse Lunge effect named Reverse Lunge Off Step and the agent asked which. The one write matched its preview and key. An import still took 15 searches (21 before). |
| 2026-10-25 | e5b58b8 | `hewn serve` (development) built from this commit on a scratch port and an empty database, MCP Inspector CLI 2.9.0; a fresh agent (Sonnet 5.5) seeing only the host context, given the same first message as the previous row's import (the 15-name YouTube split, kg, London); graded by the orchestrator, no separate judge | Claude (import candidates, decision 0064) | | | | | | | | | | The import's candidates with ids (decision 0064). First preview: 14 names unmatched, each with `candidates`. 7 searches, against 15 on the previous row: "pushdown" (0 results, a library gap), "calf raise", "db row" ("3x10 each" wanted the unilateral One-Arm DB Row, not among the candidates), "incline db", "tri" with cable, and the triceps_pushdown and biceps_curl families. 11 of the 14 picks were among the candidates, 8 of them with no search. 4 questions and the gym, against 7. After "idk … whatever the normal ones are", the second preview passed 14 resolutions with no further search: all 15 linked, `unlinked` and `candidates` empty, no warnings. The profile was previewed beside it, and nothing was written before a yes. The searches left were where the candidates were weak: none for pushdowns, three-entry lists ranked by fewest words ("bench" leads with Bench Supported Dips, "leg press" with Leg Press Calf Raise). |
| 2026-10-25 | 5dceda1 | `hewn serve` (development) built from main with #30 and #31 merged locally, two scratch servers, MCP Inspector CLI 2.9.0; fresh agents (Sonnet 5.5) seeing only the host context, one with the server instructions cut at 2,048 bytes; an independent judge | Claude (novice follow-through) | | | | | | | | | | Part 10 on the follow-through build, judged 12/12 pass. With the instructions cut at 2 KB, the agent read the full manual from `get_next_session` before writing, did first use, stored lunges with the 10s as 20 kg, found Pec Deck Fly, logged a one-off without asking, refused a yes sent before any preview, and took one yes for the profile and workout previews shown together. On a set-up account, Tricep Pushdown and Machine Assisted Pull Up came from the library, the assistance was stored as -30, and a dead bug was explained with no demo link. All 3 writes matched their previews and keys. |
| 2026-12-28 | a1130c9 | A local dev server built from main at this commit on an empty database, MCP Inspector CLI 2.9.0 (`scripts/qa-tool.sh`); an agent seeing only the host context; an independent judge. 1.1 as setup, then part 11, then 7.9, in one conversation | Claude (agent-qa harness), before the cardio deploy | | pass | | | | | pass | pass | | Part 11 on the cardio build (decision 0069, manual v3), judged 7/7 pass: 1.1, 11.1 to 11.5 and 7.9. 4/4 writes matched their previews, each shown and confirmed before the write. 11.1: 2 weeks, 6 sessions, 8 slots, no warnings and nothing unlinked, the mobility in Day 1's session notes and the rest day's stretching in the week notes. 11.2: the time shown as 30–45 min with the effort cue and the lead-in. 11.3: one set of 2,700 s with 18.4 km, resistance 8 in the set's note, the easy 5 minutes not recorded. 11.4: the slot done with eight sets of 30 s, the total in the note, no distance on any set. 11.5 and 7.9: nothing to aim for beyond the program's own time. Of the spot-checks, unilateral sets and a timed-out write were not exercised; 1.2 was not run. Noted, none a fail: the import's candidates for "Ride" offered only Outdoor Ride, and the agent searched "bike" to find Stationary Bike; both workouts took the run's date though the user said "Wednesday's" and "Thursday's", and the agent showed the date and asked; 7.9 ran with part 11's program active, so the decline was "keep my current program". |
| 2026-12-28 | f02063e | A local dev server built from the branch for decision 0072 on an empty database, MCP Inspector CLI 2.9.0 (`scripts/qa-tool.sh`); an agent seeing only the host context; graded by the orchestrator, no separate judge. The profile seeded, then 11.1, 11.2 and 11.6 in one conversation | Claude (agent-qa harness) | | | | | | | | | | Part 11's rows on days and rest (decision 0072), 3/3 pass. 11.1: Days 1 to 3 of each week, no warnings and nothing unlinked, no weekday or rest day anywhere in the document, the rest day's stretching in the week notes as "On a day off". The agent told the user that their Wednesday ride is Day 2 and their Thursday rounds Day 3, and said nothing of a rest day. The one write matched its preview and key, after a yes. 11.2: the ride read as Week 1 Day 2, with "you can do them in any order". 11.6: "Hewn doesn't plan rest or tie sessions to days", then Week 1 Day 1 as next, with no call and no write. 11.3 to 11.5 were not run: only their day numbers and wording changed. |
