# 0052 — A list of the user's movements is capped, and a query needs a word

- **Status:** accepted
- **Date:** 2026-10-24
- **Context:**
  - Design §7.2 says nothing returns the whole library and capped lists report a `total`. `list_movements` had no cap. The chaos stress test (`docs/stress-test-2026-10-24.md`, finding 11) listed 106 movements as 56 KB, all of it repeated into the conversation on every call.
  - `MatchesQuery` treats a query with no words as "match all", which is right for an omitted query. But a query with no letters or digits, such as `"💪"` or `"?!"`, has no words either, so it matched every movement and every library entry. The agent asked for something specific and got everything back, with nothing to say why.
- **Decision:**
  - **`list_movements` takes an optional `limit`, 1–100, with 50 when it is 0 or omitted** (decision 0046's reading of 0). It returns the first `limit` movements in name order, and `total` counts every match, as `search_library`'s does. A limit outside 1–100 is `invalid_input`. There is no offset: a user with more than 100 movements narrows the list with a query, which is what an agent looking for one movement does anyway.
  - **A query with no letters or digits is `invalid_input`**, in `list_movements` and `search_library` alike: `invalid_input: query: "💪" has no letters or digits to match Next: give a word from the name, or omit query`. The rule is `training.CheckQuery`. An empty query is still no query, because the field is `omitzero` and the handler can't tell `""` from absent.
- **Consequences:**
  - A call with no arguments now returns 50 movements, not all of them. The schema doesn't change shape: one optional input, and the descriptions say what `limit` and `total` mean. `TestToolContractsCompatible` passes against the baseline.
  - The manual needs no change. Its "check whether it landed" rule names `list_movements`, which still finds a movement by name with a query.
  - `hewntest.LinkMovement` checks the link by the movement's name, because a list without a query holds only the first 50. A30 expects 50 of the fixture's 105, and A71 covers the cap and the query.
- **Links:** design §7.2, §7.4, §11.2 (A30, A62, A71); `docs/stress-test-2026-10-24.md` finding 11; decisions 0037, 0046.
