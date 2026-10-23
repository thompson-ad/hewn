# 0038 — The agent may build a program or a one-off from the library when asked; Hewn never generates one or prescribes a load

- **Status:** accepted
- **Date:** 2026-10-23
- **Context:**
  - UX §10 and roadmap §5 listed program generation as something Hewn will not do, and roadmap §6 positioned Hewn as "not for writing programs".
  - On 2026-10-23 the owner asked for a third way to start tracking: ask for a program, or a one-off workout, built only from the existing library, for strength and hypertrophy only.
  - The library was designed for this. Every entry carries movement pattern, primary muscles, mechanic, rep-range fit, fatigue cost and caution tags, and `search_library` already filters by pattern, family and equipment.
  - The import path already previews a program and lists any name that would become an unlinked movement.
- **Decision:**
  - The agent builds, under the manual's rules, and only when asked: strength and hypertrophy only, library names only, the profile's equipment, injuries and standing rules respected, sets × rep or seconds ranges, never loads.
  - A program goes through `import_program` (a rotation unless the user asks for a number of weeks). A one-off is shown in chat with the last performance per movement and logged as a one-off afterwards.
  - The server gains nothing for this. "Library only" is a manual rule backed by the preview's unlinked list, not a server-enforced flag.
- **Consequences:**
  - Hewn stays a store: no generator, no load targets, no progression. "The app never advises" still holds; the agent advises because the user asked.
  - A wrong pick is visible in the preview before anything is written, and the user can ask for changes.
  - What gets built depends on the manual reaching the agent. Some hosts cut the server instructions at 2,048 characters, so manual v2 points to the full text in `get_next_session` (design §8, A53).
  - The roadmap §6 positioning drops "writing programs" from "not for" and adds "running or conditioning".
  - A server-side `library_only` import flag stays possible later as an optional input if the manual rule proves weak.
- **Links:** UX §2, §5.8, §8, §10; design §0.4, §8, §12; roadmap step 3, §5, §6; decisions 0003, 0015, 0039; `docs/build-plan.md`.
