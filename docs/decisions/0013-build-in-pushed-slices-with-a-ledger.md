# 0013 — Step 1 is built in hour-sized slices, each a pushed green commit, tracked in a ledger

- **Status:** accepted
- **Date:** 2026-10-04
- **Context:** The build runs for hours with agents and may be interrupted at any point when credits run out. The quality of the first substrate decides how much entropy later agentic work adds. The brain's answers are the same for both: commit on every green, keep knowledge in the world, prove the seams before building on them.
- **Decision:** A walking skeleton with one tool deploys first and is called from Claude before any feature exists. Then slices of about an hour in dependency order, each: acceptance scenarios first and red, rule driven green from the inside, thin wiring, `make check`, commit, push, deploy, tick `docs/progress.md`, record shape decisions here, grow `CLAUDE.md`. One agent per phase of three or four slices. A cold session resumes at the first unticked slice.
- **Consequences:** At most about an hour of work is ever lost. Every future session starts from this guide, these records and the ledger rather than from a prompt. Three guard tests make the roadmap's rules fail the build instead of relying on memory.
- **Links:** build plan §3, §5, §6; design §11; brain `workflow-walking-skeleton`, `workflow-tdd`, `human-centered-code#knowledge-in-head-vs-world`, `full-stack-tao#culture-and-process`.
