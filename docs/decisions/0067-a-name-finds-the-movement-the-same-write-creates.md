# 0067 — A name finds the movement the same write creates

- **Status:** accepted; extends the resolution order of design §5.1
- **Date:** 2026-12-27
- **Context:**
  - A write could create a movement but not refer to it by name. A user who pushed a sled twice in one workout had "Sled Push" created for the first performance and refused for the second: *matches none of your movements and no library entry*. An import had the same gap between its names.
  - A name the library also has failed differently. With an unlinked "Pull Up" created, `{name: "Pull Up"}` meant the library's entry, and the write was a `conflict` whose hint said to refer to it by the same name, which the agent had just done.
  - Recaps and imports each kept their own copy of the rules for new movements: sharing them, and refusing a name the user already has. Decision 0029 was one copy catching up with the other.
- **Decision:**
  - **The order.** A `{name}` means the user's movement with that name or alias, then a planned movement with that name, then the library's entry. The user's own come first because a name that has history must keep meaning it. A planned movement comes before the library because the agent has just said, in this write, what the name means.
  - **Position doesn't matter.** Every creation in the write is known before any name is settled. An import's order is the document's, which the agent can't change, and a rule that depended on order would make the same resolutions work for one document and fail for another. Movements are still created in the order they are first referred to.
  - **What counts as planned.** What a `{create}` makes, and in an import the unlinked movement each unmatched, unresolved document name becomes. Only the movement's own name counts, not the aliases the import will add, so two unknown names that point at each other are still refused.
  - **A creation that is itself an error plans nothing.** Errors come in the order they always did, so a name before a malformed `{create}` is still reported first, as matching nothing.
  - **One module.** `training/planned.go` settles references, shares planned movements, checks an import's new names and aliases against each other, and gives a target its stored id. The check that a new movement can't take a used name is once, in `Resolve`. Callers say what an unknown name means (an import creates it, a recap refuses it), and word the errors for a name that is unresolved, already used, or created twice differently.
- **Consequences:**
  - Two different creations with one name are still a `conflict`. Variants of one library entry stay separate (decision 0021): "Paused Pull Up" linked to the library's Pull Up is not what "Pull Up" means.
  - A document name that means a movement another name's resolution creates counts and is listed as if both names repeated the `{create}`: it is not among the unmatched names, so it has no candidates and no warning.
  - The contract keeps its shape; the description of a movement's `name` changes in the `import_program`, `record_workout` and `update_workout` snapshots.
- **Links:** design §3, §5.1, §5.3, §5.5; decisions 0021, 0029; A85, A86.
