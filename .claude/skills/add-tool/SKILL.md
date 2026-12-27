---
name: add-tool
description: Add or change an MCP tool in Hewn, from acceptance scenario to deployed commit. Use when a task adds a tool, changes a tool's contract or snapshot, or touches a feature's rule, queries or handler across internal/training, internal/sqlite and internal/mcpserver.
---

# Add or change a tool

The contract is `docs/system-design.md` §7.4: name, kind, inputs, outputs, description. Don't improvise any of them. Before changing a shared type, a table or a tool schema, check `docs/roadmap.md` §3.

## The loop

1. **Outer loop first.** Write the scenarios in `internal/acceptance/<area>_test.go`, named `TestA<NN>_<Behaviour>`, Given / When / Then in comments, through `internal/hewntest`, decoding into the test's own structs. Run them. They must fail because a tool or field is missing, not because the harness is wrong.
2. **Inner loop.** Drive the pure rule in `internal/training/<feature>.go` with table tests, inside out, smallest transformation each step: fake it, then triangulate with the next example. If you can't add the next test without rewriting what passed the last one, revert to the last green commit and take a cheaper step.
3. **Wire thin.** Queries as `*Tx` methods in `internal/sqlite/<feature>.go`, taking `userID`, parameterised, explicit column lists (a list of ids binds as one JSON array: `IN (SELECT value FROM json_each(?))`). The handler in `internal/mcpserver/<feature>.go`: a read is `db.Read` → load → rule → shape; a write is a plan and a save, and opens no transaction itself. Register through `addTool` or `addWriteTool` in the feature's `add…Tools`, called from `server.addTools` before `addPreviewTool`, with exactly the §7.4 name, kind, inputs and outputs. Optional inputs are tagged `omitzero`; a new enum type joins `enumSchemas` in `tool.go`. A write tool gives `addWriteTool` two functions (see `mcpserver/movements.go`): a plan that loads what the rule needs, runs it and returns `writePlan{Record, Effects, Warnings, ToSave}`, never writing; and a save that takes the plan's `ToSave`, stores it, reads back what storing decided (ids, times, the position) in the same transaction and returns the output with its record (and position, where the tool has one). `addWriteTool` does the rest: the preview, the commit's transaction, its mode, effects and warnings (from the plan it ran), the WRITE sentence and the `preview_write` entry. Add the tool's cases to `internal/acceptance/sweep_test.go` (A24 and, through `writeOrder` and `writeArgs`, A76 and A84 for a write, A37, A41); the sweep fails until you do. Run `make golden` and review the snapshot diff: it is the contract agents will depend on.
4. **Refactor only what the examples revealed.** Rule of three. Tests stay simpler than the code they test.
5. **Green, commit, push.** `make check` green. Commit on every green with a message that says what changed and why, co-author line at the end. Push after every commit; red CI is fixed before anything else.
6. **Deploy.** `make deploy`. On a failed health check, `make rollback SHA=<previous>` and find out why before deploying again (`docs/runbook.md`).
7. **Leave knowledge in the world.** A decision that changed a shape gets a record in `docs/decisions/`, and the design section it changes is updated to match. A gotcha that cost you gets one line in `CLAUDE.md`. A new procedure gets a skill; guidance for one part of the codebase gets a path-scoped rule.

## Checklist before the commit

- The description says what the tool does and what it is not for, and never instructs the model (decision 0015).
- Optional inputs are `omitzero`; outputs that are always present but may be null are pointers whose enum schema includes `null`.
- Errors are `*training.Error` with a field path and a `Next:` hint an agent can act on. Other users' ids are `not_found`.
- Every query is user-scoped. No `SELECT *`. Never bind a `time.Time`.
- Fixtures go through the real tools, never SQL, and assert their own state before returning. A fixture is added only when a second scenario would repeat setup.
- The snapshot diff is reviewed. After `v0.1.0`, `TestToolContractsCompatible` refuses a removed or retyped field, an output that is no longer always present, a lost enum value or a newly required input: a contract that must change shape is a new tool. Never regenerate `testdata/tools-baseline/` to make it pass; `make baseline` runs only at a tag.
- `docs/roadmap.md` §3 is checked: nothing in the change precludes a later step.
- `go fix ./...`, then `make check` and `make lint`.
