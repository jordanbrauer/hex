// Package lua bridges hex/site's build pipeline into Lua scripts as the
// "site" module.
//
// The module is a lua.Module descriptor (ADR-0026): its runtime table, Teal
// type stub and hex(3) section all derive from one New call. It exposes three
// registration functions — site.block, site.filter and site.action — which an
// installer package (hex/site/lua/provider) runs while loading the app's
// scripts during Register.
//
//	local site = require("site")
//
//	-- A :::name block handler (shortcode), rendered at build time.
//	site.block("greeting", function(ctx)
//	  return "<p>Hello " .. ctx.args .. "</p>"
//	end)
//
//	-- A content filter: receives a value plus its context, returns the
//	-- replacement. Failures fail the build.
//	local ok, err = site.filter("markdown.html", function(html, page)
//	  return (html:gsub("TODO", '<span class="todo">TODO</span>'))
//	end, 20)
//
//	-- A lifecycle action: observes a context, returns nothing. Failures are
//	logged and the build continues.
//	local ok, err = site.action("build.after", function(ctx)
//	  print("built " .. #ctx.entries .. " pages")
//	end)
//
// Filters and actions register into the "site.hooks" registry (site/hooks),
// so Lua and Go hooks share one priority-ordered catalogue (decision-14).
// Register site/provider before hex/site/lua/provider: the site provider binds
// the registry in Register and freezes it at Boot, and script loading must
// fall between the two. site.block needs no registry and keeps working on its
// own.
//
// Scripts load from the same Source FS as blocks, after the module is
// installed and before the registry freezes, so a reload rebuilds through the
// hooks serving started with. Hooks run at build and reload time, never per
// request.
//
// Context tables are explicit and documented (docs/page.md, docs/site_context.md),
// not reflected from Go structs. A filter changes the corpus by returning a
// replacement value; a context is read-only by convention. A page's rendered
// artifacts (html, plaintext, toc) appear only in the hook that owns them, and
// HTML versus TOC/plaintext stay independent.
//
// Lua hook and block callbacks run through hex/lua's protected call plus a
// last-resort recover. A filter or block failure (raw Lua error, runtime error,
// Go binding panic, or structured Lua error table) fails the build with a
// canonical error preserving code/kind/attrs and a local traceback; an action
// failure is logged with its traceback and the remaining actions still run.
// Scripts and hooks run synchronously at build/reload time — never per request —
// and asynchronous event/actor handlers must not call a Lua state directly
// without an owner loop/serialization. Lua is trusted per decision-6; recover
// cannot catch infinite loops, OOM, or fatal runtime errors.
package lua

import (
	"embed"
	"fmt"
	"io/fs"
	"strings"

	glua "github.com/yuin/gopher-lua"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/site/hooks"
)

// typeStub is the generated Teal .d.tl source describing the "site" module. It
// is rendered from the New descriptor by `hex gen lua`: edit the descriptor
// below, then run `just lua`, rather than editing the file by hand.
//
//go:embed site.d.tl
var typeStub string

//go:embed module.md
var moduleMD string

//go:embed docs/*.md
var docsFS embed.FS

// Bindings configures the "site" module. New never dereferences a field, so
// New(Bindings{}) describes the module for stub generation.
type Bindings struct {
	// Blocks is the handler registry site.block writes into. Required for
	// site.block at call time; nil leaves the other functions working.
	Blocks *Blocks

	// Hooks is the site build registry site.filter and site.action write
	// into. Optional: when nil (no site/provider registered) the two
	// functions return an error naming the fix, and site.block still works.
	Hooks *hooks.Registry
}

// New returns the "site" module descriptor. It never dereferences Bindings or
// runs a handler, so New(Bindings{}) is safe and yields the complete module
// tree for schema and stub generation.
func New(b Bindings) *hexlua.Module {
	short, long := hexlua.ParseDoc(moduleMD)

	m := hexlua.NewModule("site")
	m.Short = short
	m.Long = long
	m.StubDoc = "Type stub for the `site` Lua module installed by hex/site/lua/provider."
	m.Stub = typeStub

	m.Record("block_context", hexlua.FuncDoc(docsFS, "block_context"),
		hexlua.RecordField{Name: "name", Type: "string"},
		hexlua.RecordField{Name: "args", Type: "string"},
		hexlua.RecordField{Name: "body", Type: "string"},
	).Record("toc_item", hexlua.FuncDoc(docsFS, "toc_item"),
		hexlua.RecordField{Name: "level", Type: "integer"},
		hexlua.RecordField{Name: "id", Type: "string"},
		hexlua.RecordField{Name: "text", Type: "string"},
	).Record("infobox_field", hexlua.FuncDoc(docsFS, "infobox_field"),
		hexlua.RecordField{Name: "key", Type: "string"},
		hexlua.RecordField{Name: "value", Type: "any"},
	).Record("frontmatter", hexlua.FuncDoc(docsFS, "frontmatter"),
		hexlua.RecordField{Name: "title", Type: "string"},
		hexlua.RecordField{Name: "summary", Type: "string"},
		hexlua.RecordField{Name: "aliases", Type: "{string}"},
		hexlua.RecordField{Name: "redirect_from", Type: "{string}"},
		hexlua.RecordField{Name: "tags", Type: "{string}"},
		hexlua.RecordField{Name: "owner", Type: "string"},
		hexlua.RecordField{Name: "verified_until", Type: "string"},
		hexlua.RecordField{Name: "infobox", Type: "{infobox_field}"},
		hexlua.RecordField{Name: "extra", Type: "{string:any}"},
	).Record("page_section", hexlua.FuncDoc(docsFS, "page_section"),
		hexlua.RecordField{Name: "name", Type: "string"},
		hexlua.RecordField{Name: "prefix", Type: "string"},
		hexlua.RecordField{Name: "title", Type: "string"},
	).Record("page_meta", hexlua.FuncDoc(docsFS, "page_meta"),
		hexlua.RecordField{Name: "tags", Type: "{string}"},
		hexlua.RecordField{Name: "aliases", Type: "{string}"},
		hexlua.RecordField{Name: "redirect_from", Type: "{string}"},
		hexlua.RecordField{Name: "owner", Type: "string"},
		hexlua.RecordField{Name: "verified_until", Type: "string"},
		hexlua.RecordField{Name: "infobox", Type: "{infobox_field}"},
		hexlua.RecordField{Name: "extra", Type: "{string:any}"},
	).Record("page_flags", hexlua.FuncDoc(docsFS, "page_flags"),
		hexlua.RecordField{Name: "draft", Type: "boolean"},
	).Record("document", hexlua.FuncDoc(docsFS, "document"),
		hexlua.RecordField{Name: "id", Type: "string"},
		hexlua.RecordField{Name: "fields", Type: "{string:string}"},
	).Record("entry_summary", hexlua.FuncDoc(docsFS, "entry_summary"),
		hexlua.RecordField{Name: "slug", Type: "string"},
		hexlua.RecordField{Name: "title", Type: "string"},
		hexlua.RecordField{Name: "summary", Type: "string"},
	).Record("site_info", hexlua.FuncDoc(docsFS, "site_info"),
		hexlua.RecordField{Name: "title", Type: "string"},
		hexlua.RecordField{Name: "description", Type: "string"},
		hexlua.RecordField{Name: "github_url", Type: "string"},
	).Record("page", hexlua.FuncDoc(docsFS, "page"),
		hexlua.RecordField{Name: "slug", Type: "string"},
		hexlua.RecordField{Name: "title", Type: "string"},
		hexlua.RecordField{Name: "summary", Type: "string"},
		hexlua.RecordField{Name: "source_path", Type: "string"},
		hexlua.RecordField{Name: "section", Type: "page_section"},
		hexlua.RecordField{Name: "meta", Type: "page_meta"},
		hexlua.RecordField{Name: "flags", Type: "page_flags"},
		hexlua.RecordField{Name: "html", Type: "string | nil"},
		hexlua.RecordField{Name: "plaintext", Type: "string | nil"},
		hexlua.RecordField{Name: "toc", Type: "{toc_item} | nil"},
	).Record("site_context", hexlua.FuncDoc(docsFS, "site_context"),
		hexlua.RecordField{Name: "info", Type: "site_info"},
		hexlua.RecordField{Name: "entries", Type: "{entry_summary}"},
	)

	return m.
		Func("block", b.block,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "block")),
			hexlua.Params(
				hexlua.Required("name", "string"),
				hexlua.Required("fn", "(function(ctx: any): string)"),
			),
			hexlua.Returns("boolean", "string"),
		).
		Func("filter", b.filter,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "filter")),
			hexlua.Params(
				hexlua.Required("name", "string"),
				hexlua.Required("fn", "(function(value: any, context: any): any)"),
				hexlua.Optional("priority", "integer"),
			),
			hexlua.Returns("boolean", "string"),
		).
		Func("action", b.action,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "action")),
			hexlua.Params(
				hexlua.Required("name", "string"),
				hexlua.Required("fn", "(function(context: any))"),
				hexlua.Optional("priority", "integer"),
			),
			hexlua.Returns("boolean", "string"),
		)
}

// block: site.block(name, fn) -> (true, err)
//
// The handler receives a block_context table and must return the block's HTML
// as a string; the HTML replaces the :::name block verbatim at render time.
func (b Bindings) block(c *hexlua.Call) (hexlua.Value, error) {
	if b.Blocks == nil {
		return nil, c.Errorf("no block registry configured (site/lua/provider wires one)")
	}

	name, err := c.String(1)
	if err != nil {
		return nil, err
	}

	fn, err := c.Function(2)
	if err != nil {
		return nil, err
	}

	L := c.L

	b.Blocks.Register(name, func(ctx BlockContext) (string, error) {
		table := L.NewTable()
		table.RawSetString("name", glua.LString(ctx.Name))
		table.RawSetString("args", glua.LString(ctx.Args))
		table.RawSetString("body", glua.LString(ctx.Body))

		return callString(L, "site.block "+name, fn, table)
	})

	return true, nil
}

// filter: site.filter(name, fn, priority?) -> (true, err)
//
// The callback receives the hook's value and its context table and must return
// the replacement value (optionally followed by an error message). Anything
// else is a registration misuse reported here; a failure at build time is
// strict and fails the build.
func (b Bindings) filter(c *hexlua.Call) (hexlua.Value, error) {
	name, fn, priority, err := hookArgs(c)
	if err != nil {
		return nil, err
	}

	if b.Hooks == nil {
		return nil, c.Errorf("site.hooks is not bound: register site/provider before site/lua/provider")
	}

	if err := checkHook(name, hooks.FilterKind); err != nil {
		return nil, c.Errorf("%v", err)
	}

	L := c.L

	err = b.Hooks.RegisterFilter(name, priority, func(value, ctx any) (any, error) {
		return callFilter(L, name, fn, value, ctx)
	})
	if err != nil {
		return nil, c.Errorf("%v", err)
	}

	return true, nil
}

// action: site.action(name, fn, priority?) -> (true, err)
//
// The callback receives the hook's context table and returns nothing. A Lua
// error is tolerant: the registry logs it and the remaining actions still run.
func (b Bindings) action(c *hexlua.Call) (hexlua.Value, error) {
	name, fn, priority, err := hookArgs(c)
	if err != nil {
		return nil, err
	}

	if b.Hooks == nil {
		return nil, c.Errorf("site.hooks is not bound: register site/provider before site/lua/provider")
	}

	if err := checkHook(name, hooks.ActionKind); err != nil {
		return nil, c.Errorf("%v", err)
	}

	L := c.L

	err = b.Hooks.RegisterAction(name, priority, func(ctx any) error {
		return callAction(L, name, fn, ctx)
	})
	if err != nil {
		return nil, c.Errorf("%v", err)
	}

	return true, nil
}

// hookArgs reads the (name, fn, priority?) arguments site.filter and
// site.action share.
func hookArgs(c *hexlua.Call) (string, *glua.LFunction, int, error) {
	name, err := c.String(1)
	if err != nil {
		return "", nil, 0, err
	}

	fn, err := c.Function(2)
	if err != nil {
		return "", nil, 0, err
	}

	priority := int64(hooks.DefaultPriority)

	if c.Arg(3) != glua.LNil {
		value, err := c.Int(3)
		if err != nil {
			return "", nil, 0, fmt.Errorf("priority: %w", err)
		}

		priority = value
	}

	return name, fn, int(priority), nil
}

// checkHook rejects a hook name outside the catalogue, or one of the other
// kind, before any conversion work: an unknown name would otherwise silently
// never run.
func checkHook(name string, kind hooks.Kind) error {
	for _, h := range hooks.Catalogue() {
		if h.Name != name {
			continue
		}

		if h.Kind != kind {
			return fmt.Errorf("hook %q is %s, not %s", name, h.Kind, kind)
		}

		return nil
	}

	return fmt.Errorf("unknown hook %q", name)
}

// callString invokes a block handler under a protected call plus a last-resort
// recover and requires a string result.
func callString(L *glua.LState, source string, fn *glua.LFunction, args ...glua.LValue) (out string, err error) {
	err = hexlua.Protect(source, func() error {
		if callErr := hexlua.CallProtected(L, fn, 1, source, args...); callErr != nil {
			return callErr
		}

		ret := L.Get(-1)
		L.Pop(1)

		result, ok := ret.(glua.LString)
		if !ok {
			return fmt.Errorf("handler returned %s, want string HTML", ret.Type())
		}

		out = string(result)

		return nil
	})
	if err != nil {
		return "", err
	}

	return out, nil
}

// LoadFS executes every *.lua file under fsys in lexical path order, so
// scripts can require("site") and register blocks, filters and actions. Load
// it after installing the module and before the site's hook registry freezes.
func LoadFS(env *hexlua.Environment, fsys fs.FS) error {
	if fsys == nil {
		return nil
	}

	return fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() || !strings.HasSuffix(strings.ToLower(p), ".lua") {
			return nil
		}

		src, err := fs.ReadFile(fsys, p)
		if err != nil {
			return fmt.Errorf("site/lua: read %s: %w", p, err)
		}

		if err := env.ExecString(string(src), p); err != nil {
			return fmt.Errorf("site/lua: %s: %w", p, err)
		}

		return nil
	})
}
