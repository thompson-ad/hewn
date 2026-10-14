# 0034 — A skip names the next session only when it changes

- **Status:** accepted
- **Date:** 2026-10-15
- **Context:** Decision 0028 recorded `skip_session`'s effects as built: `Skips <session>[ (<reason>)]` or `Unskips <session>`, then *always* the resulting next session. Recaps, corrections and deletes name it only when it changes (decisions 0022, 0023). 0028 noted the difference for review without changing it. In practice, skipping a later session ("I'll miss Week 2 Day 1") produced `Next session becomes Week 1 Day 1` when Week 1 Day 1 was already next, which reads as if something moved.
- **Decision:** `skip_session` uses the same rule as the other writes. After `Skips …` or `Unskips …` it adds `Next session becomes <session>` or `The program becomes complete` only when the active program's next session differs before and after. `position` in the output still always gives the next session. This supersedes the "always" in 0028's `skip_session` bullet; the rest of that bullet stands.
- **Consequences:** Every write's effects follow one rule, so an effect about the next session always means it moved. Effects are strings, so no schema changed. `docs/qa-script.md` 4.9 is unchanged: skipping the next session still names the new one.
- **Links:** design §5.6; decisions 0022, 0023, 0028.
