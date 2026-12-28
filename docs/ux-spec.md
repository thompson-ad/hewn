# Track Any Program — UX Specification

Status: final UX, and authoritative for behaviour. The UX and edge cases below are settled; `docs/system-design.md` §0.2 says which parts step 1 implements, and `docs/roadmap.md` places the rest. Revised 2026-10-23 for one-off workouts, rotations and programs the agent builds from the library (decisions 0038, 0039), 2026-12-27 for cardio, distance and session notes (decision 0069), and 2026-12-28 for weeks and days that are not the calendar's (decision 0072).

---

## 1. What this is

An agent-first workout tracker. The app stores a user's program, their movement identities, and what they actually did. It exposes read and write operations to whatever agent harness the user chooses. It has no UI of its own and no opinion on how anything is rendered.

Value proposition: **track any program.** The user engages with a program through their agent and builds a per-movement progression history that survives across programs. A program arrives in one of three ways:

1. **Upload.** The user's own program (markdown, PDF, CSV or spreadsheet).
2. **Keep what you freestyled.** A workout done off any plan is logged as a one-off. If the user liked it, it becomes a session of a rotation, and more sessions can join (§5.7).
3. **Ask the agent.** The agent builds a program or a one-off from the movement library (§5.8).

### Scope for v1

| In | Out |
|---|---|
| One user (the author). Possibly one more sharing the same movement library. | Multi-user product features. |
| Strength, hypertrophy and cardio programs. Sets of load × reps, or of time: holds, continuous efforts and rounds. | Nutrition, and goals measured in none of reps, time or distance. |
| Distance on a set, as a result, when the user gives it. | Distance as something a slot prescribes or a set counts. Heart rate, calories, pace or machine settings as fields. |
| Mobility and effort cues as text carried with the program. | Tracking mobility or rest days. |
| Fixed-list programs: an ordered list of sessions, each an ordered list of movements with sets and a rep or time range. | Rule-based programs (percentage schemes, "repeat until you stall"). |
| Rotations: a list of sessions without weeks that repeats (§6). | Prescribed loads or percentages. |
| One-off workouts that answer no session. | |
| One active program at a time. | Concurrent programs. |
| Agent is the only way in. | Hand-editing raw data, export, history import. |

### Reference inputs

Two inputs exist and are the canonical examples the design must handle:

- **Movement library** — 609 movements, lifts and fourteen cardio activities, schema v1.3.0 (separate document). Fields the UX relies on: `id`, `name`, `family` (substitution group), `equipment`, `rep_unit` (`reps` or `seconds`), `laterality` (`bilateral`, `unilateral`, `alternating`), `load_progression`, `caution_tags`, `client_demo` (video URL, empty for the few entries that have none).
- **A 30-week program** in markdown, generated from that library. One `index.md` plus `week-01.md` … `week-30.md`. Each week has three days; each day is a table of `# | Exercise | Sets × Reps | Demo`. Prescriptions look like `3 × 5–8` or `2 × 30–45 s`. No loads are prescribed. Every exercise name matches a library name exactly.

---

## 2. Principles

1. **The agent is the interface.** The operations and the agent manual *are* the UX. There are no screens.
2. **The app stores; the agent interprets.** The app never suggests a load, never decides progression, never renders, never generates a program. It returns facts. When asked, the agent may build a program or a one-off from the library, never with loads (§5.8).
3. **Two hero operations.** The session read and the post-workout recap. Everything else exists to support them.
4. **Confirm before every write, echo after.** The user sees what will be stored, says yes, then sees what was stored.
5. **Position comes from completed workouts.** No calendar, no planned-session state, no expectation about pace or when sessions happen.
6. **Movement identity belongs to the user.** The library supplies metadata; it never owns history.
7. **One-off by default.** A deviation applies to its workout only, until the user promotes it.
8. **Small and dense.** Minimal footprint, no features that aren't on the paths below. Extension points are named in §9 so they aren't precluded.

---

## 3. Vocabulary

Use these terms exactly. `GLOSSARY.md` holds the cardio terms, and week and day, with the words to avoid.

| Term | Meaning |
|---|---|
| **Program** | The active list of sessions: weeks → sessions → slots, or a rotation. Replaced wholesale on import. |
| **Rotation** | A program without weeks. Its sessions repeat in passes and it never completes (§6). |
| **Pass** | One time through a rotation: it ends when every session has been done or skipped. |
| **Week** | A numbered set of the program's sessions, done in any order over however many days it takes. It ends when every session in it is done or skipped, never because time has passed. |
| **Session** | A prescribed unit in the program, identified by position (e.g. Week 3, Day 2, or Session 2 of a rotation). A lifting day and a cardio day are both sessions. |
| **Day** | A session's number within its week or rotation, from 1 without gaps. The order the program suggests, never a day of the calendar. |
| **Rest day** | A day on which the user does no workout. Not part of the program: Hewn never expects, records or infers one. |
| **Session notes** | Text the program carries for one session, shown whenever that session is read. |
| **Slot** | A prescribed movement within a session: the movement, number of sets, and a rep or seconds range, in order. |
| **Prescription** | What a slot asks for: sets of a rep range or a time range. Never a load, a distance or a pace. |
| **Effort cue** | The words that say how hard a cardio slot should feel ("conversational", "near all-out"). Text in the session notes, never a field. |
| **Workout** | What actually happened in one training session: against a session of the program, or a one-off. Has a date, a gym, performances and notes. |
| **One-off workout** | A workout that answers no session. Every performance is added work. |
| **Performance** | One movement done in one workout, with its sets. |
| **Set** | One continuous effort within a performance: reps or seconds, load, side (left / right / none), optional distance, optional note. A ride is one set; each round of intervals is a set. The load is the weight the working limb or limbs move (§7, decision 0062). |
| **Distance** | How far a set went: a result of the work, never what a set counts or a slot prescribes. Recorded when known, with its own unit. |
| **Gym** | Where a workout was done, in the user's words. A road, a park or a home counts. |
| **Cardio** | Work where what counts is how long it lasted and, optionally, how far it went, done continuously or as rounds. Defined by what is measured, not by a list of activities. |
| **Mobility** | Stretching and movement-quality work a program asks for and Hewn does not track. Text carried with the program, never a movement, slot, session or workout. |
| **Movement** | The user's identity for something they train, a lift or a cardio activity: a name, aliases, and an optional link to a library entry. All history attaches here. |
| **Library** | The read-only, shared movement dataset. Supplies metadata (family, equipment, demo video, rep unit, laterality, caution tags). |
| **Progression** | A movement's performances in order. A derived view, never a stored object. Day 0 has none; the first workout starts it. |
| **Deviation** | Where a performance differs from its slot: *swapped* (different movement), *dropped* (slot not done), or *added* (performance with no slot). Carries a reason when the user gives one. |
| **Profile** | The user's standing information: units, gyms and their equipment, injuries and constraints, standing rules, how they want the agent to behave. Opaque text to the app apart from units and timezone. |
| **Manual** | The app's own guidance to any agent: how the operations fit together and the behavioural rules in §8. |

---

## 4. The user's workflow

**Before training, at a desk or on a phone, whenever suits.** The user asks their agent for the next session. The agent makes one read, renders the result however it likes, and the user copies it onto paper.

**Gym.** No phone. The user trains from paper and writes results on paper.

**Leaving the gym, same conversation.** The user sends a voice note describing what happened — loads and reps, anything swapped, dropped or added, how it felt. The agent structures this against the session still in its context, shows the user what it intends to record, waits for a yes, writes once, and echoes what was stored.

**Off-plan, whenever.** The user trains something else, no plan, or one the agent built in chat. The recap is the same voice note. The agent logs it as a one-off, or keeps it as a session of a rotation when the user liked it (§5.7).

**Desk time, whenever.** History questions, program overview, corrections, maintenance (merging duplicate movements, promoting a swap to permanent, updating the profile), and asking the agent to build a program (§5.8).

---

## 5. Flows

### 5.1 Onboarding

**Profile.** Asked once, in one conversation, before the first write: a new user's profile is empty and defaults to kg and UTC, which dates an evening workout in the Americas a day late. Units, timezone, each gym and the equipment it has, injuries or constraints, standing rules (for example "never prescribe barbell squats"), and agent behaviour preferences. Stored as opaque text apart from units and timezone.

**Program upload.** The user provides a document. The app:

1. Parses it into weeks → sessions → slots. Each slot captures the movement name, set count, and rep or seconds range, in order. A document without weeks is a rotation: its days, in order, repeat (§6). Text under a week header, before its first day, is that week's notes; text under a day header is that session's notes. Anything richer (supersets, tempo, coach notes) stays text there and is not structured. An extra table or column is kept only in the original document, which is retained so the agent can consult it.
2. Maps each movement name to one of the user's movements. Exact alias match first. For the rest, the agent proposes matches against the user's movements and the library; the user is asked only about ambiguous ones (flat vs incline, barbell vs smith). Every confirmed match becomes an alias, so later imports are more deterministic. Unmatched names become new movements, linked to a library entry where one fits, otherwise unlinked.
3. Returns a structural summary — weeks, sessions, unique movements, how many linked to the library, how many were ambiguous — rather than the full program for review.
4. Asks where the user is in the program. Default is the start. Sessions before that point are treated as completed.
5. Replaces any active program. History is unaffected because it attaches to movements, not programs.

For the reference 30-week program, every name matches the library exactly, so step 2 asks nothing.

**A program that mixes lifting, cardio and mobility** is one program:

- A cardio day is a session, and holds position like any other. Its slots are sets × a time range, in seconds or minutes (`1 × 30–45 min`, `10 × 30 s`), and a session may mix lifting and cardio slots.
- A distance is never prescribed: "run 5 km" is written as a time range, and the distance is recorded afterwards.
- An either-or slot ("rower or run") names one movement: the program's default, or the one the user says they use.
- The effort cue, the rest between rounds, the easy lead-in and that day's mobility go in the session notes.
- Mobility is never a session or a slot. What a rest day asks for goes in the week notes with no day named ("on a day off"). A rotation has no week notes, so its mobility goes in its sessions' notes.

**Days are sessions, not dates.** A week's days are numbered from 1 without gaps, in the program's order, so a program that rests on its Day 3 has its Day 4 as Day 3. Rest days are left out, and so are weekdays and dates in titles and notes, unless the user says their days are fixed: they are wrong after the first day missed. The preview reports a day number that only some weeks lack, since the document may be cut short, and says once when no week has a number.

### 5.2 Session read

One operation. Optional parameters: a specific session instead of the next one; the gym the user is going to.

Returns:

- The session's position, any week-level notes from the program, and the session's own notes: for cardio, they say how hard to go.
- Each slot in order: the movement, sets, rep or seconds range, library metadata (demo URL, family, equipment).
- Per slot, the last one or two performances of that movement — **per side** for unilateral movements — each labelled with the gym it happened at, and with each set's distance where one was recorded. Work done without its numbers is passed over (§5.3).
- The profile, or its relevant sections.
- If a gym was stated: any slot whose equipment is not listed for that gym, flagged, with same-family library alternatives that the gym can support.
- Any pending proposals (see §8): a swap that has reached the promotion threshold, a recurring note that may belong in the profile.

Returns no targets and no recommendations. The user decides what to lift. The agent renders; the app has no layout.

### 5.3 Recap write

Input is the agent's structured reading of a voice note, against the session in context.

Rules for structuring:

- Each slot becomes a performance with its sets. A prescription like "3 × 8–10" at 80 kg, reported as "8, 8, 7", is three sets with actual reps.
- Unilateral movements expand to per-side sets. "10 each side at 20 kg" becomes a left set and a right set.
- Cardio is recorded in seconds. A continuous effort is one set, and each round of intervals is a set. Cut short is *done*, with the seconds actually done; fewer rounds is fewer sets.
- A distance goes on the set it belongs to, with its unit as the user said it (m, km or mi). It is optional, is never converted, and has no default unit. Any set may have one, a loaded carry included. If the user knows only the total over several rounds, it goes in the performance's note.
- Heart rate, calories, pace, how it felt and machine settings are notes.
- Warm-up sets are discarded if mentioned, and so is a cardio slot's easy lead-in.
- A slot done with a different movement is a *swapped* deviation. A slot not done is a *dropped* deviation. Anything done that isn't a slot is an *added* performance.
- A reason is recorded when the user gives one. The agent doesn't ask for it, and never makes one up.
- Work done without its numbers is *done* (or *swapped*, or *added*) with no sets, never *dropped*. The agent asks for the numbers first, unless the user has said they don't have them, and never makes them up. The session read passes over it to the last performance that has numbers; progression includes it. A correction can add the sets later.
- Reasons: equipment busy, equipment unavailable, time, pain, preference, fatigue, other.
- A set the user can't remember is recorded without a load and with a note. No field is invented for this.
- Notes attach to the workout, to a specific performance or to a set.
- Bodyweight, if mentioned, is recorded as a separate bodyweight entry.
- Date defaults to today and can be backdated. Gym is recorded: wherever the workout was done, in the user's words, so a road, a park or home counts.

Then: the agent shows the full intended record; the user confirms; the app stores it and returns the stored record with its identifier; the agent reads it back.

Recording a workout against a session completes that session, even if slots were dropped or done without their numbers. The user can repeat a session if they want; that is a second workout against the same session.

A **one-off workout** answers no session, with or without an active program. Every performance is added work, with a reason only if the user gives one. It never moves position. Its history lands on the movements like any other workout, so the session read and progression show it.

In the same breath, the agent raises any proposal that the recap has triggered (§8).

### 5.4 Corrections

"Bench was 7 on the last set" the next morning. The agent fetches the workout, shows the amended record, the user confirms, the app updates it by identifier and echoes. Same confirm-and-echo as any write.

A correction keeps the workout's kind. A one-off stays a one-off, and a workout against a session keeps answering a session of its own program.

### 5.5 Desk time

- **Progression for a movement**, with a limit. Raw performances and sets, per side where applicable, each with date and gym. The agent computes anything derived (best, estimated 1RM, trend, volume); the app precomputes nothing.
- **Family-level progression**: performances across all of the user's movements that link to the same library family. This is how history survives substitutions and program changes.
- **Program overview** and **a specific week**.
- **Recent workouts**, for audit and correction.
- **The user's movements**, with aliases and library links. **Library search** by name, family or equipment.

### 5.6 Maintenance

- **Promote a swap.** Replace the prescribed movement with the performed one in every *uncompleted* session of the active program where it appears. This is the only program edit in v1. Completed sessions are history and are never rewritten.
- **Merge two movements.** All history moves to the survivor; the other's name becomes an alias of the survivor.
- **Create a movement**, optionally linked to a library entry. Rep unit and laterality come from the library entry or are stated at creation.
- **Link or re-link** a movement to a library entry. **Add an alias.**
- **Skip a session**, so it stops being next. In a rotation, a skip counts for the current pass only.
- **Update the profile.** Whole-document replace or append.
- **Record bodyweight.**

### 5.7 Going off-plan and keeping a session

Going off-plan is always allowed. When the recap doesn't answer the session in context, or the user says they freestyled:

- **With no active program**, the agent logs it as a one-off (§5.3) without asking first, previewed and confirmed like any write. After the read-back, it mentions that the workout can also be kept as a repeating session. If the user wants that, the agent imports a rotation built from it and doesn't record the workout again: its history is already on the movements.
- **With a program active**, the agent says that only one program can be active, and offers two choices. Nothing is written before the user chooses.
  1. **Log it as a one-off** (§5.3). History still lands on the movements.
  2. **Keep it as a session.** If the active program is a rotation, the user says whether to add the session to it or start a new rotation. Otherwise it starts a new rotation, which replaces the active program. The import preview names what is replaced.

Keeping a session the user hasn't logged yet is two writes, each previewed and confirmed:

1. **Import the rotation.** A new rotation is one day. Adding a session means the active rotation's document with a day appended, imported again. The pass starts over.
2. **Record the workout against the new session.** It counts as that session's first run.

The new session's slots come from what was done. The agent proposes sets × a range spanning the reps done (8, 8, 7 → 3 × 7–8), counting a per-side movement's sets once, and the user edits it. No loads. The title is the user's word, or one the agent proposes.

### 5.8 Building from the library

The agent builds a program or a one-off when the user asks, and only then. The app supplies the library and stores the result; it never generates anything.

- **Strength, hypertrophy and cardio.** Losing weight or toning up are fine reasons for one. Hewn doesn't build or track other goals (nutrition, or anything measured in none of reps, time or distance): the agent says so plainly, and may still help in chat without Hewn.
- **Library movements only.** Every exercise name is a library name exactly. The import preview lists any name that would become an unlinked movement, and that list is empty before the user sees it.
- **The profile governs.** Each gym's equipment, injuries and standing rules; library caution tags inform choices.
- **Sets × a rep or seconds range, never loads.** The library entry's rep range fit is a guide.
- **Cardio is a time and an effort cue.** The time is the slot's prescription and the cue goes in the session notes. Never a pace, distance or heart-rate target.
- **A rotation**, unless the user asks for a number of weeks. Either is imported with the same preview → confirm → write.
- **A one-off** is built in chat with the last performance per movement shown. After training, the recap is logged as a one-off (§5.3).

---

## 6. Position

- **Next** is the first session in program order that is not completed.
- A session is **completed** when at least one workout references it, or it has been marked skipped, or it precedes the resume point given at upload.
- There is no calendar. Nothing advances with time. A holiday changes nothing: the user picks up where they left off.
- A week is done when each of its sessions is done or skipped. A session left over when the user moves on to the next week stays next until then: moving on never closes a week.
- **Out of order**: doing Day 3 before Day 2 leaves Day 2 as next.
- **Repeats**: a session can have several workouts; the first makes it complete.
- **Skipping** must be explicit, or an unwanted session stays next forever.
- **End**: when every session is complete, the session read says the program is complete. The user uploads the next one.

**Rotations** repeat in passes and never complete.

- **Done this pass**: a session with a workout or a skip in the current pass. Workouts and skips count in date order. When every session is done, the next pass begins with none done. Sessions before the resume point count as done in the first pass only.
- **Next** is the first session in order not done this pass. It is a suggestion: the user may do any session, and doing Session 3 first leaves Session 2 next.
- **Repeats**: a second workout against a session done this pass is a repeat.
- **Skipping** counts for the current pass only. The session comes round again next pass. A skip that finished a pass can still be undone until something else is recorded, which takes the rotation back into that pass.

---

## 7. Edge cases — decided

| Situation | Behaviour |
|---|---|
| Movement name in a program is ambiguous | Agent asks at import; the answer becomes an alias. |
| Movement not in the library | Created as an unlinked movement. Tracks normally; no demo, family or equipment metadata. Can be linked later. |
| Library entry with no demo video | Links and tracks like any other, with its family and equipment; its demo link is empty, so none is shown. |
| Mapping discovered wrong later | Merge or re-link. History follows the movement. |
| Two movements turn out to be the same lift | Merge. The agent may propose it; the user confirms. |
| Variant the user wants tracked separately (e.g. paused bench) | A separate movement, linked to the same library family. Family view still aggregates. |
| Unilateral movement | Sets recorded per side. Progression shown per side. Alternating movements are not per side. |
| Bodyweight movement | Load is external load: absent or 0 for unloaded, positive for added, negative for assisted. Bodyweight comes from the latest bodyweight entry; if none exists the load is still recorded and the agent notes it. |
| Timed hold | Seconds, from the library rep unit or stated at creation. |
| Continuous cardio (a ride, a run) | One set, in seconds, with its distance when the user gives it. |
| Intervals | Each round is a set, with its own distance when known. Rest between rounds is not recorded. |
| Only the total distance over several rounds is known | It goes in the performance's note. No set gets a distance the user didn't give. |
| Cardio cut short | *Done*, with the seconds actually done. Fewer rounds is fewer sets. |
| A different cardio activity from the slot's | Swapped, as for a lift. An either-or slot works the same way: it names one movement, and doing the other is a swap. |
| Program names a rest day, weekdays or dates | Left out at import, and its days numbered without a gap (§5.1). Weekdays stay if the user says their days are fixed. |
| "Is today a rest day?" | Hewn doesn't plan rest, said plainly, with what is next. |
| Asks for a session by a weekday the program doesn't hold | The agent asks which session, unless it is clear. |
| Missed a cardio day | It stays next until it has a workout or a skip. The agent asks before skipping it. |
| Program asks for mobility | Text in the session notes, or in the week notes when it is for a day off (a rotation has only session notes, §5.1). Shown with the session, never recorded as done. |
| Workout done outside a gym | The gym is the place, in the user's words: the road, the park, home. |
| Rep range prescribed, actual reps done | Slot keeps the range; set stores the actual. |
| Can't remember a lift | Set with no load and a note. |
| Partial session (did 3 of 6 slots) | Workout recorded; missing slots are dropped deviations, with reasons where the user gave them; session is complete. |
| Did a slot, but has no numbers for it (cardio with no time included) | *Done* with no sets, once the agent has asked for the numbers. Never dropped. |
| Extra work not in the program | Added performance in the workout. |
| Equipment busy or missing | Swapped deviation, with the reason; agent may offer same-family substitutes from the library using the gym's equipment list. |
| Same swap recurring | On the third occurrence of the same prescribed → performed swap, the agent proposes promotion. User confirms. |
| Two gyms | Gym on every workout; gyms and their equipment in the profile. Last performances are labelled with gym so machine loads are interpretable. Session read can flag equipment mismatches for a stated gym. |
| Injury or constraint | A standing rule in the profile. Library caution tags are available to the agent for reasoning about substitutes; the app enforces nothing. |
| Note that sounds durable ("knee twinge on split squats") | Stays on the workout. The agent asks whether to add it to the profile; if the same note recurs, the agent proposes it unprompted. |
| Voice note ambiguous | Agent asks before showing the record for confirmation. |
| Logging late | Workout takes a date; can be backdated. "Did Tuesday and Thursday" is two workouts. |
| Correction after confirmation | Update by identifier, confirm, echo. |
| Accidental double write | Every write returns an identifier; the confirm step is the guard; the fix is an update or a delete of the duplicate. |
| Re-upload of the same program mid-way | Upload asks where the user is; earlier sessions treated as complete. |
| Re-upload of a different program | Replaces the active program. History untouched. |
| Program complete | Session read says so. |
| Dumbbells, plates and pins | A load is the weight the working limb or limbs move: one dumbbell when each arm moves its own (a press or curl, "the 20s" is 20), every dumbbell together when the legs or hips move them (a lunge, squat or RDL, "the 10s" is 20). A barbell load is the bar and its plates, and a plate count is per side ("two plates" is 100 on a 20 kg bar with 20 kg plates). A plate-loaded machine's load is the plates added. The agent asks once what a gym's plates or pins weigh and offers to keep it in the profile. |
| First session for a movement | No progression to show. The user chooses a load in the gym and reports it. No onboarding question about starting loads. |
| Warm-ups | Ignored. Programs rarely prescribe them; if mentioned in a recap they are discarded. |
| RPE / RIR | Not recorded. If mentioned, it goes in a note. |
| Heart rate, calories, pace, machine settings | Notes, never fields. A machine setting (resistance, incline, damper) goes in the set's note, written the same way each time, so that last performances compare. |
| Freestyled while a program is active | The agent says only one program can be active, and offers a one-off or keeping it as a session (§5.7). Nothing is written before the user chooses. |
| Freestyled with no program | Logged as a one-off without asking first. After the read-back the agent mentions it can be kept as a repeating session; if the user wants that, a new rotation is built from it and the workout isn't recorded again. |
| Kept a session, then another later that week | Added to the rotation by importing it again with the day appended. |
| Rotation done out of order | Allowed. The session done counts for this pass; the earlier undone one stays next. |
| Rotation session the user doesn't fancy | Skipped for this pass, after the agent asks. |
| Logged a one-off, later wants to keep it | Import a rotation built from it, without recording it again: its history is already on the movements. The one-off stays a one-off, and the new session is not yet done. |
| Wants to go back to a replaced program | Upload it again with a resume point. History is unaffected. |
| Asks for a cardio plan | The agent builds it like any program: library names, a time per slot and an effort cue in the session notes, with no pace, distance or heart-rate target (§5.8). |
| Asks for a nutrition plan, or another goal measured in none of reps, time or distance | Hewn doesn't build or track it, said plainly; the agent may still help in chat without Hewn. |
| Asks for a program | The agent builds it from the library: library names only, no loads, previewed before import (§5.8). |

---

## 8. The agent manual

The manual is the behavioural floor so that different harnesses behave like one app. It is short, shipped so a harness can load it up front, and also returned (or pointed to) by the first read so no harness needs prior configuration.

**Rules**

- Confirm before every write. Echo the stored record after.
- When one answer needs several writes, preview them all and show them together, so that one yes covers them. A yes covers only the previews already shown.
- Never record warm-ups, or a cardio slot's easy lead-in.
- Record cardio in seconds: a continuous effort is one set, and each round is a set. Record a distance when the user gives it, in the unit they said, never converted (§5.3).
- Heart rate, calories, pace, how it felt and machine settings are notes.
- Never volunteer load, pace, distance or duration targets, or progression advice. Show history; the user decides. Advise only if asked.
- Record unilateral movements per side.
- Don't ask for a reason; record one only if the user gave it. Work done without its numbers is done with no sets, never dropped and never with made-up numbers (§5.3).
- A load is a weight, never a count of plates or a pin number: the weight the working limb or limbs move (§7).
- Workout notes stay on the workout. Only standing rules go in the profile. Condense the profile; do not append indefinitely.
- On the third occurrence of the same swap, propose promotion.
- When a note recurs across workouts, propose adding it to the profile.
- Ask before skipping a session.
- When a workout doesn't answer the session in context and no program is active, log it as a one-off and then mention it can be kept as a repeating session. With a program active, offer a one-off or keeping it as a session; nothing is written before the user chooses (§5.7).
- Never bring up rest days, say which day a session is due or say the user is behind, unless asked (§6).
- Number a program's days from 1 without gaps, and leave out rest days, weekdays and dates (§5.1).
- Mobility is never a session, slot or workout. Mobility, effort cues, rest between rounds and lead-ins go in the notes (§5.1).
- Show the session notes with the session.
- Build a program or a one-off only when asked: strength, hypertrophy and cardio, library names only, sets × ranges, never loads, paces or distances (§5.8).
- The session read must include, per slot, the last performance per side with its gym, and must flag equipment mismatches for a stated gym.
- If a voice note is ambiguous, ask before proposing the record.

**Autonomy**

Zero silent writes. The agent may raise three kinds of proposal unprompted — promote a swap, add a recurring note to the profile, merge two movements that look identical — and every one of them is confirmed by the user before anything is written.

---

## 9. Constraints that keep the future open

Not to be built in v1; not to be precluded by v1.

- Every piece of data is attributable to a user, and the library is shared and read-only, so a second user is a sign-in problem rather than a data problem.
- A movement's identity is the user's, never a library identifier. History never hangs off the library.
- A set's measure is representable as a unit plus a value, even though a set counts only reps or seconds today. Distance is a separate, optional result beside the measure, never the measure itself.
- Deviation reasons are an extensible list.
- The profile is opaque text, apart from units and timezone.
- Workouts reference a session by program position, so re-parsing a program cannot orphan them.
- The original program document is retained alongside its parsed form.

---

## 10. Explicitly out of scope for v1

Rest timers. Notifications or anything proactive. Program generation by the app (the agent may build from the library when asked, §5.8). History import from other apps. Measures beyond reps, seconds and distance (heart rate, calories, pace and machine settings are notes). Distance or pace as a prescription. Tracking mobility. Concurrent programs. Rule-based programs. Export. Hand-editing raw data. Any program edit other than promoting a swap. Any user-facing rendering.
