CREATE TABLE custom_records (
    id TEXT PRIMARY KEY NOT NULL,
    display_name TEXT NOT NULL,
    score INTEGER NOT NULL,
    status TEXT NOT NULL,
    note TEXT,
    owner_id TEXT NOT NULL,
    created_at TIMESTAMP NOT NULL
);
