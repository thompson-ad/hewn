# 0010 — Hand-written SQL, STRICT tables, additive and immutable migrations

- **Status:** accepted
- **Date:** 2026-10-03
- **Context:** Thirteen tables and sixteen tools do not justify an ORM or a query generator; sqlc was evaluated and rejected for unreleased SQLite parser fixes and tooling weight. Rollback must always be possible, and future agents must not be able to rewrite history.
- **Decision:** `database/sql` with hand-written, parameterised queries as `*Tx` methods taking `userID`, all in one package. Every table is STRICT; timestamps and dates are checked strings. Schema version is `PRAGMA user_version`. Migrations are files applied in order; each is additive so the previous binary still runs; a `VACUUM INTO` snapshot is taken before any migration. Once committed, a migration file is immutable: `TestMigrationsImmutable` fails the build if its hash changes.
- **Consequences:** Every query is readable and reviewable. A schema mistake is fixed by a new migration, never by editing the old one. Dropping or retyping a column needs a two-step deploy and a decision record (roadmap §3).
- **Links:** design §4, §10.3, §11.3; roadmap §3.
