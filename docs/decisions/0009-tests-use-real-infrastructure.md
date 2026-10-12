# 0009 — Tests use real SQLite and real JWTs; no mocks; outer loop first

- **Status:** accepted
- **Date:** 2026-10-04
- **Context:** The brain ranks test doubles by resemblance to the real thing and calls mocks a last resort; unit tests all passing while the integration fails is the classic failure. SQLite is a file and a JWT issuer is a tiny HTTP server, so the real thing is cheap here.
- **Decision:** Acceptance scenarios go through the production HTTP handler with the SDK client, a real signed JWT from a test issuer and a real migrated SQLite file. They are written first, red, before the slice's code; the pure rule is then driven green from the inside with table tests. A DSL layer (`hewntest`) holds self-verifying fixtures that reach state through the real tools, never SQL, and builders that compose inputs. One journey test sits at the top. Tests are simpler than the code they test and prefer duplication to clever helpers.
- **Consequences:** No contract tests are needed to keep doubles honest, because there are none. The suite is slower than a mocked one and still runs in seconds. A state the app cannot reach cannot appear in a test.
- **Links:** design §11; brain `essentialist-2#double-loop-tdd`, `essentialist-2#acceptance-test-rig`, `essentialist-3#self-verifying-fixtures`, `tao-of-node#node-service-testing`.
