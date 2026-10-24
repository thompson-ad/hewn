# 0048 — A correction or a delete may name the version it was made from

- **Status:** accepted
- **Date:** 2026-10-24
- **Context:**
  - The chaos stress test (`docs/stress-test-2026-10-24.md`, tool definitions item 4) committed a stale correction after another device had changed the workout's gym. `update_workout` replaces the whole record (decision 0023), so it silently reverted that edit, and the echo said so only as one effect line.
  - The report suggested an optional `updated_at` on `WorkoutOut` and an `if_unchanged_since` input. `WorkoutOut` has carried `updated_at` since decision 0022, present wherever a stored workout is returned and absent in a preview of a new one, so only the input was missing.
- **Decision:**
  - `update_workout` and `delete_workout` take an optional `expected_updated_at`: the workout's `updated_at` as `get_workout` returned it. `delete_workout` gets its own input type for it, so `get_workout`'s input doesn't change.
  - When it is given and differs from the stored `updated_at`: `conflict: expected_updated_at: wo_… was last changed at <stored>, not <expected>. Nothing was changed. Next: get_workout shows it now; preview the correction again` (for a delete, *preview the delete again*). It is checked right after the workout is loaded, in the preview and the commit, by `training.CheckUnchanged`.
  - It is compared as an instant: any RFC 3339 offset is accepted and normalised to the stored form, with fractions of a second dropped as stored timestamps drop them. Anything else is `invalid_input` with the hint *pass the workout's updated_at as get_workout returns it*.
  - The manual's correction rule says to pass the fetched `updated_at` as `expected_updated_at` to both writes, and to fetch and preview again when refused. Unlike decision 0047's `program_id`, it goes into the preview's arguments too, since the agent has it from `get_workout` before it previews.
- **Consequences:**
  - A stale correction or delete is refused, and the edit made elsewhere stays. Without the field nothing changes.
  - `updated_at` has whole seconds, so two writes within one second are one version. People don't correct a workout twice in a second.
  - A correction re-sent with the same `expected_updated_at` after it landed is refused as a conflict, because the first one moved `updated_at` on. It still changes nothing further, so `update_workout` stays idempotent (decision 0045), and the conflict's time is the one the first write stored.
  - The output keeps its shape, and only `updated_at`'s description changes. Two inputs are added, and `TestToolContractsCompatible` passes against the untouched baseline.
- **Links:** design §5.5, §6, §7.2, §7.3, §7.4, §8, §11.2 (A65); `docs/stress-test-2026-10-24.md`, tool definitions item 4; decisions 0022, 0023, 0045, 0047.
