---
title: Disk
summary: "The Storage-facade Disk interface, its path rules, the local driver, named mounts and <driver>://<mount>/<path> DSNs, provider config, URL/visibility, and the Backend hook for cloud drivers."
aliases: [disk, hex/disk, storage, filesystem, file storage, local disk, mounts, disk dsn, dsn, s3, minio, disk.local, hex/disk/local, uploads]
tags: [reference, disk]
verified_until: 2027-06-08
infobox:
  package: "`hex/disk`"
  provider: "`hex/disk/provider`"
  config: "`disk.*` ([[Configuration]])"
  related: "`hex/disk/local`, [[Configuration]], [[Providers]], [[Lua bindings]]"
---

# Disk

`hex/disk` is a driver-agnostic filesystem abstraction modelled on Laravel's
Storage facade. A `Disk` reads, writes, lists, copies, and removes files under a
root, and the same interface covers a local directory, S3, MinIO, or GCS.

You address a disk two ways, and the difference matters:

- **by name**, through the container: `"disk"` for the default, `"disk.<name>"`
  for each configured disk;
- **by DSN**, through `disk.Mounts`: `local://media/avatars/42.png`, where the
  scheme is the *driver* and the authority is the *mount name*.

v1 ships one backend, `hex/disk/local` (ADR-0008,
`docs/adr/0008-disk-local-first.md`). Cloud drivers arrive as opt-in subpackages;
until then an application plugs one in through the provider's `Backend` hook.

## When to use it

- For user uploads, generated reports, and anything a hex app writes to storage
  that is not the database.
- Through `hex/disk/provider` when the app configures more than one disk, so each
  becomes its own container binding and the default gets the bare `"disk"` name.
- Through `disk.Mounts` when the storage location travels as configuration — a
  database column holding `s3://media/avatars/42.png`, for instance — instead of
  a hard-coded container key.
- With `hex/disk/local` directly in tests: it is a real directory, so assertions
  can read the filesystem.

Do not use it to serve HTTP responses. A disk gives you `Reader` and `URL`; the
serving, caching, and range handling belong to [[HTTP server|hex/web]] or
[[Assets]].

## The mental model

```text
Disk interface                     one backend, one root, relative paths
  read    Get Reader Exists Size LastModified
  write   Put Writer Delete Copy Move
  dirs    List MakeDirectory DeleteDirectory
  address URL
  optional interfaces: TempURLer, Visibilizer

disk.Mounts                        configuration-time names + drivers
  Mount{Name: "media", Driver: "local", Disk: <Disk>}
  Resolve("local://media/avatars/42.png") -> (<Disk>, "avatars/42.png")
  Resolve("avatars/42.png")               -> (default disk, "avatars/42.png")

hex/disk/provider
  Register → build one Disk per [disks.<name>] → bind "disk.<name>" and "disk"
           → bind the Mounts resolver as "disk.mounts" → install the Lua module
```

The interface is deliberately one big surface (the package carries a
`//nolint:interfacebloat` for it): a driver implements all of it, and callers
never need a type switch to do ordinary storage work. The two optional
interfaces — `TempURLer` for signed, expiring URLs and `Visibilizer` for public
or private objects — are separate precisely so a driver that cannot support them
does not have to fake them.

### Path rules

Every path on every disk obeys the same rules, enforced before the driver sees
it:

- forward slashes always, on every OS; the local driver converts internally;
- relative to the disk root — no leading `/`;
- empty paths and `..` segments are rejected with `ErrInvalidPath`, so no path can
  escape the root;
- `.` is allowed and means the disk root, which is how a DSN addresses a mount
  root and how `List` addresses the top level;
- backslashes become forward slashes, and repeated slashes collapse;
- `List` treats `""` and `"."` as the root and returns immediate children only,
  not a recursive walk.

`disk.CleanPath` exports the validator so a driver subpackage can share it
instead of re-implementing the rules.

### Mounts and DSNs

A mount is the configuration-time identity of a disk: a name, a driver, and the
`Disk`. `disk.NewMounts(defaultName, mounts...)` validates that set once and
returns an immutable resolver that is safe for concurrent use.

`Resolve(ref)` decides between a DSN and a plain path by looking for `://`:

| Reference | Result |
|---|---|
| `local://media/avatars/42.png` | The `media` mount's disk, path `avatars/42.png` |
| `local://media/.` | The `media` mount's disk, path `.` (the mount root) |
| `avatars/42.png` | The default disk, path `avatars/42.png` |
| `s3://media/x.png` when `media` is a `local` mount | `ErrDriverMismatch` |
| `local://nosuch/x.png` | `ErrUnknownMount` |
| `local://media/../secrets` | `ErrInvalidPath` |
| `local://media` (no path) | `ErrInvalidPath` — use `.` for the root |

> [!WARNING]
> The DSN scheme is the mount's **driver**, not its name. `media://media/x` is
> a driver mismatch even though both strings are `media`. Writing
> `local://media/x` is the correct form for a `local` mount named `media`.

Resolution never falls back: an unknown mount or a mismatched scheme is an error,
not a silent default-disk read. That is the point of the DSN form — a
misconfigured S3 reference cannot be quietly served by a local disk. A
single-slash typo such as `s3:/media/x` is not a DSN at all; it is a relative
path on the default disk.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Disk` | `type Disk interface` | The full storage surface, listed in the mental model. |
| `CleanPath` | `func CleanPath(p string) (string, error)` | Validate and normalise a path; shared with drivers. |
| `Mount` | `type Mount struct{ Name, Driver string; Disk Disk }` | One configured disk plus the identity used to address it. |
| `NewMounts` | `func NewMounts(defaultName string, mounts ...Mount) (*Mounts, error)` | Validates the set once; the resolver never mutates. |
| `Mounts.Default` | `func (m *Mounts) Default() Disk` | The disk behind the default mount. `nil` on a nil resolver. |
| `Mounts.Disk` | `func (m *Mounts) Disk(name string) (Disk, error)` | By mount name; `ErrUnknownMount`, never a fallback. |
| `Mounts.Resolve` | `func (m *Mounts) Resolve(ref string) (Disk, string, error)` | DSN or plain path; returns the disk and a cleaned path. |
| `TempURLer` | `interface{ TempURL(ctx, path string, expiry time.Duration) (string, error) }` | Optional: signed, expiring URLs. |
| `Visibilizer` | `interface{ Visibility(...); SetVisibility(...) }` | Optional: per-file public/private. |
| `VisibilityPublic`, `VisibilityPrivate` | `Visibility` | Values for `Visibilizer`. |

Sentinels:

| Error | Meaning |
|---|---|
| `ErrNotFound` | A read-shaped operation found no file at the path (`errors.Is`). |
| `ErrInvalidPath` | Empty, absolute, or `..`-containing path. |
| `ErrNotSupported` | The driver cannot do this operation — `URL` on a disk with no prefix, for instance. |
| `ErrUnknownMount` | The DSN authority is not a configured mount. |
| `ErrDriverMismatch` | The DSN scheme does not match the mount's configured driver. |

`NewMounts` rejects a configuration rather than guessing: an empty default name,
a mount with no name, driver, or disk, a duplicated mount name, or a default that
is not in the set.

## The local driver

`hex/disk/local` is a directory on the host filesystem, anchored at `Root`. It is
the only backend in v1.

| `Options` field | Default | Meaning |
|---|---|---|
| `Root` | required | Directory the disk is anchored to. Made absolute and created at `New`. |
| `URLPrefix` | `""` | Prepended to paths by `URL`. Empty means `URL` returns `ErrNotSupported`. |
| `FileMode` | `0o644` | Mode for created files. |
| `DirMode` | `0o755` | Mode for created directories. |
| `PublicFileMode` | `0o644` | Mode used by `SetVisibility(VisibilityPublic)`. |

| Symbol | Signature | Notes |
|---|---|---|
| `New` | `func New(opts Options) (*Local, error)` | Resolves and creates `Root`; errors on an empty root. |
| `Root` | `func (l *Local) Root() string` | The absolute root directory. |

Behaviour worth knowing:

- `Put` and `Writer` create missing parent directories.
- `Writer` opens with `O_CREATE|O_TRUNC`, so it truncates immediately, not at
  `Close`.
- `Delete` on a missing file is not an error; `DeleteDirectory` is a recursive
  `RemoveAll` and tolerates a missing tree.
- `List` returns paths prefixed with the listed directory, e.g. listing `notes`
  yields `notes/hello.txt`.
- `URL` is the prefix, its trailing slashes trimmed, plus `/` and the cleaned
  path — or `ErrNotSupported` when no prefix is configured. A local disk does not
  invent a `file://` URL.
- `Visibility` reports public when the world-readable bit is set;
  `SetVisibility` chmods to `FileMode` (private) or `PublicFileMode` (public).
- Not-found errors are translated: `os.ErrNotExist` becomes
  `disk.ErrNotFound`, and hex sentinels pass through unchanged. Other failures
  (`permission denied`, a directory where a file was expected) surface as the
  driver's own error — the raw `*os.PathError` or a `disk/local: …` message.

## Provider and configuration

`hex/disk/provider` reads the `disk` namespace, builds one disk per entry, and
binds all of them.

| Field | Default | Meaning |
|---|---|---|
| `Namespace` | `"disk"` | Config namespace to decode. |
| `Backend` | `nil` | `func(name string, cfg DiskConfig) (disk.Disk, error)`; when set, it builds every disk instead of the built-in driver switch. The entry's `driver` still names the mount's DSN scheme. |

`DiskConfig` is the decoded shape of one `[disks.<name>]` table:

| Field | TOML key | Meaning |
|---|---|---|
| `Driver` | `driver` | Backend implementation. Empty or `"local"` builds the local driver. Anything else needs a `Backend` hook. |
| `Root` | `root` | Driver-specific root; for `local`, a directory path resolved to an absolute path (relative to the working directory). |

The provider exports `Configs()`, the embedded
`disk.toml` and `disk.cue`. Add it to `config.Provider.Sources` before your own
config directory (see [[Configuration]]). An app that supplies no disk config at
all fails with
`disk/provider: decode namespace "disk": config: unknown namespace "disk"`; a
`disk` namespace with no `[disks.*]` tables fails with
`disk/provider: namespace "disk" defines no disks`. Both errors describe a
source stack that contributes no `[disks.*]` tables: with
`diskprovider.Configs()` in `Sources`, the embedded `default` and
`[disks.local]` entry merge into the namespace, so the default comes from the
embedded layer unless a later layer clears it. [[Cache and disk]] works through
that merge and the one trap it creates for a multi-disk app.

Which disk gets the bare `"disk"` binding follows three rules, applied to the
merged namespace: an explicit `default` wins (and must name a configured disk);
otherwise a namespace with exactly one disk defaults to it; otherwise
registration fails and lists the names, so a typo cannot silently become the
default.

Container bindings built from a configuration:

| Binding | Value |
|---|---|
| `disk` | The default disk. |
| `disk.<name>` | Each configured disk, e.g. `disk.media`, `disk.uploads`. |
| `disk.mounts` | The `*disk.Mounts` resolver over the same set. |

The embedded defaults are one local disk:

```toml
# disk.toml contributed by hex/disk/provider
default = "local"

[disks.local]
driver = "local"
root = "storage"
```

```cue
// disk.cue contributed by hex/disk/provider
default?: string

disks?: [string]: {
	// Driver names are open because a Backend hook supplies any
	// implementation the application wires: local, s3, minio, gcs, or
	// its own. An unset driver defaults to local.
	driver?: string
	root:    string
}
```

A multi-disk app overrides the namespace in its own `config/disk.toml`:

```toml
default = "media"

[disks.media]
driver = "local"
root = "storage/media"

[disks.uploads]
driver = "local"
root = "storage/uploads"
```

Registration failures are explicit, because a half-configured storage layer is
worse than a failed boot:

| Situation | Error |
|---|---|
| Namespace defines no disks (no framework defaults in `Sources`) | `disk/provider: namespace "disk" defines no disks` |
| Several disks, no `default` (only when no layer sets one; with the embedded defaults merged, the message names `local` too) | `disk/provider: multiple disks configured ([local media uploads]) but no default set` |
| `default` names a missing disk | `disk/provider: default "x" is not a configured disk` |
| Unknown `driver` and no `Backend` | `disk/provider: disk "media": unknown driver "s3" (supply a Backend hook for custom drivers)` |
| A disk is named `mounts` | `disk/provider: disk name "mounts" is reserved for the "disk.mounts" binding` |
| Local `root` cannot be created | `disk/provider: disk "media": disk/local: …` |

The reserved name exists because `"disk." + "mounts"` would shadow the resolver
binding.

## Cloud drivers through `Backend`

No S3, MinIO, or GCS implementation ships yet. The supported path is the
`Backend` hook, which is called once per configured entry during `Register`:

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
unchanged. The hook's return value is bound directly; the entry's `driver` is
still what `Mounts` validates DSNs against, so keep the configured name and the
implementation in agreement. A cloud driver satisfies `disk.Disk` plus, when it
can, `disk.TempURLer` and `disk.Visibilizer`. An unknown `driver` elsewhere in the
namespace is an error rather than a silent substitution — the provider will not
serve an S3 configuration from a local directory.

The same hook is the way to get `URL` working on local disks: the provider builds
`local.Options{Root: cfg.Root}` and nothing else, so `URLPrefix` has no config key
in v1. Construct the disk yourself in the hook when you need URLs, as above.

## Example: mounts, DSNs, and the error surface

This program builds two local disks into a resolver, writes through a DSN, reads
a URL, addresses the default mount with a plain path, and checks each refusal:

```go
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
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("stored at", p)
	fmt.Println("url", href)

	// A plain path addresses the default mount.
	d, p, err = mounts.Resolve("notes/hello.txt")
	if err != nil {
		log.Fatal(err)
	}

	if err := d.Put(ctx, p, []byte("hello")); err != nil {
		log.Fatal(err)
	}

	names, err := d.List(ctx, "notes")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("uploads/notes:", names)

	// A scheme that does not match the mount's driver is refused.
	if _, _, err := mounts.Resolve("s3://media/avatars/42.png"); err != nil {
		fmt.Println("mismatch:", errors.Is(err, disk.ErrDriverMismatch))
	}

	// Escaping the root is an invalid path, not a read outside it.
	if _, _, err := mounts.Resolve("local://media/../secrets"); err != nil {
		fmt.Println("escape:", errors.Is(err, disk.ErrInvalidPath))
	}

	// A URL on a disk without a prefix is unsupported, not empty.
	if _, err := uploads.URL(ctx, "notes/hello.txt"); err != nil {
		fmt.Println("url unsupported:", errors.Is(err, disk.ErrNotSupported))
	}
}
```

```text
stored at avatars/42.png
url https://cdn.example.com/avatars/42.png
uploads/notes: [notes/hello.txt]
mismatch: true
escape: true
url unsupported: true
```

## Example: two disks through the provider

The same wiring through `hex/disk/provider`: an application `disk.toml` names two
local disks, the `Backend` hook gives each a CDN prefix, and the program resolves
the default binding, the mounts resolver, and a DSN.

```go
package main

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"testing/fstest"

	"github.com/jordanbrauer/hex"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/disk"
	"github.com/jordanbrauer/hex/disk/local"
	diskprovider "github.com/jordanbrauer/hex/disk/provider"
)

func main() {
	ctx := context.Background()

	root, err := os.MkdirTemp("", "hex-disks-*")
	if err != nil {
		log.Fatal(err)
	}

	defer func() { _ = os.RemoveAll(root) }()

	app := hex.New()

	if err := app.Register(
		&configprovider.Provider{Sources: []fs.FS{configfs(root)}},
		&diskprovider.Provider{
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

	if err := app.Bootstrap(ctx); err != nil {
		log.Fatal("bootstrap: ", err)
	}

	defer func() { _ = app.Shutdown(ctx) }()

	defaultDisk, err := container.Make[disk.Disk](app, "disk")
	if err != nil {
		log.Fatal("resolve disk: ", err)
	}

	if err := defaultDisk.Put(ctx, "hello.txt", []byte("hi")); err != nil {
		log.Fatal("put: ", err)
	}

	href, err := defaultDisk.URL(ctx, "hello.txt")
	if err != nil {
		log.Fatal("url: ", err)
	}

	fmt.Println("default url:", href)

	mounts, err := container.Make[*disk.Mounts](app, "disk.mounts")
	if err != nil {
		log.Fatal("resolve mounts: ", err)
	}

	_, p, err := mounts.Resolve("local://uploads/backup.zip")
	if err != nil {
		log.Fatal("resolve dsn: ", err)
	}

	fmt.Println("uploads path:", p)

	d, p, err := mounts.Resolve("local://media/avatars/42.png")
	if err != nil {
		log.Fatal("resolve dsn: ", err)
	}

	if err := d.Put(ctx, p, []byte("png")); err != nil {
		log.Fatal("put: ", err)
	}

	fmt.Println("media path:", p)
}

func configfs(root string) fs.FS {
	media := filepath.ToSlash(filepath.Join(root, "media"))
	uploads := filepath.ToSlash(filepath.Join(root, "uploads"))

	toml := fmt.Sprintf(`default = "media"

[disks.media]
driver = "local"
root = %q

[disks.uploads]
driver = "local"
root = %q
`, media, uploads)

	return fstest.MapFS{"disk.toml": &fstest.MapFile{Data: []byte(toml)}}
}
```

```text
default url: https://cdn.example.com/media/hello.txt
uploads path: backup.zip
media path: avatars/42.png
```

The program uses three bindings: `"disk"` for the default disk, `"disk.mounts"`
for DSN resolution, and — available to any other component — a per-disk
`"disk.<name>"` binding for code that already knows which disk it wants.

## Testing disk effects

`hextest.NewDisk(t)` returns a `*TempDisk` embedding a `hex/disk/local` disk
rooted in a fresh `t.TempDir()`, removed in `t.Cleanup`. Pass it anywhere a
`disk.Disk` is accepted and assert the resulting filesystem state:

```go
d := hextest.NewDisk(t)

// call the action or service with d
d.AssertExists("uploads/report.txt")
d.AssertContents("uploads/report.txt", []byte("data"))
d.AssertDirectory("uploads")
d.AssertMissing("uploads/old.txt")
```

`AssertExists` accepts files and directories; `AssertContents` compares exact
bytes; `AssertDirectory` requires a directory; `AssertMissing` fails when either
a file or directory exists. Assertions report through `t.Errorf` and include
the path. Each call owns its root, so subtests can run in parallel. See
[[App in tests]].

## Lua

The `disk` module exposes the default disk and hands out handles for the rest;
Lua addresses a disk by **mount name**, while Go uses the driver-prefixed DSN:

```lua
local disk = require("disk")

local ok, err = disk.put("notes/hello.txt", "hello")
local names, err = disk.list("notes")

local media, err = disk.mount("media")
local png, err = media.get("avatars/42.png")
```

The handle table carries the same operations minus `mount`, so a script cannot
walk the mount graph indefinitely. A missing file is an error tuple
(`disk: not found`), not `(nil, nil)` — unlike `cache.get`. See
[[Lua bindings]] for the module descriptor and the Teal stub.

The provider installs the module from `Register`, so `hex/lua/provider` must be
registered before `hex/disk/provider`; an app without Lua boots unchanged.

## Failure modes

| Situation | Result |
|---|---|
| `Get`/`Reader`/`Size` on a missing file | `disk.ErrNotFound` |
| Any path with `..`, a leading `/`, or empty | `disk.ErrInvalidPath` |
| `URL` on a local disk with no `URLPrefix` | `disk.ErrNotSupported` |
| `Mounts.Disk("x")` for an unconfigured name | `disk: unknown mount: "x"` |
| DSN scheme differs from the mount driver | `ErrDriverMismatch` |
| DSN with an empty path | `ErrInvalidPath` — use `.` for the root |
| `Mounts` used before configuration | `disk: no mounts configured` |

## Threading and ownership

- Every `Disk` implementation must be safe for concurrent use; the local driver
  is plain filesystem calls with no shared mutable state beyond its immutable
  options.
- `Mounts` is built once from configuration and never mutated, so there is no
  runtime remounting — change the configuration and restart.
- `Reader` and `Writer` return handles the caller must close; `Put`, `Get`,
  `Copy`, and `Move` manage their own.
- `context.Context` is accepted everywhere for a future network driver. The local
  driver does not consult it, so a cancelled context does not interrupt a local
  copy.

## Driver contract suite

`hex/disk/disktest` is the shared contract suite every disk driver must pass.
Call `disktest.Run` from a black-box test with a factory that returns a fresh,
empty `disk.Disk` per call and registers any cleanup:

```go
package mydisk_test

import (
	"testing"

	"github.com/jordanbrauer/hex/disk"
	"github.com/jordanbrauer/hex/disk/disktest"
)

func TestMyDisk_satisfiesSharedContract(t *testing.T) {
	disktest.Run(t, func(t *testing.T) disk.Disk {
		return mydisk.New(t.TempDir())
	})
}
```

The suite covers put/get/overwrite, streaming `Reader` and truncating
`Writer`, metadata and existence, `disk.ErrNotFound`, delete/copy/move,
directories and immediate `List` children, invalid path rejection
(`disk.ErrInvalidPath`), and the optional `URL` (allowing
`disk.ErrNotSupported`) and `disk.Visibilizer` interfaces. `hex/disk/local`
runs it in `disk/local/local_test.go`.

## References

- GoDoc: [`hex/disk`](https://pkg.go.dev/github.com/jordanbrauer/hex/disk),
  [`hex/disk/local`](https://pkg.go.dev/github.com/jordanbrauer/hex/disk/local),
  [`hex/disk/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/disk/provider)
- ADR-0008 (`docs/adr/0008-disk-local-first.md`) — local first, cloud backends as
  opt-in subpackages behind the same interface.
- ADR-0026 (`docs/adr/0026-lua-binding-descriptors.md`) — the `disk` module
  descriptor, including the mount handle.
- Tests: `disk/disktest/disktest.go`, `disk/mounts_test.go`,
  `disk/path_test.go`, `disk/local/local_test.go`,
  `disk/provider/provider_test.go`, `hextest/disk_test.go`
- Related: [[Configuration]], [[Providers]], [[Lua bindings]], [[Assets]],
  [[HTTP server]], [[Cache and disk]]
