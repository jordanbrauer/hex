---
title: CLI
summary: "The hex command tree: groups, global flags, help and version, hidden commands, repo-local plugin commands, and how the CLI reports errors and exits."
aliases: [hex cli, command line interface, command tree, global flags, hex command]
tags: [reference, cli]
verified_until: 2027-06-08
infobox:
  command: "`hex`"
  package: "`hex/cli`"
  related: "[[hex init]], [[hex make]], [[hex gen]], [[hex publish]], [[Lua plugins]], [[Model CLI projection]]"
---

# CLI

`hex` is the scaffolding CLI for the hex framework, and one module
(`github.com/jordanbrauer/hex/cmd/hex`) is the whole binary: the same process
scaffolds projects, generates code, publishes framework configs, and builds or
previews a [[Site engine|documentation site]] through `hex gen docs`. There
is no plugin daemon and no network call at startup.

The command tree is built with Cobra through `hex/cli`, exactly the way
`hex init` wires a scaffolded app's tree. That is deliberate: what you learn
here applies to your own app's binary, which gets its root command from the
same `cli.Root` and mounts framework commands ([[REPL|repl]], `run`, `serve`)
from the same providers.

This page is the map. Each visible group has its own page — [[hex init]],
[[hex make]], [[hex gen]], [[hex publish]] — and the generated manpages
carry the same content in `man` form for every visible command (the hidden
`gen` group is excluded; see [[hex gen]]).

## When to use it

- To find the command that does a job before reaching for its flags.
- To script hex: every generator except `hex make frontend` honors
  `--dry-run` and `--format json`, and the exit code is stable.
- To make the CLI an extension point: a repository can add its own `hex`
  subcommands with [[Lua plugins|.hex/command plugins]] and no Go code.

Do not expect the CLI to be your application's CLI. `hex` scaffolds and edits
projects; the project's own binary (`go run . serve`, `myapp repl`) runs them.
An application can project its model actions into its own Cobra tree with
`hex/model/cli` (package `modelcli`) alongside hand-written commands and
`.hex/command` Lua plugins; see [[Model CLI projection]].

## The command tree

| Command | Kind | What it does | Page |
|---|---|---|---|
| `hex init [name]` | scaffolder | Creates a complete hex project. | [[hex init]] |
| `hex make <generator>` | scaffolder | Adds code and wires it into an existing project. | [[hex make]] |
| `hex publish [component]` | scaffolder | Copies a framework provider's config files into `config/`. | [[hex publish]] |
| `hex gen man \| lua \| docs` | tool (hidden) | Regenerates manpages and Teal stubs, and builds or serves the docs site artifact. | [[hex gen]] |
| `hex repl` | framework | Interactive Teal/Lua/Fennel console component against the CLI's kernel. | [[REPL]] |
| `hex run [file]` | framework | Runs a Lua/Teal/Fennel script against the CLI's kernel. | [[Lua runtime]] |
| `hex help [command]` | Cobra | Prints help for the tree or one command. | — |
| `hex completion <shell>` | Cobra (hidden) | Emits a shell completion script. | — |
| `hex <plugin>` | plugin | A command discovered in `.hex/command/`. | [[Lua plugins]] |

`repl` and `run` are framework-provided. `hex/repl/provider` ships the
first-class `repl` command (`replprovider.Command(app)`), while
`hex/lua/provider` ships the scripted `run` command
(`luaprovider.RunCommand(app)`). Generated apps register `provider.Repl()` last
in `app/boot.go` and mount `replprovider.Command(app)` explicitly in
`app/command/root.go`; there is no `ReplCommand` in `hex/lua/provider` any more.
`hex run --check` validates a script's syntax/types without executing it, and
`hex repl --mode teal|lua|fennel` overrides the configured mode for one session
(the help lists `teal (tl)`, `lua` and `fennel (fnl)`; an unknown value is
ignored, so the next source in the precedence chain — the configured mode, then
Teal — wins). Inside the interactive REPL, switch modes with the colon command
`:mode <teal|tl|lua|fennel|fnl>`; see [[REPL]].

`gen` is hidden from `hex --help` because it regenerates this repository's own
artifacts; `completion` is hidden by Cobra's default. Both still run when
named, and both are excluded from the generated manpage — a hidden group's
subcommands are skipped with it. `gen man` and `gen lua` write committed
sources; `gen docs` writes the `dist/wiki` build artifact, and
`gen docs --serve` previews the same source live.

The CLI's own kernel registers only the Lua, REPL, and generator providers — no
config store, no database. So `hex repl` has no `repl.mode` to read and starts in
Teal unless you pass `--mode`; a scaffolded app, which does register a config
store, follows `config/repl.toml`.

## Global flags

`hex/cli` installs three persistent flags on the root; every subcommand accepts
them.

| Flag | Short | Meaning |
|---|---|---|
| `--env` | `-e` | Overrides the environment for this command. |
| `--log-level` | | Log level: `debug`, `info`, `warn`, `error`, `fatal`. |
| `--verbose` | `-v` | Shortcut for `--log-level=debug`; wins over `--log-level`. |

`--log-level` and `--verbose` are applied by the root `PersistentPreRunE`
before the command runs, so they affect everything the command logs. An
unparseable level fails the run:

```bash
hex --log-level verbose make provider payments
```

```text
error: invalid --log-level "verbose": invalid level: "verbose"
```

`--env` is installed for *consumer* apps to interpret — `hex/cli` only defines
and parses it. Neither `hex` nor the app `hex init` scaffolds gives it
behaviour today: there is no per-environment config selection behind the flag.
The detected environment comes from `HEX_ENV` then `APP_ENV` (see
[[Environments]]); config values come from `config/*.toml`.

## Help and version

With no arguments, `hex` prints the root help and exits 0 — it does not
scaffold anything. `hex --help` and `hex help make` print the same text Cobra
derives from the live tree.

```bash
hex --help
```

```text
hex is the scaffolding CLI for the hex Go framework.
Create new projects with `hex init` and add code with `hex make`.

Usage:
  hex [command]

Available Commands:
  help        Help about any command
  init        Scaffold a new hex project
  make        Generate correctly-placed, correctly-wired code for a hex project
  publish     Copy a framework provider's config files into config/
  repl        Interactive REPL wired to the app container
  run         Run a Lua/Teal/Fennel script against the app container

Flags:
  -e, --env string         override the environment for this command
  -h, --help               help for hex
      --log-level string   log level: debug, info, warn, error, fatal
  -v, --verbose            shortcut for --log-level=debug
      --version            version for hex

Use "hex [command] --help" for more information about a command.
```

`--version` prints the name, the word `version`, and the injected version
string, then exits 0:

```bash
hex --version
```

```text
hex version v0.0.8-alpha.0.20261208155328-947315740fb1
```

A binary built from an unpublished checkout reports a Go pseudo-version like
that one. A release binary reports its tag without the leading `v` —
GoReleaser injects `{{.Version}}`, which has the prefix stripped — so a
Homebrew install and a released archive print the same `0.0.8-alpha` form. The
same value is written into the `go.mod` of every project it scaffolds — see
[[hex init]] for what that means when the commit is not published.

## Plugin commands

At startup the CLI mounts repo-local commands from `.hex/command/`, relative to
the current working directory. Discovery does not walk up to find a project, so
run `hex` from the repository root for plugins to load. A missing
`.hex/command/` is a silent no-op.

Plugins get their own heading in help, and Cobra retitles the built-in list:

```bash
hex --help
```

```text
Plugins:
  hello       Say hello

Additional Commands:
  help        Help about any command
  init        Scaffold a new hex project
  ...
```

A malformed plugin only warns — the built-in commands still run — and a plugin
whose name collides with a built-in or earlier plugin is skipped. The manifest,
the `run.lua`/`run.tl`/`run.fnl` entrypoint, and the plugin runtime's globals
are documented in [[Lua plugins]]; this page only records where the commands
come from.

## Errors and exit codes

The root command silences Cobra's usage dump and its own error printing, then
`cli.Execute` prints a single `error:` line to stderr and returns exit code 1.
Every failure looks the same, whether it is a bad flag, a missing argument, or
a generator refusing to overwrite a file:

```bash
hex nope
```

```text
error: unknown command "nope" for "hex"
```

```bash
hex make provider
```

```text
error: accepts 1 arg(s), received 0
```

| Outcome | Exit code |
|---|---|
| Success, including `--help`, no arguments, and `--version` | `0` |
| Any error returned by a command | `1` |

Generators validate before they write where they can: a bad `--dialect`, an
unknown `--actions` value, an invalid generator name, or a project-less
directory fails with `error: ...` and leaves the tree untouched. A partially
written tree is possible where the failure comes after a write — the frontend
generator's provider-wiring step, and a controller generated without a routes
provider, both documented in [[hex make]].

## Where to go next

- [[hex init]] — scaffold a project, and the version/`--force` traps.
- [[hex make]] — every generator, its files, and the marker contract.
- [[hex gen]] — manpages and Teal stubs, generated versus hand-authored.
- [[hex publish]] — config publishing, repl/run, and the retired site commands.
- [[Install and scaffold your first project]] — the guided path from install to
  a running route.
- [[Lua plugins]] — the `.hex/command` convention behind plugin commands.
