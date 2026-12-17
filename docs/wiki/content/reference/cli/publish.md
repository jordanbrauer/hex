---
title: hex publish
summary: "Copy framework provider configs into a project with hex publish, use the framework commands the CLI mounts (repl and run), and where the retired hex site commands went."
aliases: [hex publish, hex site, hex site and publish, site serve and build, publishing configs]
tags: [reference, cli]
verified_until: 2027-06-08
infobox:
  command: "`hex publish`, `hex repl`, `hex run`"
  related: "[[CLI]], [[hex gen]], [[Site engine]], [[Configuration]], [[REPL]]"
---

# hex publish

A handful of commands exist outside the scaffold/edit loop: `hex publish`
copies a framework provider's config defaults into a project, and the
framework providers mount `repl` and `run` on the same tree. Only `publish`
writes into the project, and it writes config files, never Go.

Documentation sites are no longer a top-level CLI group. `hex gen docs` builds
or serves an app's docs source and is documented in [[hex gen]]; the `hex/site`
packages remain the library and provider for apps that embed a site.

## Retired: `hex site serve` and `hex site build`

The generic `hex site` group was removed with no alias. The same engine, layout
resolution, and static export now run through the app-facing `gen docs`
command, so hex's CLI has one docs entry point (hidden on `hex` itself) and a
scaffolded app can mount the same command for its own project:

| Retired | Replacement |
|---|---|
| `hex site build [dir] --out X` | `hex gen docs --dir [dir] --out X` |
| `hex site build` (defaults) | `hex gen docs` (`docs/wiki/content` → `dist/wiki`) |
| `hex site serve [dir]` | `hex gen docs --dir [dir] --serve` |
| `hex site serve [dir] --dev` | `hex gen docs --dir [dir] --serve --dev` |
| `hex site serve [dir] --watch` | `hex gen docs --dir [dir] --serve --watch` |
| `hex site serve --addr`, `--mcp` | `hex gen docs --serve --addr`, `--serve --mcp` |
| `hex site serve --theme`, `--assets`, `--title` | `hex gen docs --serve --theme`, `--assets`, `--title` |

The preview flags exist only with `--serve`: `hex gen docs --watch` fails with
`error: gen docs: --watch requires --serve`. `--out` is ignored in serve
mode, which writes no files. `hex/site` remains importable — the
retirement is CLI surface only.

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

Two framework providers ship the interactive and scripted commands, which the
CLI mounts and every scaffolded app gets under its own binary name:

| Command | Provider | Reads | Writes |
|---|---|---|---|
| `hex repl` | `hex/repl/provider` (`replprovider.Command(app)`) | stdin; `--mode` (the standalone CLI has no config store, so no `repl.mode`); the kernel's Lua modules | The history file under the OS config directory (`<app>/repl-history`) on an interactive TTY session. |
| `hex run [file]` | `hex/lua/provider` (`luaprovider.RunCommand(app)`) | A script file, `--code`/`-c`, or stdin (`-`), in Lua, Teal, or Fennel; `--lang` forces the language for inline or stdin source | Nothing; `--check` validates without executing. |

Neither touches a project's source tree. The REPL component, colon commands,
HUD, browser, and hook surface belong to [[REPL]] and [[REPL Lua hooks]];
`hex run` and the non-TTY scripted REPL loop use the evaluation semantics on
[[Lua runtime]] and inherit the same `(value, err)` conventions as any
[[Lua bindings|binding]]. Inside a scaffolded app the same commands run against
that app's configured kernel, so `repl.mode` and every provider-installed module
do apply there.

## Where to go next

- [[hex gen]] — `gen docs` builds the artifact and `--serve` previews it.
- [[Site engine]] — entries, sections, wikilinks, search, graph, and the routes
  the preview serves.
- [[Site rendering and themes]] — the theme contract the preview and artifact
  share.
- [[Build and style a docs site]] — the end-to-end walkthrough that uses these
  commands on a scratch project.
- [[Configuration]] — why published configs are a fallback, not a requirement.
- [[MCP]] — the tools `hex gen docs --serve --mcp` exposes.
- [[REPL]], [[REPL Lua hooks]], and [[Lua runtime]] — the two framework
  commands above.
