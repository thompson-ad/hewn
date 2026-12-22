# Coding standards

What a change is reviewed against. Each rule is already Hewn's, stated in full
where its link points; if the two disagree, that document is right.

## Rules are pure, handlers are thin

A product rule is a pure function in `internal/training`: standard library
only, no I/O. A handler loads a snapshot, calls the rule, saves, and shapes
the output. (Design §3, decision 0008.)

## Inject the clock

A rule takes `now` as an argument and never reads the clock. (Decision 0008,
`.claude/rules/testing.md`.)

## Only `sqlite` talks to the database

Every query is a `*Tx` method that takes `userID`, is parameterised, and lists
its columns: no `SELECT *`. Another user's id is `not_found`. Timestamps are
UTC RFC3339 strings and dates are `YYYY-MM-DD`; never bind a `time.Time`.
(Design §7.2, §10.3.)

## Migrations are additive and immutable

A committed migration never changes. A new one adds nullable columns, tables
or indexes, and the previous binary still runs against it. (Roadmap §3.)

## Tool contracts only widen

Never rename or remove a tool, remove or retype a field, or make an input
required. Review the snapshot diff; never regenerate the baseline to get past
the guard. (Roadmap §3.)

## The tools are the only way data changes

No form, endpoint or script edits the database. (Decision 0014.)

## Descriptions describe, the manual instructs

A tool description never tells the model how to behave or when to call another
tool. (Decision 0015.)

## Every error says what will work

An error an agent can see is a `*training.Error` with a field path, and ends
in a `Next:` hint unless its message already names the fix. (Design §7.2.)

## Scenarios first, and no mocks

An acceptance scenario is written before the code it proves and committed with
it. Tests use real SQLite, real JWTs and the real HTTP edge. A guard test is
never skipped or weakened. (`.claude/rules/testing.md`.)

## Interfaces only at the consumer, only when needed

Standard library first, explicit wiring, no repository interfaces.
(Design §3.)

## Keep private things out of the logs

Never log tokens, `Authorization` headers, profile bodies or notes.
(`CLAUDE.md`.)

## Knowledge lands with the change

A decision that changes a shape gets a record in `docs/decisions/`, and the
design section it changes is updated in the same pull request.
(`docs/decisions/README.md`.)
