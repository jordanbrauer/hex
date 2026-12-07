// Package lua exposes hex/disk to Lua scripts as the "disk" module.
//
//	local disk = require("disk")
//
//	local body, err = disk.get("notes/hello.txt")
//	local ok, err = disk.put("notes/hello.txt", "hello")
//	local present, err = disk.exists("notes/hello.txt")
//	local names, err = disk.list("notes")            -- array table
//	local n, err = disk.size("notes/hello.txt")
//	local href, err = disk.url("notes/hello.txt")    -- drivers may refuse
//	local removed, err = disk.delete("notes/hello.txt")
//
// The module operates on the application's default disk. Paths are
// forward-slash-separated and relative to the disk root; `disk.put` creates
// missing parent directories and `disk.list` is not recursive.
//
// Content is byte-oriented: disk.get returns a Lua string and disk.put
// accepts one, so binary files round-trip unchanged rather than arriving as
// a table of numbers. Lua strings hold bytes, not characters.
//
// Every function follows the module-wide (value, err) convention: the
// result and nil on success, nil and a message on failure. A missing file
// is an error tuple ("disk: not found"), not (nil, nil).
package lua

import (
	"context"
	"embed"

	"github.com/jordanbrauer/hex/disk"
	hexlua "github.com/jordanbrauer/hex/lua"
)

// TypeStub is the Teal .d.tl source describing the `disk` module. It is
// generated from the New descriptor by `hex gen-lua`: edit the descriptor
// below, then run `just lua`, rather than editing the file by hand.
//
//go:embed disk.d.tl
var TypeStub string

//go:embed module.md
var moduleMD string

//go:embed docs/*.md
var docsFS embed.FS

// Bindings configures the 'disk' module.
type Bindings struct {
	// Disk is the default backend to read/write. Required at call time,
	// not at construction time — New(Bindings{}) builds the descriptor
	// for stub generation without a backend.
	Disk disk.Disk

	// Context, when non-nil, is used for every disk call.
	// Defaults to context.Background().
	Context context.Context
}

// New returns the `disk` module descriptor. It never dereferences Bindings
// or runs a handler, so New(Bindings{}) is safe and yields the complete
// module tree for schema and stub generation.
func New(b Bindings) *hexlua.Module {
	short, long := hexlua.ParseDoc(moduleMD)

	m := hexlua.NewModule("disk")
	m.Short = short
	m.Long = long
	m.StubDoc = "Type stub for the `disk` Lua module installed by hex/disk/provider."
	m.Stub = TypeStub

	return m.
		Func("get", b.get,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "get")),
			hexlua.Params(hexlua.Required("path", "string")),
			hexlua.Returns("string", "string"),
		).
		Func("put", b.put,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "put")),
			hexlua.Params(
				hexlua.Required("path", "string"),
				hexlua.Required("content", "string"),
			),
			hexlua.Returns("boolean", "string"),
		).
		Func("delete", b.delete,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "delete")),
			hexlua.Params(hexlua.Required("path", "string")),
			hexlua.Returns("boolean", "string"),
		).
		Func("exists", b.exists,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "exists")),
			hexlua.Params(hexlua.Required("path", "string")),
			hexlua.Returns("boolean", "string"),
		).
		Func("list", b.list,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "list")),
			hexlua.Params(hexlua.Optional("prefix", "string")),
			hexlua.Returns("{string}", "string"),
		).
		Func("url", b.url,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "url")),
			hexlua.Params(hexlua.Required("path", "string")),
			hexlua.Returns("string", "string"),
		).
		Func("size", b.size,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "size")),
			hexlua.Params(hexlua.Required("path", "string")),
			hexlua.Returns("integer", "string"),
		)
}

// ctx returns the context to use for a disk call, defaulting to
// context.Background when Bindings.Context is nil.
func (b Bindings) ctx() context.Context {
	if b.Context != nil {
		return b.Context
	}

	return context.Background()
}

// get: disk.get(path) -> (content, err)
func (b Bindings) get(c *hexlua.Call) (hexlua.Value, error) {
	if b.Disk == nil {
		return nil, c.Errorf("no disk configured")
	}

	path, err := c.String(1)
	if err != nil {
		return nil, err
	}

	content, getErr := b.Disk.Get(b.ctx(), path)
	if getErr != nil {
		return nil, c.Errorf("%v", getErr)
	}

	return string(content), nil
}

// put: disk.put(path, content) -> (boolean, err)
func (b Bindings) put(c *hexlua.Call) (hexlua.Value, error) {
	if b.Disk == nil {
		return nil, c.Errorf("no disk configured")
	}

	path, err := c.String(1)
	if err != nil {
		return nil, err
	}

	content, err := c.String(2)
	if err != nil {
		return nil, err
	}

	if putErr := b.Disk.Put(b.ctx(), path, []byte(content)); putErr != nil {
		return nil, c.Errorf("%v", putErr)
	}

	return true, nil
}

// delete: disk.delete(path) -> (boolean, err)
func (b Bindings) delete(c *hexlua.Call) (hexlua.Value, error) {
	if b.Disk == nil {
		return nil, c.Errorf("no disk configured")
	}

	path, err := c.String(1)
	if err != nil {
		return nil, err
	}

	if delErr := b.Disk.Delete(b.ctx(), path); delErr != nil {
		return nil, c.Errorf("%v", delErr)
	}

	return true, nil
}

// exists: disk.exists(path) -> (boolean, err)
func (b Bindings) exists(c *hexlua.Call) (hexlua.Value, error) {
	if b.Disk == nil {
		return nil, c.Errorf("no disk configured")
	}

	path, err := c.String(1)
	if err != nil {
		return nil, err
	}

	ok, existsErr := b.Disk.Exists(b.ctx(), path)
	if existsErr != nil {
		return nil, c.Errorf("%v", existsErr)
	}

	return ok, nil
}

// list: disk.list(prefix?) -> ({string}, err)
func (b Bindings) list(c *hexlua.Call) (hexlua.Value, error) {
	if b.Disk == nil {
		return nil, c.Errorf("no disk configured")
	}

	prefix, err := c.OptString(1, "")
	if err != nil {
		return nil, err
	}

	names, listErr := b.Disk.List(b.ctx(), prefix)
	if listErr != nil {
		return nil, c.Errorf("%v", listErr)
	}

	return names, nil
}

// url: disk.url(path) -> (string, err)
func (b Bindings) url(c *hexlua.Call) (hexlua.Value, error) {
	if b.Disk == nil {
		return nil, c.Errorf("no disk configured")
	}

	path, err := c.String(1)
	if err != nil {
		return nil, err
	}

	href, urlErr := b.Disk.URL(b.ctx(), path)
	if urlErr != nil {
		return nil, c.Errorf("%v", urlErr)
	}

	return href, nil
}

// size: disk.size(path) -> (integer, err)
func (b Bindings) size(c *hexlua.Call) (hexlua.Value, error) {
	if b.Disk == nil {
		return nil, c.Errorf("no disk configured")
	}

	path, err := c.String(1)
	if err != nil {
		return nil, err
	}

	n, sizeErr := b.Disk.Size(b.ctx(), path)
	if sizeErr != nil {
		return nil, c.Errorf("%v", sizeErr)
	}

	return n, nil
}
