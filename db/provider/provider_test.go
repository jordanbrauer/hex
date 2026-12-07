package provider_test

import (
	"context"
	"embed"
	"io/fs"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/jordanbrauer/hex"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	dbprovider "github.com/jordanbrauer/hex/db/provider"
	hexlua "github.com/jordanbrauer/hex/lua"
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	"github.com/jordanbrauer/hex/provider"
)

//go:embed testdata
var testdataFS embed.FS

// testConfigs returns the application-layer config override: an in-memory
// SQLite database with a single pooled connection, so the provider test needs
// no file and every query sees the same database.
func testConfigs(t *testing.T) fs.FS {
	t.Helper()

	sub, err := fs.Sub(testdataFS, "testdata")
	if err != nil {
		t.Fatalf("fs.Sub(testdata): %v", err)
	}

	return sub
}

// requireProbe requires the db module from its Register hook. Register hooks
// all run before any Boot hook, so it observes the provider's deferred
// connection resolution: Boot has not opened the *sql.DB yet.
type requireProbe struct {
	provider.Base
	err error
}

func (p *requireProbe) Register(app provider.Application) error {
	env, err := container.Make[*hexlua.Environment](app, "lua")
	if err != nil {
		return err
	}

	p.err = env.ExecString(`require("db")`, "require_probe.lua")

	return nil
}

func TestProvider_noOpWithoutASharedLuaEnvironment(t *testing.T) {
	kernel := hex.New()

	if err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{dbprovider.Configs(), testConfigs(t)}},
		&dbprovider.Provider{},
	); err != nil {
		t.Fatalf("Register without a lua environment: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap without a lua environment: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	if _, err := kernel.Make("lua"); err == nil {
		t.Error("provider bound a lua environment it did not own")
	}
}

func TestProvider_resolvesTheConnectionOnFirstRequire(t *testing.T) {
	probe := &requireProbe{}
	kernel := hex.New()

	if err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{dbprovider.Configs(), testConfigs(t)}},
		&luaprovider.Provider{},
		&dbprovider.Provider{},
		probe,
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	// The probe required the module before Boot, so the *sql.DB binding could
	// not resolve. Requiring must fail there rather than at Register time —
	// that is the deferred resolution the provider promises (pi-7ag).
	// TestProvider_servesQueriesAfterBoot covers the successful path with a
	// fresh kernel, because gopher-lua marks a module whose loader raised as
	// previously erroneous in package.loaded.
	if probe.err == nil {
		t.Fatal(`require("db") succeeded before Boot opened the connection`)
	}

	if !strings.Contains(probe.err.Error(), `resolve "db"`) {
		t.Errorf("require error does not report the deferred resolution: %v", probe.err)
	}
}

func TestProvider_servesQueriesAfterBoot(t *testing.T) {
	kernel := hex.New()

	if err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{dbprovider.Configs(), testConfigs(t)}},
		&luaprovider.Provider{},
		&dbprovider.Provider{},
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	env, err := container.Make[*hexlua.Environment](kernel, "lua")
	if err != nil {
		t.Fatalf("Make(lua): %v", err)
	}

	if !strings.Contains(env.Types()["db"], "query_one") {
		t.Error("the db Teal stub was not registered on the shared environment")
	}

	err = env.ExecString(`
		local db = require("db")

		local created, err = db.exec(
			"CREATE TABLE widgets (id INTEGER PRIMARY KEY, name TEXT NOT NULL)")
		if err ~= nil then error(err) end
		if created == nil then error("no exec_result from CREATE TABLE") end

		local inserted, err = db.exec("INSERT INTO widgets (name) VALUES (?)", "sprocket")
		if err ~= nil then error(err) end
		if inserted.rows_affected ~= 1 then
			error("rows_affected: " .. tostring(inserted.rows_affected))
		end

		local widget, err = db.query_one("SELECT id, name FROM widgets WHERE name = ?", "sprocket")
		if err ~= nil then error(err) end
		if widget == nil or widget.name ~= "sprocket" then
			error("query_one did not see the inserted row")
		end

		local value, err = db.transaction(function(tx)
			tx.exec("UPDATE widgets SET name = ? WHERE id = ?", "cog", widget.id)
			return "updated"
		end)
		if err ~= nil then error(err) end
		if value ~= "updated" then error("transaction value: " .. tostring(value)) end

		local rows, err = db.query("SELECT name FROM widgets")
		if err ~= nil then error(err) end
		if #rows ~= 1 or rows[1].name ~= "cog" then
			error("transaction did not commit the update")
		end
	`, "provider_boot.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}
