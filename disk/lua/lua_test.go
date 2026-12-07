package lua_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jordanbrauer/hex/disk"
	"github.com/jordanbrauer/hex/disk/local"
	disklua "github.com/jordanbrauer/hex/disk/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
)

// newEnv installs the disk module backed by d on a fresh Environment.
func newEnv(t *testing.T, d disk.Disk) *hexlua.Environment {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := disklua.New(disklua.Bindings{Disk: d}).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	return env
}

// newLocalDisk returns a local disk rooted in a per-test temporary
// directory, so the module is exercised against a real driver.
func newLocalDisk(t *testing.T) disk.Disk {
	t.Helper()

	d, err := local.New(local.Options{Root: t.TempDir()})
	if err != nil {
		t.Fatalf("local.New: %v", err)
	}

	return d
}

// errBackend is the failure every failingDisk method reports.
var errBackend = errors.New("backend down")

// failingDisk is a disk.Disk whose every bound operation fails, so the
// module's error path is exercised without a real backend. Only the methods
// the module exposes are overridden.
type failingDisk struct{ disk.Disk }

func (failingDisk) Get(context.Context, string) ([]byte, error) { return nil, errBackend }

func (failingDisk) Put(context.Context, string, []byte) error { return errBackend }

func (failingDisk) Delete(context.Context, string) error { return errBackend }

func (failingDisk) Exists(context.Context, string) (bool, error) { return false, errBackend }

func (failingDisk) List(context.Context, string) ([]string, error) { return nil, errBackend }

func (failingDisk) URL(context.Context, string) (string, error) { return "", errBackend }

func (failingDisk) Size(context.Context, string) (int64, error) { return 0, errBackend }

func TestNew_zeroBindingsBuildsSchemaWithoutTouchingDisk(t *testing.T) {
	module := disklua.New(disklua.Bindings{})

	if module.Name != "disk" {
		t.Fatalf("Name = %q, want disk", module.Name)
	}

	if module.Short == "" || module.Long == "" {
		t.Errorf("module docs not populated: short=%q long=%q", module.Short, module.Long)
	}

	if module.Stub != disklua.TypeStub {
		t.Errorf("Stub does not match TypeStub")
	}

	want := []string{"get", "put", "delete", "exists", "list", "url", "size"}

	funcs := module.Functions()
	if len(funcs) != len(want) {
		t.Fatalf("got %d functions, want %d", len(funcs), len(want))
	}

	for i, fn := range funcs {
		if fn.Name != want[i] {
			t.Errorf("function %d = %q, want %q", i, fn.Name, want[i])
		}

		if fn.Doc == "" {
			t.Errorf("%s has no doc", fn.Name)
		}

		if len(fn.Returns) != 2 {
			t.Errorf("%s returns %v, want (value, err)", fn.Name, fn.Returns)
		}
	}

	get := funcs[0]
	if len(get.Params) != 1 || get.Params[0].Name != "path" || get.Params[0].Optional {
		t.Errorf("get params = %+v", get.Params)
	}

	list := funcs[4]
	if len(list.Params) != 1 || list.Params[0].Name != "prefix" || !list.Params[0].Optional {
		t.Errorf("list params = %+v, want optional prefix", list.Params)
	}

	// With no disk, installing still works and the handler reports the
	// missing binding instead of panicking on a nil dereference.
	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := module.Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local disk = require("disk")
		local v, err = disk.get("k")
		if v ~= nil then error("expected nil value") end
		if err == nil then error("expected an error") end
		if not string.find(err, "no disk configured", 1, true) then
			error("unexpected message: " .. err)
		end
	`, "disk_no_disk.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestInstall_registersTypeStub(t *testing.T) {
	env := newEnv(t, newLocalDisk(t))

	if got := env.Types()["disk"]; got != disklua.TypeStub {
		t.Errorf("Types()[\"disk\"] = %q, want the disk stub", got)
	}
}

func TestDisk_putGetDelete(t *testing.T) {
	d := newLocalDisk(t)
	env := newEnv(t, d)

	err := env.ExecString(`
		local disk = require("disk")
		local ok, err = disk.put("notes/hello.txt", "hello")
		if err ~= nil then error(err) end
		if not ok then error("put ok=false") end

		local v, err = disk.get("notes/hello.txt")
		if err ~= nil then error(err) end
		if v ~= "hello" then error("v=" .. tostring(v)) end

		local removed, err = disk.delete("notes/hello.txt")
		if err ~= nil then error(err) end
		if not removed then error("delete ok=false") end

		local gone, err2 = disk.get("notes/hello.txt")
		if gone ~= nil then error("still present after delete: " .. tostring(gone)) end
		if not string.find(err2, "not found", 1, true) then
			error("unexpected message: " .. tostring(err2))
		end
	`, "disk_roundtrip.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	// The file is gone from the underlying disk after the Lua delete.
	if _, err := d.Get(context.Background(), "notes/hello.txt"); !errors.Is(err, disk.ErrNotFound) {
		t.Errorf("Get after delete = %v, want disk.ErrNotFound", err)
	}
}

func TestDisk_existsAndList(t *testing.T) {
	env := newEnv(t, newLocalDisk(t))

	err := env.ExecString(`
		local disk = require("disk")

		local present, err = disk.exists("notes/hello.txt")
		if err ~= nil then error(err) end
		if present then error("exists=true before put") end

		disk.put("a.txt", "a")
		disk.put("notes/hello.txt", "hello")

		local there, err2 = disk.exists("notes/hello.txt")
		if err2 ~= nil then error(err2) end
		if not there then error("exists=false after put") end

		-- The prefix is optional and the root listing is a Lua array.
		local root, err3 = disk.list()
		if err3 ~= nil then error(err3) end
		if #root ~= 2 then error("root entries=" .. tostring(#root)) end
		if root[1] ~= "a.txt" or root[2] ~= "notes" then
			error("root listing=" .. tostring(root[1]) .. "," .. tostring(root[2]))
		end

		local dotted, err4 = disk.list(".")
		if err4 ~= nil then error(err4) end
		if #dotted ~= 2 then error("dotted root entries=" .. tostring(#dotted)) end

		local notes, err5 = disk.list("notes")
		if err5 ~= nil then error(err5) end
		if #notes ~= 1 or notes[1] ~= "notes/hello.txt" then
			error("notes listing=" .. tostring(notes[1]))
		end
	`, "disk_list.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestDisk_roundTripsBinaryContent(t *testing.T) {
	d := newLocalDisk(t)
	env := newEnv(t, d)

	err := env.ExecString(`
		local disk = require("disk")

		-- Lua strings are byte strings: zeros and non-UTF-8 bytes must
		-- survive the round trip rather than becoming a number table.
		local payload = string.char(0, 255, 65, 0)
		local ok, err = disk.put("bin/data", payload)
		if err ~= nil then error(err) end
		if not ok then error("put ok=false") end

		local body, err2 = disk.get("bin/data")
		if err2 ~= nil then error(err2) end
		if type(body) ~= "string" then error("body type=" .. type(body)) end
		if #body ~= 4 then error("body length=" .. tostring(#body)) end
		if string.byte(body, 1) ~= 0 then error("byte 1=" .. tostring(string.byte(body, 1))) end
		if string.byte(body, 2) ~= 255 then error("byte 2=" .. tostring(string.byte(body, 2))) end
		if string.byte(body, 3) ~= 65 then error("byte 3=" .. tostring(string.byte(body, 3))) end
		if string.byte(body, 4) ~= 0 then error("byte 4=" .. tostring(string.byte(body, 4))) end
	`, "disk_binary.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	content, err := d.Get(context.Background(), "bin/data")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	want := []byte{0, 255, 65, 0}
	if len(content) != len(want) {
		t.Fatalf("stored content = %v, want %v", content, want)
	}

	for i := range want {
		if content[i] != want[i] {
			t.Fatalf("stored content = %v, want %v", content, want)
		}
	}
}

func TestDisk_size(t *testing.T) {
	env := newEnv(t, newLocalDisk(t))

	err := env.ExecString(`
		local disk = require("disk")
		disk.put("s.txt", "hello")

		local n, err = disk.size("s.txt")
		if err ~= nil then error(err) end
		if n ~= 5 then error("size=" .. tostring(n)) end

		local missing, err2 = disk.size("missing.txt")
		if missing ~= nil then error("missing size not nil") end
		if err2 == nil then error("missing size did not fail") end
	`, "disk_size.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestDisk_url(t *testing.T) {
	env := newEnv(t, newLocalDisk(t))

	err := env.ExecString(`
		local disk = require("disk")
		disk.put("s.txt", "hello")

		local href, err = disk.url("s.txt")
		if href ~= nil then error("href=" .. tostring(href)) end
		if err == nil then error("url did not fail") end
		if not string.find(err, "not supported", 1, true) then
			error("unexpected message: " .. err)
		end
	`, "disk_url_unsupported.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	d, err := local.New(local.Options{Root: t.TempDir(), URLPrefix: "https://cdn.example.com"})
	if err != nil {
		t.Fatalf("local.New: %v", err)
	}

	env = newEnv(t, d)

	err = env.ExecString(`
		local disk = require("disk")
		disk.put("s.txt", "hello")

		local href, err = disk.url("s.txt")
		if err ~= nil then error(err) end
		if href ~= "https://cdn.example.com/s.txt" then error("href=" .. tostring(href)) end
	`, "disk_url.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestDisk_errorPathReturnsTuple(t *testing.T) {
	env := newEnv(t, failingDisk{})

	err := env.ExecString(`
		local disk = require("disk")

		local v, err = disk.get("k")
		if v ~= nil or err == nil then error("get did not fail as a tuple") end

		local p, err2 = disk.put("k", "v")
		if p ~= nil or err2 == nil then error("put did not fail as a tuple") end

		local d, err3 = disk.delete("k")
		if d ~= nil or err3 == nil then error("delete did not fail as a tuple") end

		local e, err4 = disk.exists("k")
		if e ~= nil or err4 == nil then error("exists did not fail as a tuple") end

		local l, err5 = disk.list()
		if l ~= nil or err5 == nil then error("list did not fail as a tuple") end

		local u, err6 = disk.url("k")
		if u ~= nil or err6 == nil then error("url did not fail as a tuple") end

		local s, err7 = disk.size("k")
		if s ~= nil or err7 == nil then error("size did not fail as a tuple") end

		if not string.find(err, "disk.get: backend down", 1, true) then
			error("unexpected get message: " .. err)
		end
	`, "disk_errors.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestDisk_argumentErrorsAreTuples(t *testing.T) {
	env := newEnv(t, newLocalDisk(t))

	err := env.ExecString(`
		local disk = require("disk")

		local v, err = disk.get()
		if v ~= nil then error("get() value not nil") end
		if not string.find(err, "argument #1", 1, true) then
			error("unexpected message: " .. tostring(err))
		end

		local v2, err2 = disk.get(true)
		if v2 ~= nil then error("get(true) value not nil") end
		if not string.find(err2, "expected string", 1, true) then
			error("unexpected message: " .. tostring(err2))
		end

		local p, err3 = disk.put("k")
		if p ~= nil then error("put(k) value not nil") end
		if not string.find(err3, "argument #2", 1, true) then
			error("unexpected message: " .. tostring(err3))
		end

		local l, err4 = disk.list(true)
		if l ~= nil then error("list(true) value not nil") end
		if not string.find(err4, "expected string", 1, true) then
			error("unexpected message: " .. tostring(err4))
		end
	`, "disk_args.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestDisk_rejectsAbsoluteAndTraversalPaths(t *testing.T) {
	env := newEnv(t, newLocalDisk(t))

	err := env.ExecString(`
		local disk = require("disk")

		local v, err = disk.put("../escape.txt", "x")
		if v ~= nil then error("traversal put value not nil") end
		if not string.find(err, "invalid path", 1, true) then
			error("unexpected traversal message: " .. tostring(err))
		end

		local v2, err2 = disk.get("/etc/passwd")
		if v2 ~= nil then error("absolute get value not nil") end
		if not string.find(err2, "invalid path", 1, true) then
			error("unexpected absolute message: " .. tostring(err2))
		end
	`, "disk_paths.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestDisk_listEmptyRootAndMissingPrefix(t *testing.T) {
	env := newEnv(t, newLocalDisk(t))

	err := env.ExecString(`
		local disk = require("disk")

		local root, err = disk.list()
		if err ~= nil then error(err) end
		if root == nil then error("empty root list is nil, want an empty table") end
		if #root ~= 0 then error("empty root entries=" .. tostring(#root)) end

		local missing, err2 = disk.list("nope")
		if missing ~= nil then error("missing prefix value not nil") end
		if err2 == nil then error("missing prefix did not fail") end
		if not string.find(err2, "not found", 1, true) then
			error("unexpected message: " .. tostring(err2))
		end
	`, "disk_list_empty.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

// ctxKey is the context key TestBindings_contextReachesDiskCalls stores its
// marker under.
type ctxKey struct{}

// ctxRecordingDisk records the context the module hands to a disk call, so
// Bindings.Context propagation is pinned without a failing backend.
type ctxRecordingDisk struct {
	disk.Disk
	got context.Context
}

func (d *ctxRecordingDisk) Exists(ctx context.Context, _ string) (bool, error) {
	d.got = ctx

	return false, nil
}

func TestBindings_contextReachesDiskCalls(t *testing.T) {
	backend := &ctxRecordingDisk{Disk: newLocalDisk(t)}
	ctx := context.WithValue(context.Background(), ctxKey{}, "marker")

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := disklua.New(disklua.Bindings{Disk: backend, Context: ctx}).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local disk = require("disk")
		local present, err = disk.exists("x")
		if err ~= nil then error(err) end
		if present then error("exists=true") end
	`, "disk_context.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	if got := backend.got.Value(ctxKey{}); got != "marker" {
		t.Errorf("disk call context marker = %v, want marker (Bindings.Context not propagated)", got)
	}
}
