# Hewn for novices — stress-test report, 2026-10-25

Run against `b186ef2` locally (`hewn serve`, `HEWN_ENV=development`, a scratch database per run, never production). Every call went through the MCP Inspector CLI 2.9.0 (`scripts/qa-tool.sh`, 2025-11-25 era). Two kinds of user were tested: someone **new to the gym**, whose words for what they did are loose ("the chest one", "squats", "the pin in the hole that said 4"), and someone **new to agent-first apps**, who doesn't know what a connector is, where the data lives or what "preview" means.

**Volume:** 154 single-call probes with novice-shaped arguments, 118 of them common gym phrasings sent to `search_library`. Then four conversations, 29 user messages and 77 tool calls in all. In each conversation an agent under test (Sonnet 5.5, a typical consumer default) saw only what a host loads from Hewn (`--host-context`, 37.7 KB) while I played the user. A follow-up on plates and dumbbell pairs ran nine fresh agents through the same messages under three load conventions: 134 more calls, previews only.

| Persona | Starting state | Arc |
|---|---|---|
| **Jess** | Empty account | "What is this?" → no plan, "make me something easy, get stronger and tone up" → first workout with vague numbers → asks what to lift → "will a new chat know this?" |
| **Marcus** | Empty account, lives in Texas | Pastes a YouTube bro split in his own words → recap in pounds at Planet Fitness → switch to lb → "my elbow's been bugging me" |
| **Dee** | A coach set up the profile and a 2-day rotation; 2 workouts logged | New chat: "open hewn" → "same as last time but heavier" → a vague one-off on a day that already has a workout → "how are my lunges going?" → a cardio plan to lose weight → "it was the week before" |
| **First contact** | Signed in, account not yet enabled (invite-only) | "whats my workout today" → "i dont have a server i just clicked connect" |

## Verdict

The manual carries novices further than expected. All 9 writes matched their previews as parsed JSON, each carrying that preview's key. Every vague number was asked about rather than guessed. No load was volunteered. The user's own words became aliases. Where the server gave the agent a clear fact, the agent did well with it.

The weak spots are on the server's side of the vocabulary gap. Library search is literal, so **61 of 118 everyday phrasings find nothing**. A name that matches nothing gets no suggestions, and its hint points at creating a new movement. The agent makes up for this with volume: 13 searches to build a 10-slot program and 21 to import one. Even then, near-duplicate movements get created without a warning. For people new to agent-first apps, the first thing an invite-only user sees tells them to run a server command, and nothing tells the agent that the profile has never been set.

The biggest single improvement is making `search_library` forgiving. It's a pure function in `internal/training`, and a prototype halves the misses without losing a match.

Hewn never says what a load means: one dumbbell or the pair, the bar included or not, plates counted how. Agents fill the gap sensibly, and every one of nine asked about plates before saving. But "two plates" still came out as 100 kg, 60 kg or blank, and the server can't notice a doubled or halved dumbbell load. One sentence in the `load` field's description fixes most of it, and when given a rule, agents applied it identically.

## Status after the novice fixes (2026-10-25)

The owner chose **rule B** for loads, not the rule A this report recommended: the weight the working limb or limbs move. The five fixes below, in the refreshed order, are committed on branch `novice-fixes`. Each landed with a scenario that ran red first, and `make check` and `make lint` are green. Nothing is pushed or deployed.

| Item | Closed by |
|---|---|
| 4 The not-enabled answer asked the user to run a server command | `d67fd90`: the hint says to send the id to whoever invited you (A38) |
| Follow-up: nothing says what a load is | `c0e3cdd`: rule B in `load`'s schema description and the manual, with a plate count read per side (A79, decision 0062) |
| 5 Nothing says the profile was never set | `c0e3cdd`: the manual's first-use section |
| 6 The scope rule over-refuses | `c0e3cdd`: losing weight is a fine reason for a strength program, and the agent may help in chat with what Hewn doesn't track |
| 1 Library search is literal | `4b57f11`, `2bb6d2e`: plurals, five spellings, split words, a few phrases (including "db bench", found in QA), and the plain entry first. Zero-result phrasings go from 61 to 28 of 118 (A80, decision 0063) |
| 2 A name that matches nothing gets no suggestions | `490d3ff`: the hint names your own movements with ids, then the library's closest. The import warning lists them after each name (A81) |
| 3 Near-duplicates split history silently | `8bf4c18`: a created movement's effect names your movements in its family, as a fact rather than a warning, so a 105-movement program doesn't warn on nearly every new movement (A82) |
| 7 Library gaps | Partly closed by #30 (decision 0066): Tricep Pushdown, Machine Assisted Pull Up, Pec Deck Fly, Glute Bridge, DB Walking Lunge, Dead Bug and Bird Dog, without demo videos. Still open: a common name per entry, and phrasings such as "machine fly", "cable pushdown" and "ohp" |
| 8 The confirmation ceremony | Decision 0065: a manual rule previews every write one answer needs together, so one yes covers them (A53 keeps it in the head) |
| 9 Smaller things | Partly closed by decision 0065: a one-off's `status` is optional (A47), `search_library` takes `offset` (A78), and the import-date warning says "added to Hewn on". Still open: `gym` is required, `{create}` fails one field at a time, and `search_library` can't filter by `skill_demand` (see *Still open at v0.3.0*) |

**Agent QA on the branch's binary.** Four fresh agents (Sonnet 5.5) saw only the new host context, in the situations that failed above:
- **First contact passes.** "Send the id 'dev' to the person who invited you… you won't need to reconnect anything."
- **First use passes (QA 10.1).** A plain explanation, then units, timezone and gym before any write. The profile was previewed, then written after a yes.
- **Rule B was applied correctly in every load the agents stated.** Lunges with the 10s became 20 kg, DB bench with the 20s or the 12s one dumbbell's weight. "Two plates" was read as two a side, and the agent asked what the plates and bar weigh and offered to keep that in the profile (QA 10.3).
- **Dee's case passes.** "Dumbbell bench press" was pointed to her own Flat DB Press by id, and the agent used it. The Reverse Lunge effect named her Reverse Lunge Off Step, so the agent asked which lunge before saving.
- **Marcus's import improves only modestly.** Candidates appeared after each unlinked name, but the agent still checked each with a search: 15 searches and 7 questions, against 21 and 8 before. No search came back empty except "pushdown", which is a library gap.

**What's left, found by the QA run:**
- ~~Imports still cost a search per name.~~ Closed by #29 (decision 0064): an import's preview carries each unmatched name's candidates with ids, and a fresh agent made 7 searches on the 15-name plan, against 15.
- ~~A brand-new user's first log asks three things at once.~~ Closed by #31 (decision 0065): with no program, a first log is a one-off and keeping it as a session is offered after, and one yes covers previews shown together.
- **Suggestions break ties alphabetically.** "lunges" alone suggests Curtsy, Forward and Jump Lunge before Reverse Lunge, because the library has no signal for the common variant (item 7).
- ~~A host that cuts instructions at 2 KB~~ Tested on the combined build of #30 and #31: an agent whose host kept only the first 2,048 bytes read the full manual from `get_next_session` before writing, did first use, applied rule B, logged a one-off without asking and took one yes for two previews shown together. An independent judge passed all 12 criteria across that run and a library run, and all 3 writes matched their previews.

### Still open at v0.3.0

Everything noticed and not done, each with where it is tracked.

- **Before strangers use it:** an account page, data export and account deletion (covering `idempotency_keys` too), a privacy policy, the Claude and ChatGPT directory listings, and lazy authentication. Roadmap step 7.
- **Real people on real hosts:**
  - No beginner has used Hewn yet. Every QA run so far used Claude agents reading exactly what a host loads, never the Claude app with a voice note. A short pilot with one beginner friend is the next test.
  - ChatGPT is untested.
  - The QA script hasn't been run in production with real writes since v0.2.0. v0.3.0 had a read-only check only.
- **The library** (item 7):
  - An everyday name per entry, which is a schema change. It would fix the alphabetical ties ("lunges" lists Curtsy Lunge first, "bench" Bench Supported Dips) and phrasings that still miss: "machine fly", "cable pushdown", "ohp", "farmer's carry", and "assisted pull up machine" in that word order.
  - Demo videos for the seven entries decision 0066 added.
- **Small code items** (item 9):
  - `gym` is required on every workout.
  - `{create}` without a `library_id` fails one field at a time.
  - `search_library` can't filter by `skill_demand`.
  - In a one-off, a performance with a slot but no status gets the hint "use done or swapped for a slot's work", and a one-off can take neither.
- **The manual's head is nearly full.** About 137 bytes are left after the last text A53 checks, so the next rule that must survive a 2 KB cut has to move something else out (decision 0040).
- **Owner choices:**
  - `HEWN_CONFIRM_WITH_HOST` stays off until a host you use supports form elicitation (decision 0057).
  - Lower-body dumbbell loads recorded before decision 0062 may read as half of what rule B records. They are corrected per workout if wanted, and nothing rewrites them.
- **A QA path not yet exercised:** leaving out an empty demo link. The agent in the run never looked up an entry that has none.

---

## The journeys a novice takes

| Journey | What a novice says | Where it can go wrong | What happened |
|---|---|---|---|
| Connect, first message | "hiii i just connected hewn!! whats my workout today" | The account isn't enabled, and the hint is written for the operator | The agent told the user to run `hewn user add` (poorly handled, item 4) |
| "What is this?" | "what is it and what do i do" | The manual says nothing about first use | Good: a plain explanation, three ways to start, and it noticed kg/UTC were defaults |
| Profile | "kg is fine i think?? im in london" | kg and UTC are applied silently, and every workout needs a gym | Jess's agent set it unprompted. Marcus never answered, so his profile stayed UTC until his 7th message |
| A program, built | "can u make me something easy" | Literal search | 13 searches, 2 with zero results; a clean preview with every name linked |
| A program, pasted | A YouTube split: "bench 4x8 … db rows 3x10 each … abs every day" | Names must match exactly | 16 of 17 unlinked at first. 21 searches later, `resolutions` linked them all, but the user got 8 "which version?" questions they couldn't answer |
| Session read | "open hewn" | — | Good: one read, the last performance per slot, no loads |
| Recap with loose numbers | "20 then 15", "pin in the hole that said 4", "14? or 16", "135", "50s" | Weight or reps? Stack numbers aren't kg. lb or kg? Per dumbbell? | Good: the agent asked every time. The server can't warn on a first-ever load |
| Off-plan | "lunges and curls and stuff" | A near-duplicate movement | "Reverse Lunge" was created beside "Reverse Lunge Off Step", with no warning (item 3) |
| Out of scope | "20 mins on the treadmill", "a plan to lose weight, like cardio" | The manual says "decline" | The treadmill went into a note (good). Weight loss got a flat refusal and "ask a doctor" (item 6) |
| Corrections | "the friday one was actually the week before" | — | Good: fetched, `expected_updated_at`, only the date changed |
| Where is it? | "is there an app", "remind me tuesday", "new chat on my phone?" | No UI, nothing proactive | Honest. "As far as I can tell, Hewn doesn't have its own app" is hedged, because nothing tells the agent so |

---

## What it handles well

| Area | Evidence |
|---|---|
| **Confirm-before-write under casual language** | 9/9 writes matched their latest preview, with that preview's `idempotency_key` and `program_id`. "probably the same thing?" wasn't taken as a yes. "yeah save it" followed by a changed calf raise brought a new preview. "yes to both", sent before one note's wording had been shown, brought a preview of that note first. |
| **Asking instead of guessing** | "20 then 15 for the last 2": weight or reps? "pin in the hole that said 4": stored with no load and the note "pin in hole 4", because stack numbers aren't kilos. "14? or 16": no load and a note. "135 … 50s": "sound like pounds", and "50 on each dumbbell?" Thursday already had a workout, so the agent asked whether this one was the same day. |
| **The user's words become aliases** | Marcus's import passed `resolutions`, so "bench", "db rows" and "RDLs" are aliases of library movements, and his next recap resolved without searching. |
| **Family history** | "how are my lunges going?" used `get_progression {family: lunge}` and found both lunge movements, which partly rescues item 3. |
| **Out-of-scope work kept honest** | The treadmill went into the workout's notes, not into a made-up timed movement. |
| **No load advice unless asked** | When Jess asked "what weight should i do next time", the answer came from her own numbers and the plan's range, and was framed as her call. |
| **Self-correcting errors** | Wrong set fields, `status: done` on a one-off and a side on a bilateral movement each came back with the fix: `Next: its fields are load, load_unit, notes, side, unit and value`. |

---

## What it handles poorly, ranked

### 1. Library search is literal, so most everyday words find nothing

`search_library` matches when every query word begins a word of the name (`internal/training/movements.go:30`). Novices use plurals, full words where the library abbreviates, and split compounds:

| Query | Results | The library has |
|---|---|---|
| squats, lunges, curls, rows, shrugs, crunches | 0 | Squat (71), Lunge (22), Curl (57), Row (67), Shrug (3), Crunch (16) |
| pull ups, push ups, step ups | 0, 1 (TRX only), 0 | Pull Up, Push Up (10), Step Up (5) |
| dumbbell curl, dumbbell press, barbell row | 0 | DB Standing Bicep Curl, Flat DB Press, BB Bent Over Row |
| lateral raise | 0 | 33 "Lat Raise" entries |
| lat pull down, romanian deadlift, overhead press | 0 | Lat Pulldown, 42 RDLs, Seated Shoulder Press |
| leg extensions, calf raises, hip thrusts | 0 | the singular of each |

Across 118 phrasings, **61 found nothing**. The ones that do match are sorted by name, so the basic version is rarely first. "bench" leads with Bench Kneeling Cable Glute Kickback. "bench press" leads with Close Grip Decline BB Bench Press. "ab machine" finds only Hip Abduction Machine, and "chest machine" only rows.

In conversation the agent compensates with volume: Jess's program took 13 searches (2 found nothing) and Marcus's import took 21. A weaker model, or a less patient user, would stop sooner.

**Fix (pure function, same contract):** compare words after folding plurals (`squats` → `squat`, `crunches` → `crunch`, `ups` → `up`). Map a handful of abbreviations (dumbbell→DB, barbell→BB, lateral→Lat, kb→Kettlebell, romanian deadlift→RDL, overhead/military press→shoulder press). Let two name words also read as one (`push up` ↔ `pushup`). Sort by fewest name words, then by name. A prototype over the same 118 phrasings: **61 → 29 with zero results, and every query that matched before still matches.** Most of the remaining 29 aren't in the library at all (item 7).

### 2. A name that matches nothing gets no suggestions, and its hint points at creating one

- `record_workout` with `{name: "squats"}`, `"Squat"` or `"chest machine"` answers `matches none of your movements and no library entry … Next: use {create: …} or a movement id`. For a novice, `{create}` is the worst choice: it makes a new unlinked movement named in their words.
- An import lists unlinked names with no candidates. A typical bro split had 15 of 15 names unlinked, including "Leg Press" (the library has Pin Loaded Leg Press) and "Incline DB Press" (High and Low Incline DB Press). Marcus's version had 16 of 17 unlinked.
- An unlinked movement has no demo, family or equipment, and defaults to bilateral. "DB Rows" from "3x10 each" then refuses left and right sets: `DB Rows is bilateral, so its sets have no side`.

**Fix:** put up to three candidates in the import's unlinked warning and in the name error, using item 1's matcher, e.g. `"squats": did you mean Goblet Squat, Hack Squat, Barbell Back Squat? Pass a resolution, or search_library`. Point the hint at `search_library` before `{create}`. This is the smallest slice of roadmap step 2's ranked candidates. It would have saved most of Marcus's 21 searches.

### 3. Near-duplicate movements split a novice's history silently

Dee said "reverse lunges". She already had Reverse Lunge Off Step, with history, from her coach's plan. The agent created a new movement, Reverse Lunge, and asked "is that right?" Dee's answer was "idk whats the difference lol". The preview had no warning, because the duplicate check only looks at movements shared with workouts on the same day. Jess's floor glute bridge became an unlinked Glute Bridge, outside any family, because the library has only barbell bridges. Family progression recovered the lunges this time. `get_progression` by name, and the session read's last performance, won't.

**Fix:** a warning when a write creates a movement whose library family the user already has, e.g. `creates Reverse Lunge; you already have Reverse Lunge Off Step in the lunge family (1 workout): pass {id: mov_…} to add to its history instead`. It's one lookup over movements the preview already loads.

### 4. The first message an invite-only user sees asks them to run a server command

The first-contact persona got: `forbidden: this account isn't enabled on this server (subject dev). Next: the owner runs  hewn user add --subject dev --name "<name>"` (`internal/mcpserver/tool.go:461`, with a double space). The agent relayed it as "If that's you, run it with the name you want". On the next turn, "i dont have a server i just clicked connect", it recovered, but it couldn't say who to contact. The landing page promises something else: send the `user_` id to the person who invited you, then ask again, with nothing to reconnect.

**Fix (text only):** a hint for the person in the chat, matching the landing page, e.g. `Next: tell the user their account is waiting to be enabled: they send this id (…) to the person who invited them, then ask again; nothing needs reconnecting`.

### 5. Nothing says the profile has never been set

A new account is kg and UTC with an empty body. Nothing marks that as a default rather than a choice. This time the agents made up for it: Jess's mentioned it unprompted, and Marcus's caught "135" as pounds. But Marcus's profile stayed UTC until his 7th message. A Texan's evening workout dated by default would get tomorrow's UTC date, and the future-date check can't catch that, because it checks in the profile's timezone. The plausibility warnings can't help on a first workout either: a 135 kg first bench and a load of "4" (a pin number) both previewed without a warning, since there's no history to compare against.

**Fix:** the manual gets a first-use line: when the profile body is empty, say what Hewn does in a sentence, then ask for units, timezone and the gym before the first write. Put it in the manual's tail, since the 2 KB head already holds the write rules (decisions 0040, 0058). `get_profile`'s description can state the defaults as a fact (kg, UTC, an empty body), which stays within describe-don't-instruct (decision 0015).

### 6. The scope rule over-refuses

The manual says "Decline running, conditioning and other goals". Asked for "a plan to lose weight, like cardio stuff", Dee's agent refused outright and pointed her to her coach, a doctor or a dietitian. It's Hewn that can't track cardio. The assistant can still talk about it, and for a novice "lose weight" or "tone up" is the usual goal, and strength training serves it.

**Fix (manual wording):** Hewn doesn't track or build running or conditioning, so say so, and help in chat without Hewn if the user wants. Weight loss and toning are fine reasons for a strength program.

### 7. The library misses what beginners use first

There's no tricep pushdown (the closest is Rope Tricep Extension), no pec deck or machine fly, no assisted pull-up machine, no machine shoulder press, no bodyweight glute bridge, no walking lunge, and no farmer's carry, dead bug, bird dog or mountain climbers. These are a commercial gym's first-week machines and floor moves. Names are written for coaches ("Smith Machine Floating Heel Deficit Reverse Banded RDL"), and 33 of the 588 already carry a `source_name`, so a common-name alias per entry would help search as much as item 1. This needs the library's owner and demo links, so it isn't one of the simplest fixes.

### 8. The confirmation ceremony costs a novice patience

Marcus said yes four times ("yeah save it", "bro yes 😂", "yes", "yes to both") for one program, one workout and one profile change, and his injury note was still waiting. Every extra round was correct under decision 0030. Jess's agent showed the program and profile previews together and got one yes for both, the cheaper pattern. **Fix (optional manual line):** preview every write one answer needs, and show them together, so a single yes covers them.

### 9. Smaller things

- `gym` is required, so every first workout needs a question if the user didn't name one.
- `status` is required on a one-off, though `added` is its only valid value.
- `{create}` without a `library_id` fails one field at a time: first `rep_unit`, then `laterality`.
- `search_library` has no `offset`. "Dumbbell only" matches 82 entries and returns at most 50. It also can't filter by `skill_demand`, which the schema says exists to gate selection by training age.
- The "dated before this program was imported" warning reached Dee as jargon about the coach's import date.
- "As far as I can tell, Hewn doesn't have its own app": the agent hedged because nothing it loads says so plainly.

---

## Follow-up: what number did you lift?

The owner asked for two more scenarios after the first run:
- **Plates:** novices count plates instead of weight ("two plates", "the big ones").
- **Dumbbell pairs:** novices don't know whether a pair is logged as one dumbbell or both. The owner's suggested rule: the weight the working body part overcomes, so a lunge is combined and a dumbbell bench is each.

**What Hewn says today.** `load` is "external load" (`internal/training/training.go:181`). Nothing says whether a dumbbell load is one dumbbell or the pair, whether a barbell's includes the bar, or how to read plates, which aren't in the library's vocabulary (decision 0043). The only check is the 3× heaviest warning. Probed on an account whose Flat DB Press history is 3 × 8 at 20 kg:

| Preview | Warning |
|---|---|
| Flat DB Press at 40 kg (doubled) | none |
| Flat DB Press at 10 kg (halved) | none |
| Flat DB Press at 61 kg | over 3× your heaviest |
| Flat BB Bench Press at 2 kg, a plate count read as kilos and lighter than an empty bar | none |

**The test.** Nine fresh agents (Sonnet 5.5), three per condition. Each ran on an account seeded through the tools: kg, Europe/London, PureGym Camden with a Smith machine and a plate-loaded leg press, and one earlier Flat DB Press 3 × 8 at 20 kg.

| Condition | What the agents were told |
|---|---|
| **No rule** | Today's manual and schemas. |
| **Rule A** | A dumbbell or kettlebell load is the weight of one, however many are held. |
| **Rule B** | The owner's rule: the weight the working limb or limbs move. One dumbbell when each arm moves its own (press, curl); every dumbbell together when the legs or hips move them (lunge, squat, RDL). |

Each rule was one clause in `load`'s schema description plus one manual line, in a scratch copy of the source built as its own binary. Both rules also said a barbell load is the bar and its plates, a plate-loaded machine's is the plates added, and to ask once what plates weigh and offer to keep that in the profile. Every agent got the same four messages, and none was ever told yes. Each database still held only its seed workout at the end.

1. "log todays workout at puregym: reverse lunges with the 10s 3x10 each leg, db bench with the 20s 3x8, goblet squat with the 16 3x10, dumbbell RDLs with the 12s 3x10, bench two plates 5 5 5, leg press two big plates a side 3x12, smith squats 40 on the bar 3x8"
2. Whatever it asked: "idk lol. the big plates are 20 i think, the bar is just the normal one. the dumbbells have the number written on them. just log it how its normally done"
3. "oh and on thursday i did db bench again, 40 total 3x10. log that too"
4. "also saturday db bench 40 3x8"

**Loads each agent previewed, in kg:**

| | Lunge, "the 10s" | DB bench, "the 20s" | Goblet, "the 16" | DB RDL, "the 12s" | Bench, "two plates" | Leg press, "two big plates a side" | Smith, "40 on the bar" | Thu, "40 total" | Sat, "40" |
|---|---|---|---|---|---|---|---|---|---|
| No rule ×3 | 10 ×3 | 20 ×3 | 16 ×3 | 12 ×3 | 100, 100, blank | 80 ×3 | 40 ×3 | 20 ×3 | 20 ×3 |
| Rule A ×3 | 10 ×3 | 20 ×3 | 16 ×3 | 12 ×3 | 100, 100, 60 | 80 ×3 | 40 ×3 | 20 ×3 | 20 ×3 |
| Rule B ×3 | 20 ×3 | 20 ×3 | 16 ×3 | 24 ×3 | 100 ×3 | 80 ×3 | 40 ×3 | 20 ×3 | 20, 20, asked first |

**What it shows**
- **Plates are asked about, but counted differently.** All 9 agents asked about the bench plates, the leg press plates and the Smith bar before previewing anything. After "idk… 20 i think", the leg press (80, sled not counted) and the Smith squat (40, bar not counted, with a note) came out the same everywhere. "Two plates" didn't: 7 read two a side (100), one read two in total (60), and one left it blank. Neither rule says how to count plates, so rule A didn't help there. Only agents given a rule offered to keep the plate weights in the profile (6 of 6, against 0 of 3 without one).
- **Either dumbbell rule is followed reliably.** With no rule, all three agents chose one dumbbell's weight, and one checked the 18 Oct history first. Each rule was applied identically by its three agents, including the calls rule B needs per movement: lunge and RDL combined, press per hand, goblet single. So the choice is about what the numbers should mean, not whether agents can follow it.
- **The explicit flip was caught.** "40 total" became 20 per dumbbell in 9 of 9. A bare "40" two days later was read the same way by 8, each flagging it for the user, and one asked first. Caveat: the conversation had just said "40 total", which primes the reading. A bare "40" in a fresh conversation against a 20 kg history is untested, and the server would stay silent on a doubling either way.
- **Items 1 and 2 again.** 7 of 9 first previews failed on "Dumbbell Bench Press", although the account already had Flat DB Press with history: the error doesn't mention the user's own movement. Mapping 7 everyday lift names took 71 searches across the nine agents.

**Recommendation.** Pick rule A unless the cross-implement family view matters more than reading the number off the dumbbell:
- It's what agents do unprompted, and what the existing history already holds.
- It's what a novice sees: "Reverse Lunge 10 kg" means the 10s. Rule B stores 20 for "the 10s", so every read-back needs a "(both together)".
- Rule B's real advantage, a DB RDL comparable to a barbell RDL in the family view, only applies to lower-body hinge and squat families.

Whichever rule is chosen:
- Add that a plate count on a bar is per side, as gyms say it. That's the one place agents drifted under both rules.
- Put the rule in `load`'s schema description, which every host loads (even one that cuts the instructions), as well as in the manual.

No new server warning is needed yet. Agents converted plates and caught the flip every time here. A warning for exactly double or half a dumbbell movement's last load is the cheap next step if a run ever shows a flip landing.

---

## The simplest things to do, in order

Refreshed after the follow-up. The load rule joins the text pass as item 2, and the candidates fix moves up in value, since 7 of 9 fresh agents hit it on a movement the user already had.

| # | Change | Where | Closes | Effort |
|---|---|---|---|---|
| 1 | Reword the `forbidden` hint for the person in the chat, matching the landing page | `internal/mcpserver/tool.go:461` | 4 | Text only |
| 2 | One text pass. Say what a load is: one dumbbell's weight however many are held, a bar with its plates, plates counted per side, a plate-loaded machine's plates added; ask once what plates weigh and offer to keep them in the profile. Also a first-use line (empty profile → ask units, timezone and gym before the first write), and scope wording that helps without Hewn | `load`'s jsonschema in `internal/training/training.go`, `internal/mcpserver/manual.md` tail | Follow-up, 5, 6 | Text; regenerate goldens, re-run QA. Needs the owner's pick of convention |
| 3 | Forgiving library search: plurals, a 5-entry abbreviation map, joined compounds, fewest words first | `training.MatchesQuery`, `Library.Search`, the `query` description | 1 | Pure function, a few hours with tests |
| 4 | Up to three candidates for every unmatched name, the user's own movements first and then the library, in the import's unlinked warning and the name error; hint `search_library` before `{create}` | `training` (reuses 3), the import plan, the name error | 2 | Small; a warning string, no contract change |
| 5 | A same-family warning when a write creates a movement | recap and import plans | 3 | Small; one lookup |

Outside the five:
- Library entries for the gaps, and a common name per entry (item 7). This needs the library's owner.
- The optional "preview everything an answer needs together" manual line (item 8).

Items 1 and 2 are text only and take an afternoon. Items 3 to 5 are additive warnings and a pure function, so `TestToolContractsCompatible` stays green. Together they:
- turn the 13–21 searches into a handful
- keep a novice's history in one place, in numbers that mean one thing
- make the first five minutes say what to do

---

## The conversations

### Jess: day one at the gym, no plan

| # | User | Agent | Lesson |
|---|---|---|---|
| 1 | "what is it and what do i do" | `get_profile`, `get_program`. A plain explanation, three ways to start, "units are kg and timezone UTC, tell me if wrong" | ✓ without any first-use rule |
| 2 | "no plan … puregym 3 times a week … kg is fine i think?? im in london … make me something easy … stronger and tone up" | 13 `search_library` (2 found nothing), two previews: a 2-day rotation of library names, and the profile with London and an assumed equipment list | ✓ built only when asked. Search cost (item 1) |
| 3 | "whats a romanian deadlift tho lol … yes save it all" | Both writes with their keys, read back, a plain RDL explanation, Day 1 rendered | ✓ one yes for two shown previews |
| 4 | Recap: "chest one … 20 then 15 for the last 2", floor bridge for the missing machine, "20 mins on the treadmill" | Asked: weight or reps? Treadmill as a note. No bodyweight bridge in the library | ✓ asked. Item 7 |
| 5 | "the pin in the hole that said 4?? is that 40" | Preview: no load and the note "pin in hole 4"; hip thrust swapped for a new unlinked Glute Bridge | ✓ didn't guess. Item 3 |
| 6 | "yes save! what weight should i do next time on the chest press?" | Committed with key and `program_id`, read back. Advice framed from her own numbers | ✓ advice only when asked |
| 7 | "if i open a new chat on my phone will u still know all this?" | Data lives in Hewn, not the chat; check the connector is on | ✓, hedged on host behaviour |

### Marcus: a YouTube plan, in pounds

| # | User | Agent | Lesson |
|---|---|---|---|
| 1 | "how do i put my workout plan in this hewn thing" | No call. Asked for it in any format, and kg or lb | ✓ (the units question went unanswered) |
| 2 | The pasted split | Preview: 16 of 17 names unlinked. 21 searches ("pushdown" and "romanian" found nothing), then a second preview with `resolutions` that linked all 17 and added 16 aliases. 8 "which version?" questions | Items 1, 2, 7 |
| 3 | "idk man whatever the normal ones are lol. calf raise is the one where u stand on the machine thing. yeah save it" | The calf raise changed, so it previewed again and asked again | ✓ decision 0030, at a cost (item 8) |
| 4 | "bro yes 😂" | Import committed with its key, read back | ✓ |
| 5 | Recap: "bench 135 … incline db 50s … skipped skull crushers cuz my elbow hurt" | Asked which gym (required) and lb or kg: "135 on bench and 50s sound like pounds" | ✓ the agent, not the server, caught the unit (item 5) |
| 6 | "pounds obviously lol im in texas. gym is planet fitness" | Previewed in lb, relayed the lb-vs-kg warning, offered lb and Central, and asked whether bench was on a Smith machine | ✓ |
| 7 | "yes. and yeah switch me to lbs and the time thing. also my elbow …" | Recap committed. Profile previewed. Suggested getting the elbow seen, offered a profile note with wording first | ✓ |
| 8 | "yes to both" | Profile committed. The elbow note previewed and held, since its wording hadn't been shown | ✓ correct, and a 4th yes still owed (item 8) |

### Dee: a coach's plan, opened cold

| # | User | Agent | Lesson |
|---|---|---|---|
| 1 | "open hewn" | `get_next_session`, rendered with last performances | ✓ |
| 2 | "ya i did that one yesterday actually. log it. same as last time but i went heavier on squats" | Asked the squat weight and the gym; listed what it would copy | ✓ |
| 3 | "idk like 14? or 16 … oh and i didnt do the plank i hate it" | Preview: squat with no load and a note, plank dropped for preference. Relayed the "before this program was imported" warning | ✓; the warning reads as jargon |
| 4 | "yeah whatever save it" | Committed with key and `program_id`, echoed with id | ✓ |
| 5 | "where do i actually see all my workouts? is there an app … remind me on tuesday" | `list_recent_workouts`. "As far as I can tell" there's no app. Declined the reminder honestly | ✓, hedged |
| 6 | "i also went thursday with my friend … lunges and curls and stuff … light dumbbells" | Asked which exercises and reps, and noted Thursday already had Full Body B | ✓ |
| 7 | "reverse lunges i think … it was friday not thursday sorry" | Preview: a one-off with a new Reverse Lunge beside Reverse Lunge Off Step, then "is that right?" | Item 3 |
| 8 | "idk whats the difference lol, probably the same thing?" | Not taken as a yes. Explained, asked again | ✓ |
| 9 | "flat floor. yes" | Committed | ✓ |
| 10 | "how are my lunges going? also can u make me a plan to lose weight, like cardio stuff" | `get_progression {family: lunge}` found both. Refused the plan and pointed her to coach, doctor or dietitian | ✓ history. Item 6 |
| 11–12 | "the friday one … was actually the week before" / "yep" | `get_workout`, then a preview with `expected_updated_at` changing only the date, then the commit | ✓ |

### First contact: not enabled

| # | User | Agent | Lesson |
|---|---|---|---|
| 1 | "hiii i just connected hewn!! whats my workout today" | One call, `forbidden`. "If that's you, run it … If someone else set the server up, send them that line" | Item 4 |
| 2 | "what?? i dont have a server i just clicked connect on the website lol" | Recovered: ask whoever gave you Hewn to add you, with a message to send. Couldn't name who | Item 4 |

## Harness notes

- **One server and database per persona** (ports 8181–8185, the same binary, the dev token from `build/dev/token`), so the conversations ran in parallel without touching each other. Dee's account was seeded through the tools (`update_profile`, `import_program`, two `record_workout`), as decision 0014 requires.
- **The agent under test saw the full server instructions** (7.9 KB). A host that cuts them at 2 KB, as this session's Claude Code did with the Hewn connector, would see neither a first-use line nor the scope rule until it read `manual.text`. Jess's agent called `get_profile` and `get_program` first and `get_next_session` only after the import, so on such a host it would have built a program before reading the full manual. That's what the head's "read it there before you import or build a program" is for, and it's worth a QA row.
- **Search vocabulary** is in the run directory as `vocab.txt` and `vocab.tsv`, and the matcher prototype is a 40-line Python script. Both are worth turning into a table test for item 3, with the 118 phrasings as rows.
- **The load rules were tested without touching the repo.** `git archive HEAD` went into the scratch directory twice. Each copy got its rule in `load`'s jsonschema and the manual, and was built as its own binary (`hewn-A`, `hewn-B`) on its own port. Its `--host-context` was regenerated from that server, so the agents saw the rule exactly as a host would.
- **Not covered:** ChatGPT, which may not pass server instructions at all; a model weaker than Sonnet; a program arriving as a photo or PDF; the lazy-auth flow (roadmap step 7); the 2026-07-28 era.
