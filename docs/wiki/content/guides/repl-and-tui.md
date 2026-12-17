---
title: Embed and extend the REPL
summary: "Embed hex/repl in a host Bubble Tea app, register Go and Lua UI hooks, load app/repl scripts from an embedded filesystem, and customise the full-screen layout."
aliases: [repl embedding, repl hooks guide, tui guide, extend repl]
tags: [guides, repl, tui]
owner: "@jordanbrauer"
verified_until: 2027-06-08
---

# Embed and extend the REPL

The standalone `<app> repl` command is a thin wrapper around the embeddable
`hex/repl` component. This guide shows how to use the same component in your own
Bubble Tea UI, wire Go and Lua extensions, ship app-owned `app/repl` scripts,
and override the full-screen layout. The exact APIs and registries are on
[[REPL]], [[REPL Lua hooks]], and [[TUI and markup]].

## Before you start

- A Go 1.26+ module that imports `github.com/jordanbrauer/hex`.
- For the provider and Lua sections, a scaffolded app with `app/provider/repl.go`,
  `provider.Repl()` in `app/boot.go`, and `replprovider.Command(app)` in
  `app/command/root.go`. `hex init` generates all three.

## Embed the component in a host TUI

`repl.New` returns a `repl.Model` satisfying Bubble Tea's `tea.Model`. Supply an
`Evaluator` (any function via `repl.EvaluatorFunc`) and control focus and size
from the host:

```go
package main

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jordanbrauer/hex/repl"
)

func main() {
	console := repl.New(repl.Options{
		Prompt: "> ",
		Evaluator: repl.EvaluatorFunc(func(mode, line string) repl.Result {
			return repl.Result{Output: "echo: " + line}
		}),
		AppName:  "host",
		Env:      "local",
		ViewMode: repl.ViewCompact,
		Width:    80,
		Height:   20,
	})

	if _, err := tea.NewProgram(console).Run(); err != nil {
		fmt.Println("repl:", err)
	}
}
```

Inside a larger host model:

- forward `tea.WindowSizeMsg` to the REPL so `Size()` and layout clipping follow
  the viewport;
- call `Focus()` and `Blur()` as your host switches panes so key handling does
  not conflict;
- leave `AltScreen` false in embedded hosts (the standalone runner manages its
  own terminal state);
- use `SetViewMode(repl.ViewCompact)` when you want to force the inline view
  shut, and `PanelOpen()` to inspect the browser state.

`Ctrl+O` toggles compact/full view inside the component, `Ctrl+B` toggles the
model/action browser in full view, and `Ctrl+R` enters reverse incremental
history search over the component's in-memory history. In full view, typing a
completable token opens the IDE-style completion popup: `Tab`/`Shift+Tab` and
`Up`/`Down` cycle the highlighted candidate, `Enter` accepts it without
submitting (a second `Enter` submits), and `Esc` dismisses it; compact view keeps
inline `Tab` completion. `repl.Run(opts)` is the standalone convenience wrapper
when you do not need a host program.

## Register Go commands, HUD segments, and browser metadata

The component exposes its registries directly for embedding:

```go
package main

import "github.com/jordanbrauer/hex/repl"

func registerGoHooks(m repl.Model) error {
	if err := m.RegisterCommand(repl.Command{
		Name:        "ping",
		Aliases:     []string{"p"},
		Description: "Reply with pong",
		Handler: func(repl.CommandContext, []string) repl.CommandResult {
			return repl.CommandResult{Output: "pong"}
		},
	}); err != nil {
		return err
	}

	if err := m.HUD().Register(repl.HUDSegment{
		Name:  "app_note",
		Order: 25,
		Align: repl.HUDAlignRight,
		Render: func(ctx repl.HUDContext) string {
			return "<bold>mode</bold>: " + ctx.Mode
		},
	}); err != nil {
		return err
	}

	return m.Browser().Register(repl.ModelMetadata{
		Name:  "Widget",
		Table: "widgets",
		Actions: []repl.ActionMetadata{
			{Name: "index", Description: "List widgets", Kind: "index"},
		},
	})
}

func main() {
	_ = registerGoHooks(repl.New(repl.Options{Evaluator: repl.EchoEvaluator()}))
}
```

In a scaffolded app, resolve the provider-bound registries during `Boot`
(`"repl.commands"`, `"repl.hud"`, `"repl.hooks"`, `"repl.keymaps"`,
`"repl.browser"`) so the standalone command and embedded component share them.
Providers resolve `"models"` (`*model.Catalog`) in Boot; the REPL provider adapts
its cached metadata into counts and browser entries without `hex/repl` importing
`hex/model`.

## Ship `app/repl` Lua hook scripts

Create `app/repl/` in your application, add `.lua`/`.tl`/`.fnl` scripts, and
embed the directory. No generator creates these files, and `hex init` does not
scaffold the directory. Because `//go:embed` paths are relative to the package
directory and cannot use `..`, the embed lives in a small package at `app/repl`
and `app/provider/repl.go` passes its `embed.FS` to the provider.

```text
app/
├── provider/
│   └── repl.go
└── repl/
    ├── embed.go
    ├── 10_ui.lua
    └── 20_teal.tl
```

```go
// app/repl/embed.go
package repl

import "embed"

//go:embed *.lua *.tl
var Files embed.FS
```

Each pattern must match at least one file, so include only the extensions you
actually have in `app/repl/` (add `*.fnl` if you ship a Fennel script too).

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

A hook script uses `require("repl")` and checks the `(value, err)` tuple on
every registration:

```lua
-- app/repl/10_ui.lua
local repl = require("repl")

local ok_cmd, err_cmd = repl.command("model_brief", "Show model counts", function(ctx, args)
  return "<bold>models</bold>: " .. tostring((ctx.models and ctx.models.count) or 0)
end)
if not ok_cmd then error(err_cmd) end

local ok_hud, err_hud = repl.hud("mode_badge", function(ctx)
  return "<bold>mode</bold>: " .. ctx.mode
end, { order = 10, align = "right", update = "change" })
if not ok_hud then error(err_hud) end

local ok_key, err_key = repl.keymap("alt-x", function(ctx)
  return "mode: " .. ctx.mode
end)
if not ok_key then error(err_key) end

local ok_on, err_on = repl.on("submit", function(ev)
  if ev.error ~= nil then
    print("failed: " .. ev.error)
  end
end)
if not ok_on then error(err_on) end
```

Scripts load in lexical path order during provider Boot, after
`require("repl")` is installed. They run in the trusted shared Lua environment,
so they may `require` your app's modules, but the API is UI-only: it registers
keymaps, colon commands, HUD segments, and lifecycle subscriptions — business
logic stays in your Lua modules. Keep callbacks fast; errors surface in the
transcript rather than crashing the UI. Keymaps dispatch before built-in
controls, so binding `ctrl-r` overrides the built-in reverse history search;
use a non-conflicting key such as `alt-x` for custom actions. The full API is
on [[REPL Lua hooks]].

## Replace the full-screen layout

Full view renders an embedded `hex/tui/markup` layout. Pass your own parsed
layout through `Options.Layout`:

```go
package main

import (
	"github.com/jordanbrauer/hex/repl"
	"github.com/jordanbrauer/hex/tui/markup"
)

const layoutXML = `<screen>
  <header>
    <hud id="hud" width="fill" height="1"/>
  </header>
  <body>
    <console id="transcript" height="fill"/>
    <panel id="browser" width="fill"/>
    <console id="input" height="1"/>
  </body>
  <footer>
    <keyhints id="keyhints" width="fill" height="1"/>
  </footer>
  <popup id="completion" anchor="input" placement="above" align="start"
         width="fill" max-height="10" border="rounded">
    <slot name="completion"/>
  </popup>
</screen>`

func newCustomREPL() (repl.Model, error) {
	layout, err := markup.ParseLayout(layoutXML)
	if err != nil {
		return repl.Model{}, err
	}

	return repl.New(repl.Options{
		Evaluator: repl.EchoEvaluator(),
		Layout:    layout,
	}), nil
}

func main() {
	_, _ = newCustomREPL()
}
```

The component looks up `Components` by id first (`hud`, `transcript`, `input`,
`browser`/`panel`, `repl`/`console`, `keyhints`) and falls back to the fixed
component tag, and supplies full-view completion rows through
`LayoutContent.Slots["completion"]`. Omit `<keyhints>` to hide the footer hints,
`<panel>` to hide the browser region entirely, or the completion `<popup>` to
omit the overlay. The DSL grammar, static attributes, popup overlay rules, and
rendering rules are on [[TUI and markup]].

## Verify

- `go build ./...` and `go test ./...` for the embedded component and provider
  wiring.
- `./myapp repl` and use `:help`, `:mode lua`, `:env`, `:models`, `:hud`,
  `:keys`, `:hooks`, `:reset`, and `:quit`; press `Ctrl+O` for the full
  layout/HUD, `Ctrl+B` for the model browser, `Ctrl+R` to search command
  history in reverse, and type in full view to open the completion popup
  (`Tab`/`Shift+Tab` or `Up`/`Down` to select, `Enter` to accept, `Esc` to
  dismiss).
- With hook scripts embedded, `:model_brief` runs your Lua command and `Alt+X`
  fires your keymap; a script error fails Boot with the offending
  `app/repl/...` path.
- A `.tl` hook script is compiled and type-checked against the embedded
  `repl.d.tl` stub during provider Boot, before any interactive mode is chosen;
  confirm the app boots with it loaded.
