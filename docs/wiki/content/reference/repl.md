---
title: REPL
summary: "The first-class Teal, Lua, and Fennel console and embeddable Bubble Tea component: component API, provider lifecycle and generated-app wiring, colon commands, HUD segments, compact/full keys, the full-view completion popup, the model/action browser, and architecture boundaries."
aliases: [repl console, console, interactive shell, tinker, iex, hex/repl]
tags: [reference, repl, tui]
verified_until: 2027-06-08
infobox:
  package: "`hex/repl`"
  subpackages: "`hex/repl/lua`, `hex/repl/provider`"
  command: "`<app> repl`"
  related: "[[REPL Lua hooks]], [[TUI and markup]], [[Embed and extend the REPL]], [[Lua runtime]], [[Providers]], [[Lua scripting and REPL]]"
---

# REPL

`hex/repl` is hex's first-class REPL/TUI surface and a reusable Bubble Tea
component. It renders a compact inline transcript/prompt/input view by default,
and `Ctrl+O` expands it into a full-screen markup layout with a HUD, key hints,
a hidden model/action browser panel, and an IDE-style completion popup overlay.
`Ctrl+R` searches the in-memory command history in reverse. The same component
is the standalone `<app> repl` command and something an application can embed
inside its own Bubble Tea screen.

The package owns only the REPL UI and its registries. Language evaluation,
Lua UI hooks, model catalogues, and provider wiring live behind seams in
`hex/repl/lua` and `hex/repl/provider` (ADR-0034,
`docs/adr/0034-repl-tui-architecture.md`).

## Architecture boundaries

The package split is deliberate: the component core stays generic, and the
adapters keep runtime, model, and transport imports out of it.

| Package | Owns | Must not own |
|---|---|---|
| `hex/repl` | Component (`repl.New`/`repl.Model`), runner (`repl.Run`), colon command/keymap/HUD/hook/browser registries, default layout rendering, compact/full view, browser panel | Lua runtime, model catalog imports, provider glue, transports |
| `hex/repl/lua` | Lua/Teal/Fennel evaluator adapter, `require("repl")` hook module, `Scope` Go hook seam, embedded `app/repl/*` script loader | REPL UI rendering, model/web/CLI/MCP/provider imports |
| `hex/repl/provider` | `Provider` lifecycle, standalone `repl` command factory, container-bound service and registries, config/model-catalog resolution | UI rendering implementation, closing the shared Lua environment |
| `hex/lua/repl` | Lua evaluation/session adapter: `Console`, `Eval`/`EvalTo`, mode prompts, completion, history, table tabulation, scripted loop | Interactive REPL UI or provider lifecycle |
| `hex/lua/provider` | Shared `*hex/lua.Environment` (`"lua"` binding), foundational Lua modules, config defaults (`repl.mode`), `run` command | REPL UI or command (the standalone `repl` command is `hex/repl/provider`) |
| `hex/tui` | Generic components (`spinner`, `progress`), markup and layout DSL, renderer utilities | REPL state, Lua hooks, model catalogues |
| `hex/tui/console` | Cobra/CLI structured output (tables, JSON/YAML/TOML/CSV), markup-aware printing, interactive prompts | The Bubble Tea REPL component |

The architecture tests enforce the core boundary: `hex/repl` imports no hex
packages internally except `hex/errors`, `hex/tui`/`hex/tui/markup` (currently
`hex/tui/markup`), plus terminal libraries, and `hex/repl/lua` owns the Lua
runtime imports. [[TUI and markup]] covers the generic packages in detail.

## Standalone surface

Every scaffolded app declares the provider and mounts its command explicitly.
The generated wiring is three files:

```go
// app/provider/repl.go
package provider

import "github.com/jordanbrauer/hex/repl/provider"

func Repl() *provider.Provider {
	return provider.Repl()
}
```

```go
// app/boot.go (tail of kernel.Register)
return kernel.Register(
	provider.Config(),
	provider.Log(),
	provider.Lua(),
	// ...generated providers above // hex:providers...
	provider.ReplBindings(),
	// hex:providers

	// Repl boots last so it sees every provider's bindings, model catalog
	// metadata, Lua modules, and contributed hooks.
	provider.Repl(),
)
```

```go
// app/command/root.go
import replprovider "github.com/jordanbrauer/hex/repl/provider"

root.AddCommand(replprovider.Command(app))
```

`provider.Repl()` boots last on purpose: its Boot phase resolves the shared Lua
environment, optional config store, optional model catalog, and all
provider-contributed hooks. `hex/lua/provider` no longer ships a `ReplCommand`;
the `run` command still comes from `luaprovider.RunCommand(app)`.

## Provider lifecycle

`hex/repl/provider` follows the standard **Provider** lifecycle:

- **Register** binds the shared `*repl/provider.Service` under `"repl"` plus its
  registries under `"repl.commands"`, `"repl.hud"`, `"repl.hooks"`,
  `"repl.keymaps"`, and `"repl.browser"`. It creates the registries, starts no
  UI or goroutine, performs no I/O, and never calls `container.Make`.
- **Boot** resolves the shared `*hex/lua.Environment` (`"lua"`), optional
  `*config.Store` (`"config"`), optional `*model.Catalog` (`"models"`), app
  name, environment label, banner, and default mode. It builds the `repl/lua`
  adapter and hook scope, installs `require("repl")`, and loads embedded
  `app/repl/*.{lua,tl,fnl}` scripts when a hook filesystem was supplied. On any
  failure it closes the partially-built scope and adapter before returning.
- **Shutdown** closes the hook scope (removing registrations and uninstalling
  `require("repl")`) and closes the adapter's sessions. It never closes the
  shared Lua environment, which is owned by `hex/lua/provider`. It is
  idempotent and safe before Boot; Boot can run again after Shutdown.

The provider resolves the default language from, highest precedence:
`WithMode`/`Provider.Mode`, then `repl.mode` in the config store, then Teal. The
generated `config/repl.toml` ships `mode = "fennel"`. `WithAppName`,
`WithBanner`, `WithCatalog`, and `WithHooks` configure the rest. Production
environments append the warning line to the banner.

Container names are configurable through `Binding`, `LuaBinding`,
`ConfigBinding`, and `ModelBinding`; the defaults are `"repl"`, `"lua"`,
`"config"`, and `"models"`. `Service.ComponentOptions(modeOverride)` builds the
`repl.Options` wired to the shared registries, adapter, catalog, app/environment
metadata, and banner; it fails before Boot or after Shutdown.

### Running the command

`<app> repl` opens the interactive component on a TTY and switches the active
language through `--mode teal|lua|fennel` (aliases `tl` and `fnl`), then
`repl.mode`, then Teal. The default view is the compact prompt; `Ctrl+O` toggles
the full-screen layout/HUD, `Ctrl+B` toggles the model/action browser panel in
full view, and `Ctrl+R` searches command history in reverse.

When stdin is not a terminal (a pipe, a test, `printf ... | ./app repl`), the
command uses `hex/lua/repl`'s plain scripted scanner/loop instead: banner,
prompt, evaluation, `exit`/`quit`, no history, completion, HUD, or mode
switching. That is the automation path, not the interactive UI.

## Embeddable component

`repl.New(opts)` returns a `repl.Model` implementing Bubble Tea's
`Init`/`Update`/`View`. Embed it inside a host Bubble Tea program alongside
generic `hex/tui` components:

```go
package main

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jordanbrauer/hex/repl"
)

func main() {
	console := repl.New(repl.Options{
		Prompt:    "> ",
		AppName:   "myapp",
		Env:       "local",
		Evaluator: repl.EchoEvaluator(),
		ViewMode:  repl.ViewCompact,
		Width:     80,
		Height:    24,
	})

	if _, err := tea.NewProgram(console).Run(); err != nil {
		fmt.Println("repl:", err)
	}
}
```

`repl.Run(opts, programOpts...)` is the convenience wrapper that builds
`repl.New(opts)` and runs it in `tea.NewProgram`, forwarding program options.

### Options and seams

| Option | Meaning |
|---|---|
| `Evaluator` | `repl.Evaluator` (`Evaluate(mode, line) Result`) called for submitted lines. `repl.EvaluatorFunc` adapts a function; `repl.EchoEvaluator()` echoes input. A nil evaluator reports an error rather than panicking. |
| `Resetter` | Optional interface an evaluator implements; `:reset` calls `Reset()` to clear language-session state before the component clears its own transcript, history, and submissions. |
| `Completer` | `func(mode, input string, cursorPos int) ([]Candidate, int)` for completion: inline Tab insertion in compact view, ranked candidates in the full-view completion popup. Colon-command completion runs before this. |
| `Modes` | Switchable `repl.Mode` entries (`Name`, `Aliases`, `Prompt`, `ContinuationPrompt`, `PromptColor`). The first is the default; empty means single-mode with `Prompt`. |
| `Prompt`, `ContinuationPrompt` | Single-mode prompts. Defaults to `> `; continuation defaults to the prompt. |
| `Banner` | Optional text appended once at startup. |
| `HistoryLimit` | In-memory history cap (zero/negative is unlimited). |
| `AppName`, `Env` | Metadata shown by the HUD and `:env`. `AppName` defaults to `"hex"` in the component. |
| `Catalog` | Optional cached model/action count metadata (`ModelCount`, `ActionCount`). Catalogs that also implement `ModelCatalog` supply `Models() []ModelMetadata` for the browser. Never imported from `hex/model`. |
| `Browser` | Optional `*repl.BrowserRegistry` of provider-contributed model/action metadata; nil creates an empty registry accessible through `Model.Browser()`. |
| `Layout` | Optional `*markup.Layout` for full view; nil uses `repl.DefaultLayout()`. |
| `ViewMode` | Initial `ViewCompact` (zero value) or `ViewFull`. |
| `AltScreen` | Emits Bubble Tea alternate-screen enter/exit commands when toggling views. Embedded hosts normally leave this false. |
| `Width`, `Height` | Initial viewport size; `tea.WindowSizeMsg` updates them at runtime. |
| `CommandRegistry`, `Commands` | Shared colon-command registry plus additional commands registered after the built-ins. |
| `HUD` | Shared `*repl.HUDRegistry`; missing built-in segments are added automatically. |
| `Hooks` | Shared `*repl.HookRegistry` for UI lifecycle events. |
| `Keymaps` | Shared `*repl.KeymapRegistry` for global interactive keybindings. |

`Evaluator.Result` carries `Output`, `Err`, `Error`, `Exit`, and
`Incomplete`. `Incomplete` buffers the next line onto the current input and
switches to the mode's continuation prompt; an empty submit evaluates the
buffer. A genuine error renders in the error style and still fires the `submit`
hook with `HookEvent.Err` (and structured `HookEvent.Error` when available).

Lua-backed evaluation and callback failures are reported once through the
canonical boundary reporter (`repl.evaluate` / `repl.callback`): stable
`error.*` log attributes plus bounded spans/metrics through `hex/telemetry`.
The full cause and local traceback go to logs/telemetry and never enter the
transcript. Panicking Go callbacks are recovered and reported the same way.

Canonical errors render compactly as message plus `code`/`kind`, optional
`model`/`action`, structured `fields`, and public `attrs`/`details`:

```text
error: model Widget action store: validation failed: name: is required [code=invalid_argument kind=invalid_argument model=Widget action=store]
  fields: name(required): is required
  attrs: sku=A-1
```

`Result.Error` and `CommandResult.Error` expose the same metadata as a
`*repl.ErrorView` (also `repl.ErrorViewOf(err)` / `repl.FormatError(err)`), and
`Model.LastError()` returns the most recent structured error view. Plain
`Result.Err` strings and plain Go hook errors keep their legacy text-only
transcript rendering. Lua-backed evaluation/callback paths report once through
the canonical boundary reporter with stable `error.*` fields, cause, and
local traceback; the Bubble Tea view never renders tracebacks. Panicking commands, keymaps, hooks, evaluators, and protected Lua
callbacks are recovered into canonical internal errors so the UI keeps running.

### Host embedding and focus

- `Focus()` and `Blur()` toggle whether the component consumes key messages;
  `Focused()` reports the state. Blur to prevent key conflicts with host
  screens.
- `Size()` reports the current viewport; forward `tea.WindowSizeMsg` from the
  host so viewport clipping and HUD composition stay correct.
- `SetViewMode(mode)` and `ViewMode()` control compact/full view;
  `SetViewMode(ViewCompact)` also closes the browser panel.
- `SetHistory`/`History`, `SetStyles`/`Styles`, `Submissions`, and `Echoes`
  expose session state for hosts and tests. `Styles` includes `Completion`,
  `CompletionSelected`, and `CompletionKind` for the full-view popup; a zero
  `Styles` value remains safe and falls back to plain text with the `>`
  selection marker.
- `Commands()`, `HUD()`, `Hooks()`, `Keymaps()`, and `Browser()` return the
  component's registries; `RegisterCommand` and `RegisterKeymap` are runtime
  registration conveniences.
- Unhandled messages are forwarded to the text input, so a host should route
  only messages intended for the REPL into `Update`.

### Tab completion

`Tab` computes candidates from the colon-command registry when the input starts
with `:` (command names, or `:mode`/`:models` arguments through their
`CommandCompleter`s), and otherwise from `Options.Completer`. A colon command
whose completer is missing or returns nothing does not fall back to the
evaluator completer.

Matching is fzf-style and deterministic across evaluator and built-in colon
completion:

- Lua identifier and table-member completion remains case-sensitive and hides
  underscore-prefixed names.
- Colon command names and `:mode` arguments match case-insensitively (normalized
  lowercase); `:models` model-name completion remains case-sensitive.
- Query text can match an exact name, a prefix, a contiguous middle-of-word
  substring, or a non-contiguous subsequence. Ranking puts exact matches before
  prefixes, prefixes before contiguous substrings, and substrings before
  subsequences; earlier match starts and tighter spans rank ahead, and equal
  scores keep the deterministic source order (Lua globals/members are sorted
  alphabetically first; commands, modes, and models keep registration/catalog
  order). An empty query lists all candidates in that source order.
`repl.RankCandidates(query, candidates, foldCase)` exposes the same
matching/ranking helper for custom `CommandCompleter` implementations.

#### Compact inline completion

Compact view keeps its inline completion behaviour unchanged. `Tab` computes
candidates for the current token and replaces only the token range from the
completer's `prefixStart` to the cursor, so surrounding input and cursor
position are preserved. A single candidate inserts immediately; multiple
candidates cycle forward on subsequent `Tab` presses and backward on
`Shift+Tab`; no match leaves input unchanged. Compact mode never renders the
completion popup.

#### Full-view completion popup

Full view uses an IDE-style completion popup: typing a completable token
computes ranked candidates and opens the popup over the transcript with the best
candidate highlighted, without mutating the input line. Colon-command completion
keeps the command registry's own candidate order and per-surface case rules
(including case-sensitive `:models` matching), while evaluator-completer
candidates are ranked case-sensitively with `RankCandidates`. Candidate rows
show `Candidate.Display` (falling back to `Candidate.Text`) plus an optional
`[kind]` label. The visible window is bounded to at most eight content rows and
fits within the transcript rows above the input (omitted when the viewport has
no room for the bordered popup), scrolls around the highlighted selection, and
shows `↑ N above · ↓ N below` overflow indicators when candidates do not fit. The popup is declared in `default_layout.xml` as a
`<popup>` overlay anchored above `input` with `width="fill"`, `max-height="10"`,
and a rounded border; candidate rows are supplied through
`LayoutContent.Slots["completion"]`. Because the layout composites popups after
flow layout, showing the popup overlays transcript rows without shifting,
clipping, or reflowing the transcript, input line, or footer positions; when no
candidates are visible the slot is empty and the popup is omitted entirely.

The popup is suppressed and cleared for empty input, a bare leading colon or
other empty token, no matches, reverse history search, an open browser panel,
a blurred/unfocused component, and compact mode. It is also cleared on
acceptance or dismissal, submission, `:reset`, view switches
(`Ctrl+O`/`SetViewMode`), focus blur, `SetHistory`, mode changes, window
resizes, and shutdown, so no stale candidates survive lifecycle transitions.

Keys while the full-view popup is open:

- `Tab` cycles the highlight forward and `Shift+Tab` backward; `Up` and `Down`
also cycle the highlight (wrapping deterministically) while the popup is open.
  With the popup closed, `Up`/`Down` walk command history as usual.
- `Enter` accepts the highlighted candidate by replacing the token span from
  `prefixStart` to the cursor, moves the cursor after the inserted text, closes
  the popup, and does **not** submit. A second `Enter` submits normally through
  the regular submission path.
- `Esc` dismisses the popup without changing the input; a further `Esc` while
  it is already closed is a no-op and does not reopen it. Typing or backspace
  continues normal text editing and recomputes candidates; when the popup is
  closed or dismissed, `Tab` (or `Shift+Tab`) reopens it with the best candidate
  highlighted whenever candidates exist.
- Custom keymaps still dispatch before built-in controls, so a registered
  `tab`, `enter`, or `esc` keymap wins over popup navigation and clears the
  stale popup state.

## Colon commands

Colon commands are a flat registry (`repl.CommandRegistry`) keyed by name and
alias, case-insensitively, with a leading `:` trimmed. Built-ins:

| Command | Behaviour |
|---|---|
| `:help [command]` | Lists every command with aliases, usage, and description; with an argument shows one command. |
| `:mode [name]` | With no argument, shows the active mode and available modes. With an argument, switches to the canonical name or alias (`tl` for `teal`, `fnl` for `fennel`). Unknown modes error with the available list. |
| `:env` | Shows app name, environment, active mode, view (`compact`/`full`), panel state (`closed`/`open`), and model/action counts when a catalog is present. |
| `:models [model]` | Lists cached model metadata from the merged `ModelCatalog` and `BrowserRegistry` sources: model name, table, collection, and action count. With a model name, shows its table/collection and each action's name, description, kind, and transactional flag; unknown models error with the available list. Lists `no models registered` or notes when only catalog counts exist, never queries a database, and completes model names on Tab. |
| `:hud` | Lists HUD segments in deterministic render order with name, alignment, order, and update mode (`change`/`render`), including built-ins and provider/Lua contributions. It inspects metadata only and never invokes render callbacks or requires a model catalog. |
| `:keys` (alias `:keymaps`) | Lists the component's built-in controls with descriptions (view toggle, browser panel, reverse history search, completion, history, navigation, quit) plus registered keymap keys in lexical order. |
| `:hooks` | Lists the built-in lifecycle events (`start`, `submit`, `mode.change`, `reset`, `shutdown`) in canonical order plus custom events in lexical order, each with its current subscriber count from `HookRegistry.EventCounts`. |
| `:reset` | Calls the evaluator's `Resetter` when implemented, clears transcript/history/submissions/continuation/panel state, and emits the `reset` hook. |
| `:quit` (alias `:q`) | Emits `shutdown` and exits cleanly. |

There are **no activator hotkeys** and no `.help`/`.mode`-style dot-commands:
typing `t`, `l`, `f`, or Backspace at an empty prompt inserts text like any
other key. Mode switching is only through `:mode`. Tab fuzzily completes
command names (`:he<TAB>` → `:help`), `:mode` arguments including aliases, and
`:models` model names; non-colon input uses the evaluator completer. The
introspection commands (`:models`, `:hud`, `:keys`, `:hooks`, `:env`) are
read-only: they consume copies snapshotted from the registries under lock and
never mutate registries or session state. The Lua adapter still recognizes
legacy `exit`/`quit`/`.exit`/`.quit` input lines as exit directives for
compatibility;
`:quit` and `Ctrl+D` are the UI commands.

Go code registers additional commands through `Command`:

```go
package main

import (
	"fmt"

	"github.com/jordanbrauer/hex/repl"
)

func main() {
	m := repl.New(repl.Options{
		Evaluator: repl.EchoEvaluator(),
		Commands: []repl.Command{
			{
				Name:        "model_count",
				Aliases:     []string{"mc"},
				Description: "Count registered models",
				Usage:       "[filter]",
				Handler: func(ctx repl.CommandContext, args []string) repl.CommandResult {
					count := 0
					if ctx.Catalog != nil {
						count = ctx.Catalog.ModelCount()
					}

					return repl.CommandResult{Output: fmt.Sprintf("models: %d", count)}
				},
			},
		},
	})

	_ = m
}
```

`CommandContext` carries `AppName`, `Env`, `Mode`, `Modes`, `ModeAliases`,
`Catalog`, `ViewMode`, `PanelOpen`, `Models`, `HUDSegments`, `KeymapKeys`, and
`HookEvents`. The component builds read-only snapshots of merged model
metadata, HUD segments, keymap names, and hook counts under each registry's
lock before invoking a handler, so introspection commands stay pure and
race-free. `CommandResult` carries `Output`, `Err`, `Exit`, `Reset`, and `Mode`;
handlers describe effects and the component applies them. `Command.Complete`
supplies argument completions. Lua hooks can register commands through
`repl.command(name, description, fn)`; see [[REPL Lua hooks]] for aliases and
usage metadata via the Go `Scope` seam. Built-in command names (`help`, `mode`,
`env`, `models`, `hud`, `keys`, `hooks`, `reset`, `quit`, and their aliases) are
reserved and cannot be re-registered.

## HUD

The HUD is a registry of named `repl.HUDSegment` values rendered only in full
view. Compact mode never renders it and never reads the catalog.

Built-in segments, added automatically when missing (a caller-supplied registry
may override a default by name):

| Segment | Order | Align | Renders |
|---|---|---|---|
| `app` | -300 | left | `app: <name>  env: <label>` (each part omitted when empty) |
| `mode` | -200 | left | `mode: <mode>`, or `mode: default` in single-mode |
| `catalog` | -100 | right | `models: N  actions: M` when `Catalog` is non-nil; injected empty string otherwise |

`HUDSegment` fields:

- `Name` — unique non-empty identifier.
- `Render(ctx HUDContext) string` — returns inline markup text; an empty string
  omits the segment for that render.
- `Order` — sorts within the alignment group, lower first; ties keep
  registration order.
- `Align` — `HUDAlignLeft` (default), `HUDAlignCenter`, or `HUDAlignRight`.
- `Update` — `HUDUpdateOnChange` (default) or `HUDUpdateOnRender`.

`:hud` reports this same deterministic segment order and each segment's name,
alignment, order, and update policy without invoking any `Render` callback.
Segments sort by alignment group (left, center, right), then `Order`, then
registration sequence. Groups are composed against `HUDContext.Width`, degrading
to a deterministic ` | ` join when the width is unconstrained or too narrow. The
default update policy caches rendered text until the HUD context changes, the
registry is updated/invalidated, or a lifecycle event fires; `UpdateRender`
recomputes every render and is only appropriate for cheap in-memory values.
Components invalidate the registry on lifecycle events, and providers call
`Invalidate()` after updating cached metadata. Segment data must come from
interfaces, cached metadata, or events — never a database query per render.

`HUDContext` carries `AppName`, `Env`, `Mode`, `Catalog`, and `Width`. Go
providers and Lua hooks write into the same registry:

```go
package main

import (
	"fmt"

	"github.com/jordanbrauer/hex/repl"
)

func registerHUD(m repl.Model) error {
	return m.HUD().Register(repl.HUDSegment{
		Name:  "widgets",
		Order: 10,
		Align: repl.HUDAlignRight,
		Render: func(ctx repl.HUDContext) string {
			if ctx.Catalog == nil {
				return ""
			}

			return fmt.Sprintf("<bold>widgets</bold>: %d", ctx.Catalog.ModelCount())
		},
	})
}

func main() {
	_ = registerHUD(repl.New(repl.Options{Evaluator: repl.EchoEvaluator()}))
}
```

In a provider, resolve the shared registry from the container
(`"repl.hud"`) or use the `repl/lua` `Scope.HUD` seam; in Lua use
`repl.hud(name, fn, options)`. `Register` rejects empty names, nil renderers,
duplicate names, and invalid enum values; `Update` replaces a segment by name
and clears its cache; `Unregister` removes it.

## Compact and full-screen keys

The default view is compact, inline transcript + prompt + input with no
persistent HUD chrome. Keys are handled by the component before reaching the
text input; a registered keymap wins first.

| Key | Compact | Full view |
|---|---|---|
| `Ctrl+O` | Expand to the full markup layout/HUD | Return to compact (closes the browser panel and completion popup) |
| `Ctrl+B` | No-op | Open/close the hidden model/action browser panel (suppresses completion popup) |
| `Ctrl+R` | Enter reverse incremental history search | Same (clears the completion popup) |
| `Tab` / `Shift+Tab` | Complete inline / cycle forward and backward | Open completion popup / cycle highlighted candidate forward and backward without mutating input |
| `Up` / `Down` | Walk history | Cycle completion popup candidates while open; walk history when closed and the browser is closed; move the browser cursor when the browser is open |
| `Enter` | Submit colon command or evaluator line | Accept highlighted completion candidate without submitting when popup open; otherwise submit when browser closed; toggle the selected model when browser open |
| `Esc` | Cancel history search | Dismiss completion popup or cancel search without changing input; close browser panel when open |
| `Ctrl+C` | Abort continuation buffer, otherwise quit | Same |
| `Ctrl+D` | Quit cleanly and emit `shutdown` | Same |

The full-view footer keyhints follow component state: closed shows
`Ctrl+O compact  Ctrl+B models  Ctrl+R search  Tab complete  Ctrl+D quit  : commands`;
with the completion popup open they show
`Tab/↑/↓ select  Enter accept  Esc dismiss  Ctrl+O compact`; with the browser panel open they show
`↑/↓ select  ←/→ collapse/expand  Enter toggle  Esc close  Ctrl+B hide`.
`:keys` (alias `:keymaps`) lists these built-in controls alongside lexically
sorted registered keymap keys; a registered keymap still wins over a built-in
key at dispatch time. A custom layout renders keyhints only if it includes a
`keyhints` component.

### Reverse history search

`Ctrl+R` enters an incremental reverse search over the component's in-memory
history (including entries supplied through `SetHistory`, which is how
`hex/repl/provider` loads persisted history). Entering search never mutates
history and never calls the evaluator or submits input. While active, a status
line above the input shows `(reverse-i-search)` with the query, the selected
match position, and the matching entry; compact and full views both render it.

- Typing appends to the query and filters entries newest-first by
  case-sensitive substring match. An empty query matches the whole history;
  no matches renders an explicit `no matches` status.
- `Backspace` edits the query and reselects the newest match.
- Repeated `Ctrl+R` or `Up` selects older matches; `Down` selects newer
  matches. Cycling wraps around the match list deterministically.
- `Enter` accepts the selected entry into the input line and exits search
  without submitting it. With no matches, `Enter` exits search leaving the
  pre-search input unchanged.
- `Esc` or `Ctrl+C` cancels search and restores the pre-search input and cursor
  position. `Ctrl+C` cancels search even in continuation mode instead of
  aborting the continuation buffer; a following `Ctrl+C` keeps its normal
  behaviour.
- `Ctrl+O` still toggles compact/full view while search is active. Entering
  search breaks any active completion cycle and closes the full-view completion
  popup (which never renders during search); other keys are ignored during
  search so evaluation, continuation, and panel state stay intact; `Ctrl+D`
  still quits and emits `shutdown`.
- Search state is cleared by accepting or cancelling, `:reset` (or any
  `CommandResult.Reset`), submission, shutdown, `Blur()`, `SetHistory`, and
  `tea.WindowSizeMsg`. A registered `ctrl-r` keymap still wins at dispatch time
  and overrides the built-in search.

## Model/action browser panel

The browser panel is hidden by default and only opens in full view. It renders
model metadata and actions from two cached sources merged deterministically:

- `Options.Catalog` when it implements `repl.ModelCatalog` (`Models()
  []ModelMetadata`); and
- `Options.Browser`, a `*repl.BrowserRegistry` of provider-contributed metadata.

`ModelMetadata` carries `Name`, `Table`, `Collection`, and `Actions`;
`ActionMetadata` carries `Name`, `Description`, `Kind`, and `Transactional`.
`:models [model]` renders the same merged snapshot without opening the panel or
querying a database. Catalog entries keep catalog order; custom entries override
same-named models in place and new custom models append in registration order.
Nothing is read while the panel is hidden or in compact mode by rendering; the
`:models` and `:env` commands read only cached metadata on demand.

Panel navigation in full view:

- `Ctrl+B` toggles open/closed. Opening resets the cursor to the first row,
  expands every model, and clears any open completion popup; the popup stays
  suppressed while the panel is open.
- `Up`/`Down` move the selection without wrapping, clamped to the rows.
- `Left` collapses the selected model; `Right` expands it.
- `Enter` toggles the selected model's collapsed state.
- `Esc` closes the panel; `Ctrl+B` also hides it.

Rows show a `[-]`/`[+]` collapse marker for models, table/collection labels,
action counts, and action rows with kind and `tx` markers plus descriptions.
Long lists scroll to keep the selected row visible while preserving the panel
header, input line, and footer keyhints; resizing clips to the viewport. An
empty registry shows `No models or actions registered`.

```go
package main

import "github.com/jordanbrauer/hex/repl"

func newBrowser(catalog repl.Catalog) (repl.Model, error) {
	browser := repl.NewBrowserRegistry()

	if err := browser.Register(repl.ModelMetadata{
		Name:  "Widget",
		Table: "widgets",
		Actions: []repl.ActionMetadata{
			{Name: "index", Description: "List widgets", Kind: "index"},
			{Name: "store", Description: "Create widget", Kind: "store", Transactional: true},
		},
	}); err != nil {
		return repl.Model{}, err
	}

	return repl.New(repl.Options{Catalog: catalog, Browser: browser, Evaluator: repl.EchoEvaluator()}), nil
}

func main() {
	_, _ = newBrowser(nil)
}
```

In a hex app, `hex/repl/provider` supplies the catalog adapter and binds the
browser registry as `"repl.browser"`; providers can register metadata during
Boot, and `BrowserRegistry.Unregister(name)` removes an entry. Lua hook scripts
cannot register model metadata directly in this slice; the Go provider seam and
catalog adapter are the sources.

## Full-view layout

Full view renders `Options.Layout` (or `repl.DefaultLayout()`) through
`hex/tui/markup`'s layout DSL:

```xml
<screen>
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
</screen>
```

The component supplies inline-markup content by component id:
`hud`, `transcript`, `input`, `browser`/`panel`, `repl`/`console` (combined
transcript plus input), and `keyhints`, plus `LayoutContent.Slots["completion"]`
for the full-view completion popup rows. Hosts can pass a parsed custom layout
with `Options.Layout`; a custom layout without the `completion` popup or slot
simply omits the overlay. The DSL, static attributes, tags, slots, popup
rendering rules, and inline markup compatibility are documented in
[[TUI and markup]].
Sharing the TUI layout with the HTML/Markdown/web pipeline remains a future
investigation; the REPL uses this purpose-built DSL today.

## Lua UI hooks

`require("repl")` is installed in the shared app Lua environment during Boot and
exposes the UI-only registration surface: global keymaps, `:`-prefixed commands,
HUD segments, and UI lifecycle subscriptions. App-owned scripts live under
`app/repl/*.{lua,tl,fnl}` and load from an embedded `fs.FS` supplied with
`provider.WithHooks`; scaffolds do not generate hook scripts. Callbacks run in
the trusted shared environment (so they may call app modules and models) but the
module registers UI affordances only, not a second business runtime. See
[[REPL Lua hooks]] for the full API, script loader, Go `Scope` seam, and the
shared-environment trust boundary.

## Limitations and future work

- Hook callbacks run synchronously on the UI update loop; slow work belongs in
  app modules/queues, and asynchronous hook execution is future work.
- No URL-addressable or HTTP console: the REPL and its hooks are local CLI/UI
  surfaces.
- Sharing the TUI markup/layout pipeline with web rendering is an icebox
  investigation; layouts stay on the fixed `hex/tui/markup` DSL for now.
- Scripted `<app> run` stays in `hex/lua/provider`; revisiting that ownership is
  deferred.

## References

- GoDoc: [`hex/repl`](https://pkg.go.dev/github.com/jordanbrauer/hex/repl),
  [`hex/repl/lua`](https://pkg.go.dev/github.com/jordanbrauer/hex/repl/lua),
  [`hex/repl/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/repl/provider)
- ADR-0034 (`docs/adr/0034-repl-tui-architecture.md`) — first-class embeddable
  REPL/TUI architecture, package boundaries, markup DSL, Lua hooks, lifecycle.
- ADR-0026 (`docs/adr/0026-lua-binding-descriptors.md`) — the `(value, err)`
  convention and descriptors used by Lua modules.
- Tests: `repl/errors_test.go`, `repl/lua/reporting_test.go`, `repl/component_test.go`,
  `repl/history_search_test.go`, `repl/commands_test.go`,
  `repl/introspection_test.go`, `repl/keymap_test.go`, `repl/hud_test.go`,
  `repl/browser_test.go`, `repl/layout_test.go`, `repl/hooks_test.go`,
  `repl/runner_test.go`, `repl/provider/provider_test.go`,
  `repl/provider/introspection_test.go`, `repl/provider/command_test.go`
- Related: [[REPL Lua hooks]], [[TUI and markup]], [[Embed and extend the REPL]],
  [[Lua runtime]], [[Lua scripting and REPL]], [[Providers]],
  [[Model Lua projection]], [[Errors]], [[Handle and report errors]]
