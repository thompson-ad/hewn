-- Hewn schema, migration 0002: a program without weeks is a rotation (design §4, §5.4; decision 0039).
-- Immutable once committed (TestMigrationsImmutable). Changes go in a new, additive file.
--
-- An older binary never reads the column and treats a rotation as a fixed list.

ALTER TABLE programs ADD COLUMN repeats INTEGER NOT NULL DEFAULT 0 CHECK (repeats IN (0,1));   -- 1 = a rotation
