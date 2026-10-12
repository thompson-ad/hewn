-- Hewn schema, migration 0001: the whole step 1 data model (design §4).
-- Immutable once committed (TestMigrationsImmutable). Changes go in a new, additive file.
--
-- Every table is STRICT. Ids are text: a kind prefix plus 26 characters of base32 of a UUIDv7.
-- Timestamps are fixed-width UTC RFC 3339; local dates are YYYY-MM-DD.
-- Sessions are identified by (program_id, ordinal); week and day are nullable labels.
-- A workout's session reference is nullable (roadmap step 3); step 1 tools always set it.

CREATE TABLE users (
  id           TEXT PRIMARY KEY,               -- usr_
  auth_subject TEXT NOT NULL UNIQUE,           -- AuthKit user id = JWT "sub"
  display_name TEXT NOT NULL,
  created_at   TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
) STRICT;

CREATE TABLE profiles (                        -- `hewn user add` inserts users + profiles in one transaction
  user_id    TEXT PRIMARY KEY REFERENCES users(id),
  units      TEXT NOT NULL DEFAULT 'kg' CHECK (units IN ('kg','lb')),
  timezone   TEXT NOT NULL DEFAULT 'UTC',      -- IANA zone name, validated in Go
  body       TEXT NOT NULL DEFAULT '',         -- opaque markdown (UX §3 Profile)
  updated_at TEXT NOT NULL CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
) STRICT;

CREATE TABLE movements (
  id          TEXT PRIMARY KEY,                -- mov_
  user_id     TEXT NOT NULL REFERENCES users(id),
  name        TEXT NOT NULL,
  library_id  TEXT,                            -- library slug; NULL = unlinked; never an identity (UX §9)
  rep_unit    TEXT NOT NULL,                   -- 'reps' | 'seconds' (extensible; Go-validated)
  laterality  TEXT NOT NULL CHECK (laterality IN ('bilateral','unilateral','alternating')),
  merged_into TEXT REFERENCES movements(id),   -- reserved for roadmap step 2 (merge); always NULL in step 1; such rows are hidden everywhere
  created_at  TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
) STRICT;
CREATE INDEX movements_by_user    ON movements(user_id);
CREATE INDEX movements_by_library ON movements(user_id, library_id);

CREATE TABLE movement_aliases (                -- every name that resolves to a movement, incl. its own
  user_id     TEXT NOT NULL REFERENCES users(id),
  alias_key   TEXT NOT NULL,                   -- training.Key(alias), §5.1
  alias       TEXT NOT NULL,
  movement_id TEXT NOT NULL REFERENCES movements(id),
  created_at  TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
  PRIMARY KEY (user_id, alias_key)
) STRICT, WITHOUT ROWID;
CREATE INDEX aliases_by_movement ON movement_aliases(movement_id);

CREATE TABLE programs (
  id              TEXT PRIMARY KEY,            -- prg_
  user_id         TEXT NOT NULL REFERENCES users(id),
  title           TEXT NOT NULL,
  source_document TEXT NOT NULL,               -- submitted markdown, byte-for-byte (UX §9)
  resume_ordinal  INTEGER NOT NULL CHECK (resume_ordinal > 0),  -- sessions with a lower ordinal are completed
  is_active       INTEGER NOT NULL CHECK (is_active IN (0,1)),
  library_version TEXT NOT NULL,
  created_at      TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
) STRICT;
CREATE UNIQUE INDEX one_active_program ON programs(user_id) WHERE is_active = 1;

CREATE TABLE program_weeks (                   -- label metadata; only for sessions that carry a week
  program_id TEXT NOT NULL REFERENCES programs(id),
  week       INTEGER NOT NULL CHECK (week > 0),
  title      TEXT,
  notes      TEXT,
  PRIMARY KEY (program_id, week)
) STRICT, WITHOUT ROWID;

CREATE TABLE sessions (
  program_id TEXT NOT NULL REFERENCES programs(id),
  ordinal    INTEGER NOT NULL CHECK (ordinal > 0),   -- 1..N in program order: the identity
  week       INTEGER CHECK (week > 0),               -- labels; NULL only for programs without weeks (roadmap step 6)
  day        INTEGER CHECK (day > 0),
  title      TEXT,
  PRIMARY KEY (program_id, ordinal),
  UNIQUE (program_id, week, day),                    -- NULLs are distinct, so unlabelled sessions don't collide
  CHECK ((week IS NULL) = (day IS NULL)),
  FOREIGN KEY (program_id, week) REFERENCES program_weeks(program_id, week)   -- not enforced while week IS NULL
) STRICT, WITHOUT ROWID;

CREATE TABLE slots (
  program_id    TEXT NOT NULL,
  ordinal       INTEGER NOT NULL,
  position      INTEGER NOT NULL CHECK (position > 0),
  movement_id   TEXT NOT NULL REFERENCES movements(id),
  document_name TEXT NOT NULL,                 -- exercise name as written
  sets          INTEGER NOT NULL CHECK (sets BETWEEN 1 AND 20),
  min_value     INTEGER NOT NULL CHECK (min_value > 0),
  max_value     INTEGER NOT NULL CHECK (max_value >= min_value),
  unit          TEXT NOT NULL,                 -- 'reps' | 'seconds'
  PRIMARY KEY (program_id, ordinal, position),
  FOREIGN KEY (program_id, ordinal) REFERENCES sessions(program_id, ordinal)
) STRICT, WITHOUT ROWID;
CREATE INDEX slots_by_movement ON slots(movement_id);

CREATE TABLE session_skips (
  id         TEXT PRIMARY KEY,                 -- skp_
  program_id TEXT NOT NULL,
  ordinal    INTEGER NOT NULL,
  reason     TEXT,
  created_at TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
  UNIQUE (program_id, ordinal),
  FOREIGN KEY (program_id, ordinal) REFERENCES sessions(program_id, ordinal)
) STRICT;

CREATE TABLE workouts (
  id           TEXT PRIMARY KEY,               -- wo_
  user_id      TEXT NOT NULL REFERENCES users(id),
  program_id   TEXT,                           -- nullable pair: a workout that answers no session (roadmap step 3).
  ordinal      INTEGER,                        --   step 1 tools always set both.
  performed_on TEXT NOT NULL CHECK (performed_on GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
  gym          TEXT NOT NULL,
  notes        TEXT,
  created_at   TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
  updated_at   TEXT NOT NULL CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
  CHECK ((program_id IS NULL) = (ordinal IS NULL)),
  FOREIGN KEY (program_id, ordinal) REFERENCES sessions(program_id, ordinal)   -- SQLite skips the check while either is NULL
) STRICT;
CREATE INDEX workouts_by_user_date ON workouts(user_id, performed_on);
CREATE INDEX workouts_by_session   ON workouts(program_id, ordinal);

CREATE TABLE performances (
  id                     TEXT PRIMARY KEY,     -- prf_
  workout_id             TEXT NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
  position               INTEGER NOT NULL,
  slot_position          INTEGER,              -- NULL for 'added'
  status                 TEXT NOT NULL CHECK (status IN ('done','swapped','dropped','added')),
  movement_id            TEXT REFERENCES movements(id),   -- performed; NULL only for 'dropped'
  prescribed_movement_id TEXT REFERENCES movements(id),   -- slot's movement when recorded; NULL for 'added'
  reason                 TEXT,                 -- required unless 'done' (validated in Go)
  notes                  TEXT,
  UNIQUE (workout_id, position),
  CHECK ((status = 'dropped') = (movement_id IS NULL)),
  CHECK ((status = 'added')   = (slot_position IS NULL)),
  CHECK ((status = 'added')   = (prescribed_movement_id IS NULL))
) STRICT;
CREATE INDEX performances_by_movement   ON performances(movement_id);
CREATE INDEX performances_by_prescribed ON performances(prescribed_movement_id);

CREATE TABLE sets (
  id             TEXT PRIMARY KEY,             -- set_
  performance_id TEXT NOT NULL REFERENCES performances(id) ON DELETE CASCADE,
  position       INTEGER NOT NULL,
  side           TEXT NOT NULL CHECK (side IN ('left','right','none')),
  value          REAL NOT NULL CHECK (value >= 0),   -- reps or seconds actually done
  unit           TEXT NOT NULL,                -- measure unit (UX §9): 'reps' | 'seconds' today
  load           REAL,                         -- external load: NULL not recorded, 0 unloaded, <0 assisted
  load_unit      TEXT,                         -- 'kg' | 'lb'; NULL iff load IS NULL
  notes          TEXT,
  UNIQUE (performance_id, position),
  CHECK ((load IS NULL) = (load_unit IS NULL))
) STRICT;

CREATE TABLE bodyweight_entries (
  id          TEXT PRIMARY KEY,                -- bw_
  user_id     TEXT NOT NULL REFERENCES users(id),
  measured_on TEXT NOT NULL CHECK (measured_on GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
  value       REAL NOT NULL CHECK (value > 0),
  unit        TEXT NOT NULL,                   -- 'kg' | 'lb'
  workout_id  TEXT REFERENCES workouts(id) ON DELETE CASCADE,
  created_at  TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
) STRICT;
CREATE INDEX bodyweight_by_user    ON bodyweight_entries(user_id, measured_on);
CREATE INDEX bodyweight_by_workout ON bodyweight_entries(workout_id);
