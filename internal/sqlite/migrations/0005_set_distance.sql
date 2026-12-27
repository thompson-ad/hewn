-- Hewn schema, migration 0005: how far a set went (design §4, §5.5).
-- Immutable once committed (TestMigrationsImmutable). Changes go in a new, additive file.
--
-- A set stored before this has neither. An older binary never reads the columns, and its inserts, which don't
-- name them, leave both NULL.

ALTER TABLE sets ADD COLUMN distance REAL CHECK (distance >= 0);   -- as given, in distance_unit; NULL not recorded
ALTER TABLE sets ADD COLUMN distance_unit TEXT CHECK ((distance IS NULL) = (distance_unit IS NULL));   -- 'm' | 'km' | 'mi' (extensible; Go-validated)
