# Add default session/password auth (SQLite detected from config/database.toml)
hex make auth

# Add auth with the optional simple roles claim column
hex make auth --roles

# Use HTTP Basic backed by config/users.htpasswd (Argon2id)
hex make auth --guard file

# Preview the auth scaffold without writing files
hex make auth --dry-run

# Machine-readable output for tooling / agents
hex make auth --dry-run --format json
