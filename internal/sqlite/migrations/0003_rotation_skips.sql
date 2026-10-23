-- Hewn schema, migration 0003: a rotation's skips (design §4, §5.6; decision 0039).
-- Immutable once committed (TestMigrationsImmutable). Changes go in a new, additive file.
--
-- Each skip counts for the pass its date falls in, so a session may be skipped once per pass:
-- there is no unique key. An older binary never reads the table.

CREATE TABLE rotation_skips (
  id         TEXT PRIMARY KEY,                 -- rsk_
  program_id TEXT NOT NULL,
  ordinal    INTEGER NOT NULL,
  reason     TEXT,
  skipped_on TEXT NOT NULL CHECK (skipped_on GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),   -- today in the profile's timezone
  created_at TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
  FOREIGN KEY (program_id, ordinal) REFERENCES sessions(program_id, ordinal)
) STRICT;
CREATE INDEX rotation_skips_by_session ON rotation_skips(program_id, ordinal);
