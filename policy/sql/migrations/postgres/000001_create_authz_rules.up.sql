-- hex/policy/sql PostgreSQL neutral authorization rules table.
-- Raw SQL migration asset; generated apps copy it into their migration set.

CREATE TABLE IF NOT EXISTS authz_rules (
    kind    TEXT NOT NULL CHECK (kind IN ('grant', 'role')),
    subject TEXT NOT NULL,
    object  TEXT NOT NULL,
    action  TEXT NOT NULL DEFAULT '',
    effect  TEXT NOT NULL DEFAULT '',
    CONSTRAINT authz_rules_unique UNIQUE (kind, subject, object, action, effect)
);
