---
title: hex gen
summary: "Regenerate the artifacts derived from code — manpage markdown from the Cobra tree, Lua Teal stubs from module descriptors — and build or live-preview the docs site; the hidden group on hex, the visible commands a consumer app mounts, and the drift gates that keep the committed artifacts honest."
aliases: [hex gen command, gen man, gen lua, gen docs, gen docs serve, manpage generation, teal stub generation, docs artifact, docs preview]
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
Lua surface, and the static docs site. It also serves that docs site for
development. Manpages and stubs are committed, so both can drift — the group
exists so they cannot drift silently. The docs artifact is build output, so it
is regenerated freely.

The group is **hidden** on the `hex` CLI: it is maintainer tooling, and it is
excluded from `hex --help` and from the manpage it generates. It still runs
when named. A scaffolded application mounts the part it needs *visibly*, as
`<app> gen lua` — see [In a scaffolded app](#in-a-scaffolded-app). The Go
library behind these commands — `gen.New`, `RenderManpage`, `RenderStub`,
`RenderLuaManpage`, and the `gen/framework` catalogue — is documented in
[[Artifact generation]].

## When to use it

- In the hex repository, after changing a command's flags/help/examples
  (`gen man`) or a Lua module descriptor (`gen lua`), instead of editing
  `docs/man/*.md` or `*.d.tl` by hand.
- In the hex repository, to build this wiki's artifact into `dist/wiki`
  (`gen docs`), preserving the frontend output under `dist/wiki/assets`, or to
  preview it live while writing (`gen docs --serve --watch`).
- In a scaffolded app, to regenerate that app's own Teal stubs after changing
  a module descriptor.
- In a consumer app that mounts `gen.Options{Docs: …}`, to build its docs
  project into `dist/wiki`, or to serve it live with `--serve`.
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

Model actions participate through the same catalogue: [[Model Lua projection|hex/model/lua]] builds `*lua.Module` descriptors from cached model
metadata, and model definitions built with `model.Define[T]()` are schema-only
without a repository, so an application can list model entries beside manual
descriptors and render their Teal stubs with `gen lua` without opening a
database.

## `hex gen docs`

```text
hex gen docs [flags]

--dir string      docs content tree (default "docs/wiki/content")
--out string      output directory for the docs artifact (default "dist/wiki";
                  ignored with --serve)
--title string    site title
--theme string    theme directory
--assets string   built frontend directory
--serve           serve the docs site instead of writing the artifact
--watch           rebuild on content changes (default: on with --dev)
--addr string     listen address (default ":8080")
--dev             watch by default
--mcp             expose the site's read-only MCP tools on /mcp
```

By default the command builds the application's docs source — the content tree,
its theme, and the built frontend directory declared in its `site.toml` — into
the complete static site: the index, every entry, section and tag page, the A–Z
lexicon, stats when the theme supplies a stats template, a 404,
`search-index.json`, `graph.json`, the theme and project frontend assets, and a
standalone redirect stub at each retired route. The pipeline is a mechanism, not
a directory convention: `docs/wiki/content` and `dist/wiki` are only defaults;
`--dir`, `--theme`, `--assets`, and `--out` accept any paths, and `docs/man` is
never read or written by it (`docs/man` stays exclusively `hex gen man` output):

```bash
hex gen docs
```

```text
→ dist/wiki
```

Unlike `man` and `lua`, this artifact is never committed: it is build output
under the app's `dist/` tree. The directory is replaced only after a successful
build, an existing asset directory (`dist/wiki/assets` by default, or the
content `site.toml` `asset_prefix` subtree) is preserved, and stale pages from
an earlier run never survive. See [[Build and style a docs site]] for the
source and frontend layout; `hex make docs` scaffolds that source tree and the
`just docs-*` recipes.

With `--serve` the same source resolves through the same unified docs profile
(`sitecfg.ResolveProfile`) and boots a dedicated site application — config,
search, site, and web providers, plus `mcp` with `--mcp` — serving the rendered
site on `--addr` until interrupted. Markdown options, frontmatter rules, theme,
assets and prefix, `site.toml` search/redirect settings, hooks, and Lua
blocks/scripts therefore agree between export and preview:

```bash
hex gen docs --serve
hex gen docs --serve --watch
```

`--watch` polls the profile source roots and rebuilds after a quiet period; each
rebuild is swapped in behind the running routes, so in-flight requests finish
against the page they started with. A broken edit is logged as an error and the
previous site keeps serving. `--dev` turns watching on unless `--watch=false`
is passed. The preview writes no artifact, so `--out` is ignored. Assets are
always served revalidating (no-cache) because their URLs are not content-hashed
yet. The serve-only flags — `--watch`, `--addr`, `--dev`, `--mcp` — fail with
`error: gen docs: --watch requires --serve` when passed without `--serve`.

Live rebuilds poll the profile source roots — the content tree (pages,
`site.toml`, and colocated `.lua` pipeline scripts), the theme's templates and
assets (including `.lua`/`.tl`/`.fnl` theme template scripts), and the project
frontend — comparing mtimes and sizes every 500ms. An edit
starts a rebuild only after 300ms of quiet, so an editor save burst coalesces
into one rebuild; a burst that never goes quiet still rebuilds at least every
two seconds. Each reload re-resolves the docs profile, so section discovery,
layout, `[markdown]`/`[search]` overrides, asset prefix, theme/assets, and
script changes apply without a restart, and in-flight requests finish against
the snapshot they started with. With `--verbose` (or `--log-level info`), the
startup line describes the resolved site, requests are logged, and each rebuild
logs the number of changed files and the resulting entry count; the default log
level is silent. With `--mcp` the preview also exposes the site's four read-only
tools at `/mcp` (see [[MCP]]).

The docs profile applies hooks and `:::name` blocks on both paths. A standalone
`gen docs` or preview build constructs a fresh hook registry and loads Lua
scripts from the profile script source, which defaults to the content source FS
— so a script in the content tree applies to exported and previewed output.
This is exposed in code through `gen.DocsOptions`'s `Source`, `Hooks`, `Blocks`,
and `Scripts` fields; the app-kernel provider path freezes its own registry at
Boot. See [[Site hooks]] for the catalogue and [[Build and style a docs site]]
for a worked script.

`gen docs` is hidden on the `hex` CLI like the rest of the group, where it reads
this repository's `docs/wiki/content`. An application opts in by mounting the
group with `gen.Options{Docs: &gen.DocsOptions{…}}`; with no `DocsOptions` the
subcommand is not mounted, so an app that only generates stubs keeps its
narrow command tree. All paths resolve against the working directory, and
nothing is embedded in the binary: run it from the application root, and an
installed `hex` reads the app's docs source where it is invoked. `--dir` is the
same override for either mode, which is how a docs-only project (like
`examples/wiki`) builds with the CLI rather than an app of its own. Inside a
hex project, `hex make docs` writes the default source at
`docs/wiki/{content,theme,resources}` plus the frontend config, so this command
needs no flags there. The defaults are conventions for that scaffold, not
pipeline rules; the same command accepts any content directory, theme, asset
directory, and output path. A separate script source is a library option
(`gen.DocsOptions.Scripts` or `sitecfg.ProfileOptions.Scripts`), while scripts
colocated in the content tree follow `--dir`.

The retired `hex site build` and `hex site serve` commands map onto this one
with no alias: `--dir` takes the old positional `[dir]` argument, `--out` keeps
its meaning, and every preview flag kept its name. [[hex publish]] records the
migration table. `hex/site` remains the library and provider behind the
command.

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
direction (`decision-22` in `.backlog/decisions/`), not current behaviour — until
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
module — whose stub is a brand-new, untracked file — is caught too. It also
runs `go run ./gen/framework/cmd/luacheck`, which fails naming any tracked
`<pkg>/lua/*.d.tl` with no `gen.Entry` Target in `gen/framework/catalog.go` —
an orphan left after a catalogue entry or Target changes, which regeneration
leaves untouched. When either fails, run the matching generator or remove the
orphan, review the diff, and commit it with the code change that caused it.
CI's docs job runs the same checks inline; there is no separate drift check to
remember.

## Where to go next

- [[Artifact generation]] — the `hex/gen` package API and framework catalogue.
- [[CLI]] — the tree these pages are generated from.
- [[hex publish]] — config publishing, repl/run, and the retired `hex site`
  commands.
- [[hex make]] — `make lua` and the app catalogue wiring.
- [[Lua bindings]] — descriptors, stubs, and the `(value, err)` convention.
- [[Lua plugins]] — repo-local commands, including how they show up in `gen man`.
- [[Releasing hex]] — where the manpages and stubs sit in a release.
