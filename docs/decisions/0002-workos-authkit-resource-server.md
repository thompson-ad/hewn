# 0002 — WorkOS AuthKit is the authorization server; Hewn is a resource server with an allowlist

- **Status:** accepted
- **Date:** 2026-10-03
- **Context:** Claude and ChatGPT connect to remote MCP servers through OAuth 2.1 with dynamic client registration or client-id metadata documents. Legacy Hewn wrote its own OAuth server; that is the most security-sensitive code in the product and the least differentiating.
- **Decision:** Hewn issues nothing and stores no OAuth state. WorkOS AuthKit is the authorization server; Hewn verifies RS256 JWTs (`iss`, `aud`, `exp`, `sub`) with `golang-jwt` and `keyfunc`, and admits only subjects on an allowlist maintained by `hewn user add`. An unknown valid subject gets a `forbidden` error naming itself, and a warn log line carries it so the owner can enable the account from the journal.
- **Consequences:** No passwords, no sessions, no token storage. A second user is a sign-in plus one CLI command (roadmap step 7). The dependency on WorkOS is accepted: its free tier covers this, and the verifier is isolated in one package so a different issuer is a config change.
- **Links:** design §9; UX §9.
