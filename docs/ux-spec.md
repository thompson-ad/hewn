# Track Any Program — UX Specification

Status: final UX, and authoritative for behaviour. The UX and edge cases below are settled; `docs/system-design.md` §0.2 says which parts step 1 implements, and `docs/roadmap.md` places the rest.

---

## 1. What this is

An agent-first workout tracker. The app stores a user's program, their movement identities, and what they actually did. It exposes read and write operations to whatever agent harness the user chooses. It has no UI of its own and no opinion on how anything is rendered.

Value proposition: **track any program.** The user uploads their own program (markdown, PDF, CSV or spreadsheet), engages with it through their agent, and builds a per-movement progression history that survives across programs.

### Scope for v1

| In | Out |
|---|---|
| One user (the author). Possibly one more sharing the same movement library. | Multi-user product features. |
| Strength and hypertrophy programs. Sets of load × reps, or timed holds in seconds. | Running, conditioning, distance or calorie measures. |
| Fixed-list programs: an ordered list of sessions, each an ordered list of movements with sets and a rep or time range. | Rule-based or cyclical programs (percentage schemes, "repeat until you stall"). |
| One active program at a time. | Concurrent programs. |
| Agent is the only way in. | Hand-editing raw data, export, history import. |

### Reference inputs

Two inputs exist and are the canonical examples the design must handle:

- **Movement library** — 588 movements, schema v1.0.0 (separate document). Fields the UX relies on: `id`, `name`, `family` (substitution group), `equipment`, `rep_unit` (`reps` or `seconds`), `laterality` (`bilateral`, `unilateral`, `alternating`), `load_progression`, `caution_tags`, `client_demo` (video URL).
- **A 30-week program** in markdown, generated from that library. One `index.md` plus `week-01.md` … `week-30.md`. Each week has three days; each day is a table of `# | Exercise | Sets × Reps | Demo`. Prescriptions look like `3 × 5–8` or `2 × 30–45 s`. No loads are prescribed. Every exercise name matches a library name exactly.

---

## 2. Principles

1. **The agent is the interface.** The operations and the agent manual *are* the UX. There are no screens.
2. **The app stores; the agent interprets.** The app never suggests a load, never decides progression, never renders. It returns facts.
3. **Two hero operations.** The session read and the post-workout recap. Everything else exists to support them.
4. **Confirm before every write, echo after.** The user sees what will be stored, says yes, then sees what was stored.
5. **Position comes from completed workouts.** No calendar, no planned-session state, no expectation about pace or when sessions happen.
6. **Movement identity belongs to the user.** The library supplies metadata; it never owns history.
7. **One-off by default.** A deviation is a one-off until the user promotes it.
8. **Small and dense.** Minimal footprint, no features that aren't on the paths below. Extension points are named in §9 so they aren't precluded.

---

## 3. Vocabulary

Use these terms exactly.

| Term | Meaning |
|---|---|
| **Program** | The uploaded fixed list. Weeks → sessions → slots. Replaced wholesale on re-upload. |
| **Session** | A prescribed unit in the program, identified by position (e.g. Week 3, Day 2). |
| **Slot** | A prescribed movement within a session: the movement, number of sets, and a rep or seconds range, in order. |
| **Workout** | A completed session: what actually happened. Has a date, a gym, performances and notes. |
| **Performance** | One movement done in one workout, with its sets. |
| **Set** | Load, reps or seconds, side (left / right / none), optional note. |
| **Movement** | The user's identity for a lift: a name, aliases, and an optional link to a library entry. All history attaches here. |
| **Library** | The read-only, shared movement dataset. Supplies metadata (family, equipment, demo video, rep unit, laterality, caution tags). |
| **Progression** | A movement's performances in order. A derived view, never a stored object. Day 0 has none; the first workout starts it. |
| **Deviation** | Where a performance differs from its slot: *swapped* (different movement), *dropped* (slot not done), or *added* (performance with no slot). Carries a reason. |
| **Profile** | The user's standing information: units, gyms and their equipment, injuries and constraints, standing rules, how they want the agent to behave. Opaque text to the app apart from units and timezone. |
| **Manual** | The app's own guidance to any agent: how the operations fit together and the behavioural rules in §8. |

---

## 4. The user's workflow

**Before training, at a desk or on a phone, whenever suits.** The user asks their agent for the next session. The agent makes one read, renders the result however it likes, and the user copies it onto paper.

**Gym.** No phone. The user trains from paper and writes results on paper.

**Leaving the gym, same conversation.** The user sends a voice note describing what happened — loads and reps, anything swapped, dropped or added, how it felt. The agent structures this against the session still in its context, shows the user what it intends to record, waits for a yes, writes once, and echoes what was stored.

**Desk time, whenever.** History questions, program overview, corrections, maintenance (merging duplicate movements, promoting a swap to permanent, updating the profile).

---

## 5. Flows

### 5.1 Onboarding

**Profile.** Asked once, in one conversation: units, timezone, each gym and the equipment it has, injuries or constraints, standing rules (for example "never prescribe barbell squats"), and agent behaviour preferences. Stored as opaque text apart from units and timezone.

**Program upload.** The user provides a document. The app:

1. Parses it into weeks → sessions → slots. Each slot captures the movement name, set count, and rep or seconds range, in order. Anything richer in the document (supersets, tempo, coach notes) is not structured; the original document is retained so the agent can consult it.
2. Maps each movement name to one of the user's movements. Exact alias match first. For the rest, the agent proposes matches against the user's movements and the library; the user is asked only about ambiguous ones (flat vs incline, barbell vs smith). Every confirmed match becomes an alias, so later imports are more deterministic. Unmatched names become new movements, linked to a library entry where one fits, otherwise unlinked.
3. Returns a structural summary — weeks, sessions, unique movements, how many linked to the library, how many were ambiguous — rather than the full program for review.
4. Asks where the user is in the program. Default is the start. Sessions before that point are treated as completed.
5. Replaces any active program. History is unaffected because it attaches to movements, not programs.

For the reference 30-week program, every name matches the library exactly, so step 2 asks nothing.

### 5.2 Session read

One operation. Optional parameters: a specific session instead of the next one; the gym the user is going to.

Returns:

- The session's position and any week-level notes from the program.
- Each slot in order: the movement, sets, rep or seconds range, library metadata (demo URL, family, equipment).
- Per slot, the last one or two performances of that movement — **per side** for unilateral movements — each labelled with the gym it happened at.
- The profile, or its relevant sections.
- If a gym was stated: any slot whose equipment is not listed for that gym, flagged, with same-family library alternatives that the gym can support.
- Any pending proposals (see §8): a swap that has reached the promotion threshold, a recurring note that may belong in the profile.

Returns no targets and no recommendations. The user decides what to lift. The agent renders; the app has no layout.

### 5.3 Recap write

Input is the agent's structured reading of a voice note, against the session in context.

Rules for structuring:

- Each slot becomes a performance with its sets. A prescription like "3 × 8–10" at 80 kg, reported as "8, 8, 7", is three sets with actual reps.
- Unilateral movements expand to per-side sets. "10 each side at 20 kg" becomes a left set and a right set.
- Warm-up sets are discarded if mentioned.
- A slot done with a different movement is a *swapped* deviation with a reason. A slot not done is a *dropped* deviation with a reason. Anything done that isn't a slot is an *added* performance.
- Reasons: equipment busy, equipment unavailable, time, pain, preference, fatigue, other.
- A set the user can't remember is recorded without a load and with a note. No field is invented for this.
- Notes attach to the workout or to a specific performance.
- Bodyweight, if mentioned, is recorded as a separate bodyweight entry.
- Date defaults to today and can be backdated. Gym is recorded.

Then: the agent shows the full intended record; the user confirms; the app stores it and returns the stored record with its identifier; the agent reads it back.

Recording a workout against a session completes that session, even if slots were dropped. The user can repeat a session if they want; that is a second workout against the same session.

In the same breath, the agent raises any proposal that the recap has triggered (§8).

### 5.4 Corrections

"Bench was 7 on the last set" the next morning. The agent fetches the workout, shows the amended record, the user confirms, the app updates it by identifier and echoes. Same confirm-and-echo as any write.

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
- **Skip a session**, so it stops being next.
- **Update the profile.** Whole-document replace or append.
- **Record bodyweight.**

---

## 6. Position

- **Next** is the first session in program order that is not completed.
- A session is **completed** when at least one workout references it, or it has been marked skipped, or it precedes the resume point given at upload.
- There is no calendar. Nothing advances with time. A holiday changes nothing: the user picks up where they left off.
- **Out of order**: doing Day 3 before Day 2 leaves Day 2 as next.
- **Repeats**: a session can have several workouts; the first makes it complete.
- **Skipping** must be explicit, or an unwanted session stays next forever.
- **End**: when every session is complete, the session read says the program is complete. The user uploads the next one.

---

## 7. Edge cases — decided

| Situation | Behaviour |
|---|---|
| Movement name in a program is ambiguous | Agent asks at import; the answer becomes an alias. |
| Movement not in the library | Created as an unlinked movement. Tracks normally; no demo, family or equipment metadata. Can be linked later. |
| Mapping discovered wrong later | Merge or re-link. History follows the movement. |
| Two movements turn out to be the same lift | Merge. The agent may propose it; the user confirms. |
| Variant the user wants tracked separately (e.g. paused bench) | A separate movement, linked to the same library family. Family view still aggregates. |
| Unilateral movement | Sets recorded per side. Progression shown per side. Alternating movements are not per side. |
| Bodyweight movement | Load is external load: absent or 0 for unloaded, positive for added, negative for assisted. Bodyweight comes from the latest bodyweight entry; if none exists the load is still recorded and the agent notes it. |
| Timed hold | Seconds, from the library rep unit or stated at creation. |
| Rep range prescribed, actual reps done | Slot keeps the range; set stores the actual. |
| Can't remember a lift | Set with no load and a note. |
| Partial session (did 3 of 6 slots) | Workout recorded; missing slots are dropped deviations with reasons; session is complete. |
| Extra work not in the program | Added performance in the workout. |
| Equipment busy or missing | Swapped deviation with reason; agent may offer same-family substitutes from the library using the gym's equipment list. |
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
| First session for a movement | No progression to show. The user chooses a load in the gym and reports it. No onboarding question about starting loads. |
| Warm-ups | Ignored. Programs rarely prescribe them; if mentioned in a recap they are discarded. |
| RPE / RIR | Not recorded. If mentioned, it goes in a note. |

---

## 8. The agent manual

The manual is the behavioural floor so that different harnesses behave like one app. It is short, shipped so a harness can load it up front, and also returned (or pointed to) by the first read so no harness needs prior configuration.

**Rules**

- Confirm before every write. Echo the stored record after.
- Never record warm-ups.
- Never volunteer load targets or progression advice. Show history; the user decides. Advise only if asked.
- Record unilateral movements per side.
- Workout notes stay on the workout. Only standing rules go in the profile. Condense the profile; do not append indefinitely.
- On the third occurrence of the same swap, propose promotion.
- When a note recurs across workouts, propose adding it to the profile.
- Ask before skipping a session.
- The session read must include, per slot, the last performance per side with its gym, and must flag equipment mismatches for a stated gym.
- If a voice note is ambiguous, ask before proposing the record.

**Autonomy**

Zero silent writes. The agent may raise three kinds of proposal unprompted — promote a swap, add a recurring note to the profile, merge two movements that look identical — and every one of them is confirmed by the user before anything is written.

---

## 9. Constraints that keep the future open

Not to be built in v1; not to be precluded by v1.

- Every piece of data is attributable to a user, and the library is shared and read-only, so a second user is a sign-in problem rather than a data problem.
- A movement's identity is the user's, never a library identifier. History never hangs off the library.
- A set's measure is representable as a unit plus a value, even though only reps and seconds exist today.
- Deviation reasons are an extensible list.
- The profile is opaque text, apart from units and timezone.
- Workouts reference a session by program position, so re-parsing a program cannot orphan them.
- The original program document is retained alongside its parsed form.

---

## 10. Explicitly out of scope for v1

Rest timers. Notifications or anything proactive. Program generation. History import from other apps. Measures beyond reps and seconds. Concurrent programs. Rule-based programs. Export. Hand-editing raw data. Any program edit other than promoting a swap. Any user-facing rendering.
