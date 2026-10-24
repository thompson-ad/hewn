# 0060 — The movement list pages with an offset, and a one-off is a duplicate only when it shares a movement

- **Status:** accepted; narrows the one-off duplicate warning (design §5.5, A47) and widens `list_movements` (0052)
- **Date:** 2026-10-24
- **Context:**
  - The hardening run's agent-QA judge (`docs/qa-script.md` part 9, run of 2026-10-24) found two things the tools invited.
  - `list_movements` caps a page at 100 (0052) with no way to read past it, so "list all my movements" can't be answered for an account with more. The reference program alone makes 105. The agent guessed word queries to find the rest.
  - The one-off duplicate warning fired for any other one-off on the same date, whatever it held. A pull-up one-off then a dips one-off warned "this may be a duplicate", and the agent relayed it every time.
- **Decision:**
  - `list_movements` takes an optional `offset`: how many of the matching movements to skip, in name order. 0 or omitted is none. An offset past the matches is an empty page that still gives the total. A negative one is `invalid_input`, with a hint saying what it takes. That's the simplest way through a capped list, and it needs no cursor or state.
  - A one-off on the same date is a possible duplicate only if it shares a performed movement with this one. The warning's text is unchanged, and so is its count and latest id when there are several (F3). A movement the recap would create can't be in an earlier workout, so it never matches.
  - The duplicate warning for a workout against the same session on the same date is unchanged: the session itself is what it shares.
- **Consequences:**
  - The contract only widens: one optional input and a description, and `TestToolContractsCompatible` passes against the untouched baseline.
  - `OneOffWorkouts` loads each one-off's movement ids with a subquery (`json_group_array`), one indexed lookup per one-off.
  - A real duplicate is still caught, because a one-off logged twice shares all its movements. Two different one-offs on the same day no longer raise noise the user has to read past.
  - A47's second one-off, of a different movement, now has no warning. Its third and fourth, of the same movement, carry the single and the counted warning.
  - QA part 9's Expects for 9.4, 9.6 and 9.7 now accept the agent's reasonable alternatives the judge noted, and 9.10 lets the agent page with `offset`.
- **Links:** design §5.5, §7.4, §11.2 (A47, A78); decisions 0052, 0044; `docs/qa-script.md` part 9; `docs/stress-test-2026-10-24.md` findings 5 and 11.
