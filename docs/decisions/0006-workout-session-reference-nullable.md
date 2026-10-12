# 0006 — A workout's session reference is nullable from day one

- **Status:** accepted
- **Date:** 2026-10-03
- **Context:** Step 1 requires every workout to answer a session of the active program. The vision includes workouts composed on the fly in chat with no program. In a STRICT SQLite table, relaxing `NOT NULL` later means rebuilding the table and its indexes.
- **Decision:** `workouts.program_id` and `workouts.ordinal` are nullable with a CHECK that both or neither are set; the composite foreign key is skipped by SQLite while either is NULL. Step 1 tools still require a session. `WorkoutOut.session` and `PastPerformance.session` are typed nullable and are never null in step 1.
- **Consequences:** Roadmap step 3 is a relaxed input and no schema change. Agents see a nullable field that is always set until then.
- **Links:** design §4, §7.3; roadmap step 3.
