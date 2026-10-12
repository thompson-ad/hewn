# 0017 — The operator CLI enables and disables accounts; it never migrates or deletes history

- **Status:** accepted
- **Date:** 2026-10-12
- **Context:** Design §10.1 lists `hewn user add|list|remove` and `migrate` but is silent on what `user remove` does to a user who has data, and on whether the user commands migrate. They run with `sudo -u hewn` beside a live `serve`, and decision 0014 says the tools are the only way training data changes.
- **Decision:** `user add` inserts `users` and the default `profiles` row (kg, UTC, empty body) in one transaction; an already enabled subject is a conflict. `user remove` deletes only a user with no movements, programs, workouts or bodyweight entries, and refuses otherwise. The user commands never migrate: they require the schema to be at least the binary's version and point at `hewn migrate` otherwise. `migrate` refuses a database ahead of the binary; `serve` warns and carries on (design §10.3). Pre-migration snapshots are named `pre-migrate-<from>-to-<to>-<UTC, nanoseconds>.db` so two in one second never collide.
- **Consequences:** The CLI cannot destroy history; disabling a user with data waits for the account page and `delete_account` (roadmap step 7). A CLI command never changes the schema under a running server.
- **Links:** design §9 (allowlist), §10.1, §10.3; roadmap step 7; decision 0014.
