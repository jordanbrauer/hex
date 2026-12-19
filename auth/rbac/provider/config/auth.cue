// Schema for hex/auth/rbac configuration (auth namespace, [rbac] table).

rbac?: {
	enabled?: bool
	dialect?: "" | "sqlite" | "sqlite3" | "postgres" | "postgresql" | "pgx"
}
