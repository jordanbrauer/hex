# ADR 0034 — REPL as a first-class, embeddable TUI surface

- **Status:** Accepted
- **Packages:** `hex/repl`, `hex/repl/lua`, `hex/repl/provider`, `hex/tui`, `hex/tui/markup`, `hex/tui/components`, `hex/lua`
- **Design:** [`doc-14`](../../.backlog/docs/designs/repl-and-tui/doc-14%20-%20REPL-and-TUI-architecture.md)
- **Relates to:** decision-19 (REPL/Tinker/LSP proposal; analysis/LSP remains future), TASK-198 (TUI/view markup unification icebox), TASK-199 (`run` ownership cleanup)
- **Tracker:** milestone m-15 — REPL and TUI

## Decision

Hex adopted a first-class, embeddable REPL/TUI architecture:

- **`hex/repl` is the console/TUI surface** and also exports a reusable Bubble Tea
  component (`repl.New(opts) tea.Model`/component with compact and full views).
  `repl.Run`/the provider command wraps the component for standalone use.
- **`hex/tui` remains generic components only** (spinner, progress, markup,
  console/renderer utilities). `tui/components/repl` moves into `hex/repl`;
  generic primitives are promoted into `hex/tui/components` only when a second
  consumer needs them. `tui/console` remains the Cobra/CLI structured-output and
  interactive-prompt API (Artisan-console style), not the Bubble Tea REPL.
- **Default UX is a compact inline REPL**; a keybinding expands to a full-screen
  HUD/layout. Browser components and panels are hidden by default. Initial HUD
  segments are app/environment, language/mode, and model/action counts when a
  model catalog is present, plus provider/Lua hook segments; HUD data comes from
  interfaces/cached metadata/events, never DB polling per keystroke.
- **TUI layouts use an extended `hex/tui/markup` XML layout DSL**: slot-based
  fixed tags/components, static attributes, and dynamic content/segments from
  components and hooks. No template expressions/component registry in v1. The
  future possibility of sharing the HTML/Markdown/web rendering pipeline is
  tracked as icebox TASK-198.
- **Lua UI hooks run in the shared app Lua environment via `require("repl")`**,
  loaded from embedded `app/repl/*.{lua,tl,fnl}` files (config/template-like FS,
  no script codegen/scaffold) plus a Go provider seam. The first API surface is
  keymaps, `:`-prefixed commands with descriptions/callbacks, HUD segments, and
  UI lifecycle event subscriptions. It is a UI-only extension surface; hooks may
  call app modules/models but do not introduce a second business runtime.
  Callbacks must be fast/non-blocking; async hooks are future work.
- **Lifecycle**: `hex/repl/provider` is registered in generated `app/boot.go`,
  with its command mounted explicitly in `app/command/root.go`. Register binds
  services/registries without UI/I/O; Boot resolves shared Lua environment/
  optional model catalog/config and loads hook scripts; Shutdown cleans REPL/UI
  resources without closing the shared Lua environment. `hex/repl` core stays
  free of direct Lua/model/transport/provider imports; `hex/repl/lua` and
  `hex/repl/provider` own adapters.
- **Scripted `run` stays in `lua/provider` for now**; TASK-199 tracks revisiting
  its ownership. `lua/repl` becomes (or feeds) the Lua evaluation/session adapter
  for `hex/repl/lua`.

## Context

Hex already shipped a Lua/Teal/Fennel REPL and a generic `hex/tui` component
library, but the REPL's evaluation/TUI/provider ownership was mixed and there was
no embeddable REPL component or structured Lua UI extension surface. The owner
selected an embeddable-component + first-class-surface architecture after
reviewing the current `lua/repl`, `tui/components/repl`, markup, provider, and
Lua environments. Doc-14 records the detailed contract, package layout,
architecture diagram, and implementation slices.

## Consequences

- Applications can run the standalone `repl` surface or embed `repl.New` into
  their own Bubble Tea TUI alongside generic `hex/tui` components.
- REPL-specific UI moves out of `hex/tui`; `tui` remains generic and reusable.
- Layout design moves toward declarative markup files (inline XML layout tags)
  rather than layout-as-Go-code, with inline styling markup preserved for text.
- App-owned Lua scripts under `app/repl/` provide Neovim-style UI tooling with
  no boilerplate generator; shared Lua env gives trusted app access.
- New provider/lifecycle wiring becomes part of generated apps; command mounting
  stays explicit in `app/command/root.go`.
- Existing TASK-29/30/32 REPL features and decision-19's analysis/LSP work fold
  into later slices. Markup pipeline unification (TASK-198) and `run` ownership
  (TASK-199) remain future/icebox.
