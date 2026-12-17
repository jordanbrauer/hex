---
title: Lua runtime
summary: "The embedded Lua, Teal, and Fennel runtime: Environment construction, compilation and execution, Go/Lua conversion, the (value, err) tuple, and one state per goroutine."
aliases: [hex/lua, lua runtime, lua environment, teal runtime, fennel runtime]
tags: [reference, lua]
verified_until: 2027-06-08
infobox:
  package: "`hex/lua`"
  subpackages: "`hex/lua/conv`, `hex/lua/teal`, `hex/lua/fennel`"
  provider: "`hex/lua/provider`"
  related: "[[Lua bindings]], [[Lua plugins]], [[REPL]], [[Lua template scripts]], [[Model Lua projection]]"
---

# Lua runtime

`hex/lua` embeds [gopher-lua](https://github.com/yuin/gopher-lua) and exposes an
`Environment`: one Lua VM that compiles and executes Lua, Teal, and Fennel
source. It is deliberately a runtime, not a plugin system (ADR-0007) — the
package installs no framework bindings of its own. Bindings arrive from
providers as module descriptors ([[Lua bindings]]), and repo-local commands
arrive from `hex/lua/plugin` ([[Lua plugins]]). View template scripts
(`hex/view/lua`) use the same compilers and conversion package in a scoped,
pooled template environment; see [[Lua template scripts]]. Model actions are
projected onto the runtime as generated module descriptors by
[[Model Lua projection]]; scripts and template mixins are not Models.

Use the runtime directly when you are:

- running a script inside a Go process — a build step, a migration helper, a
  task runner;
- installing a consumer-owned module with `PreloadModule` or a global with
  `SetGlobal`;
- type-checking Teal in CI with `CheckFile`/`CheckString`;
- embedding an evaluation console in your own UI — use `hex/repl`'s component
  ([[REPL]]) or `hex/lua/repl`'s `Console`/`Eval` adapter directly.

In a hex app, do not construct a second `Environment` per component. The
`hex/lua/provider` builds one during `Register`, binds it in the [[Container]]
under `"lua"`, and every provider that ships a Lua surface installs its module
on that shared environment. `lua.New()` in application code is for tests and
standalone tools.

> [!WARNING]
> The runtime is not a sandbox. `New()` opens the Lua standard library (`os`,
> `io`, `require`, …) and a script can reach any Go binding installed on its
> environment. See [[Lua plugins]] for the trust model that governs `.hex/`
> scripts.

## The mental model

```text
hex.App
  └── hex/lua/provider ──► container "lua" ──► *lua.Environment (one *lua.LState)
        │                                            │
        │                                            ├── Types()      Teal stubs (SetType)
        │                                            ├── preload      require("db") loaders
        │                                            └── globals      print, SetGlobal values, …
        │
        └── component providers call module.Install(env)

source ──► LoadString / LoadFile / Compile ──► *Script ──► env.Exec(script)
             (Teal and Fennel compile to Lua here)
```

An `Environment` owns exactly one gopher-lua state. `SetType`, `PreloadModule`,
and `SetGlobal` are configuration performed before scripts run; `Compile`
produces a reusable `Script`; `Exec` attaches that script to the environment
and runs it.

## Constructing an environment

| Symbol | Signature | Notes |
|---|---|---|
| `New` | `func New(opts ...Option) *Environment` | Fresh state with the standard library open and `print` redirected to `Stdout`. The zero value is not usable. |
| `Environment.L` | `*lua.LState` | Escape hatch for advanced gopher-lua work. Treat it as an escape hatch, not the primary API. |
| `PreloadModule` | `func (e *Environment) PreloadModule(name string, loader lua.LGFunction)` | Registers a `require(name)` loader. The loader pushes the module table and returns `1`. |
| `SetType` | `func (e *Environment) SetType(moduleName, tealSource string)` | Records a module's Teal stub for a Teal session (the REPL) to consume. It has no runtime effect. |
| `Types` | `func (e *Environment) Types() map[string]string` | A copy of the registered stubs. |
| `SetGlobal` | `func (e *Environment) SetGlobal(name string, value any) error` | Installs a global, marshalling `value` with `lua/conv`. |
| `GetGlobal` | `func (e *Environment) GetGlobal(name string) lua.LValue` | Returns the global, or `LNil` when unset. |
| `SetStdout` | `func (e *Environment) SetStdout(w io.Writer)` | Redirects `print`; nil restores `os.Stdout`. |
| `Stdout` | `func (e *Environment) Stdout() io.Writer` | The writer `print` currently uses. |
| `Close` | `func (e *Environment) Close() error` | Releases the state. Safe to call more than once; after `Close` the environment must not be used. |

Options:

| Option | Effect |
|---|---|
| `WithoutStandardLibraries()` | Skips gopher-lua's default stdlib (`io`, `os`, `debug`, …) and does not install the `print` override. Use it for a locked-down state; `print` is then absent. |
| `WithCallStackSize(n)` | Maximum Lua call-stack depth. Default is gopher-lua's (~256); raise it for deeply recursive scripts. |
| `WithRegistrySize(n)` | Initial size of the Lua registry. Tune only when registering many values. |
| `WithPackagePath(dirs...)` | Prepends `dir/?.lua` and `dir/?/init.lua` to Lua's `package.path`, in the order given, before the default paths. |

The framework imports `hex/lua` as `hexlua` because `lua` names the gopher-lua
package; the snippets below follow that convention.

```go
env := hexlua.New(hexlua.WithPackagePath("./scripts/lib"))
defer func() { _ = env.Close() }()
```

A bare environment has no modules beyond the standard library. Install what a
script may `require`:

```go
env.PreloadModule("greeting", func(L *lua.LState) int {
	mod := L.SetFuncs(L.NewTable(), map[string]lua.LGFunction{
		"hello": func(L *lua.LState) int {
			L.Push(lua.LString("Hello, " + L.CheckString(1) + "!"))
			L.Push(lua.LNil)

			return 2
		},
	})
	L.Push(mod)

	return 1
})

if err := env.SetGlobal("build_version", "v1.2.3"); err != nil {
	return err
}
```

A preload loader pushes exactly one value — the module table — and returns `1`.
`SetGlobal` marshals any value `lua/conv` understands and wraps an unsupported
type in `lua: set global "<name>": …`.

## Languages

The runtime carries three front-ends. The file extension picks one; inline
source passes the language explicitly to `LoadString`/`CheckString`.

| Language | Extensions | Compilation | What fails at load time |
|---|---|---|---|
| Lua | `.lua`, and anything unknown | gopher-lua parser and compiler | Syntax errors only. |
| Teal | `.tl` | Embedded Teal compiler (`hex/lua/teal`), which transpiles to Lua 5.1 | Syntax **and** type errors: the type-checker runs on every compile. |
| Fennel | `.fnl` | Embedded Fennel compiler (`hex/lua/fennel`) | Syntax errors (unbalanced forms, etc.). Fennel has no static type layer. |

`LanguageFor(path)` returns the `Language` implied by the extension and
defaults to `Lua`. Teal and Fennel compilers are lazy-loaded into the state on
first use, so a pure-Lua consumer pays nothing for them.

```text
lua — 5.1 semantics via gopher-lua
teal — typed Lua; tl.lua compiled inside the same LState
fennel — Lisp syntax; compiles to the same Lua
```

`hex/lua/teal` also exposes a `Session`, and `hex/lua/repl`'s `Console` uses it
to keep declarations alive across lines. That matters for more than the REPL:
`Environment.SetType` metadata is consumed by a Teal **session**, which writes
each stub into a private directory on `package.path`. Plain Teal compilation
through `LoadString`/`CheckString` does not consult `Types()` — a Teal script
that `require`s a Go-installed module fails with `module not found` unless the
stub is already on `package.path`. The interactive [[REPL]] (through the
`hex/repl/lua` adapter) pre-declares every registered module as a typed global
for exactly this reason, and embedded `app/repl/*.tl` hook scripts typecheck
against the same stubs; running a Teal script through `hex run` does not.

## Compilation and execution

| Symbol | Signature | Notes |
|---|---|---|
| `Compile` | `func Compile(source, name string) (*Script, error)` | Parses and compiles a Lua chunk. Does not touch an environment, so one `Script` can run in many. `name` appears in errors and stack traces. |
| `CompileFile` | `func CompileFile(path string) (*Script, error)` | Reads and compiles the file; its absolute path becomes the script name. Language is always Lua. |
| `Script.Name` | `func (s *Script) Name() string` | The source name. |
| `Environment.LoadString` | `func (e *Environment) LoadString(source, name string, lang Language) (*Script, error)` | Compiles source as Lua/Teal/Fennel, routing Teal and Fennel through their embedded compilers. |
| `Environment.LoadFile` | `func (e *Environment) LoadFile(path string) (*Script, error)` | Reads the file and detects the language by extension. |
| `Environment.Exec` | `func (e *Environment) Exec(script *Script) error` | Runs a compiled script through a protected call plus a last-resort recover. Script errors return canonical errors with the local Lua traceback; escaped panics become canonical internal errors and never re-panic. |
| `Environment.ExecString` | `func (e *Environment) ExecString(source, name string) error` | Lua-only convenience: `Compile` + `Exec`. |
| `Environment.ExecFile` | `func (e *Environment) ExecFile(path string) error` | `LoadFile` + `Exec`; handles all three languages. |
| `Environment.CheckFile` | `func (e *Environment) CheckFile(path string) error` | Validates without executing: Lua parses, Teal type-checks, Fennel compiles. |
| `Environment.CheckString` | `func (e *Environment) CheckString(source, name string, lang Language) error` | The in-memory form, for CI and pre-flight checks. |

Compile once, execute many:

```go
env := hexlua.New()
defer func() { _ = env.Close() }()

script, err := hexlua.Compile(`print("tick", os.time())`, "tick.lua")
if err != nil {
	return err
}

for i := 0; i < 3; i++ {
	if err := env.Exec(script); err != nil {
		return err
	}
}
```

A `Script` is safe to share across environments — each `Exec` re-attaches it —
but not safe for concurrent `Exec` calls on the same environment.

The `run` command the framework mounts in an app (`hex run` in the CLI,
`<app> run` in a scaffold) executes a file, inline source, or stdin against the
container's shared environment, and detects the language by extension:

```bash
cat > report.tl <<'EOF'
local n: integer = 41
print("report", n + 1)
EOF

hex run report.tl
hex run --check report.tl
```

```text
report	42
```

`--check` validates without executing and prints nothing on success; a Teal
type error fails the command and names the offending line.

## Values between Go and Lua

`hex/lua/conv` is the single conversion implementation. Bindings use it in both
directions, so Go and Lua agree on what a table, slice, or `nil` means.

| Direction | Function | Mapping |
|---|---|---|
| Lua → Go | `conv.ToGo(v lua.LValue) (any, error)` | `nil`→`nil`, bool→`bool`, number→`int64` when integral else `float64`, string→`string`, table→`[]any` or `map[string]any` (stringified keys). Functions, channels, and userdata are errors. |
| Go → Lua | `conv.ToLua(L *lua.LState, v any) (lua.LValue, error)` | `nil`→`LNil`, `lua.LValue` passes through, named scalars convert, slices/arrays/maps become tables (`fmt.Sprint` on non-string map keys). Unsupported kinds are errors. |
| Lua → Go, typed | `conv.Decode(lv, out)` / `conv.DecodeWith(lv, out, opts...)` | Binds a table into a struct, map, slice, or pointer using `lua` tags, a case-insensitive field fallback, and strict unknown keys. |
| Go → Lua, by handler | module `Handler` returns `(lua.Value, error)` | The builder converts the value with `conv.ToLua` and emits Lua's `(value, err)` tuple. |

Two rules are easy to get wrong:

- **A table is either an array or a map, never both.** `ToGo` treats it as an
  array when every key is an integer in `1..maxn`; anything else becomes a map.
- **Typed decoding does not coerce.** `Call.Decode` never turns `"300"` into an
  integer field or `300` into a string field; the scalar accessors
  (`Call.String`, `Call.Int`, …) do accept numeric strings because Lua callers
  expect that. Unknown keys are errors unless you pass `conv.IgnoreUnknown()`.

Both directions refuse a self-referential container with a `cyclic` error
instead of recursing until the process dies.

## The `(value, err)` convention

Every module function returns two Lua values: the result and a structured error
table (or `nil`). On success the second value is `nil`; on failure the first is
`nil` and the second is an error table carrying `code`, `kind`, `message`,
`attrs`, `fields`, `details`, `retryable`, and `visibility`, with a metatable
providing `__tostring`, `:with(attrs)`, and `:wrap(cause)`. Public model/action
errors also carry `model` and `action` in `attrs` (and in the message), keeping
the same structured context as HTTP/MCP/CLI. Go handlers express that with
`(lua.Value, error)` — returning a non-nil error becomes `(nil, errTable)`
through the conversion seam.

```lua
local value, err = cache.get("greeting")
if err ~= nil then
	error(err)
end

print(value)
```

`err ~= nil` and `tostring(err)` keep working; code that previously treated
`err` as a string must now use `err.message` or `tostring(err)` (the
`require("errors")` module documents the table API on [[Errors]]). This
string→table change is the deliberate pre-1.0 ABI migration from ADR-0036.
Module Teal stubs type the error slot as `any`; Teal records are file-local, so
the full `error` record is declared only in the `require("errors")` stub.

Multiple logical results travel in one table (`lua.Values`), not extra tuple
elements. The descriptor rules and the `Call` accessors that read arguments are
on [[Lua bindings]]; this page owns the conversion layer they sit on.

## Errors, panic boundaries, and limits

Boundaries that own a Lua failure (REPL evaluation/callbacks, BDD steps, and
site hook actions) report it once through the canonical `hex/log` +
`hex/telemetry` reporter with stable `error.*` fields. `view/lua` and
`site/lua` filters/blocks return canonical errors without independent logging;
the owning web/site boundary reports the failure once. `lua.TracebackOf`/
`lua.Report` stay local diagnostics and never enter an `ErrorEnvelope`, Lua
error table, span attribute, or metric label. See [[Errors]],
[[Handle and report errors]], and [[Logging]] / [[Telemetry]].

Compilation and validation are separated from execution and return canonical
`hex/errors` errors before any script runs:

| Situation | Canonical code / kind | Local metadata |
|---|---|---|
| Parse, Teal type-check, Fennel compile, load/validation | `lua.compile` / `invalid_argument` | Source name; no traceback |
| Lua runtime failure raised as a string | `lua.runtime` / `internal` | Lua traceback (`TracebackOf`) |
| Explicit raw `error("msg")` or returned raw value | `lua.raw` / `internal` | Lua traceback |
| Go callback panic caught by protected call | `lua.callback_panic` / `internal` | Lua traceback (and Go stack when enabled) |
| Escaped panic caught by last-resort recover | `lua.recovered_panic` / `internal` | Go stack (`debug.Stack`) |
| Structured Lua error table raised/returned | the table's code/kind (e.g. `conflict`) | Lua traceback attached locally |

`Environment.Exec`, module callbacks, BDD steps, REPL callbacks, view template
functions, and site hooks/blocks all cross a protected call plus a last-resort
recover. A recovered panic becomes a canonical `internal` error with generic
public message; the stack/traceback remains local (`lua.TracebackOf`,
`lua.Report`, `lua.LocalMessage`) and is never serialized by `ErrorEnvelope`.
REPL transcripts and BDD failures use the compact local message plus canonical
code/kind/fields/attrs while full tracebacks/causes go to logs or the failure
report.

### Go ↔ Lua conversion seam

`hex/lua` exports the conversion seam that the structured `require("errors")`
module and boundary adapters build on:

- `ErrorInfo` / `ErrorInfoOf(err)` project any Go error (including custom
  `Coded`/`Kinded`/`Fielded` errors) to code, kind, message, template, fields,
  attrs, details, retryability, visibility, and local traceback. Plain Go errors
  keep their local message for the trusted Lua table while their public envelope
  stays generic; boundary errors keep their `lua.message` local text.
- `ErrorToLua(L, err)` / `ErrorInfoToLua(L, info)` render the structured Lua
  error table shape (`code`, `kind`, `message`, `fields`, `attrs`, `details`,
  `retryable`, `visibility`) with the `__tostring`, `:with(attrs)`, and
  `:wrap(cause)` metatable methods. Traceback, Go cause, and internal-only
  attributes are never encoded; internal-visibility tables suppress attrs,
  fields, and details.
- `ErrorFromLua(value)` converts a structured table back to a canonical Go
  error (preserving `:wrap` causes); raw strings/values map to `lua.raw`
  internal errors. `lua.Nil` maps to nil.

Module `Handler` errors return structured Lua error tables in the `(value, err)`
tuple; raw Lua errors map to canonical internal `lua.raw`/`lua.runtime` errors
with local traceback. `lua.Raw` functions own their own stack/error behavior
inside the protected VM call. See [[Errors]] for the Lua-facing module and the
pre-1.0 string→table ABI migration notes.

### Trusted Lua and recover limits

Lua is **trusted** per decision-6: scripts are repo-local code with the full
standard library and any installed Go bindings; there is no sandbox for
untrusted authors. `recover` at a Lua boundary cannot catch:

- infinite loops or long-running computations (use execution budgets,
  cancellation, or process isolation);
- out-of-memory or fatal Go runtime failures (use process isolation/resource
  limits);
- unsynchronized concurrent access to one `*lua.LState` (serialize with an
  owner loop or mutex — see below).

Asynchronous event/actor handlers must not call Lua directly without such an
owner loop/serialization step. Hex's own adapters serialize access: REPL
`Scope` holds `invokeMu`, BDD creates one fresh environment per suite and
rejects parallel scenarios, and view scripts pool one state per concurrent call.

## Lifetimes and threading

- **One environment per goroutine.** `*lua.LState` is not safe for concurrent
  use, and neither is `Environment`. A provider binds one shared instance for
  the whole app, so concurrent callers that reach Lua must serialise themselves
  — a mutex around the call, or a fresh environment per worker.
- **Scripts are shareable; executions are not.** Compile once and `Exec` the
  same `Script` from many environments. Do not `Exec` concurrently against one
  environment.
- **The provider owns the app's environment.** `hex/lua/provider` closes it in
  `Shutdown`; consumers must not close it. A standalone `lua.New()` is yours to
  close.
- **`SetStdout` is live.** `print` writes to the current writer, so a host can
  redirect output per evaluation (the REPL does this). The setting is not
  synchronised; redirect around a call, not while another goroutine prints.
- **Async handlers need an owner loop.** Event subscribers, actor mailboxes, or
  background workers must not call Lua directly on a shared environment;
  marshal work to the owner goroutine or serialize it explicitly.
- **Recover has limits.** Panic recovery cannot stop infinite loops, OOM, fatal
  runtime errors, or unsynchronized state corruption; those require budgets,
  process isolation, or serialization.
- **A `Script` name is diagnostic.** Pass the file path or a synthetic name
  (`"<inline>"`, `"<repl>"`); it is what the error and traceback show.

## Failure modes

| Situation | Result |
|---|---|
| Lua syntax error | `Compile`/`LoadString` returns canonical `lua.compile` error (`lua: parse <name>: …`) |
| Teal type error | `LoadString`/`CheckString` returns canonical `lua.compile` (`lua: compile teal <name>: …: type error: …`) |
| Fennel syntax error | `LoadString`/`CheckString` returns canonical `lua.compile` (`lua: compile fennel <name>: …`) |
| Lua runtime error | `Exec` returns canonical internal `lua.runtime` error with the Lua traceback locally |
| Raw `error("msg")` | `Exec` returns canonical internal `lua.raw` error; traceback available via `TracebackOf` |
| Go binding panic | `Exec` returns canonical internal `lua.callback_panic`; never re-panics |
| Escaped panic | `Exec` returns canonical internal `lua.recovered_panic` with Go stack locally |
| `Exec(nil)` | canonical internal error `lua: nil script` |
| `SetGlobal` with an unsupported Go type | `lua: set global "<name>": conv: unsupported …` |
| A cyclic table or slice | `conv: cyclic table` / `conv: cyclic slice` / `conv: cyclic map` |
| Teal `require` of a Go module outside a session | `type error: module not found: '<name>'` — the stub is only on a Teal session's path |
| `Close` then reuse | Undefined; the state is freed. Close last. |

## References

- GoDoc: [`hex/lua`](https://pkg.go.dev/github.com/jordanbrauer/hex/lua),
  [`hex/lua/conv`](https://pkg.go.dev/github.com/jordanbrauer/hex/lua/conv),
  [`hex/lua/teal`](https://pkg.go.dev/github.com/jordanbrauer/hex/lua/teal),
  [`hex/lua/fennel`](https://pkg.go.dev/github.com/jordanbrauer/hex/lua/fennel)
- ADR-0007 (`docs/adr/0007-lua-runtime-only.md`) — the runtime/plugin split.
- ADR-0026 (`docs/adr/0026-lua-binding-descriptors.md`) — module descriptors,
  the tuple convention, and `conv`.
- ADR-0017 (`docs/adr/0017-lua-plugin-discovery.md`) — the plugin layer built
  on this runtime.
- Tests: `lua/lua_test.go`, `lua/errors_test.go`, `lua/teal/teal_test.go`,
  `lua/fennel/` (compiler), `lua/conv/conv_test.go`, `lua/conv/decode_test.go`,
  `errors/lua/lua_test.go`
- Related: [[Lua bindings]], [[Lua plugins]], [[REPL]], [[Providers]],
  [[Lua scripting and REPL]]
