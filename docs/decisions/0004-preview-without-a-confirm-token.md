# 0004 — `preview_write` is read-only and binds nothing; write tools take the same arguments

- **Status:** accepted
- **Date:** 2026-10-03
- **Context:** The UX requires confirm-before-write and echo-after. Rev 2.1 bound preview and commit with HMAC tokens, a confirmations table and replay idempotency. For one user, the manual plus the host's approval prompt already enforce the conversation, and MCP elicitation is the long-term mechanism hosts are adopting.
- **Decision:** `preview_write` runs the target write tool's pure normalisation on a read snapshot and returns the record, effects and warnings. The write tool takes the same arguments, re-normalises against current state, commits, and echoes. No token. The manual tells the agent to read before retrying a timed-out write.
- **Consequences:** Four tables and a protocol fewer. A retried timed-out write can duplicate a workout; the second preview warns and `delete_workout` fixes it. Roadmap step 4 adds an optional idempotency key or token as an optional field, so this choice costs nothing to reverse.
- **Links:** design §6; roadmap step 4; brain `laws#simplicity-budget`.
