# 0018 — The edge as go-sdk v1.8.0 actually runs it

- **Status:** accepted
- **Date:** 2026-10-12
- **Context:** K3 built the edge against the pinned SDK and found facts design §2 and §7.1 do not state. Each needed a choice, and some change a shape (`mcpserver.Config`, the import table).
- **Decision:**
  - **DNS-rebinding guard.** `StreamableHTTPHandler` refuses (403) any request that reaches a loopback listener with a non-loopback `Host`. Caddy forwards `Host: app.hewn.me` to `127.0.0.1:8080`, so the guard would refuse every production request. `mcpserver.Config.LocalhostProtection` keeps it on in development (`make run-dev`) and off in production, where the listener is loopback-only and Caddy is the only way in.
  - **Protocol.** The v1.8.0 client speaks protocol `2026-07-28` (`server/discover`, no `initialize`); the server also answers older clients, including a bare `tools/list` POST with no handshake. Instructions reach the client either way.
  - **Request context.** The HTTP request's context reaches tool handlers, so the request log is one mutable record per request, created by the HTTP middleware and filled in by the MCP layer (tool, user id, code). The SDK's own logger is limited to warn and above, because it logs every stateless connection at info.
  - **JWKS.** `keyfunc.NewDefaultOverrideCtx` makes its first fetch synchronously, bounded by the 5 s `HTTPTimeout`; a failure is logged and the verifier starts anyway. Unknown-kid refreshes keep keyfunc's default limit of one per five minutes, so a second rotation inside that window waits for the 15-minute refresh.
  - **Test seams.** `mcpserver.Config.PanicToolForTests` registers `test_panic` for A42; production never sets it, so `tools/list` and the snapshots never show it. `mcpservertest` imports `authn` to wire the real verifier into the real edge, as `cmd` does; the package `mcpserver` itself still never imports `authn` (`internal/arch` table).
  - **Unknown subjects.** The log line's message is `unknown subject <sub>` with a `subject` attribute, at warn, at most once per subject per hour by the request clock.
- **Consequences:** Production depends on Caddy being the only path to the listener, which the unit and the firewall already guarantee. Nothing in the tool contract changed.
- **Links:** design §2 (SDK facts), §7.1, §9, §10.2, §11.3; decision 0009.
