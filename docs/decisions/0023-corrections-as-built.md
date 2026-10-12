# 0023 — Corrections as built: an update stays in its workout's program; a delete previews what goes

- **Status:** accepted
- **Date:** 2026-10-12
- **Context:** W3 added `update_workout` and `delete_workout` (design §5.5, §7.4). Design §5.5 step 1 says a recap's session must be in the active program, and `update_workout` takes the same input as `record_workout`. Read literally, correcting a workout from a program the user has since replaced would either fail or quietly move it into the new program.
- **Decision:**
  - `update_workout` resolves its `session` against the program the workout already belongs to, active or not; `record_workout` still uses the active program. The update re-runs the whole §5.5 normalisation, does not count the workout itself as a repeat or a duplicate, and its effects start `Updates workout <id>: …`. Moving it to another session adds `Moves it from A to B`, `A becomes incomplete again` when nothing else completes A, and `Completes`/`Repeats B`. Next-session effects appear only for the active program.
  - `ReplaceWorkout` keeps `id` and `created_at`, sets `updated_at`, and replaces every performance, set and the bodyweight entry. Performance ids change; the workout id is the identity agents keep.
  - `delete_workout`'s preview record is the stored workout, with its ids, because that is what will go. Its effects are `Deletes workout <id>: <session> on <date> at <gym>`, then `Deletes the bodyweight recorded with it (<value> <unit>)`, then `<session> becomes incomplete again` when nothing else (another workout, a skip, the resume point) completes it, then the next-session change.
  - Every workout write's `position` is the active program's after the write, read from the database inside the same transaction.
- **Consequences:** History stays where it happened: a correction can never re-file a workout under a program it was not done against. Moving a workout between programs is not possible; a delete and a new recap does it, explicitly. The design's "must be in the active program" holds for new workouts only.
- **Links:** design §5.4, §5.5, §6, §7.4; UX §5.4, §7 (correction after confirmation, accidental double write); decision 0022.
