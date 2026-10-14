# 0033 — A planned movement's id stays an empty string, and an output that was always present stays so

- **Status:** accepted
- **Date:** 2026-10-15
- **Context:** In a `record_workout` or `update_workout` preview, a movement the write would create (a `{create}`, or a `{name}` planned from the library) has no id yet, so its `MovementBrief.id` is `""`. Decision 0030 deferred making it absent or null, if the contract rules allow it. They do not. `MovementBrief` is one shared type, returned by nine tools: `delete_workout`, `get_next_session`, `get_program`, `get_progression`, `get_workout`, `link_movement`, `list_movements`, `record_workout` and `update_workout`. Design §7.3 gives `id: ID`: always present and never null.
  - **Null** needs `id` widened to `string | null`. Roadmap §3 rule 2 allows widening to nullable only "where the design already said it may be null", and it did not. Every client would also have to handle a null id from every one of those tools, although only a preview can produce one.
  - **Absent** (`omitzero`) takes `id` out of the output schemas' `required` in 13 places across those tools. A typed client then sees `id?: string`, a field it can no longer rely on. That breaks rule 2 ("never remove or retype a field") and rule 3 (the vocabulary never loses a field). `TestToolContractsCompatible` did not compare output `required`, so it would have let this through.
  - **Preview only.** `preview_write`'s `record` is an untyped object, so only the preview could drop the key. But the preview record would then differ in shape from the committed record it shows ahead of time, and only by special-case marshalling of a shared type.
- **Decision:**
  - The id stays `""`. The field's schema description now says so: *the movement's id; empty only in a preview, for a movement the write would create*. The `Creates movement …` effect already names the movement, and the commit's echo carries the new id.
  - The guard now enforces the rule it missed. For outputs, a property that the baseline listed as `required` and that still exists must stay `required` (*… is no longer always present*). `TestToolContractsCompatibleCatchesBreaks` has the case. The v0.1.0 baseline passes it unchanged.
  - A23 asserts that the previewed `id` is present and `""`.
- **Consequences:** Every consumer of `MovementBrief` keeps a non-null string id. An agent tells a planned movement by its empty id or its `Creates movement` effect. If a later step needs a real "planned" marker, it is a new optional field (for example `planned?: true`), never a retyped `id`. Contract changes that make an output optional now fail the build instead of depending on review.
- **Links:** roadmap §3; design §6, §7.2, §7.3, §11.3; decisions 0004, 0027, 0030.
