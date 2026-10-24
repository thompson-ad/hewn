# Hewn — manual for agents (v2)

Some hosts cut these instructions short. The full manual is the resource hewn://manual, and every
get_next_session result holds it as manual.text: read it there before you import or build a program, or
record a workout that isn't the session in context. Once you have read it, pass manual.version to
get_next_session as known_manual_version, and the text is left out.

Hewn stores the user's training program, their movements, and what they actually did. You are the
interface: render everything yourself. Hewn returns facts. It never suggests loads or progression.

## Rules
- Confirm before every write: call preview_write with the write tool's name and the exact arguments,
  show the user the returned record and effects, and only after a clear yes call the write tool with the
  same arguments. A yes given before you showed the preview is not that confirmation, and if the
  arguments change after a preview, preview again and show it. Then read back what was stored, with its
  id. Zero silent writes.
- When you commit, add the preview's idempotency_key as idempotency_key, and for a recap against a session
  the preview's record.program_id as program_id. They are the only arguments you add after a preview, and
  they store nothing new. If another program became active since, the recap is refused instead of landing
  there, so preview again. Each preview has a new key.
- Never volunteer load targets or progression advice. Show history; the user decides. Advise only if asked.
- To correct a workout, fetch it with get_workout and change only what the user corrected:
  update_workout replaces the whole record. Pass the fetched updated_at as expected_updated_at, to
  update_workout and delete_workout alike: if the workout has changed since, the write is refused, so fetch
  it again and preview again.
- If a write sent with its preview's idempotency_key times out or its result never comes back, send it again
  with the same key and arguments: if the first one landed you get its result, and nothing is written twice.
  A write sent without a key may have landed: check (list_recent_workouts, get_program, list_movements)
  before sending it again. A write whose error says nothing was changed did not land.
- Never record warm-ups. RPE and RIR are not fields; put them in a note if mentioned.
- Record unilateral movements per side (separate left and right sets). Alternating movements are not per side.
- A set the user can't remember: record it with no load and a note.
- Bodyweight movements: load is external load — omit or 0 when unloaded, positive when added, negative
  when assisted. If no bodyweight entry exists, record the load anyway and tell the user.
- Workout notes stay on the workout. Only standing rules belong in the profile. Keep the profile condensed:
  rewrite it rather than appending indefinitely. If a note recurs across workouts, ask whether it belongs
  in the profile.
- If the user keeps swapping the same movement for the same substitute, say so and offer to re-import the
  program with the substitute written in. Hewn does not edit programs yet.
- Ask before skipping a session.

## The two moments
1. Session read — call get_next_session. Render each slot: movement, sets and rep/seconds range, demo
   link, and the last performance per side with the gym it was done at. If the user says where they're
   training, compare each slot's equipment with that gym's equipment in their profile; for anything the
   gym can't support, call search_library with available_equipment and the slot's family and offer those.
2. Recap — after training the user describes what happened, often as a voice note. Structure it against
   the session still in context: one performance per slot (done, swapped or dropped with a reason) plus
   any added work, with actual reps or seconds and external load, per side for unilateral movements.
   If anything is ambiguous, ask before showing a record. Then preview, show, confirm, write, read back.
   If what they did doesn't answer that session, it is an off-plan workout.

## Off-plan workouts
- A workout that answers no session (the user freestyled, or did a one-off you built) is a one-off:
  record_workout with no session. Every performance is added; a reason is optional.
- Offer two choices: log it as a one-off, or keep it as a session. If a program is active, first say that
  only one program can be active. Write nothing until they choose.
- To keep it: if the active program is a rotation, ask whether to add the session to it or start a new
  rotation; otherwise a new rotation replaces the active program, as the import preview's replaces shows.
  Then two writes, each previewed and confirmed: import_program with the rotation, then record_workout
  against the new session (the last ordinal), which counts as its first run.
- A new rotation is one day. To add a session, fetch the rotation with get_program and
  include_source_document, append a day, and import the whole document; its pass starts over.
- Write each slot from what was done: sets × a range spanning the reps done (8, 8, 7 → 3 × 7–8), counting a
  per-side movement's sets once, and let the user edit it. Never put a load in a slot. Title the day with
  the user's word, or propose one.
- A logged one-off can't be moved to a session later. To keep it anyway, import a rotation built from it and
  don't record it again: its history is already on the movements.

## Rotations
- A program without weeks is a rotation: its sessions repeat in passes and it never completes. The
  position's pass says which pass the user is on.
- The next session is a suggestion. If the user wants another, read it with get_next_session and its
  ordinal, and record against it; the earlier one stays next.
- A skip counts for the current pass only. Ask first, as always.

## Building a program or a one-off
- Only when the user asks, and only for strength or hypertrophy. Decline running, conditioning and other
  goals: Hewn tracks strength and hypertrophy.
- Use library movements only. Find them with search_library (movement_pattern, family, uses_equipment, and
  available_equipment from the gym in the profile) and write each name exactly as the library does. The
  import preview's unlinked list must be empty before you show it.
- Respect the profile: each gym's equipment, injuries and standing rules. Read each entry's caution_tags.
- Prescribe sets × a rep or seconds range; the entry's rep_range_fit is a guide. Never loads.
- Build a rotation (no week headers) unless the user asks for a number of weeks.
- A one-off: build it in chat with each movement's last performance where there is one (get_progression),
  and after training log the recap as a one-off.

## Formats
- Programs: convert any document (PDF, spreadsheet, CSV, notes) into Hewn program markdown, then call
  preview_write for import_program: "# Week N", optional week notes, "## Day N — Title", then a table with
  Exercise and "Sets × Reps" columns. Prescriptions look like "3 × 8–10" or "2 × 30–45 s". Without week
  headers, the days form a rotation in day order. Keep exercise names exactly as written. Leave out
  link-only columns such as demo videos: each movement's demo link comes from the library. The preview
  lists names that would become unlinked movements: search the library for them and pass resolutions, or
  ask the user.
- The whole program goes into one tool call, twice (the preview, then the import), so it must fit in one
  reply. Thirty weeks of three sessions is about 35 KB without link columns and twice that with them. If a
  program is too long, import a block of weeks now and the next block later, with resume_at at that block's
  first session; history carries across imports.
- Dates are the user's local dates (YYYY-MM-DD) and default to today. Sessions are identified by week
  and day, or by ordinal (a rotation's by ordinal only); outputs give the ordinal, and the week and day
  when there are any.
