# 0008 — Pure rules in `training` take `now`; the shell does I/O

- **Status:** accepted
- **Date:** 2026-10-03
- **Context:** Most of Hewn's defects will live in rules: recap normalisation, name resolution, position. Rules tangled with SQL or HTTP cannot be tested without dragging infrastructure along, and the brain's highest-value test is the fast unit test on core code.
- **Decision:** Every product rule is a pure function in `training`: inputs are snapshots loaded by `sqlite` plus `now`; outputs are decisions, normalised records or `*training.Error`. Handlers are thin: load → rule → save → shape. `training` imports only the standard library, enforced by a guard test.
- **Consequences:** The deepest tests in the codebase are plain tables with no database. `preview_write` falls out for free: it runs the same rule on a read snapshot. Any logic that needs I/O is a sign it belongs in the shell.
- **Links:** design §3, §5; brain `essentialist-2#high-value-unit-tests`, `full-stack-tao#layers-and-modularity`.
