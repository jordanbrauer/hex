package lua_test

import (
	"context"
	"errors"
	"strings"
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

// newMountEnv installs the disk module with a mount resolver, so its default
// disk and disk.mount handles are exercised through a real Environment.
func newMountEnv(t *testing.T, mounts *disk.Mounts) *hexlua.Environment {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	bindings := disklua.Bindings{Disk: mounts.Default(), Mounts: mounts}
	if err := disklua.New(bindings).Install(env); err != nil {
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
		if not string.find(tostring(err), "no disk configured", 1, true) then
			error("unexpected message: " .. tostring(err))
		end
	`, "disk_no_disk.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestNew_descriptorDeclaresOperationsAndHandleRecord(t *testing.T) {
	module := disklua.New(disklua.Bindings{})

	want := []string{"get", "put", "delete", "exists", "list", "url", "size", "mount"}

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

	// The mount function returns the handle record, which mirrors the seven
	// operations the module exposes to Lua.
	mount := funcs[7]
	if len(mount.Params) != 1 || mount.Params[0].Name != "name" || mount.Params[0].Optional {
		t.Errorf("mount params = %+v", mount.Params)
	}

	if got := mount.Returns; len(got) != 2 || got[0] != "disk_handle" {
		t.Errorf("mount returns = %v, want (disk_handle, err)", got)
	}
}

// handleSignature spells the Teal function type a handle record field must
// carry for one module operation, so the record is checked against the same
// params and returns the module declares.
func handleSignature(fn *hexlua.Function) string {
	params := make([]string, 0, len(fn.Params))
	for _, p := range fn.Params {
		params = append(params, p.Name+": "+p.Type)
	}

	return "function(" + strings.Join(params, ", ") + "): (" + strings.Join(fn.Returns, ", ") + ")"
}

func TestNew_handleRecordMirrorsTheModuleOperations(t *testing.T) {
	module := disklua.New(disklua.Bindings{})
	funcs := module.Functions()

	records := module.Records()
	if len(records) != 1 || records[0].Name != "disk_handle" {
		t.Fatalf("records = %+v, want one disk_handle record", records)
	}

	if records[0].Doc == "" {
		t.Error("disk_handle record has no doc")
	}

	fields := records[0].Fields

	// mount is not part of the handle: a handle cannot reach another disk.
	operations := make([]*hexlua.Function, 0, len(funcs))
	for _, fn := range funcs {
		if fn.Name != "mount" {
			operations = append(operations, fn)
		}
	}

	if len(fields) != len(operations) {
		t.Fatalf("disk_handle fields = %d, want %d", len(fields), len(operations))
	}

	for i, fn := range operations {
		if fields[i].Name != fn.Name {
			t.Errorf("disk_handle field %d = %q, want %q", i, fields[i].Name, fn.Name)
		}

		want := handleSignature(fn)
		if fields[i].Type != want {
			t.Errorf("disk_handle field %q type = %q, want %q", fields[i].Name, fields[i].Type, want)
		}
	}
}

func TestDisk_mountWithoutResolverReturnsTuple(t *testing.T) {
	env := newEnv(t, newLocalDisk(t))

	err := env.ExecString(`
		local disk = require("disk")

		local handle, err = disk.mount("media")
		if handle ~= nil then error("mount value not nil without a resolver") end
		if err == nil then error("mount did not fail without a resolver") end
		if not string.find(tostring(err), "no disks configured", 1, true) then
			error("unexpected mount message: " .. tostring(err))
		end
	`, "disk_mount_no_resolver.lua")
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
		if not string.find(tostring(err2), "not found", 1, true) then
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
		if not string.find(tostring(err), "not supported", 1, true) then
			error("unexpected message: " .. tostring(err))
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

		if not string.find(tostring(err), "disk.get: backend down", 1, true) then
			error("unexpected get message: " .. tostring(err))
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
		if not string.find(tostring(err), "argument #1", 1, true) then
			error("unexpected message: " .. tostring(err))
		end

		local v2, err2 = disk.get(true)
		if v2 ~= nil then error("get(true) value not nil") end
		if not string.find(tostring(err2), "expected string", 1, true) then
			error("unexpected message: " .. tostring(err2))
		end

		local p, err3 = disk.put("k")
		if p ~= nil then error("put(k) value not nil") end
		if not string.find(tostring(err3), "argument #2", 1, true) then
			error("unexpected message: " .. tostring(err3))
		end

		local l, err4 = disk.list(true)
		if l ~= nil then error("list(true) value not nil") end
		if not string.find(tostring(err4), "expected string", 1, true) then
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
		if not string.find(tostring(err), "invalid path", 1, true) then
			error("unexpected traversal message: " .. tostring(err))
		end

		local v2, err2 = disk.get("/etc/passwd")
		if v2 ~= nil then error("absolute get value not nil") end
		if not string.find(tostring(err2), "invalid path", 1, true) then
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
		if not string.find(tostring(err2), "not found", 1, true) then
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

// newLocalMounts returns a resolver over a default "uploads" disk and a named
// "media" disk, both real local backends in per-test temporary roots. The media
// disk carries a URL prefix so handle.url is observable.
func newLocalMounts(t *testing.T) (*disk.Mounts, disk.Disk, disk.Disk) {
	t.Helper()

	uploads := newLocalDisk(t)

	media, err := local.New(local.Options{Root: t.TempDir(), URLPrefix: "https://cdn.example.com/media"})
	if err != nil {
		t.Fatalf("local.New: %v", err)
	}

	mounts, err := disk.NewMounts("uploads",
		disk.Mount{Name: "uploads", Driver: "local", Disk: uploads},
		disk.Mount{Name: "media", Driver: "s3", Disk: media},
	)
	if err != nil {
		t.Fatalf("NewMounts: %v", err)
	}

	return mounts, uploads, media
}

func TestDisk_mountHandleOperatesOnNamedDisk(t *testing.T) {
	mounts, uploads, media := newLocalMounts(t)
	env := newMountEnv(t, mounts)

	err := env.ExecString(`
		local disk = require("disk")

		-- The module's own functions keep using the default disk.
		local ok, err = disk.put("shared.txt", "default")
		if err ~= nil then error(err) end
		if not ok then error("default put ok=false") end

		local handle, err = disk.mount("media")
		if err ~= nil then error(err) end
		if type(handle) ~= "table" then error("handle type=" .. type(handle)) end

		-- A handle is bound to one disk: it cannot reach another mount.
		if handle.mount ~= nil then error("handle exposes mount") end

		local ok2, err2 = handle.put("avatars/42.png", "png")
		if err2 ~= nil then error(err2) end
		if not ok2 then error("handle put ok=false") end

		-- A path that exists on both disks stays on the disk that wrote it.
		handle.put("shared.txt", "media")

		local body, err3 = handle.get("avatars/42.png")
		if err3 ~= nil then error(err3) end
		if body ~= "png" then error("handle body=" .. tostring(body)) end

		local present, err4 = handle.exists("avatars/42.png")
		if err4 ~= nil then error(err4) end
		if not present then error("handle exists=false") end

		-- The prefix stays optional on a handle.
		local entries, err5 = handle.list()
		if err5 ~= nil then error(err5) end
		if #entries ~= 2 then error("handle entries=" .. tostring(#entries)) end

		local n, err6 = handle.size("avatars/42.png")
		if err6 ~= nil then error(err6) end
		if n ~= 3 then error("handle size=" .. tostring(n)) end

		local href, err7 = handle.url("avatars/42.png")
		if err7 ~= nil then error(err7) end
		if href ~= "https://cdn.example.com/media/avatars/42.png" then
			error("handle url=" .. tostring(href))
		end

		local removed, err8 = handle.delete("shared.txt")
		if err8 ~= nil then error(err8) end
		if not removed then error("handle delete ok=false") end

		local gone, err9 = handle.exists("shared.txt")
		if err9 ~= nil then error(err9) end
		if gone then error("handle exists=true after delete") end

		local defBody, err10 = disk.get("shared.txt")
		if err10 ~= nil then error(err10) end
		if defBody ~= "default" then error("default body=" .. tostring(defBody)) end
	`, "disk_mount.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	// The handle wrote to the media root and the module wrote to the
	// default root; neither leaked into the other.
	got, err := media.Get(context.Background(), "avatars/42.png")
	if err != nil {
		t.Fatalf("media Get: %v", err)
	}

	if string(got) != "png" {
		t.Errorf("media avatars/42.png = %q, want png", got)
	}

	if _, err := media.Get(context.Background(), "shared.txt"); !errors.Is(err, disk.ErrNotFound) {
		t.Errorf("media shared.txt = %v, want disk.ErrNotFound after handle delete", err)
	}

	got, err = uploads.Get(context.Background(), "shared.txt")
	if err != nil {
		t.Fatalf("default Get: %v", err)
	}

	if string(got) != "default" {
		t.Errorf("default shared.txt = %q, want default", got)
	}
}

func TestDisk_mountUnknownReturnsNilTuple(t *testing.T) {
	mounts, _, _ := newLocalMounts(t)
	env := newMountEnv(t, mounts)

	err := env.ExecString(`
		local disk = require("disk")

		local handle, err = disk.mount("archive")
		if handle ~= nil then error("unknown mount value not nil") end
		if err == nil then error("unknown mount did not fail") end
		if not string.find(tostring(err), "unknown mount", 1, true) then
			error("unexpected message: " .. tostring(err))
		end

		local missing, err2 = disk.mount()
		if missing ~= nil then error("mount() value not nil") end
		if not string.find(tostring(err2), "argument #1", 1, true) then
			error("unexpected message: " .. tostring(err2))
		end
	`, "disk_mount_unknown.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestDisk_mountHandleErrorPathReturnsTuple(t *testing.T) {
	mounts, err := disk.NewMounts("broken", disk.Mount{Name: "broken", Driver: "local", Disk: failingDisk{}})
	if err != nil {
		t.Fatalf("NewMounts: %v", err)
	}

	env := newMountEnv(t, mounts)

	err = env.ExecString(`
		local disk = require("disk")
		local handle, err = disk.mount("broken")
		if err ~= nil then error(err) end

		local v, err2 = handle.get("k")
		if v ~= nil or err2 == nil then error("handle.get did not fail as a tuple") end
		if not string.find(tostring(err2), "disk.get: backend down", 1, true) then
			error("unexpected message: " .. tostring(err2))
		end
	`, "disk_mount_errors.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}
