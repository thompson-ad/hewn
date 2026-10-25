# 0064 — An import's unmatched names carry their candidates, with ids

- **Status:** accepted; adds `candidates` to `ImportPlan` (`import_program`'s preview and commit record) and changes one line of the manual (design §5.3, §7.3, §8)
- **Date:** 2026-10-25
- **Context:**
  - Decision 0063 put what an unmatched name most likely means after it in the import's warning, as text: "Squats (maybe Goblet Squat, Hack Squat, Barbell Back Squat)". In agent QA on that build, a fresh agent importing a 15-name YouTube split still made 15 `search_library` calls, one per name, against 21 before (`docs/stress-test-2026-10-25-novices.md`, *Status after the novice fixes*).
  - A warning carries no ids, equipment or laterality, so it can't tell the agent which entry to pass or what tells "Flat BB Bench Press" from "Decline DB Press". A full library record from a search is about 35 lines.
  - The manual sent the agent to search anyway: "The preview lists names that would become unlinked movements: search the library for them and pass resolutions, or ask the user."
- **Decision:**
  - `ImportPlan` gains `candidates`: one entry per name that matches nothing and has no resolution, in the document's order, with what `Closest` finds for it. That is `{name, movements: [{id, name}], library: [{id, name, equipment, laterality}]}`. The user's movements use the existing `MovementName`. The library's use a new `LibraryCandidate`, which holds only what tells one entry from the next: no demo link, family or caution tags.
  - The field is always present, `[]` when every name resolved, and each entry's lists are `[]` when nothing is close. A name a resolution makes unlinked on purpose (`{create: …}` with no `library_id`) isn't listed: it has been decided.
  - The warning keeps its text, since agents relay warnings to the user, and `Closest` runs once per name for both.
  - The manual's line now reads: the preview lists names that would become unlinked movements, "and its candidates give each one's closest movements and library entries with their ids: pass the one meant as a resolution, search the library only for a name whose candidates don't fit, or ask the user."
- **Consequences:**
  - A contract widening only. `TestToolContractsCompatible` passes against the untouched baseline, and the `import_program` snapshot adds one required array. The commit's record embeds the plan, so it carries the same candidates. After the commit they are what `link_movement` can link an unlinked movement to.
  - The candidates are as good as `Closest`. Ties still break by fewest words and then alphabetically, so "bench" lists Bench Supported Dips before Flat BB Bench Press, and "lunges" lists Curtsy Lunge first (stress test item 7). Up to three of each kind may be too few for a broad word, and the manual leaves the agent free to search then.
  - Roadmap step 2 isn't precluded. Its staged import can return the same plan, and its Jaccard ranking can replace `Closest`'s inside `closestCandidates` without changing the shape. A score or reason per candidate would be a new field.
  - Agent QA on this build, with the same 15-name plan as 0063's run: _(filled in below)_.
- **Links:** design §5.3, §7.3, §8; decision 0063; A81, A83; roadmap step 2 (ranked candidates); `docs/stress-test-2026-10-25-novices.md`; `docs/qa-script.md` (2026-10-25 rows).
