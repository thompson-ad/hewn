-- Hewn schema, migration 0006: a session's notes (design §4, §5.2).
-- Immutable once committed (TestMigrationsImmutable). Changes go in a new, additive file.
--
-- A session stored before this has none. An older binary never reads the column, and its inserts, which don't
-- name it, leave it NULL.

ALTER TABLE sessions ADD COLUMN notes TEXT;   -- the text under the day's header; NULL when there is none
