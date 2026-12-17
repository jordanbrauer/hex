package lua

import (
	"embed"
	"fmt"
	"strings"

	glua "github.com/yuin/gopher-lua"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/repl"
)

// typeStub is the generated Teal .d.tl source describing the "repl" module. It
// is rendered from NewModule's descriptor by hex gen lua and checked by
// replaying gen.RenderStub in the repl/lua tests (the module is installed by
// hex/repl/lua, not the standalone framework binding catalogue).
//
//go:embed repl.d.tl
var typeStub string

//go:embed module.md
var moduleMD string

//go:embed docs/*.md
var docsFS embed.FS

// Bindings configures the "repl" UI hook module. NewModule never dereferences
// Bindings or runs a handler, so zero bindings build the full descriptor for
// stub generation and schema checks.
type Bindings struct {
	// Scope receives keymap, command, HUD, and lifecycle registrations. It is
	// required at call time; nil returns an error tuple from each function.
	Scope *Scope
}

// NewModule returns the descriptor for the require("repl") Lua module. It
// never dereferences Bindings or runs a handler, so NewModule(Bindings{}) is
// safe and yields the complete module tree for schema and stub generation.
func NewModule(b Bindings) *hexlua.Module {
	short, long := hexlua.ParseDoc(moduleMD)

	m := hexlua.NewModule("repl")
	m.Short = short
	m.Long = long
	m.StubDoc = "Type stub for the `repl` Lua UI-hook module installed by hex/repl/lua."
	m.Stub = typeStub

	return m.
		Func("keymap", b.keymap,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "keymap")),
			hexlua.Params(
				hexlua.Required("key", "string"),
				hexlua.Required("fn", "(function(ctx: any): string)"),
			),
			hexlua.Returns("boolean", "string"),
		).
		Func("command", b.command,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "command")),
			hexlua.Params(
				hexlua.Required("name", "string"),
				hexlua.Required("description", "string"),
				hexlua.Required("fn", "(function(ctx: any, args: {string}): string)"),
			),
			hexlua.Returns("boolean", "string"),
		).
		Func("hud", b.hud,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "hud")),
			hexlua.Params(
				hexlua.Required("name", "string"),
				hexlua.Required("fn", "(function(ctx: any): string)"),
				hexlua.Optional("options", "{string:any}"),
			),
			hexlua.Returns("boolean", "string"),
		).
		Func("on", b.on,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "on")),
			hexlua.Params(
				hexlua.Required("event", "string"),
				hexlua.Required("fn", "(function(ev: any))"),
			),
			hexlua.Returns("boolean", "string"),
		)
}

// scope resolves the handler's bindings or returns a call error.
func (b Bindings) scope(c *hexlua.Call) (*Scope, error) {
	if b.Scope == nil {
		return nil, c.Errorf("repl UI hooks are not bound (install a repl/lua Scope first)")
	}

	return b.Scope, nil
}

// keymap: repl.keymap(key, fn) -> (true, err)
func (b Bindings) keymap(c *hexlua.Call) (hexlua.Value, error) {
	scope, err := b.scope(c)
	if err != nil {
		return nil, err
	}

	key, err := c.String(1)
	if err != nil {
		return nil, err
	}

	fn, err := c.Function(2)
	if err != nil {
		return nil, err
	}

	err = scope.Keymap(key, func(ctx repl.CommandContext) repl.CommandResult {
		out, callErr := scope.call("repl.keymap "+key, fn, func(L *glua.LState) []glua.LValue {
			return []glua.LValue{commandContextTable(L, ctx)}
		})
		if callErr != nil {
			return repl.CommandResult{Err: fmt.Sprintf("keymap %s: %s", key, hexlua.LocalMessage(callErr))}
		}

		return repl.CommandResult{Output: out}
	})
	if err != nil {
		return nil, c.Errorf("%v", err)
	}

	return true, nil
}

// command: repl.command(name, description, fn) -> (true, err)
func (b Bindings) command(c *hexlua.Call) (hexlua.Value, error) {
	scope, err := b.scope(c)
	if err != nil {
		return nil, err
	}

	name, err := c.String(1)
	if err != nil {
		return nil, err
	}

	description, err := c.String(2)
	if err != nil {
		return nil, err
	}

	fn, err := c.Function(3)
	if err != nil {
		return nil, err
	}

	err = scope.Command(repl.Command{
		Name:        name,
		Description: description,
		Handler: func(ctx repl.CommandContext, args []string) repl.CommandResult {
			out, callErr := scope.call("repl.command "+name, fn, func(L *glua.LState) []glua.LValue {
				return []glua.LValue{commandContextTable(L, ctx), stringListTable(L, args)}
			})
			if callErr != nil {
				return repl.CommandResult{Err: fmt.Sprintf("command :%s: %s", name, hexlua.LocalMessage(callErr))}
			}

			return repl.CommandResult{Output: out}
		},
	})
	if err != nil {
		return nil, c.Errorf("%v", err)
	}

	return true, nil
}

// hudOptions is the optional third argument to repl.hud.
type hudOptions struct {
	// Order sorts the segment within its alignment group; lower first.
	Order int `lua:"order"`
	// Align is "left" (default), "center", or "right".
	Align string `lua:"align"`
	// Update is "change" (default cached) or "render" (every render).
	Update string `lua:"update"`
}

// hud: repl.hud(name, fn, options?) -> (true, err)
func (b Bindings) hud(c *hexlua.Call) (hexlua.Value, error) {
	scope, err := b.scope(c)
	if err != nil {
		return nil, err
	}

	name, err := c.String(1)
	if err != nil {
		return nil, err
	}

	fn, err := c.Function(2)
	if err != nil {
		return nil, err
	}

	var opts hudOptions
	if err := c.OptDecode(3, &opts); err != nil {
		return nil, err
	}

	align, err := parseHUDAlignOption(opts.Align)
	if err != nil {
		return nil, c.Errorf("%v", err)
	}

	update, err := parseHUDUpdateOption(opts.Update)
	if err != nil {
		return nil, c.Errorf("%v", err)
	}

	err = scope.HUD(repl.HUDSegment{
		Name:   name,
		Order:  opts.Order,
		Align:  align,
		Update: update,
		Render: func(ctx repl.HUDContext) string {
			out, callErr := scope.call("repl.hud "+name, fn, func(L *glua.LState) []glua.LValue {
				return []glua.LValue{hudContextTable(L, ctx)}
			})
			if callErr != nil {
				return fmt.Sprintf("%s: error: %s", name, hexlua.LocalMessage(callErr))
			}

			return out
		},
	})
	if err != nil {
		return nil, c.Errorf("%v", err)
	}

	return true, nil
}

// on: repl.on(event, fn) -> (true, err)
func (b Bindings) on(c *hexlua.Call) (hexlua.Value, error) {
	scope, err := b.scope(c)
	if err != nil {
		return nil, err
	}

	event, err := c.String(1)
	if err != nil {
		return nil, err
	}

	fn, err := c.Function(2)
	if err != nil {
		return nil, err
	}

	err = scope.On(event, func(ev repl.HookEvent) error {
		_, callErr := scope.call("repl.on "+event, fn, func(L *glua.LState) []glua.LValue {
			return []glua.LValue{hookEventTable(L, ev)}
		})
		if callErr != nil {
			return fmt.Errorf("%s hook: %w", ev.Name, hexlua.SummaryError(callErr))
		}

		return nil
	})
	if err != nil {
		return nil, c.Errorf("%v", err)
	}

	return true, nil
}

// parseHUDAlignOption maps a Lua options.align string to a HUDAlign.
func parseHUDAlignOption(raw string) (repl.HUDAlign, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "left":
		return repl.HUDAlignLeft, nil
	case "center":
		return repl.HUDAlignCenter, nil
	case "right":
		return repl.HUDAlignRight, nil
	default:
		return repl.HUDAlignLeft, fmt.Errorf("repl.hud options: unknown align %q (expected left, center, or right)", raw)
	}
}

// parseHUDUpdateOption maps a Lua options.update string to a HUDUpdate.
func parseHUDUpdateOption(raw string) (repl.HUDUpdate, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "change", "on-change":
		return repl.HUDUpdateOnChange, nil
	case "render", "always", "every-render":
		return repl.HUDUpdateOnRender, nil
	default:
		return repl.HUDUpdateOnChange, fmt.Errorf("repl.hud options: unknown update %q (expected change or render)", raw)
	}
}
