---
paths:
  - "**/*_test.go"
  - "internal/hewntest/**"
  - "internal/acceptance/**"
  - "internal/mcpserver/mcpservertest/**"
  - "internal/sqlite/sqlitetest/**"
---

# Test style

The full strategy is `docs/system-design.md` §11. These are the rules that apply whenever a test file is open.

- **Outer loop.** Acceptance scenarios are black-box: through `hewntest`, over the real HTTP edge, with a real signed JWT from `authntest` and a real migrated SQLite file from `sqlitetest`. Named `TestA<NN>_<Behaviour>`, one file per feature area, Given / When / Then in comments, decoding into the test's own structs. They are written before the code they prove and committed with it.
- **Inner loop.** Pure rules in `training` get table-driven subtests with `t.Parallel()` and `cmp.Diff`, one table per rule. The hot spots get the deepest tables: recap normalisation (every row of the §5.5 table, every error message), the parser, position.
- **No mocks, no doubles.** Real implementations everywhere. If a test needs a double, the design is wrong, not the test.
- **Fixtures** (`hewntest`) reach state through the real tools, never SQL, and are self-verifying: they assert the state they created before returning. Add one only when a second scenario would repeat setup. Raw seeders live in `sqlitetest` and are used only by `sqlite`'s own tests.
- **Builders** compose inputs: `Program()…Markdown()`, `Workout()…Build()`, `Sets()`. Prefer a builder call to a hand-written JSON literal.
- **Readability over DRY.** Duplication in a test is fine. A helper more complex than the behaviour under test is not. Don't export private functions to test them.
- **Time.** Rules and tool handlers get `now` injected (`hewntest.WithClock`, `mcpservertest.Options.Now`); a rule never reads the clock. Tokens are verified against the real clock (decision 0022), so token helpers (`hewntest.Expired`, `authntest`) and log-polling loops read `time.Now()`; never inject a fixed clock into token expiry. Expiry and refresh tests run in `synctest` bubbles.
- **Inside a `synctest` bubble nothing listens on a socket** (`httptest.NewServer`): a goroutine blocked on the network stops fake time. Use `authntest.NewInMemoryIssuer` and `httptest.NewRecorder`.
- **Middleware is tested directly over HTTP** (A38): it runs on every request.
- **The request log line is written after the response is sent**: a test that reads it must poll the log, not read it once.
- **Fuzz** seeds found by the fuzzer are committed. `FuzzParse`, `FuzzPrescription` and `FuzzExplainAgreesWithTheValidator` must stay green.
- **The sweep** (`acceptance/sweep_test.go`) checks rules that hold for every tool (A12, A24, A37, A40, A41, A46, A76, A84) over the list the server serves; its tables must name every tool, so a new tool brings its cases.
- **One journey test** (`acceptance/journey_test.go`) mirrors `docs/qa-script.md` and is the top of the pyramid; keep the two in step.
- **Guards** (`TestMigrationsImmutable`, `TestImportBoundaries`, `TestToolContractsCompatible`) are never skipped or weakened to make a change pass. If one fails, the change is wrong.
