package provider

import (
	"database/sql"

	_ "modernc.org/sqlite"

	cacheprovider "github.com/jordanbrauer/hex/cache/provider"
	"github.com/jordanbrauer/hex/cron"
	cronprovider "github.com/jordanbrauer/hex/cron/provider"
	dbprovider "github.com/jordanbrauer/hex/db/provider"
	"github.com/jordanbrauer/hex/db/sqlite"
	diskprovider "github.com/jordanbrauer/hex/disk/provider"
	logprovider "github.com/jordanbrauer/hex/log/provider"
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	mcpprovider "github.com/jordanbrauer/hex/mcp/provider"
	queueprovider "github.com/jordanbrauer/hex/queue/provider"
	replprovider "github.com/jordanbrauer/hex/repl/provider"
	sessionprovider "github.com/jordanbrauer/hex/session/provider"
	viewprovider "github.com/jordanbrauer/hex/view/provider"
	webprovider "github.com/jordanbrauer/hex/web/provider"

	"github.com/jordanbrauer/hex/examples/parity/database"
	parityweb "github.com/jordanbrauer/hex/examples/parity/web"
)

// Log wires the framework log provider.
func Log() *logprovider.Provider { return &logprovider.Provider{} }

// Lua wires the shared Lua environment.
func Lua() *luaprovider.Provider { return &luaprovider.Provider{} }

// Database opens SQLite, runs embedded raw SQL migrations, and defaults the
// DSN to the per-user OS state directory when database.dsn is empty.
func Database() *dbprovider.Provider {
	return &dbprovider.Provider{
		Namespace: "database",
		Binding:   "db",
		DefaultDSN: func() (string, error) {
			return sqlite.DefaultPath("parity")
		},
		Migrator: func(db *sql.DB) error {
			return sqlite.Migrate(db, database.Migrations, database.MigrationsDir)
		},
	}
}

// Cache wires the configured cache backend.
func Cache() *cacheprovider.Provider { return &cacheprovider.Provider{} }

// Disk wires configured local disks.
func Disk() *diskprovider.Provider { return &diskprovider.Provider{} }

// Queue wires the in-process memory queue.
func Queue() *queueprovider.Provider { return &queueprovider.Provider{} }

// Session wires session storage selection ("auto" chooses SQL with a database).
func Session() *sessionprovider.Provider { return &sessionprovider.Provider{} }

// Cron wires the scheduler with second precision for the heartbeat fixture.
func Cron() *cronprovider.Provider {
	return &cronprovider.Provider{Options: []cron.Option{cron.WithSeconds()}}
}

// Web wires the Echo server.
func Web() *webprovider.Provider { return &webprovider.Provider{} }

// View wires the Go template engine over the embedded views.
func View() *viewprovider.Provider {
	return &viewprovider.Provider{FS: parityweb.Files, Dir: "views"}
}

// MCP wires the MCP HTTP server.
func MCP() *mcpprovider.Provider { return &mcpprovider.Provider{} }

// Repl wires the REPL surface.
func Repl() *replprovider.Provider { return replprovider.Repl() }

// Container keys for framework bindings the app resolves.
const (
	CacheBinding = "cache"
	QueueBinding = "queue"
)
