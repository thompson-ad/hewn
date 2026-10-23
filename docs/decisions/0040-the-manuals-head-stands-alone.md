# 0040 — The manual's first 2,048 bytes stand alone, and point to the full text

- **Status:** accepted
- **Date:** 2026-10-23
- **Context:**
  - On 2026-10-23 Claude Code was seen passing Hewn's server instructions to the model cut at exactly 2,048 characters. Manual v1 was 3,949 bytes, so the model never saw the program format or most of the rules.
  - Step 3 adds guidance for going off-plan, keeping a session, rotations and building from the library (decisions 0038, 0039). That makes the manual longer still (v2 is 6,939 bytes).
  - `get_next_session` already returns the manual in full, even with no active program. Whether Claude.ai cuts the instructions too is not yet checked (build plan §6).
- **Decision:**
  - Manual v2 opens with one line: some hosts cut the instructions short, every `get_next_session` result holds the manual in full, and the agent reads it there before importing or building a program or recording a workout that isn't the session in context.
  - The Rules section comes next, with the confirm-before-every-write rule first and the never-advise rule second. The two moments, off-plan workouts, rotations, building and formats follow.
  - A53 keeps the pointer line and the whole confirm rule inside the first 2,048 bytes.
  - There is no `get_manual` tool. Roadmap step 2 keeps it optional.
- **Consequences:**
  - An agent whose host cuts the instructions still sees where the rest is and the rule that matters most. One read fetches everything, at no cost to hosts that pass the whole text.
  - Anything added to the manual later goes after the head, so the head doesn't push the confirm rule out. A53 fails if it would.
  - The manual can grow without a new tool. If a host turns out to drop the instructions altogether, a `get_manual` read tool stays an additive option.
- **Links:** design §8, §11.2 (A40, A53); UX §8; roadmap step 2, step 7; decisions 0015, 0016, 0038, 0039; `docs/build-plan.md`.
