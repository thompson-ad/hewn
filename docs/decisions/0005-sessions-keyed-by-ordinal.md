# 0005 — Sessions are keyed by ordinal; week and day are labels

- **Status:** accepted
- **Date:** 2026-10-03
- **Context:** The UX spec speaks of "Week 3 Day 2" and rev 2.1 made `(week, day)` the composite key of sessions, slots, skips and workouts. "Track any program" includes A/B rotations and splits with no weeks; changing a composite key later touches four tables and every tool.
- **Decision:** Sessions are identified by `(program_id, ordinal)`, 1..N in program order. `week` and `day` are nullable label columns with a unique index. `SessionRef` accepts `{ordinal}` or `{week, day}`; every output returns `SessionOut` with all three.
- **Consequences:** Programs without weeks (roadmap step 6) need no schema or contract change. Agents can still speak in weeks and days. Effects render `Week 3 Day 2` when labels exist and `Session 8` otherwise.
- **Links:** design §4, §5.4, §7.3; roadmap step 6; UX §6, §9.
