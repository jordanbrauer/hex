-- hex/session/sql PostgreSQL sessions table.
-- Raw SQL migration asset; generated apps copy it into their migration set.

CREATE TABLE IF NOT EXISTS sessions (
    id_hash      TEXT PRIMARY KEY NOT NULL,
    data         BYTEA NOT NULL,
    created_at   BIGINT NOT NULL,
    last_seen_at BIGINT NOT NULL,
    expires_at   BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_sessions_expires_at
    ON sessions (expires_at);

CREATE INDEX IF NOT EXISTS idx_sessions_last_seen_at
    ON sessions (last_seen_at);
