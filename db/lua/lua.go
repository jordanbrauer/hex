// Package lua exposes hex/db to Lua scripts through the "db" module.
//
// The module is a lua.Module descriptor (ADR-0026): its runtime table, Teal
// type stub and hex(3) section all derive from one New call. hex/db/provider
// installs it whenever a shared *hex/lua.Environment is bound in the
// container; consumers wiring it manually use New(bindings).Loader() or
// New(bindings).Install(env).
//
//	local db = require("db")
//
//	-- Many rows: an array of {column = value} tables, possibly empty.
//	local rows, err = db.query("SELECT id, name FROM users WHERE active = ?", true)
//	for _, row in ipairs(rows) do
//	    print(row.id, row.name)
//	end
//
//	-- One row, or (nil, nil) when nothing matches.
//	local user, err = db.query_one("SELECT * FROM users WHERE id = ?", 1)
//
//	-- Writes report rows_affected and last_insert_id.
//	local result, err = db.exec(
//	    "UPDATE users SET name = ? WHERE id = ?", "Alice", 1)
//	print(result.rows_affected, result.last_insert_id)
//
//	-- Transactions: the callback receives a tx table with query, query_one
//	-- and exec bound to one transaction — and nothing else, so a nested
//	-- transaction is refused. Throwing from the callback rolls back;
//	-- returning normally commits. The callback's first return value becomes
//	-- db.transaction's value, or true when it returns nothing.
//	local value, err = db.transaction(function(tx)
//	    tx.exec("INSERT INTO widgets (name) VALUES (?)", "sprocket")
//	    return "created"
//	end)
//
// Every function follows the module-wide (value, err) convention: the result
// and nil on success, nil and a structured error table on failure. Only a thrown error
// aborts a transaction; a returned (nil, errTable) tuple is the script's own
// business.
//
// Positional query arguments travel through lua/conv: numbers become
// int64/float64, tables become maps/slices, and Lua nil becomes SQL NULL. A
// value lua/conv cannot represent (a function, userdata or thread) is passed
// to the driver as its Lua string form rather than failing the call.
//
// Concurrency: *sql.DB is safe for concurrent use, but *lua.LState is not.
// When multiple goroutines share an LState (event handlers, web request
// handlers), pass Bindings.Mutex to serialise each call. db.transaction
// deliberately does not hold that mutex across its callback, because the
// callback's own tx.query, tx.query_one and tx.exec calls acquire it.
package lua

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"sync"
	"time"

	glua "github.com/yuin/gopher-lua"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/lua/conv"
)

// typeStub is the generated Teal .d.tl source describing the `db` module. It
// is rendered from the New descriptor by `hex gen lua`: edit the descriptor
// below, then run `just lua`, rather than editing the file by hand.
//
//go:embed db.d.tl
var typeStub string

//go:embed module.md
var moduleMD string

//go:embed docs/*.md
var docsFS embed.FS

// Bindings configures the `db` module.
type Bindings struct {
	// DB is the connection the module executes against. Required at call
	// time, not at construction time — New(Bindings{}) builds the descriptor
	// for schema and stub generation without a connection.
	DB *sql.DB

	// Mutex, when non-nil, is locked around every query, query_one and exec
	// call. Use it when multiple goroutines call require("db") functions
	// against the same *lua.LState. Nil is fine for the REPL and other
	// single-threaded contexts.
	Mutex *sync.Mutex

	// Context, when non-nil, is used for every DB call. Defaults to
	// context.Background().
	Context context.Context

	// tx, when non-nil, scopes the module to an active transaction. It is
	// set by db.transaction when it builds the callback's tx table, so the
	// same three functions run against that transaction instead of DB.
	tx *sql.Tx
}

// New returns the `db` module descriptor. It never dereferences Bindings or
// runs a handler, so New(Bindings{}) is safe and yields the complete module
// tree for schema and stub generation.
func New(b Bindings) *hexlua.Module {
	return newModule(b, false)
}

// newModule builds the descriptor shared by the module a provider installs
// and the transaction-scoped table db.transaction hands to its callback.
// scoped is true for that inner table, which exposes query, query_one and
// exec but no transaction — nested transactions are refused by construction.
func newModule(b Bindings, scoped bool) *hexlua.Module {
	short, long := hexlua.ParseDoc(moduleMD)

	m := hexlua.NewModule("db")
	m.Short = short
	m.Long = long
	m.StubDoc = "Type stub for the `db` Lua module installed by hex/db/provider."
	m.Stub = typeStub

	m.Record("exec_result", hexlua.FuncDoc(docsFS, "exec_result"),
		hexlua.RecordField{Name: "rows_affected", Type: "integer"},
		hexlua.RecordField{Name: "last_insert_id", Type: "integer"},
	)

	m.
		Func("query", b.query,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "query")),
			hexlua.Params(hexlua.Required("sql", "string")),
			hexlua.Variadic(),
			hexlua.Returns("{{string:any}}", "any"),
		).
		Func("query_one", b.queryOne,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "query_one")),
			hexlua.Params(hexlua.Required("sql", "string")),
			hexlua.Variadic(),
			hexlua.Returns("{string:any}", "any"),
		).
		Func("exec", b.exec,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "exec")),
			hexlua.Params(hexlua.Required("sql", "string")),
			hexlua.Variadic(),
			hexlua.Returns("exec_result", "any"),
		)

	if !scoped {
		// transaction needs the Lua stack itself: it calls the callback and
		// pushes the callback's first return value, which the typed
		// (value, err) Handler cannot express. The explicit params/returns
		// keep the generated stub describing the same surface (ADR-0026).
		m.Func("transaction", nil,
			hexlua.Raw(b.transaction),
			hexlua.Doc(hexlua.FuncDoc(docsFS, "transaction")),
			hexlua.Params(hexlua.Required("callback", "function(tx: db): any")),
			hexlua.Returns("any", "any"),
		)
	}

	return m
}

// executor is either a *sql.DB or *sql.Tx — the interface query, query_one
// and exec need to run against either.
type executor interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// query: db.query(sql, ...args) -> (rows, err)
func (b Bindings) query(c *hexlua.Call) (hexlua.Value, error) {
	sqlText, err := c.String(1)
	if err != nil {
		return nil, err
	}

	args := queryArgs(c)

	var rows *glua.LTable

	runErr := b.run(func(x executor) error {
		result, queryErr := x.QueryContext(b.ctx(), sqlText, args...)
		if queryErr != nil {
			return queryErr
		}

		defer func() { _ = result.Close() }()

		rows, queryErr = rowsToTable(c.L, result)

		return queryErr
	})
	if runErr != nil {
		return nil, c.Errorf("%v", runErr)
	}

	return rows, nil
}

// queryOne: db.query_one(sql, ...args) -> (row, err)
func (b Bindings) queryOne(c *hexlua.Call) (hexlua.Value, error) {
	sqlText, err := c.String(1)
	if err != nil {
		return nil, err
	}

	args := queryArgs(c)

	var row *glua.LTable

	runErr := b.run(func(x executor) error {
		rows, queryErr := x.QueryContext(b.ctx(), sqlText, args...)
		if queryErr != nil {
			return queryErr
		}

		defer func() { _ = rows.Close() }()

		if !rows.Next() {
			return rows.Err()
		}

		cols, colsErr := rows.Columns()
		if colsErr != nil {
			return colsErr
		}

		row, queryErr = scanRow(c.L, rows, cols)

		return queryErr
	})
	if runErr != nil {
		return nil, c.Errorf("%v", runErr)
	}

	return row, nil
}

// exec: db.exec(sql, ...args) -> (exec_result, err)
func (b Bindings) exec(c *hexlua.Call) (hexlua.Value, error) {
	sqlText, err := c.String(1)
	if err != nil {
		return nil, err
	}

	args := queryArgs(c)

	var result *glua.LTable

	runErr := b.run(func(x executor) error {
		res, execErr := x.ExecContext(b.ctx(), sqlText, args...)
		if execErr != nil {
			return execErr
		}

		result = c.L.NewTable()

		if n, affectedErr := res.RowsAffected(); affectedErr == nil {
			c.L.SetField(result, "rows_affected", glua.LNumber(n))
		}

		if id, idErr := res.LastInsertId(); idErr == nil {
			c.L.SetField(result, "last_insert_id", glua.LNumber(id))
		}

		return nil
	})
	if runErr != nil {
		return nil, c.Errorf("%v", runErr)
	}

	return result, nil
}

// transaction is a Raw handler: db.transaction(callback) -> (value, err).
//
// It opens a transaction, hands the callback a transaction-scoped module
// table (query, query_one and exec — no transaction, so nesting is refused),
// commits when the callback returns, and rolls back when it throws. The
// callback's first return value becomes the function's value; a callback
// that returns nothing yields true.
//
// The mutex is deliberately not held across the callback: the inner
// tx.query, tx.query_one and tx.exec calls acquire it themselves, and
// holding it here would deadlock them.
func (b Bindings) transaction(L *glua.LState) int {
	fn, ok := L.Get(1).(*glua.LFunction)
	if !ok {
		return pushError(L, fmt.Errorf(
			"db.transaction: argument #1: expected function, got %s", L.Get(1).Type()))
	}

	// The caller's arguments are still on the stack; the tuple the handler
	// returns is built from scratch from here on.
	L.SetTop(0)

	if b.DB == nil {
		return pushError(L, errors.New("db.transaction: no connection (register hex/db/provider first)"))
	}

	tx, err := b.DB.BeginTx(b.ctx(), nil)
	if err != nil {
		return pushError(L, fmt.Errorf("db.transaction: begin: %w", err))
	}

	scoped := b
	scoped.tx = tx

	// The loader builds the same (value, err) functions the provider's
	// module exposes, bound to the transaction, and pushes the table.
	loader := newModule(scoped, true).Loader()
	loader(L)

	txTable := L.Get(L.GetTop())
	L.Pop(1)

	if callErr := hexlua.CallProtected(L, fn, glua.MultRet, "db.transaction callback", txTable); callErr != nil {
		_ = tx.Rollback()

		return pushError(L, callErr)
	}

	var value glua.LValue = glua.LTrue
	if L.GetTop() > 0 {
		value = L.Get(1)
	}

	if commitErr := tx.Commit(); commitErr != nil {
		L.SetTop(0)

		return pushError(L, fmt.Errorf("db.transaction: commit: %w", commitErr))
	}

	L.SetTop(0)
	L.Push(value)
	L.Push(glua.LNil)

	return 2
}

// run resolves the executor, takes the bindings mutex when one is
// configured, and runs one DB call.
func (b Bindings) run(fn func(executor) error) error {
	x, err := b.executor()
	if err != nil {
		return err
	}

	if b.Mutex != nil {
		b.Mutex.Lock()
		defer b.Mutex.Unlock()
	}

	return fn(x)
}

// executor returns the connection the module runs against: the active
// transaction when one is in scope, otherwise the Bindings.DB.
func (b Bindings) executor() (executor, error) {
	if b.tx != nil {
		return b.tx, nil
	}

	if b.DB != nil {
		return b.DB, nil
	}

	return nil, errors.New("no connection (register hex/db/provider first)")
}

// ctx returns the context to use for a DB call, defaulting to
// context.Background when Bindings.Context is nil.
func (b Bindings) ctx() context.Context {
	if b.Context != nil {
		return b.Context
	}

	return context.Background()
}

// queryArgs converts the trailing positional arguments of query, query_one
// and exec into database/sql placeholder arguments. lua/conv handles the
// common shapes — int64 for Lua numbers, string, bool, nil for NULL, maps
// and slices for tables. A value conv cannot represent (a function, userdata
// or thread) falls back to its Lua string form rather than failing the whole
// call, matching the module's behaviour before the descriptor migration.
func queryArgs(c *hexlua.Call) []any {
	tail := c.Args(2)
	if len(tail) == 0 {
		return nil
	}

	args := make([]any, len(tail))

	for i, arg := range tail {
		value, err := conv.ToGo(arg)
		if err != nil {
			value = arg.String()
		}

		args[i] = value
	}

	return args
}

// rowsToTable materialises *sql.Rows into a Lua array of tables keyed by
// column name, so a row shape follows the query rather than a fixed schema.
func rowsToTable(L *glua.LState, rows *sql.Rows) (*glua.LTable, error) {
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	tbl := L.NewTable()
	idx := 0

	for rows.Next() {
		row, scanErr := scanRow(L, rows, cols)
		if scanErr != nil {
			return nil, scanErr
		}

		idx++
		tbl.RawSetInt(idx, row)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return tbl, nil
}

// scanRow scans one row into a fresh Lua table keyed by column name. Cell
// values are converted via valueToLua.
func scanRow(L *glua.LState, rows *sql.Rows, cols []string) (*glua.LTable, error) {
	holders := make([]any, len(cols))
	for i := range holders {
		var v any

		holders[i] = &v
	}

	if err := rows.Scan(holders...); err != nil {
		return nil, err
	}

	row := L.NewTable()

	for i, col := range cols {
		L.SetField(row, col, valueToLua(*(holders[i].(*any))))
	}

	return row, nil
}

// valueToLua converts a Go value scanned out of *sql.Rows to a Lua value. It
// covers the common driver types; unknown types fall back to fmt.Sprintf %v.
func valueToLua(v any) glua.LValue {
	if v == nil {
		return glua.LNil
	}

	switch t := v.(type) {
	case bool:
		return glua.LBool(t)
	case int64:
		return glua.LNumber(t)
	case int32:
		return glua.LNumber(t)
	case int:
		return glua.LNumber(t)
	case float64:
		return glua.LNumber(t)
	case float32:
		return glua.LNumber(t)
	case string:
		return glua.LString(t)
	case []byte:
		return glua.LString(t)
	case time.Time:
		return glua.LString(t.Format(time.RFC3339Nano))
	default:
		return glua.LString(fmt.Sprintf("%v", t))
	}
}

// pushError pushes (nil, errTable) — the module's structured error tuple for
// the Raw transaction handler, which owns its own stack. The error goes through
// the same canonical conversion seam as descriptor-bound module functions.
func pushError(L *glua.LState, err error) int {
	L.Push(glua.LNil)
	L.Push(hexlua.ErrorToLua(L, err))

	return 2
}
