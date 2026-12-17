// Package database owns the embedded raw SQL migrations consumed by the
// database provider.
package database

import "embed"

//go:embed migrations/*.sql
var Migrations embed.FS

// MigrationsDir is the subdirectory within Migrations that holds SQL files.
const MigrationsDir = "migrations"
