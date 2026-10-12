# 0028 — Reconciled: phase decisions that changed a rule but had no record

- **Status:** accepted
- **Date:** 2026-10-12
- **Context:** T4 checked `docs/decisions/` against every `decisions_made` entry in the phase reports for K, A, W and T. K's are in 0017–0020, W's in 0022–0024, T's in 0025–0027, and most of A's in 0021. A few of A's entries changed a rule the design was silent on but were written only into the A4 report, because A4 added no record of its own. Records are frozen, so this one adds them rather than editing 0021.
- **Decision:** These are part of the as-built contract:
  - **Week notes.** Any non-blank, non-table line between a week header and its first day header is a week note, including a heading that is neither a week nor a day header; wrapping `_` and `*` are stripped and the notes are joined with newlines.
  - **`get_program`.** Asking for a `week` the active program does not have is `not_found` on `week`, naming how many weeks it has; a negative week is `invalid_input`.
  - **`skip_session`** (A4). `skipped` is a nullable boolean, so an absent value means true and an explicit false is told apart. `reason` is trimmed, empty means none, at most 500 characters, and is not stored when unskipping. The record's `status` is recomputed after the change (`skipped`, or `pending` once unskipped). The effects are `Skips <session>[ (<reason>)]` or `Unskips <session>`, then always the resulting next session: `Next session becomes <session>` or `The program becomes complete`.
  - **The library.** Loading also checks that `movement_count`, when present, equals the number of entries.
- **Consequences:** Every rule the phases decided where the design was silent now has a record: 0017–0028 together with the design are the step 1 contract the review phase checks against. The skip effects always name the next session, even when it does not change; recaps and deletes name it only when it changes (0022, 0023). That difference is as built and is noted for review rather than changed here.
- **Links:** design §5.2, §5.4, §5.6, §5.8, §7.4; decisions 0021–0027; build plan §5 T4, §7.
