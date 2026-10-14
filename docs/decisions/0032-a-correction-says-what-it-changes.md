# 0032 — A correction's effects say what it changes, and only that

- **Status:** accepted
- **Date:** 2026-10-15
- **Context:** `update_workout` planned its effects as `record_workout` does, so a correction of one bench set (`docs/qa-script.md` 4.6) restated every swap, drop, addition and the bodyweight of the stored workout (`Swaps slot 2 …`, `Drops slot 6 …`, `Records bodyweight 82.5 kg`) and never said which set changed. The user confirming the preview had to find the change in the record themselves. Decision 0029 had added the two effects a correction could hide (a changed date, a removed bodyweight); decision 0030 deferred the rest as additive.
- **Decision:** An update that stays in the same session compares the recap with the stored workout and says what differs, in this order after `Updates workout <id>: …`:
  - `Changes the date from <old> to <new>` (0029), `Changes the gym from <old> to <new>`, and `Adds a note to the workout` / `Changes the workout's note` / `Removes the workout's note`.
  - One effect per slot that changes, in the recap's order: `Changes slot <n> <document name>: <change>, <change>…`. A change is what was done (`done`, `swapped for <movement> (<reason>)`, `dropped (<reason>)`) as `<old> → <new>`; then, when the same movement was done before and after, each set by position: `set 3 8 → 7` (reps or seconds only, seconds as `45 s`), `set 1 20 kg → 22.5 kg` (load only, `no load` when none), `set 1 left 10 at 20 kg → right 10 at 20 kg` (anything else), `adds set 4 6 at 80 kg`, `removes set 3 (7 at 10 kg)`; then `note added`, `note changed` or `note removed` (for a set, `set 3 note added`).
  - An added performance is matched to a stored one of the same movement: `Changes added Plank: added (preference) → added (other), …`; one with no match is `Adds <movement> (<reason>)` as in a recap, and a stored one left unmatched is `Removes added <movement> (<reason>)`.
  - `Creates movement …` as before.
  - The bodyweight: `Records bodyweight <v>` when there was none, `Changes bodyweight from <old> to <new>`, `Removes the bodyweight recorded with it (<old>)` (0029), or, when it is the same, `Keeps bodyweight <v>` last, so the user sees it survived.
  - When nothing differs: `Changes nothing: the recap matches the stored workout` (before any `Keeps bodyweight`).
  - An update that moves the workout to another session keeps the recap's effects (`Moves it from …`, `Completes …`, every swap, drop and addition), because the slots it would compare against belong to a different session.
  - Notes are never quoted in effects; the record beside them shows the text.
- **Consequences:** The preview of a correction reads as the correction the user asked for, and an agent that rebuilt a recap wrongly shows it as an unexpected change instead of hiding it in a restatement. Effects are strings, so no schema changed. `training.Recap.Replacing` is now the whole stored workout, which the handler already loaded.
- **Links:** UX §5.4; design §5.5, §6; decisions 0023, 0029, 0030; `docs/qa-script.md` 4.6.
