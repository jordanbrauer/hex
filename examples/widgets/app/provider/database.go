package provider

import (
	"database/sql"

	_ "modernc.org/sqlite"

	"github.com/jordanbrauer/hex/db/provider"
	"github.com/jordanbrauer/hex/db/sqlite"

	"github.com/jordanbrauer/hex/examples/widgets/database"
)

// Database wires the app's SQLite connection and runs the embedded raw SQL
// migrations during Boot.
func Database() *provider.Provider {
	return &provider.Provider{
		Namespace: "database",
		Binding:   "db",
		Migrator: func(db *sql.DB) error {
			return sqlite.Migrate(db, database.Migrations, database.MigrationsDir)
		},
	}
}
