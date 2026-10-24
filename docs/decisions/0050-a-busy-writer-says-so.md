# 0050 — A write that can't have the writer within 5 s is busy

- **Status:** accepted
- **Date:** 2026-10-24
- **Context:**
  - Hewn has one writer connection (design §10.3), so writes queue for it. The chaos stress test (`docs/stress-test-2026-10-24.md`, finding 4) ran 60 workers for 15 s and saw `record_workout` wait up to 13 s, with zero errors. The writer was a queue with no deadline. A host that times out at 10 s and retries turns a slow write into a duplicate (finding 3).
  - S08 made each write about ten times cheaper, so 60 workers no longer queue past 5 s. At 200 workers, a write still waited up to 14.2 s.
  - No error told a client to retry. `internal`'s hint says "retry once … quote the request id", which is wrong for a server that is only busy (tool definitions, item 3).
- **Decision:**
  - **A write waits at most `Config.WriteWait` for the writer, 5 s by default (`mcpserver.DefaultWriteWait`).** Then it fails with a new code: `busy: the server is busy with other writes. Nothing was changed. Next: retry in a few seconds`. Five seconds is long enough for a burst of writes ahead of it, and short enough that a host waiting 10 s hears back before it gives up.
  - **Only the wait for the writer is bounded.** `sqlite.DB.WriteWithin(ctx, wait, fn)` takes the writer's one connection under a timeout of `wait`, then runs `BEGIN IMMEDIATE`, `fn` and the commit under the request's context. A write that has the writer is never cut short by the wait. `Write(ctx, fn)` is `WriteWithin(ctx, 0, fn)`, which waits as long as the context allows; the CLI and the tests use it.
  - **The storage edge returns `training.Busy()`,** as it turns `sql.ErrNoRows` into `not_found`. A request whose own context ends first, because the client cancelled, gets the context's error, not `busy`.
  - **`busy` is a write's error,** so `render` adds "Nothing was changed." as for every other one (decision 0045). That is true: `fn` never ran. Reads, and `preview_write`, don't use the writer and never see it.
  - **The code set grows by one.** `training.Code`'s comment no longer calls the set closed for step 1. A code is added in design §7.2 first, and never removed. `busy` says to wait and send the same call again unchanged, while `invalid_input`, `not_found`, `conflict`, `no_active_program` and `forbidden` say the call must change. S14's `retryable` flag will carry that distinction in `_meta`.
- **Consequences:**
  - On a copy of the stress test's shape, 200 workers for 15 s gave 114 writes `busy` at 5.0–5.1 s. The 1,532 that committed waited at most 5.06 s, against 14.2 s before.
  - The manual needs no change: it already says a write whose error says nothing was changed did not land, and the hint says what to do.
  - A68 holds the writer the way a long write in flight would (`hewntest.Server.HoldWriter`, through `mcpservertest`), because real contention between requests isn't deterministic on one CPU. `TestWriteWithinIsBusyWhileTheWriterIsTaken` proves the contention itself in storage.
  - No input or output schema changes. A new code is new text in an error, which the contract guard doesn't see.
- **Links:** design §6, §7.2, §10.3, §11.2 (A68); `docs/stress-test-2026-10-24.md` finding 4 and tool definitions item 3; decisions 0037, 0045.
