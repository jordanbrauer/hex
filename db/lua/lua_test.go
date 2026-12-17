package lua_test

import (
	"context"
	"database/sql"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/jordanbrauer/hex/db"
	dblua "github.com/jordanbrauer/hex/db/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
)

// openDB opens an in-memory SQLite database for one test.
func openDB(t *testing.T) *sql.DB {
	t.Helper()

	conn, err := db.Open(context.Background(), db.Config{
		Driver: "sqlite",
		DSN:    ":memory:",
	})
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

// seed creates the small users table the scripted assertions read.
func seed(t *testing.T, conn *sql.DB) {
	t.Helper()

	stmts := []string{
		`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL, active INTEGER NOT NULL DEFAULT 1)`,
		`INSERT INTO users (name, active) VALUES ('alice', 1), ('bob', 1), ('carol', 0)`,
	}

	for _, stmt := range stmts {
		if _, err := conn.Exec(stmt); err != nil {
			t.Fatalf("seed %q: %v", stmt, err)
		}
	}
}

// newEnv installs the db module against a seeded in-memory database.
func newEnv(t *testing.T) (*hexlua.Environment, *sql.DB) {
	t.Helper()

	conn := seededDB(t)

	return newEnvWith(t, dblua.Bindings{DB: conn}), conn
}

// seededDB opens an in-memory database with the users fixture applied.
func seededDB(t *testing.T) *sql.DB {
	t.Helper()

	conn := openDB(t)
	seed(t, conn)

	return conn
}

// newEnvWith installs the db module with the supplied bindings. It goes
// through Module.Install, the same call hex/db/provider makes.
func newEnvWith(t *testing.T, bindings dblua.Bindings) *hexlua.Environment {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := dblua.New(bindings).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	return env
}

func exec(t *testing.T, env *hexlua.Environment, script, name string) {
	t.Helper()

	if err := env.ExecString(script, name); err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestQuery_returnsAllMatchingRowsWithPositionalArgs(t *testing.T) {
	env, _ := newEnv(t)

	exec(t, env, `
		local db = require("db")
		local rows, err = db.query(
			"SELECT id, name, active FROM users WHERE active = ? AND id > ? ORDER BY id", true, 0)
		if err ~= nil then error(err) end
		if #rows ~= 2 then error("expected 2 rows, got " .. #rows) end
		if rows[1].name ~= "alice" then error("row 1: " .. rows[1].name) end
		if rows[2].name ~= "bob" then error("row 2: " .. rows[2].name) end
		if rows[1].id ~= 1 then error("id type/value: " .. tostring(rows[1].id)) end
		if rows[1].active ~= 1 then error("active type/value: " .. tostring(rows[1].active)) end
	`, "query_test.lua")
}

func TestQuery_returnsAnEmptyTableWhenNothingMatches(t *testing.T) {
	env, _ := newEnv(t)

	exec(t, env, `
		local db = require("db")
		local rows, err = db.query("SELECT id, name FROM users WHERE id = ?", 999)
		if err ~= nil then error(err) end
		if rows == nil then error("expected an empty table, got nil") end
		if #rows ~= 0 then error("expected 0 rows, got " .. #rows) end
	`, "query_empty_test.lua")
}

func TestQuery_convertsPositionalArgsThroughConv(t *testing.T) {
	env, _ := newEnv(t)

	exec(t, env, `
		local db = require("db")
		local rows, err = db.query("SELECT ? AS i, ? AS f, ? AS s, ? AS n", 7, 1.5, "text", nil)
		if err ~= nil then error(err) end
		local row = rows[1]
		if row.i ~= 7 then error("integer: " .. tostring(row.i)) end
		if row.f ~= 1.5 then error("float: " .. tostring(row.f)) end
		if row.s ~= "text" then error("string: " .. tostring(row.s)) end
		if row.n ~= nil then error("nil argument: " .. tostring(row.n)) end
	`, "query_args_test.lua")
}

func TestQuery_fallsBackToStringForUnrepresentableArgs(t *testing.T) {
	env, _ := newEnv(t)

	// lua/conv cannot represent a function; the module hands the driver the
	// function's Lua string form instead of failing the call.
	exec(t, env, `
		local db = require("db")
		local rows, err = db.query("SELECT ? AS v", function() end)
		if err ~= nil then error(err) end
		local value = rows[1].v
		if type(value) ~= "string" then error("expected a string, got " .. type(value)) end
		if string.sub(value, 1, 9) ~= "function:" then error("value: " .. value) end
	`, "query_fallback_test.lua")
}

func TestQuery_handlesNullAsLuaNil(t *testing.T) {
	env, conn := newEnv(t)

	if _, err := conn.Exec(`ALTER TABLE users ADD COLUMN email TEXT`); err != nil {
		t.Fatalf("alter: %v", err)
	}

	if _, err := conn.Exec(`UPDATE users SET email = 'alice@example.com' WHERE name = 'alice'`); err != nil {
		t.Fatalf("update: %v", err)
	}

	exec(t, env, `
		local db = require("db")
		local alice, err = db.query_one("SELECT * FROM users WHERE name = 'alice'")
		if err ~= nil then error(err) end
		if alice.email ~= "alice@example.com" then error("alice email: " .. tostring(alice.email)) end

		local bob, err2 = db.query_one("SELECT * FROM users WHERE name = 'bob'")
		if err2 ~= nil then error(err2) end
		if bob.email ~= nil then error("bob email should be nil, got: " .. tostring(bob.email)) end
	`, "null_test.lua")
}

func TestQueryOne_returnsSingleRow(t *testing.T) {
	env, _ := newEnv(t)

	exec(t, env, `
		local db = require("db")
		local u, err = db.query_one("SELECT * FROM users WHERE name = ?", "alice")
		if err ~= nil then error(err) end
		if u == nil then error("expected user, got nil") end
		if u.name ~= "alice" then error("wrong user: " .. tostring(u.name)) end
		if u.id ~= 1 then error("wrong id: " .. tostring(u.id)) end
	`, "query_one_test.lua")
}

func TestQueryOne_returnsNilWhenNoMatch(t *testing.T) {
	env, _ := newEnv(t)

	exec(t, env, `
		local db = require("db")
		local u, err = db.query_one("SELECT * FROM users WHERE id = ?", 999)
		if err ~= nil then error(err) end
		if u ~= nil then error("expected nil, got " .. tostring(u.name)) end
	`, "query_one_nil_test.lua")
}

func TestExec_returnsAffectedRowsAndInsertID(t *testing.T) {
	env, conn := newEnv(t)

	exec(t, env, `
		local db = require("db")
		local r, err = db.exec("INSERT INTO users (name, active) VALUES (?, ?)", "dave", 1)
		if err ~= nil then error(err) end
		if r.rows_affected ~= 1 then error("expected 1 row affected, got " .. tostring(r.rows_affected)) end
		if r.last_insert_id == nil then error("no last_insert_id") end
	`, "exec_test.lua")

	var count int
	if err := conn.QueryRow("SELECT COUNT(*) FROM users WHERE name = 'dave'").Scan(&count); err != nil {
		t.Fatalf("verify: %v", err)
	}

	if count != 1 {
		t.Errorf("expected 1 dave row, got %d", count)
	}
}

func TestModule_reportsSqlErrorsAsTuples(t *testing.T) {
	env, _ := newEnv(t)

	exec(t, env, `
		local db = require("db")

		local rows, queryErr = db.query("SELECT * FROM does_not_exist")
		if rows ~= nil then error("expected nil rows on sql error") end
		if queryErr == nil or not string.find(tostring(queryErr), "^db%.query: ") then
			error("query error: " .. tostring(queryErr))
		end

		local row, oneErr = db.query_one("SELECT * FROM does_not_exist")
		if row ~= nil then error("expected nil row on sql error") end
		if oneErr == nil or not string.find(tostring(oneErr), "^db%.query_one: ") then
			error("query_one error: " .. tostring(oneErr))
		end

		local result, execErr = db.exec("INSERT INTO does_not_exist (x) VALUES (1)")
		if result ~= nil then error("expected nil result on sql error") end
		if execErr == nil or not string.find(tostring(execErr), "^db%.exec: ") then
			error("exec error: " .. tostring(execErr))
		end
	`, "sql_error_test.lua")
}

func TestTransaction_commitsOnSuccess(t *testing.T) {
	env, conn := newEnv(t)

	exec(t, env, `
		local db = require("db")
		local value, err = db.transaction(function(tx)
			tx.exec("INSERT INTO users (name, active) VALUES (?, 1)", "x")
			tx.exec("INSERT INTO users (name, active) VALUES (?, 1)", "y")
		end)
		if err ~= nil then error(err) end
		if value ~= true then error("expected true when the callback returns nothing") end
	`, "tx_commit_test.lua")

	var count int
	if err := conn.QueryRow("SELECT COUNT(*) FROM users WHERE name IN ('x','y')").Scan(&count); err != nil {
		t.Fatalf("verify: %v", err)
	}

	if count != 2 {
		t.Errorf("expected 2 committed rows, got %d", count)
	}
}

func TestTransaction_returnsTheCallbackValue(t *testing.T) {
	env, _ := newEnv(t)

	exec(t, env, `
		local db = require("db")

		local n, err = db.transaction(function(tx)
			local row, queryErr = tx.query_one("SELECT COUNT(*) AS n FROM users")
			if queryErr ~= nil then error(queryErr) end
			return row.n
		end)
		if err ~= nil then error(err) end
		if n ~= 3 then error("expected 3, got " .. tostring(n)) end

		local first, second = db.transaction(function(tx)
			return {answer = 42}, "ignored"
		end)
		local _ = second
		if first.answer ~= 42 then error("expected the first return value, got " .. tostring(first)) end
	`, "tx_value_test.lua")
}

func TestTransaction_rollsBackOnCallbackError(t *testing.T) {
	env, conn := newEnv(t)

	exec(t, env, `
		local db = require("db")
		local value, err = db.transaction(function(tx)
			tx.exec("INSERT INTO users (name, active) VALUES (?, 1)", "should_not_persist")
			error("intentional failure")
		end)
		if value ~= nil then error("expected nil after rollback, got " .. tostring(value)) end
		if err == nil then error("expected err to be set") end
		if err.code ~= "lua.raw" then error("err code: " .. tostring(err.code)) end
		if not string.find(tostring(err), "intentional failure", 1, true) then error("err: " .. tostring(err)) end
	`, "tx_rollback_test.lua")

	var count int
	if err := conn.QueryRow("SELECT COUNT(*) FROM users WHERE name = 'should_not_persist'").Scan(&count); err != nil {
		t.Fatalf("verify: %v", err)
	}

	if count != 0 {
		t.Errorf("rollback failed; row still present, count=%d", count)
	}
}

func TestTransaction_refusesNestedTransactions(t *testing.T) {
	env, _ := newEnv(t)

	exec(t, env, `
		local db = require("db")
		local value, err = db.transaction(function(tx)
			if tx.query == nil or tx.query_one == nil or tx.exec == nil then
				error("tx is missing an executor function")
			end
			if tx.transaction ~= nil then
				error("tx exposes a transaction function")
			end

			local called, _ = pcall(function()
				tx.transaction(function() end)
			end)
			if called then error("nested transaction call succeeded") end

			return "ok"
		end)
		if err ~= nil then error(err) end
		if value ~= "ok" then error("value: " .. tostring(value)) end
	`, "tx_nested_test.lua")
}

func TestTransaction_requiresACallbackFunction(t *testing.T) {
	env, _ := newEnv(t)

	exec(t, env, `
		local db = require("db")
		local value, err = db.transaction(42)
		if value ~= nil then error("expected nil value, got " .. tostring(value)) end
		if err == nil or not string.find(tostring(err), "expected function") then
			error("err: " .. tostring(err))
		end
	`, "tx_arg_test.lua")
}

func TestModule_reportsNoConnection(t *testing.T) {
	env := newEnvWith(t, dblua.Bindings{})

	exec(t, env, `
		local db = require("db")

		for _, name in ipairs({"query", "query_one", "exec"}) do
			local value, err = db[name]("SELECT 1")
			if value ~= nil then error(name .. " returned a value without a connection") end
			if err == nil or not string.find(tostring(err), "no connection") then
				error(name .. ": " .. tostring(err))
			end
		end

		local value, err = db.transaction(function() end)
		if value ~= nil then error("transaction returned a value without a connection") end
		if err == nil or not string.find(tostring(err), "no connection") then
			error("transaction: " .. tostring(err))
		end
	`, "no_connection_test.lua")
}

func TestBindings_usesTheConfiguredContext(t *testing.T) {
	conn := openDB(t)
	seed(t, conn)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	env := newEnvWith(t, dblua.Bindings{DB: conn, Context: ctx})

	exec(t, env, `
		local db = require("db")
		local rows, err = db.query("SELECT 1")
		if rows ~= nil then error("expected nil rows on a canceled context") end
		if err == nil or not string.find(tostring(err), "context canceled") then
			error("err: " .. tostring(err))
		end
	`, "context_test.lua")
}

func TestBindings_lockAroundCalls(t *testing.T) {
	mutex := &sync.Mutex{}
	env := newEnvWith(t, dblua.Bindings{DB: seededDB(t), Mutex: mutex})

	// Hold the mutex from the test goroutine: the Lua call must block until
	// it is released, which proves the handler takes it.
	mutex.Lock()

	done := make(chan error, 1)

	go func() {
		done <- env.ExecString(`
			local db = require("db")
			local rows, err = db.query("SELECT COUNT(*) AS n FROM users")
			if err ~= nil then error(err) end
			if rows[1].n ~= 3 then error("n: " .. tostring(rows[1].n)) end
		`, "mutex_test.lua")
	}()

	select {
	case err := <-done:
		t.Fatalf("query returned while the bindings mutex was held: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	mutex.Unlock()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Exec: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("query did not complete after the bindings mutex was released")
	}
}

func TestTransaction_doesNotHoldTheMutexAcrossItsCallback(t *testing.T) {
	env := newEnvWith(t, dblua.Bindings{DB: seededDB(t), Mutex: &sync.Mutex{}})

	done := make(chan error, 1)

	go func() {
		done <- env.ExecString(`
			local db = require("db")
			local value, err = db.transaction(function(tx)
				local result, execErr = tx.exec(
					"INSERT INTO users (name, active) VALUES (?, 1)", "mutex")
				if execErr ~= nil then error(execErr) end
				if result.rows_affected ~= 1 then error("rows affected") end
				return true
			end)
			if err ~= nil then error(err) end
			if value ~= true then error("value: " .. tostring(value)) end
		`, "mutex_transaction_test.lua")
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Exec: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("db.transaction deadlocked with a non-nil Mutex; the mutex must not be held across the callback")
	}
}

// TestModule_escapesSqlThroughPlaceholders guards the positional-argument
// path: a quote in an argument must not become SQL.
func TestModule_escapesSqlThroughPlaceholders(t *testing.T) {
	env, _ := newEnv(t)

	exec(t, env, `
		local db = require("db")
		local rows, err = db.query("SELECT name FROM users WHERE name = ?", "alice' OR '1'='1")
		if err ~= nil then error(err) end
		if #rows ~= 0 then error("injected SQL matched " .. #rows .. " rows") end
	`, "injection_test.lua")
}
