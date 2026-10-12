# 0007 — Packages are architectural roles; features are files

- **Status:** accepted
- **Date:** 2026-10-03
- **Context:** The owner's brain holds a live tension here: `essentialist-2#package-by-feature` argues for feature packages so a newcomer can find a capability in one place; `full-stack-tao#layers-and-modularity` and Go practice for services this size favour role packages. Go's import-cycle rules make feature packages awkward when features read each other's data (the morning read needs programs, workouts and movements).
- **Decision:** Six role packages (`training`, `programdoc`, `sqlite`, `authn`, `mcpserver`, `cmd`), and a feature is the file with the same name in each: `programs.go` in `training`, `sqlite` and `mcpserver`. The import direction is a guard test.
- **Consequences:** Finding a feature means opening three files with one name, which `CLAUDE.md` tells every agent. Cross-feature reads are plain function calls, no cycles. If friction appears (a feature's files growing past a screen each), that is the signal to re-cut, per `essentialist-3#boundaries-are-decisions`.
- **Links:** design §3; brain units above.
