---
title: Cache and disk
summary: "Wire the cache and disk providers, cache values with TTL rules, read and write files through one Disk interface, address named mounts with DSNs, keep S3 or MinIO behind the Backend hook, reach both from Lua, and test with a memory cache and a temp root."
aliases: [cache and disk, cache and file storage, caching guide, cache guide, disk guide, file storage guide, storage guide, uploads guide, s3 guide, minio guide, mounts guide]
tags: [guides, cache, disk]
owner: "@jordanbrauer"
verified_until: 2027-06-08
---

# Cache and disk

This guide works the two places a hex app keeps bytes outside a request. The
cache holds derived values that are cheap to rebuild and allowed to disappear;
a disk holds the files that must survive. They are separate packages with
separate providers, but they share a shape: an interface, a driver, a
configuration namespace, and a container binding.

The two layers, and the seam each one exposes:

```text
Cache interface                        derived, expiring bytes
  Get / Set / Delete / Has / Clear / Increment
  cache.Get[T] / Set[T] / Remember[T]  JSON helpers over the same interface
  hex/cache/provider → "cache"         memory today; Redis via a Backend hook

Disk interface                         durable files under a root
  Get / Put / Reader / Writer / List / URL / …
  disk.Mounts                          names, drivers, <driver>://<mount>/<path>
  hex/disk/provider → "disk", "disk.<name>", "disk.mounts"
                                       local today; S3/MinIO via a Backend hook
```

The exact API is in [[Cache]] and [[Disk]], the config keys are in
[[Configuration]], and the local-first decision is ADR-0008
(`docs/adr/0008-disk-local-first.md`). Every program and command below ran
against the current tree, and its output is the output those runs printed.
Durations in test output vary between runs; everything else is stable.

## Know the two layers

The question to ask is not "where do I put this?" but "what happens when it
vanishes?".

| | Cache | Disk |
|---|---|---|
| Holds | derived values: rendered fragments, lookups, counters | files: uploads, reports, exports |
| If an entry disappears | normal; rebuild it | a bug; the file is the record |
| Who owns growth | you: TTL, `Delete`, `Clear` | you: the files you write |
| Container binding | `"cache"` | `"disk"` for the default, `"disk.<name>"` per mount |
| Driver in this release | memory | local |
| Shared across processes | only with a `Backend` hook (Redis, Valkey, memcached) | only through the backend (S3/MinIO/GCS via `Backend`) |

A cache miss is not an error, and a disk miss is. Keep that asymmetry: a
lookup that misses the cache falls back to the disk or the database, while a
file that is missing from a disk is `disk.ErrNotFound` and usually a 404. The
worked example later in this guide puts one in front of the other.

## Before you start

- Go 1.26 or newer.
- A module that can import `github.com/jordanbrauer/hex`. In a project created
  by [[Install and scaffold your first project]] that is already true.
- An empty directory for the scratch module, or a scaffolded app.

The examples run in a scratch module. Point its `replace` at your hex checkout,
because a checkout's pseudo-version is not on the module proxy:

```bash
mkdir storagedemo && cd storagedemo
go mod init example.com/storagedemo
go mod edit -require=github.com/jordanbrauer/hex@v0.0.0
go mod edit -replace github.com/jordanbrauer/hex=/path/to/hex
```

Use an absolute path if the checkout is not a sibling directory. The
provider-wiring and Lua sections use a scaffolded app instead; the
[[Install and scaffold your first project]] guide covers `hex init`.

Each program below is a complete `main.go` in its own directory. Create the
directory, paste the file in, then run `go mod tidy` before `go run ./<dir>`.
Re-run tidy after pasting a program that adds an import.

## Wire the cache provider

The scaffolder wires the cache for you. Adding `--cache` to `hex init`
contributes the provider factory, the app's config file, and the framework
defaults in the config source stack.

```bash
hex init demo --module example.com/demo --db none --cache --yes
```

The command prints every file it writes and reports
`hex project created at demo` before its `Next steps` list. The generated
`app/provider/cache.go` returns the framework provider, so the only thing the
app decides is which backend it wants:

```go
package provider

import (
	"github.com/jordanbrauer/hex/cache/provider"
)

// Cache wires an in-memory cache. Swap to Redis/memcached by supplying
// a Backend function that returns your chosen implementation:
//
//	Backend: func() cache.Cache {
//	    return myredis.New(...)
//	},
func Cache() *provider.Provider {
	return &provider.Provider{
		Namespace: "cache",
	}
}
```

`config/cache.toml` carries the namespace value:

```toml
driver = "memory"
```

and `app/provider/config.go` adds the provider's embedded defaults to the
source stack, before the app's own `config/` directory so the app can override
them:

```go
Sources: []fs.FS{
	logprovider.Configs(),
	luaprovider.Configs(),
	cacheprovider.Configs(),
	config.Files,
},
```

The provider has three knobs:

| Field | Default | Meaning |
|---|---|---|
| `Binding` | `"cache"` | Container name the cache is bound under. |
| `Namespace` | `"cache"` | Config namespace consulted for `driver`. |
| `Backend` | `nil` | `func() cache.Cache`; when set it wins and config is not consulted. |

Two lifecycle facts keep the wiring simple. `Register` builds the backend and
binds it; the provider defines no `Boot` work and no `Shutdown`, because a cache
owns no connection here. The `Backend` hook therefore runs during registration
— return a lazily connecting client, not a blocking dial. The provider also
installs the `cache` Lua module when a shared [[Lua runtime|Lua environment]] is
bound (`hex/lua/provider` registers before it).

`cache.driver` is deliberately narrow: the embedded `cache.cue` allows only
`"memory"`, so an unsupported driver fails at load rather than booting a cache
that silently ignores the configuration:

```text
provider: register *provider.Provider: config: cache: schema validation failed (cache.cue)
  - driver: conflicting values "redis" and "memory"
```

A shared backend needs a `Backend` hook and your own schema contribution for
the namespace, as [[Cache]] describes.

## Read, write, and expire cache entries

`hex/cache` is byte-oriented, so a driver never guesses at your types. The
generic helpers `cache.Set`, `cache.Get`, and `cache.Remember` JSON-encode and
decode on top, which is what most application code should use.

```go
// cacheops/main.go
package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jordanbrauer/hex/cache"
	"github.com/jordanbrauer/hex/cache/memory"
)

type user struct {
	Name  string `json:"name"`
	Admin bool   `json:"admin"`
}

func main() {
	ctx := context.Background()

	// A deterministic clock turns TTL assertions into arithmetic.
	now := time.Date(2026, time.December, 8, 12, 0, 0, 0, time.UTC)
	c := memory.WithClock(func() time.Time { return now })

	if err := cache.Set(ctx, c, "user:1", user{Name: "Ada", Admin: true}, 5*time.Minute); err != nil {
		panic(err)
	}

	u, hit, err := cache.Get[user](ctx, c, "user:1")
	fmt.Printf("typed get: %+v hit=%t err=%v\n", u, hit, err)

	present, err := c.Has(ctx, "user:1")
	fmt.Printf("has: %t err=%v\n", present, err)

	if err := c.Delete(ctx, "user:1"); err != nil {
		panic(err)
	}

	present, err = c.Has(ctx, "user:1")
	fmt.Printf("has after delete: %t err=%v\n", present, err)

	// Deleting a key that is already gone is not an error.
	fmt.Printf("delete missing: %v\n", c.Delete(ctx, "user:1"))

	// A miss is (zero, false, nil), never an error.
	u, hit, err = cache.Get[user](ctx, c, "user:1")
	fmt.Printf("miss: %+v hit=%t err=%v\n", u, hit, err)

	// A positive TTL expires; the entry disappears on the next read.
	if err := c.Set(ctx, "token", []byte("abc"), time.Minute); err != nil {
		panic(err)
	}

	now = now.Add(59 * time.Second)

	token, hit, err := c.Get(ctx, "token")
	fmt.Printf("before expiry: %q hit=%t err=%v\n", token, hit, err)

	// Expiry is lazy: the entry is still counted until something reads it.
	fmt.Println("entries before reading the expired key:", c.Len())

	now = now.Add(2 * time.Second)

	token, hit, err = c.Get(ctx, "token")
	fmt.Printf("after expiry: %q hit=%t err=%v\n", token, hit, err)
	fmt.Println("entries after reading the expired key:", c.Len())

	// A zero TTL never expires, for as long as the process lives.
	if err := c.Set(ctx, "permanent", []byte("x"), 0); err != nil {
		panic(err)
	}

	now = now.Add(1000 * time.Hour)

	_, hit, _ = c.Get(ctx, "permanent")
	fmt.Println("zero TTL survived 1000h:", hit)

	// A negative TTL is refused by the helper and by the driver.
	negative := c.Set(ctx, "k", []byte("v"), -time.Second)
	negTyped := cache.Set(ctx, c, "k", "v", -time.Second)

	fmt.Println("negative TTL driver:", errors.Is(negative, cache.ErrNegativeTTL),
		"helper:", errors.Is(negTyped, cache.ErrNegativeTTL))

	// Increment is the only atomic read-modify-write in the interface.
	n, err := c.Increment(ctx, "visits", 3)
	fmt.Printf("increment from missing: %d err=%v\n", n, err)

	n, err = c.Increment(ctx, "visits", -1)
	fmt.Printf("increment again: %d err=%v\n", n, err)

	if err := c.Set(ctx, "word", []byte("hello"), 0); err != nil {
		panic(err)
	}

	_, err = c.Increment(ctx, "word", 1)
	fmt.Println("increment non-numeric:", err)

	// Clear empties the map; the memory driver always allows it.
	fmt.Println("clear:", c.Clear(ctx))
	fmt.Println("entries after clear:", c.Len())
}
```

```bash
go run ./cacheops
```

```text
typed get: {Name:Ada Admin:true} hit=true err=<nil>
has: true err=<nil>
has after delete: false err=<nil>
delete missing: <nil>
miss: {Name: Admin:false} hit=false err=<nil>
before expiry: "abc" hit=true err=<nil>
entries before reading the expired key: 1
after expiry: "" hit=false err=<nil>
entries after reading the expired key: 0
zero TTL survived 1000h: true
negative TTL driver: true helper: true
increment from missing: 3 err=<nil>
increment again: 2 err=<nil>
increment non-numeric: cache: value at "word" is not numeric: strconv.ParseInt: parsing "hello": invalid syntax
clear: <nil>
entries after clear: 0
```

Read the output as the cache contract:

- **A miss is not an error.** `cache.Get` returns the zero value, `hit=false`,
  and a `nil` error. `err != nil` means the backend failed or the stored bytes
  did not decode into `T` — not that the key is absent.
- **The TTL rule is three cases.** `ttl > 0` expires after that duration,
  `ttl == 0` never expires for the cache's lifetime, and `ttl < 0` is
  `cache.ErrNegativeTTL` from both the helper and the driver.
- **`Delete` is idempotent.** Deleting a key that is already gone is not an
  error, which is what makes eviction-after-write safe.
- **`Has` is a `Get`.** An expired entry counts as absent because `Has` reads
  through the same path.
- **`Increment` is the only atomic read-modify-write.** A missing key is
  created with `delta` and no expiration; a non-numeric value is an error; an
  expired entry starts from zero and loses its old TTL.
- **`Len` is a memory-driver extra.** It counts entries including
  expired-but-not-yet-swept ones and is not part of `Cache`. `Clear` *is* part of
  the interface, and the memory driver always allows it; a shared backend may
  refuse it.

`Remember` is the cache-aside helper used later in this guide. It returns the
cached value when present, otherwise calls the loader and stores the result.
Two details matter: it does not deduplicate concurrent callers (it is a cache,
not a lock), and if the write fails it returns the loaded value *together with*
the cache error so the caller can decide whether that is fatal. When duplicate
loader work is the thing you are avoiding, compose it with
`golang.org/x/sync/singleflight`.

## Understand expiry, eviction and concurrency

The memory driver is the only backend in this release, and its rules are the
ones your tests will assert:

- **Expiry is lazy.** There is no background sweeper. An expired entry is
  noticed on the next `Get`/`Has` for that key and deleted then. An entry
  nobody reads again stays in the map, which is why `Len` can exceed the
  number of live entries.
- **There is no capacity limit and no eviction policy.** The driver never
  evicts a live entry to make room. `Delete` and `Clear` are the only ways to
  shrink it, so a long-lived process must bound its own key space.
- **Values are copied in and out.** Mutating the slice you passed to `Set`, or
  the one `Get` returned, cannot corrupt the stored entry.
- **Every operation is safe for concurrent use.** The memory driver guards its
  map with a read-write mutex, and `Increment` takes the write lock, so
  concurrent increments do not lose updates:

```go
// concurrent/main.go
package main

import (
	"context"
	"fmt"
	"sync"

	"github.com/jordanbrauer/hex/cache/memory"
)

func main() {
	ctx := context.Background()
	c := memory.New()

	var (
		wg   sync.WaitGroup
		errs = make(chan error, 100)
	)

	for range 100 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			if _, err := c.Increment(ctx, "hits", 1); err != nil {
				errs <- err
			}
		}()
	}

	wg.Wait()
	close(errs)

	// Increment holds the same mutex as every other operation, so no
	// update is lost even though 100 goroutines race on one key.
	raw, hit, err := c.Get(ctx, "hits")
	fmt.Printf("hits=%s hit=%t err=%v goroutine errors=%d\n", raw, hit, err, len(errs))
	fmt.Println("stored entries:", c.Len())
}
```

```bash
go run ./concurrent
```

```text
hits=100 hit=true err=<nil> goroutine errors=0
stored entries: 1
```

The provider binds a singleton, so every consumer shares one cache. A second
provider instance with a different `Binding` is how you get a second,
independent cache. Under the race detector (`go run -race ./concurrent`) the
same program prints the same output and reports no data race: the exact total
comes from the mutex, not from luck.

## Wire the disk provider

There is no disk flag on `hex init` in this release, so add the provider to a
scaffolded app by hand. The framework provider does the work; the app file is
only a factory, the same shape the cache generator emits.

Create `app/provider/disk.go`:

```go
package provider

import (
	"github.com/jordanbrauer/hex/disk/provider"
)

// Disk wires the app's configured disks. Each [disks.<name>] table in
// config/disk.toml becomes a "disk.<name>" binding, the configured default
// becomes the bare "disk" binding, and the same set becomes "disk.mounts".
//
// Supply a Backend hook to build cloud drivers; the built-in switch only
// knows the local driver.
func Disk() *provider.Provider {
	return &provider.Provider{}
}
```

Add the provider's embedded defaults to `app/provider/config.go`, before the
app's own config directory:

```go
Sources: []fs.FS{
	logprovider.Configs(),
	luaprovider.Configs(),
	cacheprovider.Configs(),
	diskprovider.Configs(),
	config.Files,
},
```

The file imports the package as
`diskprovider "github.com/jordanbrauer/hex/disk/provider"`, the same alias the
generated `app/provider/config.go` uses for the cache provider, because both
packages are named `provider`.

Register it above the `// hex:providers` marker in `app/boot.go`, after the
Lua provider so the `disk` Lua module can be installed:

```go
return kernel.Register(
	provider.Config(),
	provider.Log(),
	provider.Lua(),
	provider.Cache(),
	provider.Disk(),
	provider.ReplBindings(),
	// hex:providers

	// Repl boots last so it sees every Lua module, catalog, and hook.
	provider.Repl(),
)
```

Then describe the disks in `config/disk.toml`:

```toml
default = "media"

[disks.media]
driver = "local"
root = "storage/media"

[disks.uploads]
driver = "local"
root = "storage/uploads"
```

Each `[disks.<name>]` table is one mount: a `driver` and a driver-specific
`root`. For the local driver, `root` is a directory resolved to an absolute
path against the process working directory when the provider registers, and
created if missing.

The embedded defaults merge with this file, which is the part that surprises
people. `diskprovider.Configs()` contributes its own `default = "local"` and a
`[disks.local] root = "storage"` table, and the config loader merges sources
key by key: your `config/disk.toml` overrides matching values and adds new
disks, but it does not remove the embedded `local` entry. With the file above,
the namespace holds three mounts — `local`, `media`, `uploads` — the bare
`"disk"` binding is `media`, and `"disk.local"` is still the embedded
`storage` disk. Override `[disks.local] root` to move it, or keep it as a
scratch disk. An app that adds the provider without its own `disk.toml` boots
on the embedded defaults alone.

Which disk gets the bare `"disk"` binding follows three rules, applied to the
merged namespace:

| Situation | Result |
|---|---|
| `default` names a configured disk | That disk is `"disk"`. |
| No `default`, exactly one disk | That disk is `"disk"`. |
| No `default`, several disks | Boot fails and names them, so a typo cannot silently become the default. |

Because the embedded file sets `default = "local"`, the first rule normally
wins: a multi-disk app that forgets `default` silently keeps the embedded
`local` disk as `"disk"`, not the disk it just added. The last two rules apply
only when no layer sets `default` — remove `diskprovider.Configs()` from
`Sources` and carry your own schema, or set `default = ""` in your file to
clear the embedded value.

The bindings a configuration produces:

| Binding | Value |
|---|---|
| `disk` | The default disk. |
| `disk.<name>` | Each configured disk, including the embedded `disk.local`. |
| `disk.mounts` | The `*disk.Mounts` resolver over the same set. |

The provider itself has two fields:

| Field | Default | Meaning |
|---|---|---|
| `Namespace` | `"disk"` | Config namespace decoded into mounts. |
| `Backend` | `nil` | `func(name string, cfg diskprovider.DiskConfig) (disk.Disk, error)`; when set it builds every disk instead of the built-in driver switch. |

Each entry decodes into a `DiskConfig` with a `Driver` (the DSN scheme, empty
or `"local"` for the built-in driver) and a `Root` (the driver-specific
location).

The provider fails loudly rather than half-configuring storage. Four errors
worth recognising, as the app prints them:

```text
provider: register *provider.Provider: disk/provider: decode namespace "disk": config: unknown namespace "disk"
provider: register *provider.Provider: disk/provider: namespace "disk" defines no disks
provider: register *provider.Provider: disk/provider: multiple disks configured ([local media uploads]) but no default set
provider: register *provider.Provider: disk/provider: default "cdn" is not a configured disk
```

The first means `diskprovider.Configs()` (or an app `disk.toml`) is missing
from the source stack. The second only happens when the framework defaults are
not in `Sources`, because the embedded file would otherwise supply a disk. The
third happens whenever no layer sets a `default`: with the defaults absent, or
with the embedded value cleared by `default = ""`. It lists every mount it
sees, so with the embedded defaults a cleared `default` reports
`[local media uploads]`. The fourth means a `default` names a disk you did not
configure.

> [!NOTE]
> The scaffold's `.gitignore` does not ignore `/storage/`. Add the root you
> configure so uploaded and generated files do not land in a commit. The local
> driver creates the root when the provider registers, so an ignored, empty
> directory needs no placeholder.

## Read and write files through the Disk interface

A `Disk` is one backend under one root. Paths are relative to that root, so the
interface never exposes the host filesystem's layout, and the same call sites
work when the backend becomes S3.

```go
// files/main.go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/jordanbrauer/hex/disk"
	"github.com/jordanbrauer/hex/disk/local"
)

func main() {
	ctx := context.Background()

	root, err := os.MkdirTemp("", "hex-disk-*")
	if err != nil {
		log.Fatal(err)
	}

	defer func() { _ = os.RemoveAll(root) }()

	d, err := local.New(local.Options{Root: filepath.Join(root, "storage")})
	if err != nil {
		log.Fatal(err)
	}

	// Put creates missing parent directories.
	if err := d.Put(ctx, "notes/hello.txt", []byte("hello")); err != nil {
		log.Fatal(err)
	}

	body, err := d.Get(ctx, "notes/hello.txt")
	fmt.Printf("get: %q err=%v\n", body, err)

	size, err := d.Size(ctx, "notes/hello.txt")
	fmt.Printf("size: %d err=%v\n", size, err)

	present, err := d.Exists(ctx, "notes/hello.txt")
	fmt.Printf("exists: %t err=%v\n", present, err)

	names, err := d.List(ctx, "notes")
	fmt.Printf("list notes: %v err=%v\n", names, err)

	// Copy and Move both create parents; dst is overwritten.
	if err := d.Copy(ctx, "notes/hello.txt", "notes/copy.txt"); err != nil {
		log.Fatal(err)
	}

	if err := d.Move(ctx, "notes/copy.txt", "archive/copy.txt"); err != nil {
		log.Fatal(err)
	}

	names, err = d.List(ctx, "archive")
	fmt.Printf("list archive: %v err=%v\n", names, err)

	// Backslashes are normalised to forward slashes.
	if err := d.Put(ctx, `notes\windows.txt`, []byte("ok")); err != nil {
		log.Fatal(err)
	}

	names, _ = d.List(ctx, "notes")
	fmt.Println("list notes after backslash Put:", names)

	// A missing file is ErrNotFound, not a nil result.
	_, err = d.Get(ctx, "notes/missing.txt")
	fmt.Println("missing file:", errors.Is(err, disk.ErrNotFound))

	// Paths are relative to the root; absolute and .. paths are refused.
	for _, p := range []string{"", "/etc/passwd", "../secrets", "notes/../../x"} {
		_, err := d.Get(ctx, p)
		fmt.Printf("path %-16q invalid=%t\n", p, errors.Is(err, disk.ErrInvalidPath))
	}

	// Deleting a missing file is fine; DeleteDirectory is recursive.
	fmt.Println("delete missing:", d.Delete(ctx, "notes/missing.txt"))
	fmt.Println("delete notes:", d.DeleteDirectory(ctx, "notes"))

	names, _ = d.List(ctx, ".")
	fmt.Println("root after delete:", names)

	// A local disk has no URL scheme unless one was configured.
	_, err = d.URL(ctx, "archive/copy.txt")
	fmt.Println("url unsupported:", errors.Is(err, disk.ErrNotSupported))
}
```

```bash
go run ./files
```

```text
get: "hello" err=<nil>
size: 5 err=<nil>
exists: true err=<nil>
list notes: [notes/hello.txt] err=<nil>
list archive: [archive/copy.txt] err=<nil>
list notes after backslash Put: [notes/hello.txt notes/windows.txt]
missing file: true
path ""               invalid=true
path "/etc/passwd"    invalid=true
path "../secrets"     invalid=true
path "notes/../../x"  invalid=true
delete missing: <nil>
delete notes: <nil>
root after delete: [archive]
url unsupported: true
```

The rules the output makes concrete:

- **Paths are forward-slash, relative, and validated before the driver.** A
  leading `/`, an empty string, or a `..` segment is `disk.ErrInvalidPath`;
  backslashes become forward slashes and repeated slashes collapse. `.` is
  allowed and means the disk root, which is how `List` addresses the top level.
- **`Get` reads the whole file; `Reader` streams it.** A caller that opens a
  `Reader` or `Writer` must close it; `Put`, `Get`, `Copy`, and `Move` manage
  their own handles.
- **`Put` and `Writer` create missing parents.** `Writer` opens with truncate,
  so an existing file is emptied as soon as the writer is opened, not at
  `Close`.
- **`List` returns immediate children only.** It is not recursive and its
  results carry the listed directory as a prefix, in name order.
- **Missing is `disk.ErrNotFound`,** reachable with `errors.Is`. `Delete`
  tolerates a missing file and `DeleteDirectory` is a recursive remove-all, so
  cleanup paths are safe to repeat.
- **`URL` is a capability, not a guarantee.** A local disk without a configured
  prefix returns `disk.ErrNotSupported` rather than inventing a `file://` URL.

The local driver anchors everything at `Root`, which `local.Root()` exposes. It
re-checks that every resolved path is still under that root as a second line of
defence, so validation is not the only barrier against traversal. It also
translates `os.ErrNotExist` into `disk.ErrNotFound`; other failures
(`permission denied`, a directory where a file was expected) surface as the
driver's own error.

## Address several disks with mounts and DSNs

A container key is a compile-time decision. When the storage location travels
as data — a database column holding `s3://media/avatars/42.png` — resolve it
through `disk.Mounts` instead. A DSN is
`<driver>://<mount-name>/<path>`: the scheme is the mount's **driver**, the
authority is the mount's **name**.

```go
// mounts/main.go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/jordanbrauer/hex/disk"
	"github.com/jordanbrauer/hex/disk/local"
)

func main() {
	ctx := context.Background()

	root, err := os.MkdirTemp("", "hex-mounts-*")
	if err != nil {
		log.Fatal(err)
	}

	defer func() { _ = os.RemoveAll(root) }()

	media, err := local.New(local.Options{
		Root:      filepath.Join(root, "media"),
		URLPrefix: "https://cdn.example.com",
	})
	if err != nil {
		log.Fatal(err)
	}

	uploads, err := local.New(local.Options{Root: filepath.Join(root, "uploads")})
	if err != nil {
		log.Fatal(err)
	}

	// One resolver over both disks; "uploads" is the default mount.
	mounts, err := disk.NewMounts("uploads",
		disk.Mount{Name: "media", Driver: "local", Disk: media},
		disk.Mount{Name: "uploads", Driver: "local", Disk: uploads},
	)
	if err != nil {
		log.Fatal(err)
	}

	// A DSN picks the disk and cleans the path in one step.
	d, p, err := mounts.Resolve("local://media/avatars/42.png")
	if err != nil {
		log.Fatal(err)
	}

	if err := d.Put(ctx, p, []byte("png bytes")); err != nil {
		log.Fatal(err)
	}

	href, err := d.URL(ctx, p)
	fmt.Printf("dsn: %s url: %s err=%v\n", p, href, err)

	// A plain path addresses the default mount.
	d, p, err = mounts.Resolve("backup.zip")
	if err != nil {
		log.Fatal(err)
	}

	if err := d.Put(ctx, p, []byte("zip bytes")); err != nil {
		log.Fatal(err)
	}

	fmt.Printf("default mount wrote: %s\n", p)

	// Mounts.Disk addresses a disk by name, never falling back.
	byName, err := mounts.Disk("media")
	fmt.Println("disk by name found:", byName != nil, "err:", err)

	_, err = mounts.Disk("photos")
	fmt.Println("unknown name:", errors.Is(err, disk.ErrUnknownMount))

	// Resolution failures are errors, not a silent default-disk read.
	_, _, err = mounts.Resolve("s3://media/avatars/42.png")
	fmt.Println("driver mismatch:", errors.Is(err, disk.ErrDriverMismatch))

	_, _, err = mounts.Resolve("local://photos/42.png")
	fmt.Println("unknown mount:", errors.Is(err, disk.ErrUnknownMount))

	_, _, err = mounts.Resolve("local://media")
	fmt.Println("empty DSN path:", errors.Is(err, disk.ErrInvalidPath))

	_, _, err = mounts.Resolve("local://media/../secrets")
	fmt.Println("path escape:", errors.Is(err, disk.ErrInvalidPath))

	// "." addresses the mount root, which is what List takes.
	_, p, err = mounts.Resolve("local://media/.")
	fmt.Printf("mount root: %q err=%v\n", p, err)

	// "media://media/x" is a driver mismatch, not a mount name: the
	// scheme is the driver.
	_, _, err = mounts.Resolve("media://media/avatars/42.png")
	fmt.Println("scheme is not the name:", errors.Is(err, disk.ErrDriverMismatch))

	// A single-slash typo is not a DSN at all; it is a default-mount path.
	_, p, err = mounts.Resolve("s3:/media/avatars/42.png")
	fmt.Printf("single slash typo: %q err=%v\n", p, err)
}
```

```bash
go run ./mounts
```

```text
dsn: avatars/42.png url: https://cdn.example.com/avatars/42.png err=<nil>
default mount wrote: backup.zip
disk by name found: true err: <nil>
unknown name: true
driver mismatch: true
unknown mount: true
empty DSN path: true
path escape: true
mount root: "." err=<nil>
scheme is not the name: true
single slash typo: "s3:/media/avatars/42.png" err=<nil>
```

The resolution table is the contract:

| Reference | Result |
|---|---|
| `local://media/avatars/42.png` | The `media` disk, path `avatars/42.png` |
| `local://media/.` | The `media` disk, path `.` (the mount root) |
| `avatars/42.png` | The default disk, path `avatars/42.png` |
| `s3://media/x.png` when `media` is a `local` mount | `disk.ErrDriverMismatch` |
| `local://nosuch/x.png` | `disk.ErrUnknownMount` |
| `local://media/../secrets` | `disk.ErrInvalidPath` |
| `local://media` (no path) | `disk.ErrInvalidPath` — use `.` for the root |

> [!WARNING]
> The scheme is the driver, not the mount name. `media://media/x` is a driver
> mismatch even though both strings are `media`; write `local://media/x` for a
> local mount named `media`. Resolution never falls back to the default disk,
> which is the point: a misconfigured S3 reference cannot be quietly served
> from local storage. A single-slash typo such as `s3:/media/x` is not a DSN at
> all — it is a relative path on the default disk.

The resolver is built once from configuration and never mutated, so there is
no runtime remounting: change `config/disk.toml` and restart. It is safe for
concurrent use. In an app, prefer the container bindings: `"disk"` for the
default, `"disk.<name>"` when the code already knows which disk it wants, and
`"disk.mounts"` when the reference is data.

## Keep S3 or MinIO behind the same interface

No S3, MinIO, or GCS implementation ships in this release (ADR-0008). The
supported seam is the provider's `Backend` hook, which is called once per
`[disks.<name>]` entry during `Register`:

```go
func disks() *diskprovider.Provider {
	return &diskprovider.Provider{
		Backend: func(name string, cfg diskprovider.DiskConfig) (disk.Disk, error) {
			return local.New(local.Options{
				Root:      cfg.Root,
				URLPrefix: "https://cdn.example.com/" + name,
			})
		},
	}
}
```

Swap `local.New` for a cloud driver's constructor and the rest of the wiring is
unchanged: the returned value is bound directly, so the same `Disk` interface,
the same `Mounts` resolver, and the same container keys keep working. Two rules
keep the seam honest:

- **The entry's `driver` still names the DSN scheme.** A mount configured with
  `driver = "s3"` is addressed as `s3://media/x`, whatever the hook returns.
  Keep the configured name and the implementation in agreement. Without a
  `Backend` hook, an unknown driver is a boot error rather than a silent
  substitution, so the provider will not serve an S3 configuration from a local
  directory.
- **Capabilities differ, so type-check for the optional interfaces.** `URL` is
  on `Disk`, but a driver may return `disk.ErrNotSupported` when it cannot
  produce one. Signed, expiring URLs live on the optional `disk.TempURLer`, and
  per-file visibility on `disk.Visibilizer`; a driver that cannot support them
  does not have to fake them. Local disks accept `URLPrefix` only through the
  `Backend` hook — the provider's local builder sets `Root` and nothing else,
  which is why the provider-built disk in the Lua transcript below reports
  `disk: operation not supported by this driver`.

The local driver's `URL` is the prefix with trailing slashes trimmed, plus `/`
and the cleaned path. Visibility maps to the filesystem: `Visibility` reports
public when the world-readable bit is set, and `SetVisibility` chmods between
`FileMode` (private) and `PublicFileMode` (public).

## A worked example: cache a file lookup

The two layers meet in the cache-aside read: look in the cache, fall back to
the disk, store the result. This program boots the same provider stack a hex
app registers, writes a report through a DSN, and then proves the second read
never reaches the disk. Its app config also re-roots the embedded `local` disk
inside the temp directory, so the run leaves nothing behind.

```go
// storage/main.go
package main

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"testing/fstest"
	"time"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/cache"
	cacheprovider "github.com/jordanbrauer/hex/cache/provider"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/disk"
	"github.com/jordanbrauer/hex/disk/local"
	diskprovider "github.com/jordanbrauer/hex/disk/provider"
)

func main() {
	ctx := context.Background()

	root, err := os.MkdirTemp("", "hex-storage-*")
	if err != nil {
		log.Fatal(err)
	}

	defer func() { _ = os.RemoveAll(root) }()

	kernel := hex.New()

	// The same provider stack a hex app registers: config first, then the
	// cache and disk providers that read from it.
	if err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{
			cacheprovider.Configs(),
			diskprovider.Configs(),
			configFS(root),
		}},
		&cacheprovider.Provider{},
		&diskprovider.Provider{
			// The built-in switch only builds local disks with a root. The
			// hook can give each one a URL prefix (or build a cloud driver).
			Backend: func(name string, cfg diskprovider.DiskConfig) (disk.Disk, error) {
				return local.New(local.Options{
					Root:      cfg.Root,
					URLPrefix: "https://cdn.example.com/" + name,
				})
			},
		},
	); err != nil {
		log.Fatal("register: ", err)
	}

	if err := kernel.Bootstrap(ctx); err != nil {
		log.Fatal("bootstrap: ", err)
	}

	defer func() { _ = kernel.Shutdown(ctx) }()

	c, err := container.Make[cache.Cache](kernel, "cache")
	if err != nil {
		log.Fatal("resolve cache: ", err)
	}

	mounts, err := container.Make[*disk.Mounts](kernel, "disk.mounts")
	if err != nil {
		log.Fatal("resolve mounts: ", err)
	}

	// Write the report through a DSN, then read it back through the same
	// DSN. The disk lookup is wrapped in cache-aside, keyed by the DSN.
	const ref = "local://media/reports/daily.csv"

	d, p, err := mounts.Resolve(ref)
	if err != nil {
		log.Fatal("resolve: ", err)
	}

	if err := d.Put(ctx, p, []byte("id,total\n1,42\n")); err != nil {
		log.Fatal("put: ", err)
	}

	reads := 0

	load := func(ctx context.Context) ([]byte, error) {
		reads++

		d, p, err := mounts.Resolve(ref)
		if err != nil {
			return nil, err
		}

		return d.Get(ctx, p)
	}

	body, err := cache.Remember(ctx, c, "file:"+ref, 5*time.Minute, load)
	if err != nil {
		log.Fatal("remember: ", err)
	}

	fmt.Printf("first read: %q (disk reads: %d)\n", body, reads)

	// Delete the file: the next lookup can only succeed from the cache.
	if err := d.Delete(ctx, p); err != nil {
		log.Fatal("delete: ", err)
	}

	body, err = cache.Remember(ctx, c, "file:"+ref, 5*time.Minute, load)
	if err != nil {
		log.Fatal("remember: ", err)
	}

	fmt.Printf("second read: %q (disk reads: %d)\n", body, reads)

	href, err := d.URL(ctx, p)
	fmt.Printf("url: %s err=%v\n", href, err)

	// A miss is not an error, so the caller can repair a stale cache.
	_, hit, err := cache.Get[[]byte](ctx, c, "file:"+ref)
	fmt.Printf("cached: hit=%t err=%v\n", hit, err)

	if err := c.Delete(ctx, "file:"+ref); err != nil {
		log.Fatal("evict: ", err)
	}

	_, hit, err = cache.Get[[]byte](ctx, c, "file:"+ref)
	fmt.Printf("after delete: hit=%t err=%v\n", hit, err)

	visits, err := c.Increment(ctx, "storage:lookups", 1)
	if err != nil {
		log.Fatal("increment: ", err)
	}

	fmt.Println("lookups:", visits)
}

// configFS is the application-owned config layer: one disk.toml naming the
// default disk, a second mount, and a new root for the embedded local disk,
// all inside the temp directory.
func configFS(root string) fs.FS {
	toml := fmt.Sprintf(`default = "media"

[disks.local]
driver = "local"
root = %q

[disks.media]
driver = "local"
root = %q

[disks.uploads]
driver = "local"
root = %q
`, filepath.ToSlash(filepath.Join(root, "local")),
		filepath.ToSlash(filepath.Join(root, "media")),
		filepath.ToSlash(filepath.Join(root, "uploads")))

	return fstest.MapFS{"disk.toml": &fstest.MapFile{Data: []byte(toml)}}
}
```

```bash
go run ./storage
```

```text
first read: "id,total\n1,42\n" (disk reads: 1)
second read: "id,total\n1,42\n" (disk reads: 1)
url: https://cdn.example.com/media/reports/daily.csv err=<nil>
cached: hit=true err=<nil>
after delete: hit=false err=<nil>
lookups: 1
```

The disk-read counter stays at 1 because the second `Remember` found the cached
bytes; the file was already gone. That is the whole contract in one run:

- **`Remember` keys on whatever you choose.** Here the key is `"file:"` plus the
  DSN, so the same reference always names the same cache entry.
- **The cache is outside the disk's durability.** Deleting the file did not
  invalidate the entry. A writer that changes a file must evict the key (or
  wait out the TTL) — `Write` in the testing section deliberately does not.
- **A cache failure is separate from a disk failure.** The loader returns
  `disk.ErrNotFound`; the cache only stores what the loader returned.
- **The URL came from the `Backend` hook.** The provider-built disk would have
  reported `disk.ErrNotSupported`, because the local builder takes no prefix
  from config.

## Reach cache and disks from Lua

Both providers install their Lua modules when a shared environment is bound, so
a scaffolded app (which wires `hex/lua/provider`) gets `cache` and `disk`
without extra work. Lua addresses a disk by **mount name**, not by DSN:
`disk` uses the default disk, and `disk.mount(name)` returns a handle bound to
any configured disk.

Put this script in `scripts/storage.lua` in the scaffold from the disk wiring
section:

```lua
local cache = require("cache")
local disk = require("disk")

-- The default disk is "media" in config/disk.toml.
local ok, err = disk.put("notes/hello.txt", "hello")
print("default put: " .. tostring(ok) .. " err=" .. tostring(err))

local body, err = disk.get("notes/hello.txt")
print("default get: " .. body .. " err=" .. tostring(err))

-- A handle reaches any configured disk by mount name.
local media, err = disk.mount("media")
print("media handle: " .. tostring(media ~= nil) .. " err=" .. tostring(err))

local ok, err = media.put("avatars/42.png", "\137PNG")
print("media put: " .. tostring(ok) .. " err=" .. tostring(err))

local names, err = media.list("avatars")
print("avatars: " .. table.concat(names, ", ") .. " err=" .. tostring(err))

-- A handle has no mount function, so a script cannot walk the mount graph.
print("handle can mount: " .. tostring(media.mount ~= nil))

-- The provider-built local disk has no URL prefix, so url is unsupported.
local href, err = media.url("avatars/42.png")
print("media url: " .. tostring(href) .. " err=" .. tostring(err))

-- A missing file is an error tuple, not (nil, nil).
local missing, err = media.get("nope.txt")
print("missing: " .. tostring(missing) .. " err=" .. tostring(err))

-- Cache the file lookup by DSN, like the Go example.
local key = "file:local://media/avatars/42.png"

local cached, err = cache.get(key)
print("first lookup: " .. tostring(cached) .. " err=" .. tostring(err))

local bytes, err = media.get("avatars/42.png")
if err ~= nil then
  error(err)
end

local ok, err = cache.set(key, bytes)
print("cache filled: " .. tostring(ok) .. " err=" .. tostring(err))

cached, err = cache.get(key)
print("cache hit: " .. tostring(cached ~= nil) .. " bytes=" .. tostring(#cached))
```

```bash
go run . run scripts/storage.lua
```

```text
default put: true err=nil
default get: hello err=nil
media handle: true err=nil
media put: true err=nil
avatars: avatars/42.png err=nil
handle can mount: false
media url: nil err=disk.url: disk: operation not supported by this driver
missing: nil err=disk.get: disk: not found
first lookup: nil err=nil
cache filled: true err=nil
cache hit: true bytes=4
```

The two modules keep their own conventions, and the difference is deliberate:

- **`disk.get` reports a missing file as an error tuple** (`disk: not found`),
  while **`cache.get` reports a miss as `(nil, nil)`**. A Lua script must check
  the error, not just the value, for disk reads.
- **`disk.mount(name)` returns a handle** with the same seven operations minus
  `mount`, so a script cannot walk the mount graph indefinitely. An unknown
  name is an error tuple.
- **Cache values are strings and the TTL is in seconds**; structured values
  must be JSON-encoded on the Lua side because the Go helpers' transcoding does
  not apply across the binding.
- **Errors are prefixed with the module and function** the script called, which
  is why the transcript reads `disk.url: disk: operation not supported by this
  driver`. The underlying sentinel is still `disk.ErrNotSupported` in Go.
- **Binary content round-trips.** `disk.get` returns a Lua string and
  `disk.put` accepts one, so the four bytes of `"\137PNG"` survive unchanged.

[[Lua bindings]] covers the module descriptors, the generated Teal stubs, and
the `hex run`/REPL entry points; [[REPL]] shows the interactive form.

## Test cache and disk

Neither package needs infrastructure to test. The memory cache is the real
backend, and a local disk is a real directory: `t.TempDir()` gives every test
its own root and removes it afterwards, and `memory.WithClock` moves TTLs
without sleeping.

The code under test is a small service that caches file reads and keeps a
lookup counter:

```go
// filecache/filecache.go
// Package filecache is a worked example: it caches file lookups so a hot read
// does not touch the disk, and keeps a small counter in the same cache.
package filecache

import (
	"context"
	"time"

	"github.com/jordanbrauer/hex/cache"
	"github.com/jordanbrauer/hex/disk"
)

// Service reads and writes files, caching every read by path.
type Service struct {
	// Cache is the cache-aside store. Use memory.New in tests.
	Cache cache.Cache

	// Disk is the file backend. Use local.New with t.TempDir in tests.
	Disk disk.Disk

	// TTL is how long a cached file stays fresh.
	TTL time.Duration
}

// New wires a Service to its cache and disk.
func New(c cache.Cache, d disk.Disk, ttl time.Duration) *Service {
	return &Service{Cache: c, Disk: d, TTL: ttl}
}

// Read returns the file at path, serving it from the cache when possible.
func (s *Service) Read(ctx context.Context, path string) ([]byte, error) {
	return cache.Remember(ctx, s.Cache, "file:"+path, s.TTL, func(ctx context.Context) ([]byte, error) {
		return s.Disk.Get(ctx, path)
	})
}

// Write replaces the file at path. It does not touch the cache, so a caller
// that changes a file must invalidate its key explicitly.
func (s *Service) Write(ctx context.Context, path string, body []byte) error {
	return s.Disk.Put(ctx, path, body)
}

// Remove deletes the file at path.
func (s *Service) Remove(ctx context.Context, path string) error {
	return s.Disk.Delete(ctx, path)
}

// Evict drops the cached copy of path.
func (s *Service) Evict(ctx context.Context, path string) error {
	return s.Cache.Delete(ctx, "file:"+path)
}

// Recorded increments the lookup counter and returns its new value.
func (s *Service) Recorded(ctx context.Context) (int64, error) {
	return s.Cache.Increment(ctx, "lookups", 1)
}
```

The tests are black-box (`package filecache_test`) and assert guarantees rather
than implementation details:

```go
// filecache/filecache_test.go
package filecache_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"example.com/storagedemo/filecache"

	"github.com/jordanbrauer/hex/cache/memory"
	"github.com/jordanbrauer/hex/disk"
	"github.com/jordanbrauer/hex/disk/local"
)

// newService returns a Service over a real local disk rooted in t.TempDir
// and a memory cache driven by a clock the test moves by hand.
func newService(t *testing.T) (*filecache.Service, *time.Time) {
	t.Helper()

	d, err := local.New(local.Options{Root: t.TempDir()})
	if err != nil {
		t.Fatalf("local.New: %v", err)
	}

	now := time.Date(2026, time.December, 8, 12, 0, 0, 0, time.UTC)
	c := memory.WithClock(func() time.Time { return now })

	return filecache.New(c, d, time.Minute), &now
}

func TestService_ReadServesTheSecondCallFromCache(t *testing.T) {
	svc, _ := newService(t)
	ctx := t.Context()

	if err := svc.Write(ctx, "notes/today.txt", []byte("v1")); err != nil {
		t.Fatalf("Write: %v", err)
	}

	first, err := svc.Read(ctx, "notes/today.txt")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}

	// Remove the file: a cache hit must not touch the disk.
	if err := svc.Remove(ctx, "notes/today.txt"); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	second, err := svc.Read(ctx, "notes/today.txt")
	if err != nil {
		t.Fatalf("Read from cache: %v", err)
	}

	if string(first) != "v1" || string(second) != "v1" {
		t.Fatalf("reads = %q, %q; want v1, v1", first, second)
	}
}

func TestService_ReadRefreshesAfterTTL(t *testing.T) {
	svc, now := newService(t)
	ctx := t.Context()

	if err := svc.Write(ctx, "notes/today.txt", []byte("v1")); err != nil {
		t.Fatalf("Write: %v", err)
	}

	if _, err := svc.Read(ctx, "notes/today.txt"); err != nil {
		t.Fatalf("Read: %v", err)
	}

	// Replace the file and cross the TTL boundary: the next read misses
	// the cache and sees the new bytes on disk.
	if err := svc.Write(ctx, "notes/today.txt", []byte("v2")); err != nil {
		t.Fatalf("Write: %v", err)
	}

	*now = now.Add(2 * time.Minute)

	got, err := svc.Read(ctx, "notes/today.txt")
	if err != nil {
		t.Fatalf("Read after TTL: %v", err)
	}

	if string(got) != "v2" {
		t.Fatalf("read %q after TTL, want v2", got)
	}

	// Evicting is the way to invalidate before the TTL elapses.
	if err := svc.Evict(ctx, "notes/today.txt"); err != nil {
		t.Fatalf("Evict: %v", err)
	}

	got, err = svc.Read(ctx, "notes/today.txt")
	if err != nil || string(got) != "v2" {
		t.Fatalf("read after evict = %q, %v; want v2 from disk", got, err)
	}
}

func TestService_ReadReportsMissingFilesAndBadPaths(t *testing.T) {
	svc, _ := newService(t)
	ctx := t.Context()

	if _, err := svc.Read(ctx, "notes/missing.txt"); !errors.Is(err, disk.ErrNotFound) {
		t.Fatalf("Read missing file = %v, want ErrNotFound", err)
	}

	if _, err := svc.Read(ctx, "../secrets"); !errors.Is(err, disk.ErrInvalidPath) {
		t.Fatalf("Read traversal path = %v, want ErrInvalidPath", err)
	}
}

func TestService_RecordedCountsEveryCall(t *testing.T) {
	svc, _ := newService(t)
	ctx := t.Context()

	var wg sync.WaitGroup

	for range 50 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			if _, err := svc.Recorded(ctx); err != nil {
				t.Errorf("Recorded: %v", err)
			}
		}()
	}

	wg.Wait()

	n, err := svc.Recorded(ctx)
	if err != nil {
		t.Fatalf("Recorded: %v", err)
	}

	if n != 51 {
		t.Fatalf("lookups = %d, want 51", n)
	}
}
```

```bash
go test -v ./filecache
```

```text
=== RUN   TestService_ReadServesTheSecondCallFromCache
--- PASS: TestService_ReadServesTheSecondCallFromCache (0.00s)
=== RUN   TestService_ReadRefreshesAfterTTL
--- PASS: TestService_ReadRefreshesAfterTTL (0.00s)
=== RUN   TestService_ReadReportsMissingFilesAndBadPaths
--- PASS: TestService_ReadReportsMissingFilesAndBadPaths (0.00s)
=== RUN   TestService_RecordedCountsEveryCall
--- PASS: TestService_RecordedCountsEveryCall (0.00s)
PASS
ok  	example.com/storagedemo/filecache	0.157s
```

The same tests pass under the race detector, which is the check that matters
for `Increment` and for the shared cache singleton:

```bash
go test -race ./filecache
```

```text
ok  	example.com/storagedemo/filecache	1.152s
```

Why these tests are enough for the behaviour:

- **The cache assertions are observable.** The first test deletes the file and
  still reads `v1`, which can only come from the cache; the second rewrites the
  file, crosses the TTL, and reads `v2`, which can only come from the disk.
- **Time is arithmetic, not a sleep.** `WithClock` moves the cache's notion of
  now, so expiry tests are instant and deterministic.
- **The disk is real.** `t.TempDir()` is a real directory, so `Put`, `Get`,
  `Delete`, and path validation all run through the same code as production,
  and the testing package removes it afterwards.
- **The error boundaries are asserted.** `ErrNotFound` and `ErrInvalidPath`
  travel through `Remember` unchanged, so the HTTP layer can map them to a 404
  and a 400 without inspecting strings.
- **The race detector covers the counter.** Fifty goroutines increment one key
  and the total is exactly 51, so a lost update fails the test.

For action and service tests that assert effects instead of wiring real
backends, `hextest` provides recording wrappers:

```go
c := hextest.NewRecordingCache(t, nil) // or memory.WithClock(...) for TTLs
d := hextest.NewDisk(t)

// call the action/service with c and d
c.AssertPresent("file:notes/today.txt")
c.AssertOperation(hextest.CacheSet, "file:notes/today.txt")
d.AssertContents("notes/today.txt", []byte("v1"))
d.AssertDirectory("notes")
```

`NewRecordingCache` delegates to a real cache (a fresh memory cache when the
base is nil), records every operation, and checks state without adding
operations. `NewDisk` embeds a `hex/disk/local` disk rooted in `t.TempDir()`.
See [[App in tests]].

## Know the pitfalls

- **Writes do not invalidate the cache.** In the worked example the cached
  bytes outlived the file. Evict the key after a write, or accept a stale read
  until the TTL passes; `Remember` has no built-in invalidation.
- **A cache miss is not an error, and a disk miss is.** Return the disk's
  `ErrNotFound` to the caller (as a 404), but treat a cache miss as "load it".
  Conflating them either turns every cold cache into a 404 or hides a missing
  file behind a generic failure.
- **`"disk"` is the default mount, not "the disk".** With two `[disks.*]`
  entries, `"disk"` is whichever the `default` names, while `"disk.media"` is
  always media. A DSN's scheme is the driver and its authority is the mount
  name; `Mounts.Resolve` and `Mounts.Disk` never fall back to the default.
- **The framework disk defaults merge with your `config/disk.toml`.**
  `diskprovider.Configs()` supplies `default = "local"` and a `[disks.local]`
  table, so a multi-disk app that omits `default` keeps the embedded local disk
  as `"disk"` rather than failing or picking one of its new mounts. Set
  `default` explicitly, and override `[disks.local] root` (or accept the
  `storage` scratch disk) rather than assuming only your own tables exist.
- **Paths cannot escape the root, and the rules apply to DSNs too.** Absolute
  paths, empty strings, and `..` segments are `ErrInvalidPath`; `.` means the
  root, and `local://media` (no path) is invalid while `local://media/.` is the
  mount root. A single-slash `s3:/media/x` is a relative path on the default
  disk, not a DSN.
- **Driver capabilities differ; check for them.** `URL` may return
  `disk.ErrNotSupported`, and `TempURLer`/`Visibilizer` are optional interfaces
  a driver only implements when it can. Code that assumes a signed URL exists
  breaks the day the backend changes.
- **Durability stops at the driver.** The memory cache loses everything on
  exit and never evicts; a local disk survives a restart of the process but not
  the loss of the host, so backups and replication are yours. A cached value is
  never the record; a disk file might be, which is exactly why it needs a
  backup.
- **Expiry is lazy and unbounded.** An expired entry nobody reads again stays
  in the map (`Len` counts it), and the memory driver never evicts to make
  room. Bound the key space with TTLs and `Delete`, or put a shared backend
  behind it.
- **`Remember` is not a single-flight or a lock.** Concurrent misses each call
  the loader and the last write wins. Use `singleflight` when duplicate work is
  the problem, and a lock or a database when correctness is.
- **A failed cache write is not a failed read.** `Remember` returns the loaded
  value together with the cache error, and the helper's `Get`/`Set` errors mean
  the backend or the JSON transcoding failed. Log the cache failure and keep
  serving when the value is usable.
- **Configuration order is load-bearing.** `hex/config/provider` must register
  first; each provider's `Configs()` goes into `Sources` before the app's own
  `config/` directory; and `hex/lua/provider` must register before the cache
  and disk providers, or their Lua modules are skipped. Missing disk config
  fails at boot with `config: unknown namespace "disk"`, not at first write.
- **The scaffold's `.gitignore` does not ignore `storage/`.** The embedded disk
  default roots at `storage` and the local driver creates it at boot, so add
  the directory to `.gitignore` before a test upload lands in a commit.

## Where to go next

- [[Cache]] — the full `Cache` contract, the generic helper edge cases,
  `Increment` rules, the provider fields, and the Lua module.
- [[Disk]] — every `Disk` method, the local driver's options, the mount
  validation errors, and the `Backend` hook.
- [[Configuration]] — the `cache.*` and `disk.*` namespaces, `Sources` order,
  and CUE validation for provider config.
- [[Providers]] — the Register → Boot → Shutdown contract both providers
  follow.
- [[Container]] — how `"disk.media"` and `"cache"` are resolved.
- [[Lua bindings]] and [[REPL]] — descriptors, Teal stubs, and `hex run`.
- [[App in tests]] and [[Web testing]] — boot a whole app around these
  providers, or drive an upload route over HTTP.
- [[Configure environments and secrets]] — keep bucket names and credentials
  out of `config/disk.toml`.
- [Guides](/guides/) — the rest of the task-oriented walkthroughs; a deployment
  guide is not written yet, so start from the index there.
