---
title: Lua scripting and REPL
summary: "Embed the shared Lua environment, drive the app REPL, add your own Lua module with generated Teal stubs, script the app from a file, and add repo-local command plugins."
aliases: [lua scripting, lua guide, repl guide, scripting guide, lua modules guide, command plugins guide]
tags: [guides, lua, repl]
owner: "@jordanbrauer"
verified_until: 2027-06-08
---

# Lua scripting and REPL

hex embeds a Lua runtime and gives every scaffolded app a console. This guide
goes from the environment the kernel builds at boot to a module you own, typed
in Teal and callable at the prompt, and finishes with repo-local command
plugins. Everything below ran against the current tree in a scratch scaffold;
the transcripts are the output those runs printed.

There are three Lua execution surfaces in a hex application (plus the UI-only
`require("repl")` hook module covered separately), and they are not
interchangeable:

```text
hex.App
  └─ hex/lua/provider ──► container "lua" ──► one *lua.Environment (one *lua.LState)
        │                                        ├─ require("config" | "env" | "errors" | "log" | "events")   always
        │                                        ├─ require("db" | "cache" | "queue" | …)          component providers
        │                                        └─ require("payment")                             your module
        │
        ├─ <app> repl    prompt against that environment; Teal mode pre-declares installed modules
        │                 hex/repl component + hex/repl/provider; require("repl") adds UI hooks
        ├─ <app> run     one script against that environment
        └─ .hex/command/ discovery for the `hex` CLI — a fresh environment per invocation
```

The interactive console is the `hex/repl` component ([[REPL]]), wired by
`hex/repl/provider`; `hex/lua/repl` supplies the evaluation/session adapter and
the plain scripted loop for pipes, and `require("repl")` is the Lua UI-hook
module documented on [[REPL Lua hooks]].

## Before you start

- Go 1.26 or newer.
- The `hex` CLI built from this checkout (`just bin` writes `./hex`). A
  released CLI works too; the flags are the same. The commands below call `hex`
  by name — either `just install` it onto your `PATH`, or read `hex` as
  `./hex` from the checkout root.
- An empty directory for the scratch scaffold.

Scaffold an app with a database and a cache, so the REPL has two live services
to look at. The command prints every file it writes, then the project summary:

```bash
hex init demo --module example.com/demo --db sqlite --cache --yes
```

```text
...
→ /tmp/luaguide/demo/lib/.gitkeep

hex project created at demo

Next steps:
  cd demo
  go mod tidy
  go run .
```

The file list above the last line is one `→` line per written file; the `...`
elides the rest.

`go mod tidy` records the module graph. The SQLite scaffold leaves
`database.dsn` empty; boot resolves it through `sqlite.DefaultPath("demo")` to
the OS per-user state directory (Linux `$XDG_STATE_HOME/demo/demo.db` or
`~/.local/state/demo/demo.db`, macOS
`~/Library/Application Support/demo/demo.db`, Windows
`%LOCALAPPDATA%\demo\demo.db`) and creates the directory. There is no
repo-local `data/` directory; set `database.dsn` in `config/database.toml` to
override it. Then build the app binary the rest of this guide drives:

```bash
cd demo
go mod tidy
go build -o demo .
```

`go build` prints nothing on success. If `go mod tidy` cannot resolve the hex
version the CLI wrote, the CLI came from a checkout whose commit is not on the
module proxy — add the `go mod edit -replace` from the troubleshooting section
of [[Install and scaffold your first project]].

## Know which Lua surface you want

Pick the surface before writing code; each has a different lifetime and a
different trust level.

| You want | Use | Section |
|---|---|---|
| A module your app calls from the REPL and from scripts | A module descriptor installed by a provider on the shared environment | [Add an app-owned Lua module](#add-an-app-owned-lua-module) |
| Model actions in Lua/REPL with typed Teal records | The package-only model Lua projection (`hex/model/lua/provider`) | [[Model Lua projection]] |
| A one-off query or prototype against the live app | `<app> run` or the interactive prompt | [Explore live data from the prompt](#explore-live-data-from-the-prompt) |
| A new subcommand written in Lua, living next to the code | `.hex/command/<name>/` plugin | [Add a repo-local command plugin](#add-a-repo-local-command-plugin) |

Framework bindings and command plugins are separate mechanisms, and mixing them
up is the usual first mistake: a plugin cannot see `db`, `cache`, or your domain
module, and a binding is not a command. Models are not scripts or mixins either:
a model owns the domain/action contract, and its Lua projection is just one
surface over the shared action dispatcher. See [[Model Lua projection]].

Server-side templates have a fourth, separate surface: directory-scoped
`.lua`/`.tl`/`.fnl` template scripts in the view/theme template filesystem.
They are view logic with safe standard libraries only, not the app's `lua`
environment, so they cannot `require` `db` or other modules. [[Lua template scripts]] is the reference and [[Template scripts]] is the guide.

## Wire the shared environment

The scaffolder already wires it. `app/provider/lua.go` is the whole provider:

```go
func Lua() *provider.Provider {
	return &provider.Provider{}
}
```

`hex/lua/provider` builds one `*hexlua.Environment` during `Register`, binds it
in the [[Container]] under `"lua"`, installs the foundational `config`, `env`, `errors`,
`log`, and `events` modules on it, and closes it in `Shutdown`. Do not create a
second environment: `lua.New()` in application code is for tests and standalone
tools.

The app's `Boot` decides the order, and the order is load-bearing:

```go
return kernel.Register(
	provider.Config(),
	provider.Log(),
	provider.Lua(),
	provider.Database(),
	provider.Cache(),
	provider.ReplBindings(),
	&paymentluaprovider.Provider{},
	// hex:providers

	// Repl boots last so it sees every Lua module, catalog, and hook.
	provider.Repl(),
)
```

| Rule | Why |
|---|---|
| `hex/config/provider` before `hex/lua/provider` | The Lua provider installs the `config` module by resolving the `*config.Store` binding. Without it, that installation is a silent no-op and `require("config")` fails. |
| `hex/log/provider` before anything that logs | Sets the level before providers emit. |
| `hex/lua/provider` before every provider that installs a module | Each component provider looks up `"lua"` in `Register` and installs its module only when it finds one. Register it later and the module simply never appears. |
| `hex/ai/provider` before `hex/ai/lua/provider` | The Lua provider resolves the agent and tool registry the AI provider binds. |
| Your module's provider anywhere after `hex/lua/provider` | Order among app modules does not matter; each one installs its own `require` key. |

A component provider that finds no Lua environment is a no-op rather than an
error, so an app that never touches Lua still boots. That softness is why the
ordering bug is quiet: no error, just a missing module at the prompt.

Two knobs are worth knowing, both on the provider struct: `Binding` renames the
container key (default `"lua"`), and `Options` is passed to `hexlua.New` — for
example `hexlua.WithPackagePath("./scripts")` to put a directory of `.lua` files
on `package.path`.

## What the prompt already reaches

A module is at the prompt exactly when its provider ran and found the shared
environment. `hex init` wires the modules it can from the matching flag.

| Module | Installed by |
|---|---|
| `config`, `env`, `errors`, `events`, `log` | `hex/lua/provider` — always available |
| `db` | `hex/db/provider` (`--db sqlite`) |
| `cache` | `hex/cache/provider` (`--cache`) |
| `queue` | `hex/queue/provider` (`--queue memory`) |
| `policy` | `hex/policy/provider` (`--policy`) — read-only |
| `disk` | `hex/disk/provider` — no `hex init` flag; register it yourself |
| `i18n` | `hex/i18n/provider` (`--i18n`) |
| `ai` | `hex/ai/lua/provider` — register by hand, after `hex/ai/provider` |
| `search`, `site` | `hex/search/lua/provider`, `hex/site/lua/provider` |

The rule that surprises people: **in Teal mode every installed module is already
a typed global**, while **in Lua and Fennel mode you `require` it**. The REPL
pre-declares the modules it found as globals for its Teal session, because that
is what makes `db.query("…")` type-check on the first line. [[REPL]] lists the
same modules with their full surface.

## Drive the REPL

`<app> repl` is the command the scaffolder mounts; it evaluates against the
container's shared environment, so every module above is reachable.

```bash
./demo repl
```

The interactive command opens the compact inline `hex/repl` component: just the
transcript, prompt, and input, with the app initializing in the configured mode.
The app logs `db/provider: ready driver=sqlite` as it boots before the prompt.

| Key or command | Effect |
|---|---|
| `Ctrl+O` | Toggle between compact and the full-screen layout + HUD |
| `Ctrl+B` | Open/close the hidden model/action browser in full view |
| `Tab` / `Shift+Tab` | Compact: fuzzy-complete inline. Full view: open the completion popup / cycle the highlighted candidate |
| `Up` / `Down` | Cycle the full-view completion popup while open; otherwise walk session history |
| `Enter` | Full view with popup open: accept the highlighted candidate without submitting (a second `Enter` submits) |
| `Esc` | Dismiss the full-view completion popup without changing input |
| `:help [command]` | List every colon command |
| `:mode [name]` | Show or switch the active language |
| `:env` | Show app, environment, mode, view/panel state, and catalog counts |
| `:models [model]` | List cached model metadata or show one model's actions |
| `:hud` | List HUD segments with align, order, and update mode |
| `:keys` (or `:keymaps`) | List built-in controls and registered keymap keys |
| `:hooks` | List hook events and subscriber counts |
| `:reset` | Clear the transcript, history, and language-session state |
| `:quit` (or `:q`, `Ctrl+D`) | Exit cleanly |

Completion matches exact names and prefixes first, then middle-of-word
substrings and subsequences. In compact view `Tab` inserts the best match and
further `Tab`/`Shift+Tab` presses cycle through candidates inline. In full view,
typing a completable token opens an IDE-style popup over the transcript with the
best candidate highlighted; `Tab`/`Shift+Tab` and `Up`/`Down` move the highlight,
`Enter` accepts the highlighted candidate into the input without submitting, and
`Esc` dismisses the popup without changing the input. The popup is suppressed
for empty/no-match tokens, history search, the open browser panel, blurred
focus, and compact mode.

Modes switch **only through `:mode`**; typing `t`, `l`, `f`, or Backspace at an
empty prompt inserts text like any other key. The mode resolves in this order:
the `--mode` flag, then `repl.mode` in `config/repl.toml`, then Teal. The
scaffold writes `mode = "fennel"` into `config/repl.toml`, which is why the bare
command starts in Fennel. Override it per session or inside the prompt:

```bash
./demo repl --mode teal
./demo repl --mode lua
```

```text
demo(tl)> :mode fennel
mode: fennel
demo(fnl)> :mode tl
mode: teal
```

`--mode` accepts `teal`/`tl`, `lua`, or `fennel`/`fnl`; `:mode` accepts the same
names and aliases, case-insensitively. History persists per app name under
`os.UserConfigDir` — on macOS `~/Library/Application Support/demo/repl-history`.

Piped or scripted input (`printf … | ./demo repl`) is not a terminal, so the
command runs `hex/lua/repl`'s plain scanner loop instead of the component: it
prints the mode banner, evaluates one language, and has no history, completion,
HUD, or mode switching. That path is what lets tests like
`examples/widgets/lua_test.go` drive the command.

The full component, provider, HUD, browser, and layout details are on [[REPL]];
Lua UI hooks and `app/repl` scripts are on [[REPL Lua hooks]].

## Explore live data from the prompt

The prompt runs on the app's real services, so a query is a real query. In Teal
mode the modules are globals:

```text
demo(tl)> print(env.name)
development
demo(tl)> print(config.string("database.driver"))
sqlite	nil
demo(tl)> print(#db.query("SELECT 1 AS one"))
1
demo(tl)> print(cache.get("missing"))
nil	nil
```

`print` receives the whole `(value, err)` tuple, which is why a two-value call
prints two tab-separated columns. A cache miss is `(nil, nil)` — absent, not an
error.

The same session in Lua mode needs `require`, and an assignment has to be a
global to survive to the next line:

```text
demo(lua)> db = require("db")
demo(lua)> cache = require("cache")
demo(lua)> print(db.query("SELECT 7 AS seven")[1].seven)
7
demo(lua)> print(cache.set("greeting", "hi"))
true	nil
demo(lua)> print(cache.get("greeting"))
hi	nil
```

Teal keeps locals inside their chunk, which bites in a console where every line
is its own chunk:

```text
demo(tl)> local n = 3
demo(tl)> print(n)
error: <repl>:1: type error: unknown variable: n
hint: prefix with `global` to declare, e.g. `global foo: number = 12`
```

Declare it a global instead, and it persists:

```text
demo(tl)> global n: integer = 3
demo(tl)> print(n)
3
```

> [!WARNING]
> There is no dry-run mode. Every write at the prompt is a real write against
> the live database, cache, or queue. When the app boots in Production the
> banner adds one line — `⚠  connected to PRODUCTION — writes are real.` — and
> that is the only guardrail. Point the console at a read replica or a lower
> environment when you only mean to look.

The REPL is single-threaded, so it serialises itself. Code that reaches the same
environment from an HTTP handler or a goroutine does not; see
[one state, one goroutine](#one-state-one-goroutine).

## Add an app-owned Lua module

`hex make lua` scaffolds a [[Lua bindings|binding package]] in the application,
catalogues it for stub generation, mounts a visible `gen lua` command, and with
`--provider` installs it on the shared environment.

```bash
hex make lua payment --provider
```

```text
→ /tmp/luaguide/demo/payment/lua/module.go
→ /tmp/luaguide/demo/payment/lua/module.md
→ /tmp/luaguide/demo/payment/lua/docs/greet.md
→ /tmp/luaguide/demo/payment/lua/payment.d.tl
→ /tmp/luaguide/demo/payment/lua/lua_test.go
→ /tmp/luaguide/demo/app/lua/catalog.go
→ /tmp/luaguide/demo/app/command/lua_gen.go
→ /tmp/luaguide/demo/app/command/root.go (added gen lua)
→ /tmp/luaguide/demo/payment/lua/provider/provider.go
→ /tmp/luaguide/demo/app/boot.go (import paymentluaprovider example.com/demo/payment/lua/provider)
→ /tmp/luaguide/demo/app/boot.go (added paymentluaprovider.Provider)
```

| File | Role |
|---|---|
| `payment/lua/module.go` | The descriptor: `New(bindings) *lua.Module` plus private handlers. |
| `payment/lua/module.md`, `docs/greet.md` | Real embedded markdown; the first paragraph is the short description. |
| `payment/lua/payment.d.tl` | The Teal stub. Generated — never edited by hand. |
| `payment/lua/lua_test.go` | Black-box test that installs the module and calls it from Lua. |
| `payment/lua/provider/provider.go` | Installs the module in `Register`; a no-op without a shared environment. |
| `app/lua/catalog.go` | The application catalogue: framework modules read-only, then your entries. |
| `app/command/lua_gen.go` | `LuaGen(root)`, mounted above `// hex:commands`, so `demo gen lua` exists. |

The descriptor is the single source of truth for the runtime module, the Teal
stub, and the docs:

```go
// New returns the `payment` module descriptor. It never runs a handler or
// dereferences Bindings, so New(Bindings{}) is safe and yields the complete
// module tree for schema and stub generation.
func New(b Bindings) *lua.Module {
	short, long := lua.ParseDoc(moduleMD)

	m := lua.NewModule("payment")
	m.Short = short
	m.Long = long
	m.StubDoc = "Type stub for the `payment` Lua module installed by example.com/demo/payment/lua/provider."
	m.Stub = TypeStub

	return m.Func("greet", b.greet,
		lua.Doc(lua.FuncDoc(docsFS, "greet")),
		lua.Params(
			lua.Required("name", "string"),
			lua.Optional("options", "{string:any}"),
		),
		lua.Returns("string", "any"),
	)
}
```

A handler reads arguments through `lua.Call`, decodes table arguments into a Go
struct, and returns the `(value, err)` tuple — the builder converts a non-nil
error into a structured Lua error table `(nil, errTable)` for the caller:

```go
// greetOptions is the typed options table greet accepts. lua tags map
// Lua keys to Go fields; omitted keys keep their defaults and unknown keys are
// errors, so a typo in a script fails loudly instead of silently doing
// nothing.
type greetOptions struct {
	// Punctuation is appended to the greeting. Defaults to "!".
	Punctuation string `lua:"punctuation"`
}

// greet: payment.greet(name, options?) -> (string, err)
func (b Bindings) greet(c *lua.Call) (lua.Value, error) {
	name, err := c.String(1)
	if err != nil {
		return nil, err
	}

	opts := greetOptions{Punctuation: "!"}
	if err := c.OptDecode(2, &opts); err != nil {
		return nil, err
	}

	prefix := b.Prefix
	if prefix == "" {
		prefix = "Hello"
	}

	return prefix + ", " + name + opts.Punctuation, nil
}
```

`OptDecode` leaves `opts` untouched when the argument is absent, which is how
the default punctuation survives. `Decode`/`DecodeWith` are the required-argument
forms; `conv.IgnoreUnknown()` relaxes the unknown-key rule for tables that carry
extra keys. The conversion and `Call` rules are on [[Lua bindings]].

The scaffolded `lua_test.go` exercises the same surface the way the framework
does: install the module on a bare `hexlua.New()` environment, then drive it from
a `require`-ing script. `go test ./payment/...` runs it.

The catalogue imports `hex/gen/framework`, so the first scaffold needs a tidy
before it builds, and the binary needs a rebuild before the new provider runs:

```bash
go mod tidy
go build -o demo .
```

The provider is now registered above `// hex:providers` in `app/boot.go`, and
the module is a typed global in Teal mode:

```text
demo(tl)> print(payment.greet("World"))
Hello, World!	nil
demo(tl)> print(payment.greet("World", { punctuation = "." }))
Hello, World.	nil
```

The failure paths are values, not exceptions — a typo in a table key is a
message in the second position:

```text
demo(tl)> print(payment.greet("World", { punctuaton = "?" }))
nil	payment.greet: argument #2: conv: decode: unknown field "punctuaton"
```

## Generate and check the Teal stub

The scaffolded `payment.d.tl` is a placeholder carrying the example signature so
the package builds immediately. The real stub is rendered from the descriptor by
the app's own `gen lua` command:

```bash
./demo gen lua
```

```text
2026/12/08 12:59:29 INFO db/provider: ready driver=sqlite
→ payment/lua/payment.d.tl
```

The first line is the app booting — the command needs a registered command tree
and therefore a booted kernel, so its logging runs first. Timestamps vary; the
written path does not. Only the application's own stubs are written; the
framework's stubs are embedded in the hex packages and never regenerated here.

The generated file is a Teal record carrying the docs and the tuple types:

```teal
-- Code generated by hex gen lua. DO NOT EDIT.

-- Type stub for the `payment` Lua module installed by example.com/demo/payment/lua/provider.

local record payment
    --- Return a greeting for `name`.
    ---
    --- `options` is an optional table: `punctuation` (a string, default `"!"`) is
    --- appended to the greeting. The table is decoded into a typed Go struct with
    --- `Call.OptDecode`, so an unknown key or a non-string value is an error rather
    --- than a silently ignored argument.
    ---
    --- Returns `(greeting, nil)` on success and `(nil, errTable)` when an argument is
    --- missing or has the wrong type.
    ---@param name string
    ---@param options {string:any}
    ---@return string
    ---@return any
    greet: function(name: string, options: {string:any}): (string, any)
end

return payment
```

The loop when you change a descriptor is **describe, regenerate, rebuild,
type-check**:

1. Add the handler and its `docs/<fn>.md`, then chain the function onto the
   descriptor. Here is a second function:

   ```go
   // farewell: payment.farewell(name) -> (string, err)
   func (b Bindings) farewell(c *lua.Call) (lua.Value, error) {
       name, err := c.String(1)
       if err != nil {
           return nil, err
       }

       return "Goodbye, " + name + "!", nil
   }
   ```

2. Rebuild. The stub is `//go:embed`-ed, so the Teal session still sees the old
   record and rejects the new key:

   ```text
   demo(tl)> print(payment.farewell("World"))
   error: <repl>:1: type error: invalid key 'farewell' in record 'payment' of type payment
   ```

3. Regenerate the stub, rebuild, and the same line type-checks:

   ```bash
   ./demo gen lua
   go build -o demo .
   ```

   ```text
   demo(tl)> print(payment.farewell("World"))
   Goodbye, World!	nil
   ```

4. Commit the regenerated stub with the descriptor change. In an application,
   `git status --porcelain -- '*.d.tl'` is the drift check: after a commit it
   prints nothing, and a ` M payment/lua/payment.d.tl` means a descriptor moved
   without its stub.

A descriptor that violates the API is rejected before a stub is written: the
naming rule is enforced by `Module.Validate`, which the provider's `Install`
calls while the app registers and the generator calls at render time. A camelCase
function name stops the app from starting at all —
`lua: module "payment" function "fareWell" is not snake_case` — and a generator
run fails before it writes the file. The stub and the runtime table cannot
disagree.

Inside the hex repository the same loop is wrapped in two recipes: `just lua`
regenerates every framework stub, and `just lua-check` (part of `just lint` and
CI's docs job) writes them and fails on any `*.d.tl` that is stale, untracked,
deleted, or has no catalogue Target. Applications get the same guarantee by adding `demo gen lua` to their
own `justfile` and checking `git status`, which is what the loop above does by
hand.

## Run a script against the app

`<app> run` is the container-aware sibling of `hex run`: same flag shape, same
source resolution, but the script executes against the shared environment, so
every installed module is reachable. A file's extension picks the language.

```lua
-- scripts/greet.lua
local payment = require("payment")

local greeting, err = payment.greet("World")
if err ~= nil then
  error(err)
end

print(greeting)
```

```bash
./demo run scripts/greet.lua
```

```text
2026/12/08 12:59:54 INFO db/provider: ready driver=sqlite
Hello, World!
```

Inline source and stdin work the same way; `--lang` forces the language when the
extension cannot (`-c` and `-`):

```bash
./demo run -c 'print(require("payment").greet("Lua"))'
```

```text
2026/12/08 12:59:54 INFO db/provider: ready driver=sqlite
Hello, Lua!	nil
```

Fennel scripts are ordinary files too:

```fennel
; scripts/greet.fnl
(local payment (require "payment"))
(local (greeting err) (payment.greet "Fennel"))
(print greeting)
```

```bash
./demo run scripts/greet.fnl
```

```text
2026/12/08 12:59:41 INFO db/provider: ready driver=sqlite
Hello, Fennel!
```

Teal is the exception. The same logic saved as `scripts/greet.tl`:

```teal
local record payment
  greet: function(name: string, options: {string:any}): (string, any)
end

local p = require("payment")

local greeting, err = p.greet("World")
if err ~= nil then
  error(err)
end

print(greeting)
```

It fails to compile: a `.tl` script — from a file, `-c`, or stdin — does not get
the REPL's session, so the framework modules are neither globals nor on
`package.path` and the type-checker cannot resolve them:

```bash
./demo run scripts/greet.tl
```

```text
2026/12/08 12:59:54 INFO db/provider: ready driver=sqlite
error: lua: compile teal /tmp/luaguide/demo/scripts/greet.tl: :5: type error: module not found: 'payment'
stack traceback:
	[G]: in function 'error'
	<string>:14: in main chunk
	[G]: ?
```

Exit status is 1. A locally declared `local record payment` does not help: the
failure is `require` itself, before the call. Use Lua for scripts that touch app
modules, and keep Teal for code that runs inside the prompt — the session that
carries the stubs. `--check` validates without executing, which is useful in CI
for scripts that do not import framework modules.

## Add a repo-local command plugin

A plugin is a folder under `.hex/command/` with a `config.toml` manifest and a
`run.{lua,tl,fnl}` entrypoint. The **`hex` CLI** discovers them at startup; a
scaffolded app does not, until you wire it (below).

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

Run it from the directory that contains `.hex/` — discovery is relative to the
working directory and does not walk up:

```bash
hex hello --name Alice
hex hello --name Alice --loud
```

```text
Hello, Alice!
HELLO, ALICE!
```

The plugin gets `argv`, `argc`, `cmd.name`, `cmd.path`, `cmd.flags()`, `dump`,
`explode`, `sleep`, plus `require("disk")`, `require("errors")`, and `require("log")`. Each invocation
builds a **fresh** environment: no state leaks between commands, and no
application module is reachable.

To give an app its own plugins, load them onto its root command. This helper is
modelled on the `hex` CLI's own wiring, and it compiles as written in a
scaffolded `app/command/root.go`:

```go
func loadCommandPlugins(root *cobra.Command) {
	exec := plugin.NewRuntimeExecutor()
	group := plugin.Group{ID: "plugins", Title: "Plugins:"}

	if err := plugin.LoadInto(root, group, []string{".hex/command"}, exec); err != nil {
		fmt.Fprintln(os.Stderr, "warning: loading command plugins:", err)
	}
}
```

Call it from `Root` just before `return root`, add the `fmt`, `os`, and
`github.com/jordanbrauer/hex/lua/plugin` imports, then tidy and rebuild:

```bash
go mod tidy
go build -o demo .
./demo hello --name Alice
```

```text
2026/12/08 12:58:52 INFO db/provider: ready driver=sqlite
Hello, Alice!
```

The command appears under the group heading in help:

```text
Plugins:
  hello       Say hello to someone
```

With the wiring in place, a throwaway `probe` plugin shows what the fresh
environment can and cannot reach:

```toml
# .hex/command/probe/config.toml
use   = "probe"
short = "Probe the plugin environment"
```

```lua
-- .hex/command/probe/run.lua
local function probe(name)
  local ok, err = pcall(require, name)
  print(ok, string.match(tostring(err), "^[^\n]*"))
end

probe("db")
probe("payment")
```

```bash
./demo probe
```

```text
2026/12/08 13:00:55 INFO db/provider: ready driver=sqlite
false	/tmp/luaguide/demo/.hex/command/probe/run.lua:2: module db not found:
false	/tmp/luaguide/demo/.hex/command/probe/run.lua:2: module payment not found:
```

Pass `plugin.WithModule("payment", paymentlua.New(bindings).Loader())` to
`NewRuntimeExecutor` to make a module available to plugins. That module is
installed on the plugin's own environment, not the shared one.

### Trust and sandbox posture

Plugins are **trusted, repo-local code**. They run with the full Lua standard
library (`os`, `io`, `require`) plus whatever the host preloads, which is the
same authority as a Makefile, a git hook, or a test helper in the same
repository. There is no sandbox, and `hex/lua/plugin` is not a boundary for
untrusted code.

That posture is recorded in ADR-0017 (`docs/adr/0017-lua-plugin-discovery.md`)
and decision-6, restated in `SECURITY.md`, and accepted for 1.0 with opt-in
sandbox mode scheduled as post-1.0 work. The tripwire that comes with it: a
feature that would load Lua which is **not** repo-local — a plugin registry, a
generator that installs third-party plugins, a config-publish flow that
downloads scripts — must not land before that sandbox mode does. Hardening
today is the host's job: `hex/lua`'s `WithoutStandardLibraries()` plus a
hand-written `plugin.Executor` builds a locked-down runtime, while
`plugin.NewRuntimeExecutor` stays the convenient trusted-code path.

### Errors, panics, and limits

Compile/load/check failures return canonical `lua.compile` Go errors before
execution. Top-level script execution, module callbacks, BDD steps, REPL hooks,
view template scripts, and site hooks/blocks run under a protected Lua call plus
a last-resort recover: raw `error("msg")` and runtime failures become canonical
internal errors (`lua.raw` / `lua.runtime`), Go callback panics become
`lua.callback_panic`, and escaped panics become `lua.recovered_panic` with the
Go stack stored locally. Nothing re-panics at an application boundary. Local
tracebacks are available for logs/reports, while public envelopes and REPL
transcripts keep only the compact message.

Module functions return structured Lua error tables in their `(value, err)`
tuple (the pre-1.0 string→table ABI change): `err ~= nil` and `tostring(err)`
keep working, while string operations use `err.message` or `tostring(err)`. The
foundational `require("errors")` module builds and inspects the same tables
(`errors.conflict(...)`, `:with`, `:wrap`, `errors.is`, `errors.raise`); see
[[Errors]] for the full API and migration notes.

Recovery only covers Go/Lua panics. It **cannot** stop infinite loops, OOM, or
fatal runtime errors, and it does not make a `*lua.LState` concurrent-safe. Use
execution budgets, process isolation, and an owner loop/serialization for async
event or actor handlers; each environment is owned by one goroutine at a time.

### Plugin or binding?

| | Framework binding | Command plugin |
|---|---|---|
| Lives in | `<pkg>/lua` + a provider | `.hex/command/<name>/` |
| Environment | The app's shared `"lua"` environment | A fresh environment per invocation |
| Callable from | The REPL and any script on the shared environment | The command line only |
| Trust | Go code your app ships | Trusted repo-local code |

If the code must be callable from application scripts or the prompt, it is a
binding. If it is a repository task, it is a plugin. [[Lua plugins]] has the full
row-by-row comparison.

## Know the pitfalls

### One state, one goroutine

The app owns a single `*lua.LState`, and it is not safe for concurrent use.
`Environment` and `Script` execution share that constraint. The REPL is
sequential, so the prompt is fine; a server that lets several goroutines call a
module must serialise them itself — a mutex around each call, or a fresh
environment per worker. `ai` and `db` ship a `Bindings.Mutex` for exactly this:
the module locks around each backend call while the environment stays shared. A
module without such a guard inherits the caller's obligation. See
[[Lua runtime]] for the full threading rules.

### Module caching

`require` caches: a second `require("payment")` returns the same table.

```text
demo(lua)> a = require("payment")
demo(lua)> b = require("payment")
demo(lua)> print(a == b)
true
```

So a module table is built once per environment and cached in
`package.loaded`. Treat it as immutable: keep mutable state in the backend the
module wraps, not on the table.

### The `agent` module is gone

The AI module is `ai`. Older code, comments, and tutorials may mention an
`agent` module; `require("agent")` fails with `module agent not found`. Register
`hex/ai/provider` and then `hex/ai/lua/provider`, and call `ai.ask`,
`ai.tools`, or `ai.forget`. See [[AI]].

### Stubs are compiled in

`payment.d.tl` is `//go:embed`-ed into the binary. Regenerating it is not enough
for a running process or a stale binary: rebuild after `demo gen lua`, or the
Teal session keeps type-checking against the old record. The error is
`invalid key '<fn>' in record '<module>' of type <module>`.

### The generated-code header says "gen lua"

Every stub starts with `-- Code generated by hex gen lua. DO NOT EDIT.` The
header keeps a historical spelling because it is committed bytes; the command
that regenerates the file is `hex gen lua` (or `demo gen lua`). Do not "fix" the
header, and do not hand-edit the file.

### Provider order is silent

A module that does not appear at the prompt is almost always a provider
registered before `hex/lua/provider` (nothing to install onto) or a component
provider missing entirely (the `hex init` flag was not passed, and no one bound
`hex/disk/provider`, `hex/ai/lua/provider`, or `hex/search/lua/provider` by
hand). There is no error in either case. Check the `Register(...)` list in
`app/boot.go` first.

### Teal in the prompt, Lua in scripts

Teal type-checking of modules is a REPL session feature. A `.tl` file has no
session, so `require` cannot resolve a module stub — the failure and the
workaround are in [Run a script against the app](#run-a-script-against-the-app).
Use `.lua` for scripts that call modules.

## Where to go next

- [[Lua runtime]] — the `Environment`, compilation, `lua/conv`, and the
  `(value, err)` tuple.
- [[Lua bindings]] — descriptors, `Call.Decode`, records, fields, and the stub
  catalogue.
- [[REPL]] — component/provider API, colon commands, HUD, browser, and keys.
- [[REPL Lua hooks]] — `require("repl")`, embedded `app/repl` scripts, and the
  Go hook scope.
- [[TUI and markup]] — the layout DSL and terminal markup primitives.
- [[Lua plugins]] — the full plugin manifest and runtime surface.
- [[AI]] — the `ai` module and the provider order it needs.
- [[App in tests]] — booting an app (config, database, providers) inside a test;
  the generated `lua_test.go` is lighter than that and installs only the module.
- [[hex make]] and [[hex gen]] — the generator surfaces behind
  `hex make lua` and `<app> gen lua`.
- [[Site engine]] — the `site` module, when a docs build is what you want to
  script.
