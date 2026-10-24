-- Hewn schema, migration 0004: idempotency keys (design §4, §6; decision 0056).
-- Immutable once committed (TestMigrationsImmutable). Changes go in a new, additive file.
--
-- A write sent with an idempotency_key stores its result under the key in the same transaction, so the same
-- key with the same arguments returns that result instead of writing again. A key is the user's own, and keys
-- more than seven days old are purged as writes happen. An older binary never reads the table, and removing
-- a user removes their keys.

CREATE TABLE idempotency_keys (
  user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  key         TEXT NOT NULL,                   -- 1–100 of [A-Za-z0-9_-], validated in Go
  tool        TEXT NOT NULL,                   -- the write tool the key was first used with
  args_sha256 TEXT NOT NULL CHECK (length(args_sha256) = 64),   -- hex SHA-256 of that call's arguments, the key left out
  result      TEXT NOT NULL,                   -- that call's structured result, as JSON
  created_at  TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
  PRIMARY KEY (user_id, key)
) STRICT;
CREATE INDEX idempotency_keys_by_age ON idempotency_keys(user_id, created_at);
