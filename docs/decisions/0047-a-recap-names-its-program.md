# 0047 — A recap may name its program, and is refused once another is active

- **Status:** accepted
- **Date:** 2026-10-24
- **Context:**
  - The chaos stress test (`docs/stress-test-2026-10-24.md`, finding 2) found that `session: {ordinal: 1}` means ordinal 1 of whichever program is active when the commit lands. In a storm of 20 imports and 40 recaps, 21 identical recaps committed against different programs. A recap previewed on the phone and confirmed after a re-import on the desktop lands on the new program, and only an agent that diffs the echo's effects against the preview notices.
  - The preview binds nothing (decision 0004), and the preview's record already carries `program_id`.
- **Decision:**
  - `WorkoutIn` gains an optional `program_id` (`prg_…`), so `record_workout` and `update_workout` both take it.
  - On a new workout it must be the active program. Another is `conflict: program_id: the active program is now "<title>" (<id>), not <id>. Nothing was changed. Next: preview again`. It is checked before the session is found, so a session the new program lacks reads as this conflict rather than as `not_found`.
  - On a correction it must be the workout's own program, active or not (decision 0023). Another is `invalid_input`, naming the workout's program. On a one-off, or a one-off's correction, it is `invalid_input`: a one-off answers no session, so it has no program. An id of another kind is `invalid_input` from `CheckID`.
  - The check is in `PlanWorkout`, so the preview and the commit say the same.
  - The manual: commit a recap against a session with the preview's `record.program_id` added as `program_id`. It is the one argument the agent adds after a preview. It can refuse the write but never changes what is stored, so the user's yes to the preview still covers the commit (decision 0030).
- **Consequences:**
  - The stale-preview race becomes a refusal that says what is active now, and the agent previews again. Without `program_id` nothing changes, so earlier agents and hosts behave as before.
  - The given id isn't looked up. Only the active program's title is named, so another user's program id comes back as "not <id>" and reveals nothing.
  - It binds the program, not the program's state. A re-import of the same document makes a new program, so it refuses too, which is right because the session's slots may differ. A change within the program between preview and commit (another workout, a skip) is not refused; the echo's effects show it, as before.
  - One optional input on two tools. The snapshots change, and `TestToolContractsCompatible` passes against the untouched baseline.
- **Links:** design §5.5, §6, §7.3, §8, §11.2 (A64); `docs/stress-test-2026-10-24.md` finding 2; decisions 0004, 0023, 0030.
