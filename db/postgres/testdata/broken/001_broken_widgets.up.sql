-- Deliberately broken: the integration suite asserts that a failing migration
-- surfaces an error and leaves schema_migrations dirty at this version instead
-- of being masked. "missing_type" has no type, so Postgres rejects the DDL.
CREATE TABLE broken_widgets (
    id BIGSERIAL PRIMARY KEY,
    name missing_type
);
