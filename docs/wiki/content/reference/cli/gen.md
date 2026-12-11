---
title: hex gen
summary: "Regenerate the artifacts derived from code — manpage markdown from the Cobra tree, Lua Teal stubs from module descriptors — and build the docs site artifact; the hidden group on hex, the visible commands a consumer app mounts, and the drift gates that keep the committed artifacts honest."
aliases: [hex gen command, gen man, gen lua, gen docs, manpage generation, teal stub generation, docs artifact]
tags: [reference, cli]
verified_until: 2027-06-08
infobox:
  command: "`hex gen man|lua|docs`"
  outputs: "`docs/man/*.md`, `**/<module>.d.tl`, `dist/wiki/`"
  related: "[[CLI]], [[Lua bindings]], [[Lua plugins]], [[hex make]]"
---

# hex gen

`hex gen` regenerates the artifacts hex derives from code: the manpage
markdown that documents the command tree, the Teal type stubs that describe the
Lua surface, and the static docs site. Manpages and stubs are committed, so
both can drift — the group exists so they cannot drift silently. The docs
artifact is build output, so it is regenerated freely.

The group is **hidden** on the `hex` CLI: it is maintainer tooling, and it is
excluded from `hex --help` and from the manpage it generates. It still runs
when named. A scaffolded application mounts the part it needs *visibly*, as
`<app> gen lua` — see [In a scaffolded app](#in-a-scaffolded-app).

## When to use it

- In the hex repository, after changing a command's flags/help/examples
  (`gen man`) or a Lua module descriptor (`gen lua`), instead of editing
  `docs/man/*.md` or `*.d.tl` by hand.
- In the hex repository, to build this wiki's artifact into `dist/wiki`
  (`gen docs`), preserving the frontend output under `dist/wiki/assets`.
- In a scaffolded app, to regenerate that app's own Teal stubs after changing
  a module descriptor.
- In a consumer app that mounts `gen.Options{Docs: …}`, to build its docs
  project into `dist/wiki`.
- When a release build fails the docs gate: run the generator, commit the diff.

Never hand-edit a generated page or stub. The next regeneration overwrites it,
and the drift gates reject a tree where the two disagree.

## `hex gen man`

```text
hex gen man [flags]

--out string   output directory for generated markdown (default "docs/man")
```

Reads the assembled Cobra command tree plus the hand-authored intro/footer
blocks, and writes two pages:

```bash
hex gen man --out /tmp/gman
```

```text
→ /tmp/gman/hex.1.md
→ /tmp/gman/hex.3.md
```

| Page | Section | Generated from | Hand-authored part |
|---|---|---|---|
| `hex.1.md` | 1 | Every visible command and subcommand: path, long help, usage line, flags, examples. | `# NAME`, `# SYNOPSIS`, `# DESCRIPTION`, `# CONVENTIONS`, `# PLUGINS`, and the `# SEE ALSO` footer. |
| `hex.3.md` | 3 | The Lua catalogue: one section per module, function signatures, records, and types. | The intro describing the `(value, err)` convention, and the footer. |

Because the walk is over the *live* tree, the pages stay in sync with help text
for free. Hidden commands are skipped, and a hidden group's children are skipped
with it — which is why `gen`, `completion`, and `help` have no `hex.1.md`
section.

> [!NOTE]
> Command plugins from `.hex/command/` are mounted onto the tree before the
> generator walks it. Run `hex gen man` from a repository that has plugins and
> they appear as command sections. Regenerate from the hex checkout, where there
> is no `.hex/command/`, to produce the shipped pages.

The section 1 and 3 pages are the only ones `gen man` writes. `hex.5.md`
(config file formats) and `hex.7.md` (framework conventions) are hand-authored
and live beside them.

## `hex gen lua`

```text
hex gen lua [flags]

--out string   root directory for generated stubs (default the current directory)
```

Reads the Lua catalogue — module descriptors paired with a stub target path —
and writes one Teal stub per entry that has a target:

```bash
hex gen lua --out /tmp/glua
```

```text
→ /tmp/glua/ai/lua/ai.d.tl
→ /tmp/glua/cache/lua/cache.d.tl
→ /tmp/glua/config/lua/config.d.tl
→ /tmp/glua/db/lua/db.d.tl
...
```

An entry with no target is **read-only**: it contributes to `hex.3` and to
editor tooling but no file is written, because the framework commits and embeds
that stub in its own package. That is the whole difference between the
framework's catalogue and an application's. See [[Lua bindings]] for the
descriptor model behind it.

## `hex gen docs`

```text
hex gen docs [flags]

--out string   output directory for the docs artifact (default "dist/wiki")
```

Builds the application's docs source — the content tree, its theme, and the
built frontend directory declared in its `site.toml` — into the complete static
site: the index, every entry, section and tag page, the A–Z lexicon, stats when
the theme supplies a stats template, a 404, `search-index.json`, `graph.json`,
and the theme and project frontend assets:

```bash
hex gen docs
```

```text
→ dist/wiki
```

Unlike `man` and `lua`, this artifact is never committed: it is build output
under the app's `dist/` tree. The directory is replaced only after a successful
build, an existing `dist/wiki/assets` is preserved, and stale pages from an
earlier run never survive. See [[Build and style a docs site]] for the source
and frontend layout.

`gen docs` is hidden on the `hex` CLI like the rest of the group, where it reads
this repository's `docs/wiki/content`. An application opts in by mounting the
group with `gen.Options{Docs: &gen.DocsOptions{…}}`; with no `DocsOptions` the
subcommand is not mounted, so an app that only generates stubs keeps its
narrow command tree. All paths resolve against the working directory, and
nothing is embedded in the binary: run it from the application root, and an
installed `hex` reads the app's docs source where it is invoked.

## In a scaffolded app

`hex make lua <package>` creates `app/lua/catalog.go` (the app's catalogue,
starting from `framework.ReadOnly()`) and `app/command/lua_gen.go`, which mounts
a **visible** command through `gen.New(gen.Options{Root: root, LuaOnly: true, …})`:

```go
func LuaGen(root *cobra.Command) *cobra.Command {
	return gen.New(gen.Options{
		Root:    root,
		LuaOnly: true,
		Lua:     gen.LuaOptions{Entries: applua.Catalog()},
	})
}
```

Run it from the project root after changing a descriptor:

```bash
myapp gen lua
```

It writes only the app's own stubs (`<package>/lua/<module>.d.tl`, or whatever
target the entry names) and leaves the framework's embedded stubs alone.

An app that wants its own manpages mounts the full group instead of `LuaOnly`,
supplying a page name, section numbers, and intro/footer markdown through
`ManOptions`/`LuaManOptions`. `Intro` is required for `man`; `--out` still
selects where the pages land. The same constructor serves hex and an app — no
repository layout, working-directory glob, or page name is assumed.

## Generated versus hand-authored

| Artifact | Author | Path |
|---|---|---|
| Command sections of `hex(1)` | generated from the Cobra tree | `docs/man/hex.1.md` |
| `hex(1)` intro and footer | hand-authored markdown | `cmd/hex/infrastructure/embedfs/mantemplates/` |
| `hex(3)` module sections | generated from Lua descriptors | `docs/man/hex.3.md` |
| `hex(3)` intro and footer | hand-authored markdown | `cmd/hex/infrastructure/embedfs/mantemplates/` |
| `hex(5)`, `hex(7)` | hand-authored | `docs/man/` |
| Teal stubs | generated from descriptors | `**/lua/<module>.d.tl` |
| Docs site artifact | generated from docs source and theme | `dist/wiki/` |
| This wiki's reference pages | hand-authored | `docs/wiki/content/` |

The site pages you are reading are written by hand today. Generating command,
Lua, and API reference pages from the same introspection is a proposed
direction (`decision-22` in `backlog/decisions/`), not current behaviour — until
it lands, this page and its siblings are the hand-written CLI reference.

Read the manpages as files in the repository (`docs/man/hex.1.md`,
`docs/man/hex.3.md`, `docs/man/hex.5.md`, `docs/man/hex.7.md`) or, when the CLI
was installed via Homebrew, with `man hex`. They are the same text.

## Drift gates

Two `just` recipes compare the committed artifacts against freshly generated
ones, and `just lint` runs both before the linter:

```bash
# what the man-check recipe runs, from the repository root
go run ./cmd/hex gen man
git diff --quiet -- docs/man
```

`lua-check` uses `git status` instead of `git diff`, so a newly catalogued
module — whose stub is a brand-new, untracked file — is caught too. When either
fails, run the matching generator, review the diff, and commit it with the code
change that caused it. CI's docs job runs the same two checks inline; there is
no separate drift check to remember.

## Where to go next

- [[CLI]] — the tree these pages are generated from.
- [[hex make]] — `make lua` and the app catalogue wiring.
- [[Lua bindings]] — descriptors, stubs, and the `(value, err)` convention.
- [[Lua plugins]] — repo-local commands, including how they show up in `gen man`.
- [[Releasing hex]] — where the manpages and stubs sit in a release.
