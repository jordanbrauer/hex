package lua

import (
	"strings"

	glua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/repl"
)

// commandContextTable builds the ctx table passed to keymap and command
// callbacks. It exposes the stable UI subset of repl.CommandContext (app/env/
// mode/modes and cached model counts); hooks call app modules directly in the
// shared environment rather than receiving a second runtime through this table.
func commandContextTable(L *glua.LState, ctx repl.CommandContext) *glua.LTable {
	table := L.NewTable()
	table.RawSetString("app_name", glua.LString(ctx.AppName))
	table.RawSetString("env", glua.LString(ctx.Env))
	table.RawSetString("mode", glua.LString(ctx.Mode))
	table.RawSetString("modes", stringListTable(L, ctx.Modes))

	models := L.NewTable()

	if ctx.Catalog != nil {
		models.RawSetString("count", glua.LNumber(ctx.Catalog.ModelCount()))
		models.RawSetString("actions", glua.LNumber(ctx.Catalog.ActionCount()))
	}

	table.RawSetString("models", models)

	return table
}

// hudContextTable builds the ctx table passed to HUD segment callbacks.
func hudContextTable(L *glua.LState, ctx repl.HUDContext) *glua.LTable {
	table := L.NewTable()
	table.RawSetString("app_name", glua.LString(ctx.AppName))
	table.RawSetString("env", glua.LString(ctx.Env))
	table.RawSetString("mode", glua.LString(ctx.Mode))
	table.RawSetString("width", glua.LNumber(ctx.Width))

	models := L.NewTable()

	if ctx.Catalog != nil {
		models.RawSetString("count", glua.LNumber(ctx.Catalog.ModelCount()))
		models.RawSetString("actions", glua.LNumber(ctx.Catalog.ActionCount()))
	}

	table.RawSetString("models", models)

	return table
}

// hookEventTable builds the event table passed to repl.on callbacks. It
// matches repl.HookEvent's lifecycle payload.
func hookEventTable(L *glua.LState, ev repl.HookEvent) *glua.LTable {
	table := L.NewTable()
	table.RawSetString("name", glua.LString(ev.Name))
	table.RawSetString("input", glua.LString(ev.Input))
	table.RawSetString("mode", glua.LString(ev.Mode))

	if ev.Err != nil {
		table.RawSetString("error", glua.LString(ev.Err.Error()))
	} else {
		table.RawSetString("error", glua.LNil)
	}

	return table
}

// trimTraceback strips gopher-lua's stack trace tail so callback errors read
// cleanly in the REPL transcript.
func trimTraceback(msg string) string {
	if i := strings.Index(msg, "\nstack traceback:"); i >= 0 {
		return strings.TrimSpace(msg[:i])
	}

	return strings.TrimSpace(msg)
}
