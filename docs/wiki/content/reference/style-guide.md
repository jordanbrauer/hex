---
title: Docs style guide
summary: "How this site is written: frontmatter, voice, code blocks, cross-links, citations, and what a docs review checks."
aliases: [style guide, writing docs, docs style]
tags: [contributing, docs]
verified_until: 2027-06-08
---

# Docs style guide

This site is part of the repository (`docs/wiki/content/`) and every page is
reviewed like code. The rules below keep the docs predictable to read, cheap to
maintain, and safe to change. They apply to every section — start, guides,
concepts, reference, operations — and to every page added to one later.

## Where a page lives

Pick the section by intent, not by topic:

| Section | Answers | Example |
|---------|---------|---------|
| `start/` | "Get me running." | install, `hex init`, project layout |
| `guides/` | "How do I do X?" | build a web app, add a migration |
| `concepts/` | "What is this idea?" | App, Container, Binding, Provider, Bootstrap |
| `reference/` | "What is the exact API?" | one page per package |
| `operations/` | "How do I run this for real?" | releases, telemetry, security |

A page's URL comes from its path: `content/guides/testing.md` is served at
`/guides/testing`. Section membership is decided by the longest matching prefix
in `content/site.toml`, so a file under the section's directory is in that
section automatically. A page whose slug no prefix claims still builds at its
root URL with a breadcrumb that has no section link, but it appears in no
section index — place new pages in a section.

### One page per package

`reference/` documents one package per page. A top-level package gets
`reference/<pkg>.md` (for example `reference/hash.md` for `hex/hash`); a
subpackage with its own public surface gets a page named for its import path
under a group directory (`reference/model/http.md` for `hex/model/http`,
`reference/lua/repl-hooks.md` for the `require("repl")` hooks), not a second
page for the parent package. A package's entire exported API — constructor,
options, methods, failure modes — belongs on its one page, not split across a
"quick" page and an "advanced" page. A CLI command group is not a Go package,
so those pages live under `reference/cli/` (`reference/cli/gen.md` for
`hex gen`), while the library package behind it keeps its own page
(`reference/gen.md` for `hex/gen`). Every reference page names its package in
`infobox.package` and its import path in `aliases` where useful.

Concepts pages cover a vocabulary term or idea (`concepts/index.md` covers the
five core terms), not a package surface; link to the reference page for the
API instead of repeating it.

The five original pages have moved into their sections: welcome became
[[What hex is]] in `start/`, and the REPL, Lua bindings, site hooks, and release
pages live under `reference/lua/`, `reference/site/`, and `operations/`. The old
URLs (`/welcome`, `/repl`, `/release`, `/hooks`, `/lua-bindings`) are
intentionally **404** until the site gains redirect support; no legacy stubs are
kept. Do not add root-level compatibility pages — use aliases for wikilink/search
compatibility and let the redirect feature handle URLs when it lands.

## Frontmatter

Every page starts with YAML frontmatter. Only `title` is required in practice;
the engine falls back to a humanized slug tail, which is never as good as a
real title.

```yaml
---
title: Database migrations
summary: "Create, apply, and roll back schema changes with hex/db."
aliases: [migrations, schema changes]
tags: [guides, database]
owner: "@jordanbrauer"
verified_until: 2027-06-01
infobox:
  package: "`hex/db`"
  related: "[[Queries]], [[Seeding]]"
---
```

The engine interprets these keys:

- **`title`** — the page heading, browser title, index label, and wikilink
  target. Use sentence case.
- **`summary`** — one sentence, no trailing period conventions to fight: write it
  as a standalone description. It appears in section indexes, the search index,
  and the command palette.
- **`aliases`** — alternate names a reader might type in a `[[wikilink]]` or
  search. Case does not matter. Aliases do **not** create redirect routes: an
  alias makes the page findable and linkable, not reachable at a second URL.
  Use `redirect_from` when a page moves.
- **`redirect_from`** — retired URL paths that permanently redirect to this page
  (`redirect_from: [/install, /quickstart]`). Sources are routes, not names: they
  must not collide with a page, section, or reserved route, and they never
  resolve a `[[wikilink]]`. Serving answers 301; the static build writes a
  meta-refresh stub at each old path. Use `site.toml` `[[redirects]]` when a
  move cannot live on the target entry, such as a section landing or generated
  page. See [[Site engine]].
- **`tags`** — cross-cutting labels. Author casing is preserved; the URL is
  slugified (`/tag/operations`). Prefer the section name as one tag plus a
  small set of topic tags; a tag with one page is usually a missing section.
- **`owner`** — a CODEOWNERS-style handle (`@user` or `@org/team`). Feeds the
  stats page; it is not rendered on the page.
- **`verified_until`** — an ISO date. Until it passes, the page shows a verified
  pill; after it, the page's pill reads Expired and the stats page reports the
  page as stale. Set it roughly six months out and re-verify by editing the
  date, not by deleting the field.
- **`infobox`** — an ordered key/value card. Values may contain `[[wikilinks]]`.
  Use it on reference pages to front-load the package name, the version it
  arrived in, and related types; keep guides prose-only.

Unknown keys are preserved in `Meta.Extra` for app hooks and are never rendered.
`draft: true` is one of them: it sets the page's draft flag for a filtering
hook, but a build with no hooks still publishes the page. This site's build
configures no hooks, so keep unfinished work out of the tree until it is ready.

## Voice

- **Second person, active, present tense.** "Run `hex make provider`", not "the
  provider generator can be run".
- **Imperative steps, one action per step.** A guide's outline is already a
  numbered list, so do not number the headings yourself: write `## Install the
  CLI`, not `## 1. Install the CLI`. Keep each step short enough to follow.
- **Explain before you show.** One sentence of why, then the command or code,
  then what the reader should see. Do not open with a paragraph of history.
- **Sentence case for headings.** `## The app kernel`, not `## The App Kernel`.
- **Match `CONTEXT.md`.** The framework's vocabulary is exact: App, Container,
  Binding, Provider, Bootstrap, Disk, Cache, Job, Pool. Never invent a synonym.
- **No internal process references.** Do not cite backlog task IDs, milestone
  names, or task status in a published page. A reader cares about the behaviour,
  not the project plan. Cite an ADR when the *decision* matters (see below).
- **Be honest about maturity.** hex is pre-1.0; say so where install or upgrade
  paths depend on it, and avoid promising APIs the code does not seal yet.
- **`hex` is lowercase**, including at the start of a sentence where it reads as
  the product name; Go identifiers and package paths keep their own casing.

## Code blocks

Use fenced code blocks with a language tag. The site highlights `go`, `lua`,
`bash`/`sh`, `toml`, `json`, `yaml`, `markdown`, and `text` through chroma;
Teal has no chroma lexer yet, so a `teal` fence renders as plain text — fence
it as `teal` anyway so it gains highlighting when the lexer lands, and check
the built page if the distinction matters.

- **Go** — `go`. Snippets must compile. Include imports when the reader cannot
  infer them, handle errors, and run `gofmt` on anything longer than a few
  lines.
- **Lua** — `lua`. Show the module name and the call shape the reader types in
  the REPL or plugin.
- **Teal** — `teal`. Type annotations belong in the snippet, not in prose.
- **Shell** — `bash` or `sh`. Show commands without the `$` prompt so they
  paste cleanly; put expected output in a separate `text` block.
- **Config** — `toml` for `site.toml`, `app.toml`, and provider config
  (`server.toml`, `database.toml`, …); `json` only when the format is genuinely
  JSON. Frontmatter examples use `yaml`.
- **Terminal transcripts** — `text`, not an untyped fence. Legacy pages with
  bare fences are fixed when they are rewritten.

One block per language, as a shape to copy (the Go fragment is part of the
scaffolded app's `main.go`, next to the generated `app.Bootstrap`):

```go
kernel := hex.New()

if err := app.Bootstrap(ctx, kernel); err != nil {
	log.Fatal("boot", "error", err)
}

defer func() {
	if err := kernel.Shutdown(ctx); err != nil {
		log.Error("shutdown", "error", err)
	}
}()
```

```lua
local rows, err = db.query("SELECT id, name FROM users LIMIT 3")
if err ~= nil then
  error(err)
end

for _, row in ipairs(rows) do
  log.info("user", { id = row.id, name = row.name })
end
```

```teal
local function describe(name: string): string
  return "hex/" .. name
end
```

```bash
hex make provider payments --dry-run
```

Expected output goes in its own `text` block, never appended to the command
block. A fenced block that a reader cannot copy and run is a bug.

### Snippet verification

Every command and every Go/Lua/Teal snippet is expected to have been run
against the current tree before the page merges:

- run shell commands in a temp directory, not in your checkout, and paste the
  output you actually saw — no invented output;
- compile Go snippets (`go run` or drop them into a scratch module that imports
  `github.com/jordanbrauer/hex`), and keep them `gofmt`-clean;
- for Teal, run the snippet through the REPL's Teal mode;
- when behaviour changes, update the snippet and its expected output in the same
  change. A stale snippet is worse than no snippet.

The reviewer re-runs anything load-bearing. There is no automated snippet test
yet, so the review is the check.

### Callouts

The engine renders GitHub-style alerts from blockquotes. Use them for an
aside, a warning, or a tip that supports the prose — not for content that
belongs in it.

```markdown
> [!NOTE]
> A fact worth calling out.

> [!WARNING]
> Something that breaks if the reader gets it wrong.
```

`[!NOTE]`, `[!TIP]`, and `[!WARNING]` are the variants the theme colours. This
is a blockquote extension, not a bespoke block. No other custom block syntax
(`:::lua-api`, include directives, live embeds) in this first pass — a fenced
block the reader can copy and run beats a block only this site can render.

## Cross-links and citations

- **Link site pages with `[[Wikilinks]]`** — that is, `[[Page Title]]` —
  resolved against titles, aliases, slugs, and slug tails,
  case-insensitively. Use the pipe form for display text:
  `[[Database migrations|migrations]]`. Wikilinks build the backlink graph, so
  prefer them over raw URLs. A red (missing) link is a build signal, not a
  style choice: fix the target or remove the link.
- **Link repository files by path in a code span** — `` `docs/adr/0022-…md` ``,
  `` `site/build.go` `` — not as a relative Markdown link; the site build only
  rewrites links between content pages.
- **External URLs** are ordinary Markdown links, and should point at stable
  pages (pkg.go.dev, the Go spec, the upstream library).
- **GoDoc citations** name the package and symbol in a code span:
  `` `site.Build` ``, `` `hex/site` ``, `` `container.Make` ``. Link to
  pkg.go.dev only on first mention in a page, and only when the reader needs to
  leave the site; the reference pages are the primary source.
- **ADR citations** use the record number in a code span (`ADR-0022`) and, when
  the reader should read it, the path in a code span
  (`` `docs/adr/0022-wiki-engine-in-framework.md` ``). ADRs are not part of this
  content tree, so do not wikilink them.

## Guide UX

The guides section is the task-oriented half of the site. Its conventions:

- **Flat index.** `/guides/` lists every guide alphabetically by title with its
  summary and read time. There is no curated order or grouping yet, and no
  previous/next links on guide pages; do not invent them in content. Ordering
  and prev/next are engine work for a later pass.
- **Guide page.** A guide opens with a framed guide header (title + summary),
  then its frontmatter tags, word count, and read time. A numbered "In this
  guide" outline follows, then the prose, then its "Linked from" backlinks.
- **Deliberate difference from the reference wiki.** This site is a
  single-column reading layout (46rem); the outline sits in a box above the
  article instead of in a sticky right rail. The outline is numbered and skips
  the page title, so the first step reads as 1; the reference wiki's rail is
  unnumbered. Guides carry no infobox. The index is generated from the content
  tree, so adding a guide is adding a file.
- **Aliases still matter.** A guide's `aliases` make it resolvable from other
  pages and search, which is how readers find the guide from the concept or
  reference page they landed on.

## Reviewing a docs change

A docs review checks, in order:

1. **Builds.** `just docs-site` succeeds, and the changed page appears in the
   built `index.html`, its section index, `search-index.json`, and `graph.json`.
2. **Links.** Every wikilink resolves (no red links), moved pages carry aliases
   for wikilink/search compatibility, and no page is orphaned from the section
   indexes. Old URLs are allowed to 404 until redirect support lands.
3. **Snippets.** Commands and code ran against the current tree; output matches.
4. **Frontmatter.** Title and summary are real; aliases and tags are useful;
   `verified_until` is a date, not a wish.
5. **Voice.** Second person, present tense, sentence-case headings, `CONTEXT.md`
   vocabulary, no backlog references, no marketing.
6. **Scope.** A reference page stays reference-shaped; a guide stays a
   walkthrough. If a page needs engine support (a live API listing, generated
   tables), say so and file the engine work separately.

Serve the site while writing with `just docs` and run the artifact check with
`just docs-site` before opening the PR.
