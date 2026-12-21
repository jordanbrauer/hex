---
id: doc-14
title: REPL and TUI architecture
type: specification
created_date: '2026-12-17T01:25:00Z'
---
# REPL and TUI architecture

**Status:** implemented for the vertical slice (ADR-0034; TASK-200–206, milestone m-15 complete; `hex/repl`, `repl/lua`, `repl/provider`). Slice 3 (analysis/LSP, decision-19) remains future. This document is the historical design record.

**Date:** 2026-12-17

**Related:** [doc-13](../model-and-operation-architecture/doc-13%20-%20Model-and-operation-architecture.md),
[doc-12](../architecture-coupling-and-capability/doc-12%20-%20Architecture-coupling-checks-and-capability-inventory.md),
[ADR-0034](../../../../docs/adr/0034-repl-tui-architecture.md),
[ADR-0029](../../../../docs/adr/0029-model-and-operation-architecture.md),
decision-19 (REPL/Tinker/LSP proposal), TASK-198 (markup pipeline investigation),
TASK-199 (`run` ownership cleanup).

---

## 1. Thesis

The REPL is the TUI: one first-class **`hex/repl`** surface built from generic
`hex/tui` components, the Lua runtime, and provider-owned services. The same
REPL also ships as an **embeddable Bubble Tea component** so applications can
place it inside their own `hex/tui` screens.

Two layers in one package:

- **`repl.New(opts)`** — reusable Bubble Tea model implementing
  `Init`/`Update`/`View`, usable inline in an application's TUI.
- **`repl.Run(opts)` / provider command** — standalone first-class app surface
  that wraps the component with the default markup layout, full-screen toggle,
  HUD, keymaps, commands, and Lua UI hooks.

`hex/tui` remains strictly generic components plus markup; it knows nothing
about Lua, models, or a REPL. `hex/tui/console` remains the Cobra/CLI
structured-output and prompt API (Artisan-console style), not the Bubble Tea
REPL component.

## 2. Package layout

```text
hex/tui/
├── components/        generic Bubble Tea components only (spinner, progress;
│                      reusable input/transcript/list/statusbar added only when
│                      a second consumer needs them)
├── markup/            inline styling + table + new XML layout/component tree DSL
├── console/           Cobra/CLI output + prompts (unchanged scope)
└── renderer/ …        existing generic rendering utilities

hex/repl/              REPL/TUI surface + reusable component
├── component          repl.New(opts) tea.Model; compact/full view modes
├── layout             compile/render tui/markup layout tree
├── hooks              Go hook registry (keymaps/commands/HUD/events)
├── commands           REPL command registry (`:` prefix, aliases/help)
├── hud                statusline segments + provider/hook data
└── eval               evaluator interface (history/completion/tabulation seams)

hex/repl/lua/          Lua/Teal/Fennel adapter
├── evaluator          wraps lua/repl evaluation/session/completion/tabulation
├── ui module          installs require("repl") in shared app Lua env
└── hooks loader       loads embedded app/repl/*.{lua,tl,fnl} before UI start

hex/repl/provider/     optional app lifecycle wiring + standalone command factory
```

`tui/components/repl` moves into `hex/repl` (REPL-specific model/view), not
`hex/tui`. Generic primitives are extracted into `hex/tui/components` only when
another consumer needs them. Existing `lua/repl` becomes the evaluation/session
adapter implemented by `hex/repl/lua` (exact migration can be settled during
implementation; pre-1.0 clean break is acceptable). The scripted `run` command
stays in `lua/provider` for now; TASK-199 tracks revisiting ownership.

## 3. Embeddable component vs standalone surface

`repl.New(opts)` returns a Bubble Tea model/component:

- delegates `Init`, `Update`, `View` like a `huh` component or `tui` model;
- accepts evaluator interface, layout (default markup or compact), hook registry,
  command registry, HUD segments, width/height and focus/blur controls;
- compact view renders transcript/prompt/input only; full view renders the
  markup layout + HUD;
- can be embedded inside an application's own Bubble Tea app alongside `tui`
  components; optional focus/blur prevents key conflicts with host screens.

The standalone `repl` command/provider wraps that model in `tea.Program` with the
default full layout and keybinding to toggle HUD/full-screen. Non-interactive
`run` remains separate; the REPL's own scripted/input modes remain available for
automation.

## 4. Markup layout DSL

Extend `hex/tui/markup` with a slot-based XML layout tree; keep it intentionally
small and not tied to HTML/CSS/template expressions.

```xml
<screen>
  <header>
    <hud/>
  </header>
  <body>
    <console id="repl"/>
  </body>
  <footer>
    <keyhints/>
  </footer>
</screen>
```

First-version rules:

- fixed layout tags: `screen`, `header`, `body`, `footer`, `row`, `col`, `slot`;
- fixed REPL/TUI component tags: `console`, `hud`, `keyhints` (later `panel`,
  `list`, `table`);
- static attributes/dimensions only; dynamic content comes from component
  models, provider interfaces, and Lua hook segments;
- existing inline style markup (`<bold>`, `<fg>`, tables, badges) continues to
  render inside text/segment values;
- no loops/conditionals/interpolation or generic component registry in v1;
- default REPL layout is embedded with `hex/repl`; app-level layout overrides
  can be considered after the grammar settles.

Sharing the HTML/Markdown/web rendering pipeline remains a future investigation
(TASK-198); Jade/Pug can target the same layout tree later if that proves
worthwhile. The REPL milestone does not depend on `hex/view`.

## 5. Lua UI hooks

`require("repl")` is installed in the shared app Lua environment. The API is
small, declarative, and Laravel/Rails-like: named commands with descriptions and
callbacks, keymaps, HUD segments, and lifecycle event subscriptions.

```lua
local repl = require("repl")

repl.keymap("ctrl-r", function(ctx) ... end)

repl.command("models", "List registered models", function(ctx, args)
  return "<bold>models</bold>"
end)

repl.hud("widgets", function(ctx)
  return "widgets: " .. tostring(ctx.models.widgets.count)
end)

repl.on("start", function(ctx) ... end)
repl.on("submit", function(ev) ... end)
repl.on("mode.change", function(ev) ... end)
repl.on("shutdown", function(ctx) ... end)
```

Agreed surface rules:

- Commands use **`:` prefix** (`:help`, `:mode lua`, `:env`, `:reset`, `:quit`,
  plus Lua-registered commands). One flat command registry with name, aliases,
  description, help/completion; nested groups can be considered later. This
  replaces/folds the earlier dot-command plan (TASK-32).
- Keymaps are global to the interactive REPL first; context/mode-scoped keymaps
  can come later.
- `on` covers UI/console lifecycle events; app-domain events stay in the existing
  `events` Lua module.
- Hooks run in the trusted shared app env (decision-6), so they can call models,
  DB, config, etc.; the UI API only registers UI affordances/segments/commands.
  It is not a second business/operation runtime.
- Callbacks must be fast/non-blocking; slow work needs an async seam later so the
  Bubble Tea event loop never stalls. Lua error callbacks are surfaced in the
  REPL error area, not crash the UI.
- Hook scripts live in `app/repl/*.{lua,tl,fnl}` and load from an embedded
  `fs.FS` supplied like configs/templates; no scaffold/generation of hook files
  now. Go providers can register the same hooks directly.
- Later user-level config hooks (like CLI plugin dirs) are explicitly deferred.

## 6. HUD and default UX

- Default standalone REPL is compact inline: prompt/transcript/input; no
  persistent full-screen chrome.
- A keybinding toggles the full-screen layout/HUD (and later hidden panels).
- HUD is hidden in compact mode by default.
- Initial HUD segments:
  - app name/environment;
  - current language/mode;
  - model/action counts when a model catalog is present;
  - custom segments registered by Go providers or `repl.hud(...)`.
- Segment data comes through interfaces/registries, not direct imports of
  `model`, `search`, `queue`, etc.; counts come from cached metadata/events, never
  DB queries on every keystroke.
- Hidden panels/browsers (models/actions, events/jobs, logs, help/keys) follow
  in later slices; the layout DSL leaves slots for them now.

## 7. Lifecycle and providers

- `hex/repl/provider` is optional, first-class app wiring: generated apps
  register it in `app/boot.go` and mount its command in
  `app/command/root.go` (commands stay explicit in the Cobra tree, matching hex
  convention).
- **Register:** bind REPL services/hook/command registries; cheap; no UI start,
  no I/O, no goroutines.
- **Boot:** resolve shared Lua environment, optional model catalog/config,
  and provider-contributed hook/HUD data; load embedded `app/repl/*` hook scripts
  before the UI starts. No UI until the `repl` command runs.
- **Shutdown:** clean up REPL component/UI goroutines, hook state, and pending
  UI work; never close the shared Lua environment (owned by `lua/provider`).
- `hex/repl` core imports only kernel interfaces + `hex/tui`/`hex/tui/markup`;
  no direct `web`, `model`, `lua`, `cli`, `mcp`, or provider adapters. The Lua
  adapter and provider own those dependencies.

## 8. Architecture

```text
app/provider/repl.go + app/boot.go
          │
          ▼
   hex/repl/provider ──▶ hex/repl (surface/component + registries)
          │                         │
          │                         ├── hex/tui/markup layout
          │                         ├── hex/tui components
          │                         ├── evaluator interface ◀── hex/repl/lua
          │                         ├── hook registry ◀── app/repl/* scripts
          │                         └── HUD/command registries
          ▼
   standalone `repl` command / embedded repl.New(opts) in user TUI
          │
          └── shared Lua env (hex/lua/provider) + model catalog/events/config
```

## 9. Implementation slices

1. **Slice 1 (first vertical slice):**
   - package split: new `hex/repl`, `hex/repl/lua`, `hex/repl/provider`;
     move `tui/components/repl`; keep `hex/tui` generic;
   - extend `hex/tui/markup` with slot layout tree + default compact/full layout;
   - embeddable `repl.New`/`Model` compact component + standalone runner;
   - `repl/provider` lifecycle/command wiring + generated app boot/root updates;
   - `require("repl")` module: keymap/command/hud/on; embedded `app/repl/*`
     loader; `:` command registry (`:help`, `:mode`, `:quit`, Lua commands);
   - minimal HUD (app/env, mode, model/action count); hidden until toggle.
2. **Slice 2:** hidden model/action browser panel + keybinding/panel layout slots;
   provider-contributed HUD segments; more command tooling.
3. **Slice 3:** analysis/LSP/two-mode console enhancements from decision-19;
   async hook execution if needed.
4. **Future/icebox:** TASK-198 shared TUI/view markup pipeline investigation;
   TASK-199 `run` command ownership cleanup.

## 10. Open details for implementation

- Exact layout tag attributes/slots and how components receive layout constraints
  (width/height/focus).
- Exact `require("repl")` signatures/return conventions (plain string vs markup,
  command argument passing, event payload shapes).
- Keybinding choices for full-screen/HUD toggle and hidden panels.
- HUD provider interface/registration API and whether initial model counts are
  catalog counts vs event-maintained instance counts.
- Embedding/hook `FS` default (`app/repl` package embed vs provider-supplied
  `fs.FS`); no scaffold generation of hook scripts in this milestone.
- How to fold TASK-29 (Ctrl+R history), TASK-30 (fuzzy completion), TASK-32
  (dot-commands → `:` commands) into the new architecture.
