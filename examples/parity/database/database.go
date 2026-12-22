// Package database embeds the fixture's raw SQL migrations and owns its
// factories and seeders.
package database

import "embed"

// MigrationsDir is the migration directory inside Migrations.
const MigrationsDir = "migrations"

// Migrations holds all raw SQLite migrations.
//
//go:embed migrations/*.sql
var Migrations embed.FS
