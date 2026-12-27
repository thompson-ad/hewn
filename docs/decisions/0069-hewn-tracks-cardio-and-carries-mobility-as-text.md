# 0069 — Hewn tracks cardio as movements and sessions, distance is a result on a set, and mobility is text

- **Status:** accepted; supersedes the positioning in 0038 ("not for running or conditioning") and nothing else in it, and narrows the missing-day warning of 0036 (design §4, §5.2, §5.5, §7.3, §7.4)
- **Date:** 2026-12-27
- **Context:**
  - The owner and a second user are starting an 11-week program with three lifting days, three cardio days and mobility three times a week. Hewn was built for the lifting half: the manual says it doesn't build or track running or conditioning, so an agent may refuse to log a ride.
  - Distance has no field, and the program's own measure of progress in cardio is more distance at the same effort. Text under a day header is dropped at import without a warning, and for cardio that text is how hard to go.
  - A dry run on a scratch database showed that the server already takes cardio as timed slots: 66 sessions and 270 slots imported, and rides and rounds were read, recorded, skipped and done out of order. So little underneath has to change.
- **Decision:** in the words of `GLOSSARY.md`:
  1. **Cardio is movements and sessions.** A cardio activity is a movement and a cardio day is a session with slots. There is no new concept, table or tool, and every existing rule applies. A session may mix lifting and cardio slots.
  2. **A cardio day holds position** like any session: it is next until it has a workout or a skip.
  3. **Mobility is text.** It is never a movement, slot, session or workout, and nothing records that it was done. A rest day is not a session.
  4. **Two facts are fields: time and distance.** Time is the seconds a set already stores; distance is new and optional. Heart rate, calories, pace, how it felt and machine settings are notes, as RPE is.
  5. **Distance is a result.** A set never counts distance and a slot never prescribes it. "Run 5 km" is written as a time range, and the distance is recorded afterwards.
  6. **A cardio prescription is sets × a time range.** Rounds are sets. Rest between rounds, the easy lead-in and the effort cue are text in the session notes. The lead-in is a warm-up and is never recorded.
  7. **An either-or slot names one movement**: the program's default, or the one the user says they use. Doing the other is a swap with a reason.
  8. **The agent never volunteers pace, distance or duration targets**, as it never volunteers loads. It may build cardio into a program or a one-off when asked.
  9. **Nothing is backfilled.** Existing workouts have no distance, a program has session notes once it is imported again, and distances already written in notes stay there unless the user asks for a correction.
- **Consequences:**
  - It changes three earlier records:
    - **0038**: only its positioning, that Hewn is "not for" running or conditioning, and with it the limit to strength and hypertrophy when building. The rest stands: the agent builds only when asked, from library names, without loads, and Hewn never generates a program.
    - **0066**: one of its reasons for leaving out the farmer's carry was that Hewn had no unit for distance. That reason has changed, since any set may now have a distance, so a loaded carry can record its metres. No carry is added here: a slot still can't prescribe a distance, and the library still has no carry pattern or family.
    - **0036**: a day number that no week has is a rest day and draws no warning. A day number that some weeks have and others lack warns for each week that lacks it, because that looks like a document cut short. That includes a day after the week's last one, where 0036 warned only of gaps before it. Its warning for missing weeks is unchanged, and so is the one for a rotation's days.
  - A ride's history, corrections, skips and swaps work as a lift's do, with nothing new to learn or to maintain.
  - A distance keeps the unit it was given in: a rower reads metres and a bike kilometres, so there is no default. Hewn never converts or totals, so comparing 5 km with 3 miles is the agent's work.
  - Hewn can't say whether mobility was done, and can't hold a distance goal or a pace as data.
  - Prescribed and recorded time share one ceiling, 43,200 seconds (12 hours). A distance over its unit's limit (1,000,000 m, 1,000 km or 620 mi, compared as given) is refused as a runaway value, in the style of 0044, with no warning tier below it.
  - Every contract change is an optional input, an added output field or a widened bound, and both migrations only add nullable columns (roadmap §3).
  - This record and the design sections it names were written before the code, as the contract its tickets build against. The manual's text (design §8), the library's cardio entries (§5.8) and the acceptance rows (§11.2) change with the tickets that build them.
- **Links:** issue #61; `GLOSSARY.md`; UX §1, §3, §5.1–§5.3, §5.8, §7–§10; design §4, §5.2, §5.5, §7.3, §7.4; roadmap §3, §5, §6; decisions 0032, 0036, 0038, 0044, 0066.
