# 0054 — Protocol answers say what to do: cache hints, unknown tools and oversized bodies

- **Status:** accepted
- **Date:** 2026-10-24
- **Context:**
  - Three protocol-level answers gave an agent or a host nothing to act on (`docs/stress-test-2026-10-24.md`, finding 12):
    - `tools/list` went out with `ttlMs: 0` in 2026-07-28, so a host re-fetched about 30 KB of definitions every time, though they are fixed for the life of the binary. So did `server/discover`.
    - A call to a tool Hewn doesn't have was the SDK's JSON-RPC −32602 `unknown tool "log_workout"`. That is spec-correct, but it names nothing the agent could call instead, and hosts may hide protocol errors from the model.
    - A body over the 2 MB limit was the SDK's plain-text `413 request body exceeds 2097152 bytes`, which a client reads as a transport failure. The 1–2 MB band already got the import's hint (A09).
- **Decision:**
  - **`ServerOptions.SetCacheable`** gives `tools/list`, `resources/list` and `server/discover` `ttlMs` 3,600,000 and `cacheScope` public: all three are fixed per binary and the same for every user. `resources/read` keeps the manual's own hint (decision 0053). Nothing else changes.
  - **An unknown tool stays a JSON-RPC −32602,** because it is about the call, not a tool's answer, and a host routes it the same way. Hewn words it: `unknown tool "log_workout"; Hewn's tools are delete_workout, get_next_session, …`, every tool in name order, the name cut to 40 characters. `checkArguments` answers it, since it already looks the tool up; it is the one `*jsonrpc.Error` Hewn returns.
  - **A body over 2 MB stays HTTP 413,** with a JSON-RPC error body an agent can read: `{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"the request is over 2 MB. A program document may be 1,000,000 bytes: leave out link-only columns, or import a block of weeks with resume_at"}}`, as `application/json`. A handler inside the bearer check reads the body up to the limit before the SDK does, which reads it whole anyway. `id` is null because a body that wasn't read can't be parsed for its id. The SDK's own limit stays as a backstop.
- **Consequences:**
  - A host on 2026-07-28 that honours the hint fetches the tool definitions once an hour. A deploy that changes a tool may take an hour to reach such a host; tools only widen (roadmap rule 2), so an old copy never misleads.
  - No tool contract changes.
- **Links:** design §7.1, §7.2, §10.2, §11.2 (A73); `docs/stress-test-2026-10-24.md` finding 12 and the SDK table; decisions 0037, 0053.
