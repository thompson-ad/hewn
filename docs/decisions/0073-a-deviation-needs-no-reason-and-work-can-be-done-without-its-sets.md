# 0073 — A deviation needs no reason, and work can be done without its sets

- **Status:** accepted; amends 0022 (the §5.5 table: a reason for every swap and drop, at least one set unless dropped) and extends 0044's optional reason from added work to every deviation. The part of 0069 that gives a cardio swap a reason goes with it.
- **Date:** 2026-12-28
- **Context:**
  - A recap had to give a reason for every swap and drop, and the user often hasn't said one. The agent asked for it in 5 of 11 recaps. In others it made one up: `other` was stored five times.
  - A slot was either done with sets or dropped, so work done without a log of its numbers had to be stored as dropped. 3 of the 19 drops on record were in fact done, and history says they weren't.
  - Both are the contract making the agent record something nobody said, as 0044 found for added work.
- **Decision:**
  1. **A reason is optional** on a `swapped` or `dropped` performance. It is stored and read back as null, and effects leave out the brackets. A `done` performance still can't have one.
  2. **A `done`, `swapped` or `added` performance may have no sets.** It means the work was done and its numbers weren't recorded. It completes its slot and the session. A `dropped` one still can't have sets.
  3. **The effects say so**: `Records slot 3 X as done, sets not recorded`, and a swap or an addition ends the same way. A correction that turns a drop into such work says `dropped (time) → done, sets not recorded`.
  4. **The session read leaves it out** of `last_performances`, where it would push out a performance with numbers. **`get_progression` includes it** and `list_movements` counts it: that it was done is a fact about the movement.
  5. **The manual** says not to ask for a reason, and to ask for numbers once, unless the user has said they don't have them, before recording work with no sets.
- **Consequences:**
  - A null reason is a fact, "not given", and is told apart from `other`. The reasons already stored stay as they are: nothing says which were made up. A drop that was in fact done can be corrected.
  - The session read and `get_progression` can disagree on the latest performance of a movement. The first answers "what numbers do I go by", the second "what have I done".
  - `tx.LastPerformances` is the session read's query and `tx.PastPerformances` progression's. They share one body, and the filter is in the count as well as the walk: a movement with only such work would otherwise walk the user's whole history.
  - A swap to a movement that counts another unit than the slot still warns, with or without sets. It is about which movement was named, not its sets.
  - An agent that forgets the sets no longer gets an error. The effect in the preview is what shows the user.
  - No migration: `performances.reason` was always nullable and nothing in the schema requires sets. The comment in `0001` that says a reason is required can't be edited; design §4 has the rule.
  - The contracts only widen. The descriptions of `reason`, `sets` and `record_workout` change, and no field does.
- **Links:** UX §3, §5.2, §5.3, §7, §8; design §4, §5.5, §7.3, §7.4, §8, §10.3, §11.2 (A17, A92, A93); decisions 0022, 0031, 0032, 0044, 0069; `docs/qa-script.md` part 12.
