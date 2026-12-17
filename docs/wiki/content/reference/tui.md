---
title: TUI and markup
summary: "Generic terminal UI primitives in hex/tui: inline styling markup, the slot-based XML layout DSL for TUI screens, static layout attributes, fixed tags and components including panel, popup overlay nodes, and the console/renderer boundaries."
aliases: [tui, hex/tui, tui/markup, markup layout, layout DSL, terminal UI, hex/tui/markup]
tags: [reference, tui]
verified_until: 2027-06-08
infobox:
  package: "`hex/tui`"
  subpackages: "`hex/tui/markup`, `hex/tui/console`, `hex/tui/renderer`, `hex/tui/components`"
  related: "[[REPL]], [[Lua runtime]], [[Providers]]"
---

# TUI and markup

`hex/tui` holds hex's generic terminal primitives. It knows nothing about Lua,
models, or the REPL:

- `hex/tui/markup` — inline XML-style styling tags, tables, badges, icons, and
  the slot-based XML layout DSL.
- `hex/tui/components` — generic Bubble Tea components (`spinner`, `progress`).
  Shared primitives are promoted here only when a second consumer needs them.
- `hex/tui/console` — the Cobra/CLI structured-output and interactive-prompt API
  (Artisan-console style): printing, prompts, confirm, choose, secret, spinners,
  progress, and `--format` output. It is **not** the Bubble Tea REPL.
- `hex/tui/renderer` — format renderers (`table`, `plain`, `json`, `yaml`,
  `toml`, `csv`) used by `tui/console`.

The interactive REPL/TUI surface lives in `hex/repl`, not here (ADR-0034,
`docs/adr/0034-repl-tui-architecture.md`); see [[REPL]]. The markup package
imports no internal hex packages, so any surface — including the REPL, CLI
output, and future renderers — can share the same inline markup.

## Inline styling markup

`markup.Parse(text string) string` renders inline markup to styled terminal
text. Supported tags nest naturally:

| Tag | Effect |
|---|---|
| `<bold>`, `<dim>`/`<faint>`, `<italic>`, `<underline>`, `<strikethrough>` | Decoration toggles |
| `<fg color="…">` / `<bg color="…">` | Named color, hex (`#rrggbb`), or ANSI number |
| `<ansi bold="true" fg="red" bg="#fff">` | Combined style attributes |
| `<hr/>` | Horizontal rule |
| `<check/>`, `<x/>`, `<warn/>` | Colored `✓`, `✗`, `!` icons |
| `<tag color="success\|info\|warning\|error">…</tag>` | Badge |
| `<table>`, `<tr>`, `<th>`, `<td>` | Table rendering |
| `<bold><fg color="#ff5733">text</fg></bold>` | Nested composition |

```text
<bold>hello <fg color="red">world</fg></bold>
<tag color="info">Live</tag>
<table>
<tr><th>name</th><th>status</th></tr>
<tr><td>Acme</td><td><fg color="green">active</fg></td></tr>
</table>
```

Inline markup is fully compatible with layout rendering: component and slot
values supplied to `Layout.Render` are parsed through `markup.Parse`, so
styling, badges, icons, and tables work inside HUD segments, key hints, and
slot content.

## Layout DSL

The layout DSL is a strict, slot-based XML tree for TUI screens. It is
intentionally small and is not HTML/CSS/template expressions:

```xml
<screen>
  <header>
    <hud id="app-hud" width="fill" height="1"/>
  </header>
  <body>
    <row height="fill">
      <slot name="sidebar" width="20" height="fill">
        <col>
          <console id="sidebar-console"/>
        </col>
      </slot>
      <col width="fill">
        <slot name="transcript" height="fill"/>
        <console id="repl" focus="true" height="fill"/>
      </col>
    </row>
  </body>
  <footer>
    <keyhints id="keys" width="fill" height="1"/>
  </footer>
</screen>
```

`markup.ParseLayout(src string) (*markup.Layout, error)` parses and validates the
document; `Layout.Validate()` re-checks a constructed or mutated tree;
`Layout.Render(content LayoutContent, width, height int) string` renders it;
`Layout.Node(id)` and `Layout.Slot(name)` look up nodes.

Overlay popups are fixed `<popup>` nodes rendered after flow layout, anchored to
a named flow component:

```xml
<screen>
  <header><hud id="hud" width="fill" height="1"/></header>
  <body>
    <console id="transcript" height="fill"/>
    <console id="input" width="fill" height="1"/>
  </body>
  <footer><keyhints id="keyhints" width="fill" height="1"/></footer>
  <popup id="completion" anchor="input" placement="above" align="start"
         width="fill" max-height="8" border="rounded">
    <slot name="completion"/>
  </popup>
</screen>
```

### Fixed tags and grammar

Tags fall into four fixed kinds, with no user-defined components, loops,
conditionals, expressions, or interpolated attributes in v1:

| Kind | Tags | Role |
|---|---|---|
| Region (layout/container) | `screen`, `header`, `body`, `footer`, `row`, `col` | Structural layout |
| Slot | `slot` | Named dynamic placeholder with optional fallback children |
| Component (leaf) | `console`, `hud`, `keyhints`, `panel` | Fixed TUI component surfaces; supplied runtime content |
| Popup (overlay) | `popup` | Fixed post-flow overlay anchored to a flow component |

Nesting rules:

- The root must be `<screen>`.
- `<screen>` may contain only `<header>`, `<body>`, and `<footer>`, each at most
  once, plus any number of `<popup>` overlay nodes; `header`/`body`/`footer`
  cannot appear inside one another.
- `header`, `body`, `footer`, `row`, `col`, `slot`, and `popup` may contain
  rows, cols, slots, and components; a `<slot>` may nest fallback content.
- `<popup>` is only allowed as a direct child of `<screen>` and cannot nest
  another `<popup>`.
- Component tags are leaves: they cannot contain children.
- Non-whitespace text content is rejected; content comes from runtime component
  and slot values.
- Unknown tags/attributes, malformed XML, multiple roots, duplicate ids,
  duplicate slot names, duplicate `header`/`body`/`footer` regions, popup
  nodes with missing/invalid attributes or unknown/non-component anchors, and a
  missing `<screen>` root are errors. Parse errors include a line number;
  semantic validation errors from `Layout.Validate()` name the offending tag or
  identity without a line prefix.

`panel` is a first-class fixed component tag alongside `console`, `hud`, and
`keyhints`. The REPL uses it for the hidden model/action browser; when its
runtime text is empty it renders no lines, so a hidden panel takes no layout
space.

### Static attributes

Only these static attributes exist; there are no expressions or interpolated
values:

| Attribute | Applies to | Rules |
|---|---|---|
| `id` | Any node (required on `<popup>`) | Non-empty, unique across the layout; used to look up component content first. |
| `name` | `<slot>` only | Non-empty, unique slot name; rejected on all other tags. |
| `width`, `height` | Any node | Positive integer terminal cells or `"fill"`; cannot be both. Unset means natural sizing (with parent default fill where applicable). On `<popup>`, `fill` spans the available viewport axis and dimensions describe the outer box including border; final size is clamped to the viewport. |
| `focus` | Components and slots only | Strict `"true"` or `"false"`; rejected on regions and popups. Static metadata for hosts. |
| `anchor` | `<popup>` only (required) | Non-empty id of an existing flow component; the popup is positioned relative to that component's absolute rectangle. |
| `placement` | `<popup>` only (required) | `"above"` or `"below"` the anchor component. |
| `align` | `<popup>` only | `"start"` (default), `"center"`, or `"end"` horizontally relative to the anchor component's width, then clamped to the viewport. |
| `max-height` | `<popup>` only | Positive integer cell cap on the outer popup height, including border, also clamped to the viewport. |
| `border` | `<popup>` only | `"none"` (default), `"single"`, `"rounded"`, or `"double"` box drawn around the outer popup dimensions. |

### Popup overlays

`<popup>` nodes are static declarative overlays, not flow boxes:

- Flow layout runs first over `screen`/`header`/`body`/`footer`/`row`/`col`/
  `slot`/components. Popups are skipped during flow layout, so they never consume
  flow height or width and never shift the transcript, input, or footer.
- Each named flow component records its absolute cell rectangle while rendering.
  A popup anchors to that rectangle: `above` places its bottom edge at the
  anchor's top edge, `below` places its top edge at the anchor's bottom edge,
  and `align` positions its left edge at the anchor's start, center, or end.
  The final rectangle is clamped horizontally and vertically to the viewport.
- Popup children use the same layout engine (`row`, `col`, `slot`, and the fixed
  components) and draw inside the border; `width`/`height`/`max-height` describe
  the outer bordered box. Dynamic text for popup components and slots still
  comes from `LayoutContent`.
- If the popup subtree renders no visible content (missing, empty, or
  whitespace-only component/slot content), the whole popup is omitted, border
  included, so callers hide a popup by omitting or emptying its dynamic content.
- Popup lines are composited over the flow-rendered base lines using display
  cell widths: ANSI escape sequences do not count toward width, wide graphemes
  are clipped safely, underlying cells and styles outside the popup rectangle
  are preserved, and popup/box styling does not leak into the surrounding base
  line.
- Popups render in document order after flow layout; multiple popups are
  allowed as long as their ids and anchors are valid.

### Runtime content and rendering

`markup.LayoutContent` supplies dynamic values:

```go
package main

import (
	"fmt"

	"github.com/jordanbrauer/hex/tui/markup"
)

func renderLayout(layout *markup.Layout) string {
	return layout.Render(markup.LayoutContent{
		Components: map[string]string{
			"app-hud":         "<bold>app: shop</bold>  env: local",
			"sidebar-console": "sidebar",
			"repl":            "> ",
			"keys":            "<bold>Ctrl+O</bold> compact",
		},
		Slots: map[string]string{
			"transcript": "<bold>hello</bold>",
		},
	}, 80, 12)
}

func main() {
	layout, err := markup.ParseLayout(`<screen><body><console id="repl"/></body></screen>`)
	if err != nil {
		panic(err)
	}

	fmt.Println(renderLayout(layout))
}
```

- `Components` values are looked up by node `id` first, then by fixed component
  tag (`console`, `hud`, `keyhints`, or `panel`); this includes components nested
  inside a popup.
- `Slots` values are looked up by slot `name`. When no slot value is supplied,
  the slot's static fallback children render instead; an empty slot with no
  children renders nothing. Popup slots use the same map, and empty popup
  content omits the popup.
- Every component/slot value is inline markup parsed by `markup.Parse`.
- A non-zero viewport width/height constrains the render: the screen fills the
  viewport, `body` fills leftover vertical space when its height is unset,
  `fill` dimensions share remaining space in their stack, popup geometry is
  clamped to the viewport, and output is clipped to the viewport. Zero or
  negative axes render unconstrained.
- `row` lays children out horizontally; `col` and other vertical regions stack
  top to bottom. Popup children use the same layout engine inside the popup
  box.

The REPL's embedded default layout and custom-layout seam are documented on
[[REPL]]; the layout fixture tests live under `tui/markup/testdata/`.

### Failure modes

| Situation | Result |
|---|---|
| Unknown tag (for example `<widget>` or `<if>`) | `markup: layout: line N: unknown tag <…>` |
| Unknown attribute (for example `theme` on any tag, or `focus` on a region) | `markup: layout: line N: unknown attribute "…" on <…>` |
| Invalid `width`/`height` (not positive integer or `fill`) | `invalid width/height …` |
| Invalid `focus` (not `true`/`false`) | `invalid focus …` |
| `<slot>` without a non-empty `name` | `<slot> requires a non-empty name attribute` |
| Duplicate `id`, slot name, or region | `duplicate id/slot name/<body> region` |
| Component with children | `<console> cannot contain child elements` |
| Raw text or template expression in the layout | `unexpected text content in layout` |
| `<popup>` missing `id`/`anchor`/`placement` | `<popup> requires a non-empty id attribute` / requires anchor or placement |
| Invalid popup `placement`/`align`/`border`/`max-height` | `invalid placement/align/border/max-height … on <popup>` |
| Popup `anchor` missing or targeting a non-component node | `popup "…" anchor "…" does not match any flow component` / `is not a flow component` |
| Popup nested in `<popup>` or placed outside `<screen>` | `<popup> is not allowed inside <…>` |
| Multiple roots / non-`<screen>` root / nested `<screen>` | layout root / `<screen>` placement error |
| Malformed XML | `markup: layout: malformed XML: …` |

## Console vs REPL

Use `hex/tui/console` when a Cobra command needs structured output or prompts:
`console.New(cmd)` wraps a command and renderer, prints markup-aware text,
renders tables/JSON/YAML/TOML/CSV through `tui/renderer`, and asks interactive
prompt questions through `huh` (with `ErrNonInteractive` when
`--non-interactive` is set). Use `hex/repl` when you need the interactive,
embeddable Teal/Lua/Fennel console with HUD, keymaps, colon commands, and Lua UI
hooks. They can coexist in one binary, but neither replaces the other.

## References

- GoDoc: [`hex/tui`](https://pkg.go.dev/github.com/jordanbrauer/hex/tui),
  [`hex/tui/markup`](https://pkg.go.dev/github.com/jordanbrauer/hex/tui/markup),
  [`hex/tui/console`](https://pkg.go.dev/github.com/jordanbrauer/hex/tui/console),
  [`hex/tui/renderer`](https://pkg.go.dev/github.com/jordanbrauer/hex/tui/renderer)
- ADR-0034 (`docs/adr/0034-repl-tui-architecture.md`) — boundaries between
  `hex/repl`, `hex/tui`, `hex/tui/markup`, and `hex/tui/console`.
- Tests: `tui/markup/markup_test.go`, `tui/markup/layout_test.go`,
  `tui/markup/popup_test.go`, `tui/markup/architecture_test.go`,
  `tui/console/console_test.go`, `tui/renderer/renderer_test.go`
- Related: [[REPL]], [[REPL Lua hooks]], [[Providers]]
