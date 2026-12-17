---
title: REPL Lua hooks
summary: "The Lua/Teal/Fennel adapter and require(\"repl\") UI-hook module behind hex/repl: keymap/command/hud/on APIs, embedded app/repl script loading, the Go Scope seam, shared-environment trust, and lua/repl evaluation compatibility."
aliases: [repl hooks, repl hook module, require repl, repl/lua, hex/repl/lua, lua repl adapter, lua/repl]
redirect_from: [/reference/lua/repl]
tags: [reference, lua, repl, tui]
verified_until: 2027-06-08
infobox:
  package: "`hex/repl/lua`"
  subpackages: "`hex/lua/repl` (evaluation adapter)"
  related: "[[REPL]], [[TUI and markup]], [[Lua runtime]], [[Lua bindings]], [[Providers]]"
---

# REPL Lua hooks

`hex/repl/lua` is the Lua/Teal/Fennel adapter for [[REPL]]. It has four jobs:

1. **Evaluator adapter** — wraps the shared application `*hex/lua.Environment`
   and `hex/lua/repl`'s persistent evaluation session behind `hex/repl`'s
   `Evaluator`/`Resetter`/`Completer` seams.
2. **`require("repl")` module** — installs the UI-only registration API
   (`keymap`, `command`, `hud`, `on`) into the shared Lua environment.
3. **Go scope seam** — `repl/lua.Scope` lets Go providers register the same
   keymaps, colon commands, HUD segments, and lifecycle hooks with scoped
   cleanup.
4. **Embedded script loader** — `LoadFS` executes app-owned
   `app/repl/*.{lua,tl,fnl}` scripts before the UI starts.

It is not the REPL UI and not the business runtime. The component, registries,
HUD, browser, and layout live in `hex/repl`; lifecycle, command mounting, config,
and model-catalog adaptation live in `hex/repl/provider`. `hex/lua/repl` remains
the evaluation/session adapter and scripted loop, not the interactive console.

## Shared-environment trust and UI-only boundary

Hook scripts run in the **trusted shared application Lua environment**: they can
`require` and call application modules and models, read config, and use any
module a provider installed. That is deliberate — hook scripts are repo-local,
embedded application code, with the same trust posture as Lua plugins.

The `require("repl")` surface itself is registration-only. It exposes UI
affordances — keymaps, colon commands, HUD segments, and UI lifecycle events —
and nothing else. It is **not** a second business/operation runtime: it cannot
register domain operations, transports, HTTP routes, jobs, or background work.
Application behavior belongs in application Lua modules; hooks call those
modules and present UI.

Callbacks run synchronously on the Bubble Tea update loop through a protected
call plus a last-resort recover, serialized by the scope's `invokeMu` so the
shared `*lua.LState` is never used concurrently. Keep them fast and
non-blocking; slow work belongs behind app modules or queues. Asynchronous hook
execution is future work — an asynchronous event/actor handler must not call
Lua directly without an owner loop or serialization. A Lua error, Go binding
panic, or explicit returned error value becomes a canonical error: the REPL
transcript/HUD shows the compact message plus code/kind/fields/attrs (exposed
as `Result.Error`/`CommandResult.Error`), while the full report, cause, fields,
attrs, and traceback are sent to logs and never dumped into the Bubble Tea UI.
It never crashes the UI. App-domain lifecycle events stay in the existing
`events` module, not here. Lua is trusted per decision-6; recover cannot catch
infinite loops, OOM, or fatal runtime errors, which need execution budgets or
process isolation.

The shared `*hex/lua.Environment` is owned by `hex/lua/provider` and outlives any
REPL session or provider shutdown. Closing a hook scope only removes that
scope's registrations and the `require("repl")` preload; it never closes the
environment.

## Script loading from `app/repl`

App-owned hook scripts live under `app/repl/` with `.lua`, `.tl`, or `.fnl`
extensions. `hex init` does **not** generate this directory or a placeholder
script, nor does any scaffold generator: applications embed their own tree and
pass it to the REPL provider.

Because Go's `//go:embed` cannot reference parent directories, embed the tree
from a small package at `app/repl` (the same pattern as `config/config.go`):

```go
// app/repl/embed.go
package repl

import "embed"

//go:embed *.lua *.tl *.fnl
var Files embed.FS
```

Every `//go:embed` pattern must match at least one file, so drop extensions your
app does not use (for example `//go:embed *.lua`). Then pass the embedded
filesystem from the provider factory:

```go
// app/provider/repl.go
package provider

import (
	"github.com/jordanbrauer/hex/repl/provider"

	"example.com/app/app/repl"
)

func Repl() *provider.Provider {
	return provider.Repl(provider.WithHooks(repl.Files))
}
```

(Without hook scripts, the generated `Repl()` stays
`return provider.Repl()`.)

`hex/repl/provider` loads the filesystem during **Boot**, after installing
`require("repl")`, before any UI starts. `repl/lua.Scope.LoadFS(fsys)` behaves
the same when you wire the scope yourself:

- If `fsys` contains an `app/repl` directory, that directory is the script root;
  otherwise `fsys` itself is treated as the script root (an already-rooted
  `fs.Sub` of `app/repl` works too).
- Files load in lexical path order (for example `10_lua.lua`, `20_teal.tl`,
  `30_fennel.fnl`); non-script files are ignored.
- Each script is a separate chunk run in the shared environment. `.tl` scripts
  compile through a persistent Teal session seeded with every
  `Environment.SetType` stub, so `require("repl")` and application modules
  type-check against the same stubs the interactive REPL sees.
- A failing script returns an error naming its path; provider Boot then closes
  the partially-built scope/adapter and leaves the shared environment open.
- `repl/lua.LoadFS(env, fsys)` is the package-level helper; `Scope.LoadFS`
  records registrations for cleanup and requires `Scope.Install(env)` first.

A complete embedded script that exercises every function:

```lua
-- app/repl/10_ui.lua
local repl = require("repl")

local ok_cmd, err_cmd = repl.command("model_brief", "Show model counts", function(ctx, args)
  local count = tostring((ctx.models and ctx.models.count) or 0)
  local actions = tostring((ctx.models and ctx.models.actions) or 0)
  return "<bold>models</bold>: " .. count .. "  <bold>actions</bold>: " .. actions
end)
if not ok_cmd then error(err_cmd) end

local ok_hud, err_hud = repl.hud("mode_badge", function(ctx)
  return "<bold>mode</bold>: " .. ctx.mode
end, { order = 10, align = "right", update = "change" })
if not ok_hud then error(err_hud) end

local ok_key, err_key = repl.keymap("alt-x", function(ctx)
  return "mode: " .. ctx.mode .. " app: " .. ctx.app_name
end)
if not ok_key then error(err_key) end

local ok_on, err_on = repl.on("submit", function(ev)
  if ev.error ~= nil then
    print("submit failed in " .. ev.mode .. ": " .. ev.error)
  end
end)
if not ok_on then error(err_on) end

local ok_mode, err_mode = repl.on("mode.change", function(ev)
  print("mode is now " .. ev.mode)
end)
if not ok_mode then error(err_mode) end
```

Teal scripts typecheck against the embedded `repl.d.tl` stub:

```teal
-- app/repl/20_teal.tl
local repl = require("repl")

local record Ctx
  mode: string
  app_name: string
end

local ok_cmd, err_cmd = repl.command("tealcmd", "Command from Teal", function(ctx: Ctx, args: {string}): string
  return "teal:" .. ctx.mode
end)
if not ok_cmd then error(err_cmd) end

local ok_hud, err_hud = repl.hud("teal_hud", function(ctx: Ctx): string
  return "teal:" .. ctx.mode
end, { order = 20, align = "center" })
if not ok_hud then error(err_hud) end
```

Fennel scripts use the same three-argument command and options table:

```fennel
;; app/repl/30_fennel.fnl
(local repl (require :repl))

(local ok_cmd (repl.command "fennelcmd" "Command from Fennel"
  (fn [ctx args] (.. "fennel:" (tostring ctx.mode)))))
(when (not ok_cmd) (error "fennel command registration failed"))

(local ok_hud (repl.hud "fennel_hud"
  (fn [ctx] (.. "fennel-hud:" (tostring ctx.mode)))
  {:order 30 :align "right"}))
(when (not ok_hud) (error "fennel hud registration failed"))
```

## `require("repl")` API

Every function returns the Lua `(value, err)` tuple (ADR-0026): `true, nil` on
success and `nil, errTable` (a structured Lua error table) on failure. Check the
error and `error(err)` (or `errors.raise(err)`) in a script if you want
registration failure to abort loading; use `err.message` or `tostring(err)` for
the rendered message.

### `repl.keymap(key, fn)`

Bind a global interactive key to `fn`.

- `key` accepts lowercase Bubble Tea names normalized by the registry:
  `ctrl-r`/`ctrl+r`, `alt-z`, `tab`, `shift-tab`, `enter`/`return`, `esc`/
  `escape`, `backspace`, `delete`/`del`, `space`, arrows, `home`/`end`,
  `pgup`/`pgdown`, `f1`–`f12`, and single characters.
- `fn(ctx)` receives `app_name`, `env`, `mode`, `modes`, and `models`
  (`models.count` and `models.actions` when a catalog is configured). Returning
  a string appends it to the transcript; returning `nil` produces no output.
- A registration-bound keymap runs before built-in controls. Registering
  `ctrl-r` therefore overrides the component's built-in reverse history search;
  prefer a non-conflicting key such as `alt-x` for custom actions. Invalid keys,
  duplicate keys, non-function callbacks, and an unconfigured keymap registry
  return `(nil, errTable)` — a structured error table whose rendered message or
  `err.message` names the problem.

```lua
local repl = require("repl")

local ok, err = repl.keymap("alt-x", function(ctx)
  return "mode: " .. ctx.mode
end)
if not ok then error(err) end
```

### `repl.command(name, description, fn)`

Register a `:`-prefixed colon command with a one-line description for `:help`
and completion.

- `name` is without the leading colon. `description` appears in `:help` and
  command completion.
- `fn(ctx, args)` receives the same session context table as keymaps and an
  array of string arguments. Return a markup string to append to the transcript;
  a Lua error or explicit second return string surfaces in the error area.
- Commands registered from Lua have no aliases or usage metadata. Register
  Go-side commands through a `repl/lua` `Scope` or `repl.Command` when you need
  aliases, usage text, or argument completion.
- Empty/duplicate names (including reserved built-ins such as `help`, `mode`,
  `env`, `models`, `hud`, `keys`, `hooks`, `reset`, and `quit`), non-function
  callbacks, or an unconfigured command registry return `(nil, errTable)` — a structured error table whose rendered message or
  `err.message` names the problem.

```lua
local repl = require("repl")

local ok, err = repl.command("model_brief", "Show model counts", function(ctx, args)
  return "<bold>models</bold>: " .. tostring((ctx.models and ctx.models.count) or 0)
end)
if not ok then error(err) end
```

### `repl.hud(name, fn, options?)`

Register a HUD segment whose callback returns inline markup text.

- `fn(ctx)` receives a context table with `app_name`, `env`, `mode`, `width`,
  and `models` counts (`models.count` and `models.actions` when a catalog is
  configured). Return a markup string to render, or `""`/`nil` to omit the
  segment for that render. HUD callback errors render inline as
  `<name>: error: …`.
- `options` is optional:
  - `order` (integer) sorts within the alignment group; lower renders first,
    ties keep registration order.
  - `align` (`"left"`, `"center"`, `"right"`) selects the group; defaults to
    `"left"`.
  - `update` (`"change"`, `"render"`) selects caching: `"change"` (default)
    caches until the HUD context changes, the registry is updated/invalidated,
    or a lifecycle event fires; `"render"` recomputes every render.
- HUD segments render only in full view. Keep them cheap and cached; never
  query a database per render.
- Empty/duplicate names, non-function callbacks, invalid options, or an
  unconfigured HUD registry return `(nil, errTable)` — a structured error table whose rendered message or
  `err.message` names the problem.

```lua
local repl = require("repl")

local ok, err = repl.hud("widgets", function(ctx)
  return "<bold>widgets</bold>: " .. tostring((ctx.models and ctx.models.count) or 0)
end, { order = 10, align = "right", update = "change" })
if not ok then error(err) end
```

### `repl.on(event, fn)`

Subscribe a callback to a REPL UI lifecycle event.

- `event` is one of `start`, `submit`, `mode.change`, `reset`, `shutdown`.
- `fn(ev)` receives `name`, `input` (submitted line/buffer for `submit`),
  `mode`, and `error` (`nil` or the submission error string). For `start`,
  `reset`, `mode.change`, and `shutdown`, `input` is empty and `error` is nil.
- Returning nothing or `nil` is normal. A Lua error, a non-nil second return
  string, or a non-string first return value is surfaced in the REPL
  transcript.
- Unknown events, non-function callbacks, or an unconfigured hook registry
  return `(nil, errTable)` — a structured error table whose rendered message or
  `err.message` names the problem.

```lua
local repl = require("repl")

local ok, err = repl.on("submit", function(ev)
  if ev.error ~= nil then
    print("failed: " .. ev.error)
  end
end)
if not ok then error(err) end

local ok_mode, err_mode = repl.on("mode.change", function(ev)
  print("mode: " .. ev.mode)
end)
if not ok_mode then error(err_mode) end
```

### Stub and validation

The generated `repl.d.tl` record is embedded by `hex/repl/lua` (not written by an
application's `gen lua` catalogue) and checked in tests by replaying
`gen.RenderStub` against `NewModule`. Teal hook scripts compile against it,
including the `(boolean, any)` return tuple for every registration call (the
error slot is a structured Lua error table or `nil`).

## Go hook seam: `repl/lua.Scope`

Go providers get the same registration surface without Lua. A `Scope` writes
into `Target` registries, records cleanups, and removes only its own
registrations on `Close`:

```go
package myprovider

import (
	"context"
	"io/fs"

	"github.com/jordanbrauer/hex/container"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/repl"
	repllua "github.com/jordanbrauer/hex/repl/lua"
)

type UIHooks struct {
	provider.Base

	// Hooks is an embedded app/repl tree, for example repl.Files.
	Hooks fs.FS
}

func (p *UIHooks) Boot(_ context.Context, app provider.Application) error {
	env, err := container.Make[*hexlua.Environment](app, "lua")
	if err != nil {
		return err
	}

	commands, err := container.Make[*repl.CommandRegistry](app, "repl.commands")
	if err != nil {
		return err
	}

	hud, err := container.Make[*repl.HUDRegistry](app, "repl.hud")
	if err != nil {
		return err
	}

	hooks, err := container.Make[*repl.HookRegistry](app, "repl.hooks")
	if err != nil {
		return err
	}

	keymaps, err := container.Make[*repl.KeymapRegistry](app, "repl.keymaps")
	if err != nil {
		return err
	}

	scope := repllua.NewScope(repllua.Target{
		Commands: commands,
		HUD:      hud,
		Hooks:    hooks,
		Keymaps:  keymaps,
	})
	if err := scope.Install(env); err != nil {
		return err
	}

	if err := scope.Command(repl.Command{
		Name:        "version",
		Description: "Show the app name",
		Handler: func(ctx repl.CommandContext, _ []string) repl.CommandResult {
			return repl.CommandResult{Output: ctx.AppName}
		},
	}); err != nil {
		_ = scope.Close()

		return err
	}

	if err := scope.HUD(repl.HUDSegment{
		Name: "ui_hooks",
		Render: func(repl.HUDContext) string {
			return "<bold>hooks</bold>: on"
		},
	}); err != nil {
		_ = scope.Close()

		return err
	}

	if err := scope.On(repl.EventSubmit, func(ev repl.HookEvent) error {
		_ = ev

		return nil
	}); err != nil {
		_ = scope.Close()

		return err
	}

	if p.Hooks != nil {
		if err := scope.LoadFS(p.Hooks); err != nil {
			_ = scope.Close()

			return err
		}
	}

	return nil
}
```

`Scope` methods are `Install(env)`, `LoadFS(fsys)`, `Command`, `Keymap`, `HUD`,
`On`, and `Close`. `On` validates the event list; every registration is removed
in reverse order on `Close`, which also uninstalls `require("repl")` so a later
`Install` reloads cleanly. In a generated app, `hex/repl/provider` already owns
a scope and loads `WithHooks` scripts; additional Go providers should resolve
the bound registries (`"repl.commands"`, `"repl.hud"`, `"repl.hooks"`,
`"repl.keymaps"`, `"repl.browser"`) and register during `Boot`.

## Evaluation adapter and `lua/repl` compatibility

`repl/lua.NewAdapter(env, AdapterOptions{AppName, Mode})` wraps the shared
environment for the component:

- `Evaluate(mode, line)` runs `lua/repl`'s persistent console per mode. Lua
  `print` and `hex/log` output both land in `Result.Output` (tables are
  tabulated), incomplete input sets `Result.Incomplete`, errors are trimmed and
  prefixed with `error:`, and Teal errors include the `lua/repl` hint. The full
  evaluation traceback is logged locally instead of entering `Result.Output` or
  `Result.Err`.
- `Reset()` closes persistent Teal sessions without touching shared Lua/Fennel
  globals; `Close()` releases adapter-owned sessions but never closes the shared
  environment.
- `Modes()` returns the Teal/Lua/Fennel mode entries (prompts, `tl`/`fnl`
  aliases, colors); `Completer()` wraps `lua/repl.Completer` serialized with
  evaluation; `LoadHistory`/`SaveHistory` use the `lua/repl` on-disk format.

`hex/lua/repl` stays the reusable evaluation/session layer beneath the adapter
and for non-TTY scripted runs:

| Symbol | Use |
|---|---|
| `repl.NewConsole(env, mode)` / `Console.Eval` / `Console.EvalTo` | Persistent evaluation over an environment, with per-mode state (Teal session, typed globals). |
| `repl.Eval(env, mode, line)` | One-shot sessionless evaluation (Teal declarations do not persist). |
| `repl.Modes(appName, defaultMode)` | Mode prompt/alias definitions reused by the adapter. |
| `repl.Completer(env)` | Globals/table-member fuzzy completion adapter. |
| `repl.LoadHistory` / `repl.SaveHistory` | History file under `os.UserConfigDir`. |
| `repl.Run(opts)` | Plain scripted scanner loop (and compatibility interactive path) used for pipes, tests, and non-TTY `<app> repl`. |

The Lua evaluation semantics — Teal persistent globals, multi-line
continuation, history, completion, and tabulation — belong to `lua/repl` and are
documented on [[Lua scripting and REPL]] and [[Lua runtime]]. Interactive
keymaps, colon commands, HUD, browser, and layout are [[REPL]] and
[[TUI and markup]].

## References

- GoDoc: [`hex/repl/lua`](https://pkg.go.dev/github.com/jordanbrauer/hex/repl/lua),
  [`hex/lua/repl`](https://pkg.go.dev/github.com/jordanbrauer/hex/lua/repl),
  [`hex/repl`](https://pkg.go.dev/github.com/jordanbrauer/hex/repl),
  [`hex/repl/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/repl/provider)
- ADR-0034 (`docs/adr/0034-repl-tui-architecture.md`) — Lua UI hooks, shared
  environment trust, embedded `app/repl` FS loading, scope lifecycle.
- ADR-0026 (`docs/adr/0026-lua-binding-descriptors.md`) — the `(value, err)`
  tuple convention.
- Tests: `repl/lua/module_test.go`, `repl/lua/loader_test.go`,
  `repl/lua/evaluator_test.go`, `repl/lua/stub_test.go`,
  `repl/lua/architecture_test.go`, `lua/repl/repl_test.go`
- Related: [[REPL]], [[TUI and markup]], [[Embed and extend the REPL]],
  [[Lua runtime]], [[Lua bindings]], [[Lua scripting and REPL]], [[Providers]]
