---
id: decision-19
title: >-
  REPL & Tinker: two-mode developer console with shared analysis and a hex-aware
  LSP
date: '2026-12-07T01:34:00Z'
status: proposed
---

## Context

The REPL is already Tinker-shaped: `lua/provider/repl.go` resolves the shared
Lua environment from the booted app's container, and providers preload
`config`, `log`, `env`, `events`, `db`, `cache`, `queue` and `agent` where
registered, so scripts already run against real services. The gap is
presentation and tooling.

Current state (audited):

- The REPL component now lives in `hex/repl` (moved from `tui/components/repl`
  by ADR-0034/TASK-205). As audited it was inline-only: a `textinput` plus
  `tea.Println` scrollback. No alt-screen, viewport, resize handling,
  selection, completion popup, or syntax styling. `Candidate.Display` and
  `Candidate.Kind` exist but are inert.
- `lua/repl` has modes (teal/lua/fennel), multi-line continuation
  (TASK-31, done), history persistence, table rendering, and a `Console`
  embedding API; `Eval` was explicitly designed for a TUI pane.
- Completion (`lua/repl/complete.go`) walks the live env but is prefix-only,
  hides `_` names, ignores metatables, and carries no types or docs.
- `lua/teal` returns only the first error as a flat `file:line: msg` string —
  no structured diagnostics for tooling.
- Dependencies ready to use without additions: bubbletea v1.3.10, bubbles
  v1.0.0 (`textarea`, `viewport`, `table`, `help`, `key`, `filepicker`),
  lipgloss, huh, chroma (Lua/Fennel lexers; no Teal). Missing: glamour
  (markdown panes), `teatest`, any LSP library. `bubbles/list` and
  `progress` would each need a transitive module (`sahilm/fuzzy`,
  `harmonica`).
- Open related tickets: TASK-29 (Ctrl+R history search), TASK-30 (fuzzy
  completion), TASK-32 (dot-commands), TASK-33 (events/queue subscription).
  `.backlog/docs/designs/doc-3 - Tree-sitter-Design.md` is a draft for
  real highlighting, not an ADR.

## Proposed direction (draft — not yet accepted)

Four layers, each useful on its own:

1. **Analysis engine** — a pure `lua/analysis` package indexing
   modules → functions → params/returns/docs/types, built from decision-18
   module descriptors (schema-only `New(zeroBindings)`), the live env for
   dynamic/plugin values, and generated Teal stubs. Structured diagnostics
   require extending `lua/teal` beyond its single flattened error. This index
   feeds completion, hover, signature help, the LSP and the docs.
2. **Classic REPL** — the existing inline component, upgraded: completion
   popup with kinds/docs, Ctrl+R search (TASK-29), fuzzy matching (TASK-30),
   dot-commands (TASK-32), chroma highlighting of the input line, richer
   value rendering. Stays inline/scrollback; no alt-screen.
3. **Workbench / Tinker** — new full-screen Bubble Tea model: alt-screen,
   modules/functions sidebar, scratchpad (textarea + line numbers), output
   and inspector viewport, status bar, command palette, help overlay.
4. **LSP server** (`hex lsp`) — stdio JSON-RPC exposing completion, hover,
   signature help, diagnostics and document symbols from the same analysis
   index, so editors get hex-aware intelligence rather than only the TUI.

Inline evaluation options, in order of effort:

- **A.** Line/selection → output pane (Emacs `C-x C-e` style). Works today
  through `Console.Eval`; recommended first.
- **B.** Cell notebook (`-- %%` delimiters) with output rendered beneath each
  cell; the real scratchpad feel, but needs a custom multi-cell view because
  `textarea` cannot host inline widgets.
- **C.** True inline ghost text/annotations; requires custom rendering and
  cursor mapping. Not worth it initially.

Proposed phasing: (1) analysis + classic polish, closing TASK-29/30/32 and
making the current REPL excellent; (2) workbench v1 with line/selection
eval; (3) cells + scratchpad persistence; (4) minimal LSP + editor setup
docs; (5) later: tree-sitter Teal highlighting (doc-3) and/or a Bubble Tea
v2 upgrade if its textarea solves selection/decorations.

## Open decisions

- **Invocation:** `hex repl --tui` (one command, two modes) vs a separate
  `hex tinker` alias, or both.
- **Eval model:** output-pane first, cells first, or both behind flags.
- **LSP scope:** build `hex lsp` now, or document `lua-language-server` /
  `teal-language-server` against the generated stubs first and add only the
  hex-specific hover/completion layer later.
- **Scratchpad persistence:** per-app `~/.config/<app>/scratchpad.lua`,
  per-project `.hex/scratchpad.lua`, or unsaved-only.
- **New dependencies:** glamour (markdown panes), `teatest` (TUI tests), an
  LSP library (`sourcegraph/jsonrpc2`/`go.lsp.dev/protocol`), and whether a
  Bubble Tea v2 upgrade is in scope.
- **Tinker safety:** read-only mode, transaction wrapping and `:rollback`,
  confirmation for destructive calls (Laravel Tinker wraps the session in a
  DB transaction by default).
- **Teal diagnostics:** what structured API `lua/teal` should expose
  (severity, line/column, message) and whether the Teal compiler can provide
  it without vendoring changes.
- **Layout/component choices:** bubbles `viewport`/`textarea`/`table` vs
  bespoke rendering; whether to take `bubbles/list`'s fuzzy dependency.
- **Input highlighting:** chroma's Lua lexer as a stand-in for Teal now, or
  wait for doc-3 tree-sitter.

## Consequences

- Nothing is implemented by this record. Existing REPL tickets remain valid
  and can land independently.
- When the direction is accepted and the open items are settled, an ADR in
  `docs/adr/` records the component architecture and dependency choices. Its
  number is assigned when written (the Lua-bindings ADR is currently planned
  as 0026). This backlog decision stays as the trail and links the ADR, the
  way decision-7 links ADR-0022 and decision-11 links ADR-0023. TASK-29/30/32
  are folded into the classic-REPL phase.
- The analysis index is deliberately shared by the TUI and any LSP, so
  completion/hover behaviour cannot diverge between the console and editors.
- New dependency choices (glamour, LSP lib, teatest, Bubble Tea v2) stay
  gated on the open decisions above.

## Groom note (2026-12-21)

ADR-0034/doc-14 accepted and shipped the first slice (embeddable `hex/repl`
component, `repl/lua`, provider, completion popup; TASK-201–206). The open
decisions above (invocation, eval model, LSP scope, dependencies) remain
unanswered; analysis/LSP stays future under doc-14 slice 3.
