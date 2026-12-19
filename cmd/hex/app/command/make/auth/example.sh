# Add default session/password auth (SQLite detected from config/database.toml)
hex make auth

# Add auth with managed RBAC (authz_rules migration, rbac provider, rbac CLI)
hex make auth --rbac

# Use HTTP Basic backed by config/users.htpasswd (Argon2id)
hex make auth --guard file

# Preview the auth scaffold without writing files
hex make auth --dry-run

# Machine-readable output for tooling / agents
hex make auth --dry-run --format json
