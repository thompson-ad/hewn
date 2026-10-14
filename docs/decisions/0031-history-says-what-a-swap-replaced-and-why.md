# 0031 — History says what a swap replaced and why

- **Status:** accepted
- **Date:** 2026-10-15
- **Context:** The QA run before v0.1.0 (`docs/qa-script.md` 4.7) asked for a swapped-in movement's progression. `PastPerformance` said `status: swapped` but not what the swap replaced or why, so a fresh conversation could not tell that a Seated D-Handle Cable Row was done in place of BB Bent Over Row because the barbells were busy. The manual's rule to notice a recurring swap needs both. Both facts were already stored (`performances.prescribed_movement_id`, `performances.reason`); only the read left them out. Decision 0030 deferred this as additive.
- **Decision:** `PastPerformance` gains two fields, always present and possibly null, wherever it is returned (`get_next_session`'s `last_performances`, `get_progression`'s `performances`):
  - `prescribed: {id, name} | null`: the slot's movement when the performance was recorded, only when it was **swapped**. A performance done as prescribed would only repeat `movement`, and an added one has no slot, so both are null.
  - `reason: Reason | null`: why it was swapped or added; null when done as prescribed. Dropped performances still never appear in history.
  - `prescribed` uses the same `{id, name}` shape as `movement` (not a `MovementBrief`), so a history entry stays small. Its name is the movement's current name, as `movement`'s is.
- **Consequences:** An agent can see "done in place of BB Bent Over Row (equipment_busy)" in one read and count repeats of the same prescribed → performed swap without fetching each workout. The change is additive (roadmap §3 rules 2 and 3: two new nullable output fields; `TestToolContractsCompatible` passes against the v0.1.0 baseline). No migration. `PerformanceOut` keeps its own rule, where `prescribed` is the slot's movement for a done performance too.
- **Links:** design §7.3, §7.4; UX §5.5, §7 (same swap recurring); roadmap §3; decisions 0025, 0026, 0030; `docs/qa-script.md` 4.7.
