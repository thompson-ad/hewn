# 0046 — Inputs mean what they say: a mode only with a body, and a 0 that numbers from 1 is not absent

- **Status:** accepted
- **Date:** 2026-10-24
- **Context:**
  - The chaos stress test (`docs/stress-test-2026-10-24.md`, findings 8 and 9) found two inputs that made an agent invent or misread data.
  - `update_profile` required `mode` even to change only the timezone, so the agent sent `{mode: "append", body: null, timezone: …}`: a mode nobody chose.
  - Every optional integer is `omitzero`, so a 0 is indistinguishable from a field left out. `slot: 0` was told "a done performance needs the slot it answers", `session: {ordinal: 0}` "give ordinal, or week and day", and `{week: 0, day: 1}` "week and day go together". In each case the agent had given the field and was told it hadn't.
  - Making those fields pointers would let 0 through to the rules, but it retypes them (`integer` → `["null", "integer"]`), which `TestToolContractsCompatible` refuses after `v0.1.0`. A `minimum: 1` keyword would need the argument check to explain a keyword it doesn't know (decision 0037).
- **Decision:**
  - `update_profile`'s `mode` is optional. It is needed only with a body: without one, only the units and timezone change. A body without a mode is `invalid_input: mode: give replace or append with a body`, and a call with nothing to change is `invalid_input` on `arguments`. Dropping a required input widens the contract, which the guard allows.
  - The argument check, after the schema has accepted a call, refuses an explicit 0 where numbering starts at 1: a `SessionRef`'s `ordinal`, `week` and `day`, wherever one appears (`session`, `resume_at`), and a performance's `slot`. `invalid_input: performances[0].slot: slots start at 1, not 0 Next: …`. It runs in `inputSchema.check`, so a call and its preview say the same, and beside `explain`, not in it, so `FuzzExplainAgreesWithTheValidator` still holds.
  - Where 0 has always meant the default (`history`, every `limit`, `get_program`'s `week`), it keeps that meaning. Refusing it would turn calls that work today into errors. Each of those fields' descriptions now says `0 or omitted: …`, and the one-based fields' say `from 1`.
- **Consequences:**
  - An agent can set the timezone without choosing a mode, and a 0 it sends is answered as a 0.
  - The input schemas keep their types. The snapshots change by descriptions and by `mode` leaving `required`, and `TestToolContractsCompatible` passes against the untouched baseline.
  - A one-based field is recognised by its place: a `SessionRef`'s three fields and any `slot`. A new input numbered from 1 under another name needs a line in `fromOne`.
  - A `slot: 0` on an added performance, which used to pass as absent, is now refused. No real recap sends it.
- **Links:** design §5.6, §7.2, §7.3, §7.4, §11.2 (A61, A62); `docs/stress-test-2026-10-24.md` findings 8 and 9; decisions 0024, 0037.
