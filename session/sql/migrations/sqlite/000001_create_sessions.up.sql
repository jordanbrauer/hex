-- hex/session/sql SQLite sessions table.
-- Raw SQL migration asset; generated apps copy it into their migration set.

CREATE TABLE IF NOT EXISTS sessions (
    id_hash      TEXT    PRIMARY KEY NOT NULL,
    data         BLOB    NOT NULL,
    created_at   INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    expires_at   INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_sessions_expires_at
    ON sessions (expires_at);

CREATE INDEX IF NOT EXISTS idx_sessions_last_seen_at
    ON sessions (last_seen_at);
