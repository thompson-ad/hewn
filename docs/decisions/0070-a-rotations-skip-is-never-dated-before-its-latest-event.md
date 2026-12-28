# 0070 — A rotation's skip is never dated before its latest event

- **Status:** accepted; extends the skip's date in design §5.6
- **Date:** 2026-12-27
- **Context:**
  - A rotation's passes are walked from its events in date order (design §5.4), and a skip was dated today in the profile's timezone. When the timezone moves west after a workout, today can be the day before that workout, and the skip was walked in an earlier pass.
  - With three sessions done on 13 October and the profile then moved to Los Angeles, where it was still 12 October, skipping Session 1 reported success and moved nothing. Skipping it again stored another row, and unskipping it was `not_found`. It lasted until the local date caught up.
- **Decision:**
  - A rotation's skip is dated today in the profile's timezone, or the date of the rotation's latest event (workout or skip) when that is later. Events on one date go by when they were made, so the skip is walked last and counts for the current pass.
  - The skip is not refused. A refusal would leave the user nothing to do but wait for the date.
- **Consequences:**
  - `skipped_on` is not always today. It is only used to order events, and no tool returns it.
  - The comment on `skipped_on` in migration `0003` still says today, because migrations are immutable. Design §5.6 has the rule.
  - Skips already stored with an earlier date stay as they are: nothing repairs data outside the tools (decision 0014).
  - A workout keeps the day the user trained as its `performed_on`, even when that falls in an earlier pass.
  - A workout made after such a skip, but before the local date catches up, is walked before it. In a two-session rotation with Session 1 done on 13 October, skipping Session 2 from Los Angeles finishes pass 1; training Session 1 again that day, 12 October there, then lands in pass 1 as a repeat, so pass 2 stays empty and Session 1 stays next. With the skip dated today that workout counted for pass 2. A workout made after workouts dated ahead already behaves this way; changing it means changing how workouts are ordered.
- **Links:** design §5.4, §5.6; decisions 0014, 0041; A51.
