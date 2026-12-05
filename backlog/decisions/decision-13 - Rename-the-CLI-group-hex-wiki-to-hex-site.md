---
id: decision-13
title: 'Rename the CLI group hex wiki to hex site'
date: '2026-12-05T00:00:00Z'
status: accepted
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

Accepted (2026-12-05, maintainer call): **full rename**, and the design
tokens become framework-level `--hex-*` rather than site-prefixed.

1. **CLI**: `hex wiki serve|build` → **`hex site serve|build`** (command
   package `cmd/hex/app/command/wiki` → `.../site`). No `hex wiki` alias —
   pre-1.0, one clean name.
2. **Package**: `hex/wiki` → **`hex/site`** (subpackages `site/theme`,
   `site/render`, `site/provider`, `site/lua`, `site/lua/provider`,
   `site/enrich`). The `Site` type keeps its name.
3. **Config**: namespace `wiki` → **`site`**, file `wiki.toml` →
   `site.toml`, and the `[site]` section is **flattened**: `title`,
   `description`, `github_url` sit at the top level next to `[[sections]]`,
   `[markdown]`, `[search]` (avoids `site.site.title`). Container bindings
   `wiki`, `wiki.renderer`, `wiki.blocks` → `site`, `site.renderer`,
   `site.blocks`.
4. **Design tokens**: CSS custom properties `--wiki-*` → **`--hex-*`**
   (framework-level tokens, not site-named): `Tokens.CSS()`,
   `theme.toml` bridge, and both sites' `app.css` update together.
5. Feature vocabulary is unaffected: "wikilink", "backlinks", `[[…]]`
   syntax, and the `.hex/command` plugin naming keep their names.

## Consequences

- Executed as TASK-77, ordered before TASK-57/71/73 so manpages and help
  text regenerate once.
## Consequences

- Whichever is chosen, TASK-57 (`--mcp` flag), TASK-71 (graph endpoint)
  and TASK-73 (themed 500) should land *after* the rename to avoid
  regenerating manpages/help twice — hence this gates the rest of m-3.
- All `hex wiki ...` references (docs, skills, justfile, READMEs, CI
  comments) move to the chosen name in the same task.
