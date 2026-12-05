---
id: decision-13
title: 'Rename the CLI group hex wiki to hex site'
date: '2026-12-05T00:00:00Z'
status: proposed
---
## Context

`hex wiki serve` / `hex wiki build` are a site generator: they take a
content tree and a theme and serve or export a static site. "wiki"
describes the *engine* semantics (wikilinks, backlinks, lexicon) and the
package `hex/wiki`, but it under-sells the CLI, which is a general
docs/site tool (Hugo/Zola-shaped), not wiki-specific.

Owner note: the CLI group should be renamed to `site`. Open question is
how far the rename reaches.

## Decision

Pending. Options:

1. **CLI only (recommended).** `hex site serve` / `hex site build`.
   Engine package stays `hex/wiki` (Site type, provider, theme contract),
   config namespace stays `wiki` (wiki.toml), theme tokens stay
   `--wiki-*`. Optionally keep `hex wiki` as a hidden deprecated alias
   for one cycle. Blast radius: `cmd/hex/app/command/wiki` →
   `cmd/hex/app/command/site`, command help/example files, manpages,
   references in README/CONTRIBUTING/AGENTS/skills/justfile, docs/wiki and
   example READMEs, CLI tests.
2. **CLI + package.** Also rename `hex/wiki` → `hex/site`, provider
   bindings, config namespace and file (`wiki.toml` → `site.toml`), theme
   token prefix (`--wiki-*` → `--site-*`), decisions/docs. Large breaking
   churn pre-1.0 for little user-visible gain; would also invalidate the
   just-shipped m-5 theme work and ADR-0022/0023 wording.
3. **CLI + package, but keep tokens/namespace.** Middle ground.

Leaning strongly to option 1: the CLI is the product surface users type;
the engine name is internal and accurate.

## Consequences

- Whichever is chosen, TASK-57 (`--mcp` flag), TASK-71 (graph endpoint)
  and TASK-73 (themed 500) should land *after* the rename to avoid
  regenerating manpages/help twice — hence this gates the rest of m-3.
- All `hex wiki ...` references (docs, skills, justfile, READMEs, CI
  comments) move to the chosen name in the same task.
