# 0025 — Session read as built: what a status means, what counts as history, and in what order

- **Status:** accepted
- **Date:** 2026-10-12
- **Context:** T1 added `get_next_session` (design §7.4, UX §5.2). The design fixes its shape but is silent on a requested session when there is no program or the program is complete, on what `times_completed` counts, on which performances are a movement's history and how ties are ordered, and on the manual's `version`.
- **Decision:**
  - `status` is `ok` whenever a session is returned, including a session asked for by `session` in a complete program. `program_complete` means no session was asked for and none is next. Without an active program the status is `no_active_program` whether or not a session was asked for: it is a state, not an error. `program`, `position` and `session` are null exactly when the design says, and `profile`, `manual` and `bodyweight` come back in every status.
  - `completed` follows position (a workout, a skip, or before the resume point); `times_completed` counts only workouts against the session, so a skipped or `before_resume` session is completed zero times.
  - A slot's `last_performances` are every performance whose performed movement is the slot's movement, in any program: `done`, a `swapped` performance that brought this movement in, or `added`. Dropped performances have no performed movement and never appear. Newest first by the workout's `performed_on`, then the workout's `created_at`, then its id, then later in the workout first. `history` is 1–5 (default 2); anything else is `invalid_input` on `history`, checked by the handler because the schema carries no bounds.
  - The latest bodyweight is ordered by `measured_on`, then `created_at`, then id, and keeps its own unit.
  - `manual.version` is `v1`, the version in the manual's title; a test keeps the two in step. Its `text` is the server instructions byte for byte.
  - New vocabulary in `training`: `PastPerformance` with `MovementName {id, name}` (design §7.3), `BodyweightEntry {value, unit, measured_on}`, `SessionDetail` (a `SessionOut` plus `week_title`, `week_notes`, `completed`, `times_completed`, `slots`) and `ReadStatus`.
- **Consequences:** An agent can read any session of a finished program, for example to repeat one, without a special case. History is about the movement, not the slot, so a substitute's work shows wherever that movement is prescribed, which is what a swap means to the user. `get_progression` (T2) reuses the same query and `PastPerformance`.
- **Links:** design §5.4, §5.7, §7.3, §7.4, §8; UX §5.2, §6, §7 (Two gyms, Unilateral movement); roadmap §3 rule 3.
