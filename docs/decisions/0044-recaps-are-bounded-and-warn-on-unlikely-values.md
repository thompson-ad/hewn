# 0044 — Recaps are bounded and warn on unlikely values; added work needs no reason

- **Status:** accepted
- **Date:** 2026-10-24
- **Context:**
  - The chaos stress test (`docs/stress-test-2026-10-24.md`, findings 5–8) found that a one-off with no performances commits, and that a performance with 5,000 sets or a workout with 2,000 performances previews fine. A runaway agent loop could store either, and it would then ride along in every session read's `last_performances`.
  - A load of `1e300` kg, a bodyweight of 1000 kg and `performed_on: 1900-01-01` all previewed with no warning.
  - Added work against a session needed a reason. When the user said only that they "also threw in" an exercise, the agent sent `reason: preference`, which nobody had said. A one-off already made the reason optional (decision 0039).
- **Decision:**
  - A workout needs at least one performance and has at most 50 (`MaxPerformances`). A performance has at most 50 sets (`MaxSets`). Anything outside that is `invalid_input` in the house wording: `the performance has 5000 sets; the limit is 50`.
  - Unlikely values are stored with a warning: a load over 500 kg (1100 lb), a bodyweight outside 30–300 kg (66–660 lb), and a date more than a year before today. A correction that keeps its workout's date isn't warned again.
  - A reason is optional for added work everywhere, as it already was in a one-off: added work has no slot to deviate from.
- **Consequences:**
  - Refusal is kept for what can't be a real workout: an empty one, or a runaway size. A merely unlikely value warns. A warning costs nothing to ignore, and it gives the agent something to read back before the user confirms. No real recap reaches the limits: a program slot prescribes at most 20 sets.
  - Each check uses only the recap and the profile already loaded. Left out because they need more data: a load over 3× the movement's best, a date before the program was imported, and a negative load on a movement that can't be assisted.
  - The lb bounds are the kg ones rounded, so each message gives the limit it actually checked, in the value's own unit.
  - The input schemas keep their shape. Only `reason`'s description changes, so `TestToolContractsCompatible` passes against the untouched baseline. Added work against a session may now have a null reason, which outputs already allowed.
- **Links:** design §5.5, §11.2 (A17, A55, A56); `docs/stress-test-2026-10-24.md` findings 5–8; decisions 0022, 0039.
