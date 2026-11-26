DROP TABLE IF EXISTS users;
-- The extension is left installed: other tables may use citext later,
-- and dropping it would fail (or cascade) once they do.
