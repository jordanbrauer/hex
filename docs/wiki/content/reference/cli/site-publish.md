---
title: hex site and publish
summary: "Serve or statically export a markdown documentation site, copy framework provider configs into a project, and the two framework commands the CLI mounts: repl and run."
aliases: [hex site, hex publish, site serve and build, publishing configs]
tags: [reference, cli]
verified_until: 2027-06-08
infobox:
  command: "`hex site serve|build`, `hex publish`"
  related: "[[CLI]], [[Site engine]], [[Site rendering and themes]], [[Configuration]], [[REPL]]"
---

# hex site and publish

A handful of commands exist outside the scaffold/edit loop: `hex site` serves or
exports a documentation site, `hex publish` copies a framework provider's config
defaults into a project, and the framework providers mount `repl` and `run` on
the same tree. Only `publish` writes into the project, and it writes config
files, never Go.

`hex site` builds on the same engine this documentation site uses — see
[[Site engine]] for the model, the routes, and the output files. This page is
about the commands: flags, resolution order, and what each reads and writes.

## `hex site serve`

```text
hex site serve [dir] [flags]

--addr string     listen address (default ":8080")
--title string    site title
--theme string    theme directory
--assets string   built frontend directory served under /assets/
--dev             disable asset hashing and caching
--watch           rebuild on content changes (default: on with --dev)
--mcp             expose the site's read-only MCP tools on /mcp
```

Reads a markdown tree from `dir` (`content` by default), resolves sections and
layout, boots a dedicated site kernel, and serves in the foreground until you
stop it:

```bash
hex site serve docs/wiki/content --addr :8080
```

From a second terminal, any entry answers:

```bash
curl -s -o /dev/null -w '%{http_code}\n' http://localhost:8080/reference/app
```

```text
200
```

The command does not use the CLI's own kernel: it registers config, search,
MCP (with `--mcp`), site, and web providers, in that order, so the rest of the
CLI stays a plain scaffolder. The order is load-bearing — search must exist
before site mounts its routes, MCP before site registers its tools, and web last
so no request arrives before the site is mounted. It prints nothing on a
successful start; the routes and outputs table in [[Site engine]] lists what it
serves.

`--dev` turns hashing and caching off for asset work. `--watch` polls the
markdown tree and rebuilds after a quiet period; an edit that breaks
frontmatter is logged and the previous site keeps serving. Watching covers
markdown only — `site.toml`, the theme, and the assets directory are resolved
once at startup, so moving them needs a restart. `--mcp` mounts the site's four
read-only tools (`search_wiki`, `get_entry`, `list_sections`, `list_tags`) at
`/mcp`; without it no MCP endpoint exists.

### How theme and assets resolve

`serve` and `build` share one resolution rule, so a project that previews
correctly exports correctly. Highest precedence first:

1. the flag (`--theme`, `--assets`);
2. the key in the content tree's `site.toml`, relative to the content directory;
3. the conventional sibling layout: `<dir>/theme` then `<dir>/../theme`, and
   `<dir>/../public` then `<dir>/public`.

A project with no theme anywhere is an error. A project with no built frontend
is not: only the theme's own files are served, so URLs naming frontend files
404. When both exist, the theme's files are the fallback layer, so the project
frontend overrides a same-named theme file in `serve` and `build` alike. The
theme contract itself is [[Site rendering and themes]].

## `hex site build`

```text
hex site build [dir] [flags]

--out string      output directory, replaced after a successful build (default "dist")
--title string    site title
--theme string    theme directory
--assets string   built frontend directory copied into out/assets
```

Renders the same pages `serve` does into static files and prints nothing on
success:

```bash
hex site build docs/wiki/content --out dist/wiki
ls dist/wiki
```

```text
404.html
assets
concepts
graph.json
guides
index.html
lexicon
operations
reference
search
search-index.json
start
stats
tag
tags
```

`--out` is replaced only after a successful build: pages render into a
temporary tree and are swapped in, so nothing stale survives and a failed
build leaves the previous artifact untouched. An existing `out/assets`
directory is preserved, which is what lets the docs frontend build straight
into `dist/wiki/assets` with no separate intermediate. Pages use root-relative
links, which is why the result has to be hosted at a domain root. The per-entry
and per-section layout, the `search-index.json` payload, and `graph.json` are
documented in [[Site engine]].

The repository's own site is built this way by `just docs-site`: it builds the
frontend with pnpm, builds `./hex`, runs `hex site build docs/wiki/content --out
dist/wiki`, then asserts the promised files exist. `just docs` serves the same
tree with `--dev`.

## `hex publish`

```text
hex publish [component] [flags]

--all     publish every framework component
--force   overwrite files already published
```

Each framework provider ships its default config in an embedded `Configs()`
filesystem. `publish` copies one component's files into the project's `config/`
directory, unchanged, so you can read and edit them:

```bash
hex publish web
```

Publishing is not required to configure anything — the framework's embedded
defaults stay in the config sources as a fallback, and a missing key resolves to
the framework value ([[Configuration]]). Publishing is for discovery and for
editing a full file.

| Component | Files |
|---|---|
| `log` | `config/log.toml` |
| `db` | `config/database.toml` |
| `cache` | `config/cache.toml` |
| `web` | `config/server.toml` |
| `telemetry` | `config/telemetry.toml` |

An existing file is never overwritten by default:

```bash
hex publish web
```

```text
error: publish web: refusing to overwrite /path/to/config/server.toml (use --force)
```

```bash
hex publish web --force
```

```text
→ /path/to/config/server.toml
```

`--all` publishes every component; components that ship nothing report a
`skip`, and `--all` cannot be combined with a component name. Passing neither a
component nor `--all` fails with `error: supply a component name or pass --all`.
An unknown name fails before writing and lists the valid ones:

```text
error: unknown component "nope" (known: cache, db, log, telemetry, web)
```

`publish` requires a project — it walks up to `go.mod` to find `config/` — and
supports the shared `--dry-run`/`--format json` pair:

```bash
hex publish --all --dry-run
```

```text
would create /path/to/config/cache.toml
would skip /path/to/config/database.toml (exists; use --force)
would skip /path/to/config/log.toml (exists; use --force)
would create /path/to/config/telemetry.toml
would skip /path/to/config/server.toml (exists; use --force)
```

## `repl` and `run`

`hex/lua/provider` ships two commands, which the CLI mounts and every scaffolded
app gets under its own binary name:

| Command | Reads | Writes |
|---|---|---|
| `hex repl` | stdin; `--mode` (the standalone CLI has no config store, so no `repl.mode`); the kernel's Lua modules | The history file under the OS config directory (`<app>/repl-history`). |
| `hex run [file]` | A script file, `--code`/`-c`, or stdin (`-`), in Lua, Teal, or Fennel; `--lang` forces the language for inline or stdin source | Nothing; `--check` validates without executing. |

Neither touches a project's source tree. Their language, module, and failure
semantics belong to [[REPL]] and [[Lua runtime]]; `hex run` inherits the same
`(value, err)` conventions as any [[Lua bindings|binding]]. Inside a
scaffolded app the same commands run against that app's configured kernel, so
`repl.mode` and every provider-installed module do apply there.

## Where to go next

- [[Site engine]] — entries, sections, wikilinks, search, graph, and the routes
  these commands serve.
- [[Site rendering and themes]] — the theme contract both commands share.
- [[Build and style a docs site]] — the end-to-end walkthrough that uses these
  commands on a scratch project.
- [[Configuration]] — why published configs are a fallback, not a requirement.
- [[MCP]] — the tools `hex site serve --mcp` exposes.
- [[REPL]] and [[Lua runtime]] — the two framework commands above.
