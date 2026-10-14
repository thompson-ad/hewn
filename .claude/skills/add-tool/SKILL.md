---
name: add-tool
description: Add or change an MCP tool in Hewn, from acceptance scenario to deployed commit, in the slice loop the build uses. Use when a task adds a tool, changes a tool's contract or snapshot, or touches a feature's rule, queries or handler across internal/training, internal/sqlite and internal/mcpserver.
---

# Add or change a tool

The contract is `docs/system-design.md` §7.4: name, kind, inputs, outputs, description. Don't improvise any of them. Before changing a shared type, a table or a tool schema, check `docs/roadmap.md` §3.

## The loop

1. **Outer loop first.** Write the scenarios in `internal/acceptance/<area>_test.go`, named `TestA<NN>_<Behaviour>`, Given / When / Then in comments, through `internal/hewntest`, decoding into the test's own structs. Run them. They must fail because a tool or field is missing, not because the harness is wrong.
2. **Inner loop.** Drive the pure rule in `internal/training/<feature>.go` with table tests, inside out, smallest transformation each step: fake it, then triangulate with the next example. If you can't add the next test without rewriting what passed the last one, revert to the last green commit and take a cheaper step.
3. **Wire thin.** Queries as `*Tx` methods in `internal/sqlite/<feature>.go`, taking `userID`, parameterised, explicit column lists (a list of ids binds as one JSON array: `IN (SELECT value FROM json_each(?))`). The handler in `internal/mcpserver/<feature>.go`: `db.Read` or `db.Write` → load → rule → save → shape. Register through `addTool` or `addWriteTool` in the feature's `add…Tools`, called from `server.addTools` before `addPreviewTool`, with exactly the §7.4 name, kind, inputs and outputs. Optional inputs are tagged `omitzero`; a new enum type joins `enumSchemas` in `tool.go`. A write tool gives `addWriteTool` two functions over one shared plan (see `mcpserver/movements.go`): a preview that plans in `db.Read` and returns `preview{Record, Effects, Warnings}`, and a commit that plans again inside `db.Write`, saves, reads the record back in the same transaction and returns `training.Commit(record, effects, warnings)`. `addWriteTool` adds the WRITE sentence and the `preview_write` entry itself. Add the tool's cases to `internal/acceptance/sweep_test.go` (A24 for a write, A37, A41); the sweep fails until you do. Run `make golden` and review the snapshot diff: it is the contract agents will depend on.
4. **Refactor only what the examples revealed.** Rule of three. Tests stay simpler than the code they test.
5. **Green, commit, push.** `make check` green. Commit on every green, `<slice>: <summary>`, co-author line at the end. Push after every commit.
6. **Deploy.** If `docs/progress.md` shows D1 ticked, run `make deploy`. On a failed health check run `make rollback SHA=<previous>`, record it under `open_questions`, and continue. Never SSH for any other reason.
7. **Leave knowledge in the world.** Tick the slice in `docs/progress.md` with the commit sha, in that commit. A decision that changed a shape gets a record in `docs/decisions/`. A gotcha that cost you gets one line in `CLAUDE.md`. A new procedure gets a skill; guidance for one part of the codebase gets a path-scoped rule.

## Checklist before the commit

- The description says what the tool does and what it is not for, and never instructs the model (decision 0015).
- Optional inputs are `omitzero`; outputs that are always present but may be null are pointers whose enum schema includes `null`.
- Errors are `*training.Error` with a field path and a `Next:` hint an agent can act on. Other users' ids are `not_found`.
- Every query is user-scoped. No `SELECT *`. Never bind a `time.Time`.
- Fixtures go through the real tools, never SQL, and assert their own state before returning. A fixture is added only when a second scenario would repeat setup.
- The snapshot diff is reviewed. After `v0.1.0`, `TestToolContractsCompatible` refuses a removed or retyped field, an output that is no longer always present, a lost enum value or a newly required input: a contract that must change shape is a new tool. Never regenerate `testdata/tools-baseline/` to make it pass; `make baseline` runs only at a tag.
- `docs/roadmap.md` §3 is checked and listed under `roadmap_checks`.
- `go fix ./...`, then `make check` and `make lint`.
