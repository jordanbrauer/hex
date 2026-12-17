---
title: Lua plugins
summary: "Repo-local command plugins written in Lua, Teal, or Fennel: the .hex/command layout, config.toml manifest, run/args entrypoints, the plugin runtime's globals, and the trusted-code posture."
aliases: [command plugins, plugin commands, .hex/command, lua command plugins, lua plugins]
tags: [reference, lua]
verified_until: 2027-06-08
infobox:
  package: "`hex/lua/plugin`"
  directory: "`.hex/command/<name>/`"
  related: "[[Lua runtime]], [[Lua bindings]], [[REPL]]"
---

# Lua plugins

`hex/lua/plugin` turns a directory of scripts into Cobra commands. A plugin is
a folder under `.hex/command/` with a `config.toml` manifest and, for a
runnable command, a `run.{lua,tl,fnl}` entrypoint; the package discovers those
folders and merges the resulting commands into an existing command tree.

The package is the escape hatch ADR-0007 reserved, and ADR-0017 scoped: `hex/lua`
stays a bare runtime, and the discovery/command convention lives here. The
`hex` CLI loads `.hex/command/` at startup, so a repository can add its own
`hex` subcommands without writing Go. A consumer app gets the same behaviour by
calling `plugin.LoadInto` on its own root command.

Use a plugin when you want:

- a repository-specific task next to the code it operates on — a release
  helper, a fixture loader, a local smoke test;
- the task written in Lua, Teal, or Fennel, with the plugin's own dependencies
  and flags, but no compiled binary;
- the command to travel with the repository rather than live in a global
  config directory.

Do not use a plugin when the code must be callable from application scripts or
the REPL: that is a framework binding, installed by a provider on the shared
environment ([[Lua bindings]]). Plugins are commands, not modules.

## The directory layout

```text
.hex/command/
├── hello/
│   ├── config.toml      # manifest
│   └── run.lua          # entrypoint (run.lua | run.tl | run.fnl)
└── notes/
    ├── config.toml      # may list child directories in `commands`
    └── run.tl
```

Discovery starts at `.hex/command/` relative to the process's current working
directory — run `hex` from the repository root, since discovery does not walk
up to find a project. Only immediate subdirectories are inspected, and a
subdirectory with no `config.toml` is skipped. A missing `.hex/command/` is not
an error: it returns no plugins, so an existing repository is unaffected.

The discovered commands are added to a Cobra group — the `hex` CLI uses
`Plugins:`. A command name that already exists on the root command wins, whether
it is a built-in or a plugin loaded from an earlier directory; the later
duplicate is skipped. In the `hex` CLI a malformed plugin is reported as a
warning and does not prevent the built-in commands from running.

## The manifest

`config.toml` describes the command and its flags:

```toml
use     = "hello"
aliases = ["hi"]
short   = "Say hello to someone"
long    = "Say hello to someone, optionally shouting."

[flags]
name = { type = "string", usage = "who to greet", value = "world", short = "n" }
loud = { type = "boolean", usage = "shout the greeting", value = false }
```

| Key | Required | Meaning |
|---|---|---|
| `use` | yes | The command name. A manifest without it fails to load. |
| `aliases` | no | Alternate names for the command. |
| `short`, `long` | no | Help text. |
| `commands` | no | Child directory names to mount as subcommands. A directory with `commands` but no `run.*` is a parent-only command. |
| `[flags]` | no | Flag definitions keyed by flag name. |

Each `[flags]` entry sets:

- `type` — `string`/`str`, `boolean`/`bool`, or `number`, optionally suffixed
  with `[]` for the slice variant (`string[]`, `bool[]`, `number[]`);
- `usage` — the help text;
- `value` — the default (a TOML string, boolean, number, or array);
- `short` — an optional one-letter shorthand.

An unrecognised `type` registers no flag at all; the manifest is the only
schema, so a typo silently drops the flag rather than failing the command.

## Entrypoints

Exactly one of `run.lua`, `run.tl`, or `run.fnl` may be present in a plugin
directory. The extension selects the language and the runtime compiles it the
same way [[Lua runtime]] does for any script; the plugin loader never branches
on language. The same rule applies to the optional `args.{lua,tl,fnl}`
entrypoint.

| File | Cobra hook | Purpose |
|---|---|---|
| `run.*` | `RunE` | The command body. |
| `args.*` | `Args` | Positional-argument validation. Raise an error to reject the invocation; returning normally accepts it. |

A directory needs a `run.*` **or** a non-empty `commands` list. A parent-only
command (no `run.*`) exists solely to group its children. A child named in
`commands` must be a directory with its own `config.toml`; the tree nests by
directory, not by a dotted name.

More than one `run.*` (for example a leftover `run.lua` beside a `run.tl`) is an
ambiguous-entrypoint error, not a precedence rule.

## The plugin runtime

Every invocation creates a **fresh** `hex/lua` environment, so no state leaks
between commands. That environment has the full Lua standard library (`os`,
`io`, `require`, …), the `disk`, `errors`, and `log` modules preloaded, and these globals:

| Global | Shape | Purpose |
|---|---|---|
| `argv` | array table | The command's positional arguments, 1-indexed. |
| `argc` | number | `#argv`, supplied as a number so scripts need no length call. |
| `cmd.name` | string | The command's name. |
| `cmd.path` | string | The full invocation path, e.g. `hex hello`. |
| `cmd.flags()` | function → table | Flag accessors closing over the parsed flag set. |
| `dump(value)` | function | Pretty-prints a value (tables recursively) to stdout, headed by the calling script's source location. |
| `explode(s, sep)` | function | Splits `s` on `sep` into an array table. |
| `sleep(ms)` | function | Blocks for `ms` milliseconds. |

`cmd.flags()` returns:

| Accessor | Returns |
|---|---|
| `get_string(name)` / `get_string_arr(name)` | string / array of strings |
| `get_boolean(name)` / `get_boolean_arr(name)` | boolean / array of booleans |
| `get_number(name)` / `get_number_arr(name)` | number / array of numbers |
| `changed(name)` | whether the flag was set on the command line |
| `has_flags()` | whether the command has any flags |

A flag lookup that fails pushes `nil`; a script should only read flags its
manifest declares. The accessors are plain functions, not the `(value, err)`
tuple used by framework bindings.

`require("disk")` is the plugin's file primitive, not the application-level
[[Disk]] module:

| Function | Returns |
|---|---|
| `disk.write(path, content)` | `(bytes, errTable)` — errTable is nil on success |
| `disk.append(path, content)` | `(bytes, errTable)` |
| `disk.erase(path)` | `errTable` or nil |
| `disk.exists(path)` | boolean |
| `disk.mkdir(path)` | `errTable` or nil |
| `disk.touch(path)` | `errTable` or nil |

`require("log")` is the same [[Logging]] module the framework installs
(`log.debug`, `log.info`, `log.warn`, `log.error`), so plugin output can use
the app's logger.

### A complete plugin

```toml
# .hex/command/hello/config.toml
use   = "hello"
short = "Say hello to someone"

[flags]
name = { type = "string", usage = "who to greet", value = "world", short = "n" }
loud = { type = "boolean", usage = "shout the greeting", value = false }
```

```lua
-- .hex/command/hello/run.lua
local name = cmd.flags().get_string("name")
local greeting = "Hello, " .. name .. "!"

if cmd.flags().get_boolean("loud") then
  greeting = string.upper(greeting)
end

print(greeting)
```

```bash
hex hello --name Alice
hex hello --name Alice --loud
```

```text
Hello, Alice!
HELLO, ALICE!
```

The command appears under `Plugins:` in `hex --help`, with the manifest's
`short` text.

### Teal and Fennel entrypoints

Teal entrypoints compile with the strict type-checker, and the plugin globals
are not declared in a stub. Declare the ones you use at the top of a `run.tl`:

```teal
local record flag_set
  get_string: function(name: string): string
  get_boolean: function(name: string): boolean
end

local record command
  name: string
  path: string
  flags: function(): flag_set
end

global argv: {string}
global argc: integer
global cmd: command

local name = cmd.flags().get_string("name")
print("Hello, " .. name .. "!", argc)
```

Without those declarations Teal reports `type error: unknown variable: cmd`
(or the first undeclared global you use) before the command runs. Fennel has no
type-checker, so it needs no declarations; `(print (. argv 1))` reaches the same
table.

## Trust model and sandbox posture

Plugins are **trusted, repo-local code**. Each invocation runs with the full Lua
standard library plus the modules above, which is the same authority as a
Makefile, a git hook, or a test helper checked into the same repository: a
plugin can read and write files, spawn processes through `os.execute`, and
reach every binding the host chose to preload.

There is **no sandbox**. This package is not a boundary for untrusted or
third-party code, and it must not be used to load plugin scripts from outside
the repository. `SECURITY.md` states the posture publicly, the `lua/plugin`
package documentation repeats it, and ADR-0017 records why it was accepted for
1.0, including the post-1.0 hardening note. Opt-in sandbox mode is deferred.

Two consequences follow:

- **A trust boundary is a repository boundary.** A feature that would fetch
  plugin code from a remote registry, install a third-party plugin, or add a
  config-publish flow that downloads plugin code must not land before sandbox
  mode does. That is the tripwire ADR-0017 records.
- **Hardening is the host's job.** `hex/lua`'s `WithoutStandardLibraries()` and
  a hand-written `plugin.Executor` (the type is a plain function) let a host
  build a locked-down runtime. `plugin.NewRuntimeExecutor` always uses a
  default `hexlua.New()`, so it is the convenient trusted-code path, not the
  hardened one.

## Plugins versus framework bindings

The two Lua surfaces are easy to confuse because both are written in Lua or
Teal and both extend the host's CLI or environment. They are separate
mechanisms:

| | Framework binding | Command plugin |
|---|---|---|
| Lives in | `hex/<pkg>/lua` + a provider | `.hex/command/<name>/` |
| Environment | The app's shared `"lua"` environment | A fresh environment per invocation |
| Surface | A module descriptor with functions, fields, records | An ordinary script with globals |
| Typing | Generated Teal stub, installed with the module | None; a Teal script declares what it uses |
| Modules | Every module the app's providers installed | `disk`, `errors`, `log`, plus `WithModule` opt-ins |
| Installed by | A provider's `Register` | Directory discovery |
| Callable from | The REPL and any script on the shared environment | The command line only |
| Trust | Go code the app ships | Trusted repo-local code |

A plugin cannot see `db`, `cache`, or a domain module unless the host preloads
it through `plugin.WithModule`; even then it gets its own environment, not the
app's `LState`.

## Embedding the loader

A consumer app wires plugins onto its own root command. The executor is the
piece that decides how a script runs:

```go
root := &cobra.Command{Use: "myapp"}

exec := plugin.NewRuntimeExecutor(
	plugin.WithModule("config", configlua.New(configlua.Bindings{Store: store}).Loader()),
)

group := plugin.Group{ID: "plugins", Title: "Plugins:"}
if err := plugin.LoadInto(root, group, []string{".hex/command"}, exec); err != nil {
	return err
}
```

| Symbol | Signature | Notes |
|---|---|---|
| `Discover` | `func Discover(dir string) ([]*Plugin, error)` | Reads the immediate subdirectories of `dir` and loads each one with a `config.toml`. A missing directory returns `(nil, nil)`. |
| `NewPlugin` | `func NewPlugin(dir string) (*Plugin, error)` | Reads `<dir>/config.toml`, validates `use`, and returns the manifest. |
| `Plugin.Command` | `func (p *Plugin) Command(exec Executor) (*cobra.Command, error)` | Builds the command and its children, wiring `run.*` to `RunE` and `args.*` to `Args`. |
| `LoadInto` | `func LoadInto(root *cobra.Command, group Group, dirs []string, exec Executor) error` | Discovers plugins under each directory in order and adds them to `root` under `group`. Existing names win. |
| `NewRuntimeExecutor` | `func NewRuntimeExecutor(opts ...RuntimeOption) Executor` | The default executor: fresh environment, plugin globals, `disk`/`errors`/`log`, then `ExecFile`. |
| `WithModule` | `func WithModule(name string, loader glua.LGFunction) RuntimeOption` | Preloads another `require()`-able module for every invocation. |
| `Executor` | `func(path string, cmd *cobra.Command, args []string) error` | The seam: supply your own to change how scripts run. |

`WithModule` is how an app exposes its own bindings without `hex/lua/plugin`
knowing about the app:

```go
exec := plugin.NewRuntimeExecutor(
	plugin.WithModule("config", configlua.New(configlua.Bindings{Store: store}).Loader()),
)
```

The module is installed once per invocation, on that invocation's environment.

## Failure modes

| Situation | Result |
|---|---|
| `.hex/command/` does not exist | No plugins, no error. |
| Subdirectory has no `config.toml` | Skipped. |
| `config.toml` has no `use` | `plugin <dir>: config.toml missing required \`use\`` |
| No `run.*` and an empty `commands` list | `plugin <dir>: missing run.{lua,tl,fnl} (or a non-empty \`commands\` list)` |
| More than one `run.*` (or `args.*`) | `plugin <dir>: ambiguous entrypoint, found […] (want exactly one)` |
| A child named in `commands` is not a directory | `plugin <dir>: child command "<name>" not found` |
| Flag `type` is unrecognised | The flag is not registered; the script reads `nil`. |
| Script raises an error | The command fails with the Lua error and a non-zero exit. |
| Plugin name collides with an existing command | The existing command wins; the plugin is skipped. |
| A plugin fails to load in the `hex` CLI | A warning is printed; built-in commands still run. |

## References

- GoDoc: [`hex/lua/plugin`](https://pkg.go.dev/github.com/jordanbrauer/hex/lua/plugin)
- ADR-0017 (`docs/adr/0017-lua-plugin-discovery.md`) — the plugin convention
  and why it lives outside `hex/lua`.
- ADR-0007 (`docs/adr/0007-lua-runtime-only.md`) — the runtime/plugin split.
- `SECURITY.md` — the public trust statement for `.hex/command/` plugins.
- Manpage: **hex**(7), "Command plugins" and "Plugin Lua API".
- Tests: `lua/plugin/discover_test.go`, `lua/plugin/plugin_test.go`,
  `lua/plugin/runtime_test.go`
- Related: [[Lua runtime]], [[Lua bindings]], [[REPL]], [[Disk]], [[Logging]],
  [[Lua scripting and REPL]]
