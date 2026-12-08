---
title: REPL
summary: "The interactive Teal, Lua, and Fennel console every scaffolded app ships: modes, installed modules, history, completion, and embedding."
aliases: [repl console, console, interactive shell, tinker, iex]
tags: [reference, lua, repl]
verified_until: 2027-06-08
infobox:
  package: "`hex/lua/repl`"
  command: "`<app> repl`"
  related: "[[Lua bindings]]"
---

# REPL

Every scaffolded hex app ships a `<app> repl` command: the Tinker / Rails console
/ Phoenix IEx analogue of a hex application. It evaluates input against the app's
shared `hex/lua` environment, so every module a provider installed — the
foundational four, the database if the app has one, your own domain modules — is
reachable at the prompt. In Teal mode each installed module is already a typed
global; in Lua and Fennel mode `require("db")` returns the same table.

```bash
myapp repl --mode teal
```

```text
myapp repl — teal mode. Ctrl+D or "exit" to quit.
note: framework modules (db, cache, config, log, env, events, queue) are typed globals.
      Your own vars need `global x: T = v` to persist across lines (locals die with the chunk).
      Pass `--mode lua` for looser Lua semantics.
myapp(tl)> global n: integer = 3
myapp(tl)> print(n)
3
```

Exit with Ctrl+D or one of `exit`, `quit`, `.exit`, `.quit`. The banner is the
only startup output; it names the mode you launched in.

## Modes

The REPL runs one of three languages. The prompt tag and color tell you which one
the next line evaluates as.

| Mode | Prompt | Select with | What it gives you |
|------|--------|-------------|-------------------|
| Teal | `app(tl)>` | `--mode teal`, or the default | Static type-checking against the Teal stubs each installed module registers. Type errors surface before the line runs. |
| Lua | `app(lua)>` | `--mode lua` | Plain Lua semantics: implicit globals, no type-checker. Use it for quick prototypes that fight Teal's strictness. |
| Fennel | `app(fnl)>` | `--mode fennel` | The Lisp-flavoured Lua dialect: macros, pattern matching, tail-call optimization. It compiles to Lua, so every module works the same way. |

Mode resolution, highest precedence first:

1. the `--mode` flag (`teal` / `tl`, `lua`, `fennel` / `fnl`);
2. `mode` in the `repl` config namespace — `config/repl.toml` in a scaffold;
3. Teal, the framework default.

The scaffolded `config/repl.toml` carries a starter `mode` value; whichever value
the file holds is the app's default, so check it before assuming Teal. Delete the
key to fall back to the framework default.

```toml
# config/repl.toml
mode = "lua"   # "teal" | "lua" | "fennel"
```

### Switching modes at the prompt

At an **empty prompt**, a single key swaps the language without restarting the
REPL:

| Key | Effect |
|-----|--------|
| `t` | switch to Teal |
| `l` | switch to Lua |
| `f` | switch to Fennel |
| Backspace | return to the mode you launched with |

The activator only fires when the input line is empty, so typing `l` mid-word
inserts an `l`. The prompt color changes immediately, so you can see which
language the next line runs.

The three modes share one environment. A value you reassign in Lua mode is
visible from Teal mode, and framework modules stay installed in all three:

> [!NOTE]
> Teal's type table and Lua's runtime globals are two views of the same
> environment. A Lua-mode assignment can replace a Teal-declared value with
> another type; Teal still enforces the declared type on the next Teal
> assignment. This is the same trade-off TypeScript makes with plain
> JavaScript. Redeclare the type in Teal (`global foo: integer = 21`) when you
> mean to widen it, or stay in Lua mode for free-form exploration.

## Installed modules

Modules come from providers, not from the REPL. A module is available at the
prompt exactly when its provider was registered and found the shared `lua`
environment.

| Module | Installed by |
|--------|--------------|
| `config`, `env`, `events`, `log` | `hex/lua/provider` — always available |
| `db` | `hex/db/provider` |
| `cache` | `hex/cache/provider` |
| `queue` | `hex/queue/provider` |
| `policy` | `hex/policy/provider` — read-only |
| `disk` | `hex/disk/provider` |
| `i18n` | `hex/i18n/provider` |
| `ai` | `hex/ai/lua/provider` |
| `search` | `hex/search/lua/provider` |
| `site` | `hex/site/lua/provider` |

`hex init` wires the installer for each component you select (`--db`, `--cache`,
`--queue`, `--policy`, `--i18n`, `--ai`); `disk`, `search`, and `site` installers
are registered by hand. A module installed through a descriptor, or one that calls
`Environment.SetType`, is pre-declared as a typed global in Teal mode, so
`db.query("…")` type-checks on the first line without a `require`. The `policy`
module only reads decisions and roles; mutation stays Go-side on the enforcer.
The module surface is in `hex(3)` (`man hex 3`); how a module's functions are
built and documented is on [[Lua bindings]].

## Persistent state across lines

Teal uses standard Lua chunk semantics: each REPL line is its own chunk, so
**locals die at the end of their line**.

```lua
myapp(tl)> local n = 3
myapp(tl)> print(n)
error: <repl>:1: type error: unknown variable: n
hint: prefix with `global` to declare, e.g. `global foo: number = 12`
```

Two ways to persist a value:

```lua
-- 1. Declare a Teal global.
myapp(tl)> global rows = db.query("SELECT id FROM users")
myapp(tl)> print(#rows)

-- 2. Keep the work on one line.
myapp(tl)> print(#db.query("SELECT id FROM users"))
```

Framework modules are already globals, so `db.query`, `cache.get`, and friends
work on any line without a declaration. Lua mode has no such rule: an
unqualified assignment is a global.

## Adding your own modules

`app/provider/repl_bindings.go` is where a scaffold exposes domain services to
the REPL. Register the Teal stub with `Environment.SetType` and the runtime
module with `Environment.PreloadModule`:

```go
env.SetType("users", `
	local record User
		id: integer
		email: string
	end
	local record users
		count: function(): (integer, string)
	end
	return users
`)

env.PreloadModule("users", func(L *glua.LState) int {
	mod := L.SetFuncs(L.NewTable(), map[string]glua.LGFunction{
		"count": func(L *glua.LState) int {
			n, err := usersService.Count(context.Background())
			if err != nil {
				L.Push(glua.LNil)
				L.Push(glua.LString(err.Error()))
				return 2
			}

			L.Push(glua.LNumber(n))
			L.Push(glua.LNil)
			return 2
		},
	})

	L.Push(mod)

	return 1
})
```

`SetType` is optional but strongly recommended: without a stub, Teal errors on
`require("users")` and the reader has to drop to `--mode lua`. Add the bindings
above the `// hex:repl` marker in that file by hand. For a module with a generated
Teal stub and a `hex(3)` entry, use the descriptor flow on [[Lua bindings]]
instead.

## History

Interactive sessions persist their input between runs through `os.UserConfigDir`:

| OS | Path |
|----|------|
| Linux | `$XDG_CONFIG_HOME/<app>/repl-history`, or `~/.config/<app>/repl-history` |
| macOS | `~/Library/Application Support/<app>/repl-history` |
| Windows | `%AppData%\<app>\repl-history` |

Writes are atomic (temp file plus rename), so a crash mid-write cannot truncate
the file. Load and save failures are silent: a first run has no file, and lost
history should not block the console. Up and Down walk the history like any
other REPL. The on-disk format stores one item per line.

Hosts that drive the console behind their own UI can persist the same file with
`repl.LoadHistory(appName)` and `repl.SaveHistory(appName, lines)`.

## Tab completion

Tab completes the identifier at the cursor by inspecting the live Lua state's
globals table.

```text
myapp(tl)> pri<TAB>            → print
myapp(tl)> db.q<TAB>           → db.query
myapp(tl)> db.q<TAB><TAB>      → db.query_one  (cycles)
```

- **Bare identifier** — walks `_G` and offers every global with that prefix:
  framework modules and your own globals.
- **Member access** (`receiver.prefix`) — walks into the receiver's table and
  offers its matching keys. Chained access (`obj.a.b<TAB>`) works.
- **Names starting with `_`** are hidden, the Lua convention for internals.
- **Tab** cycles forward, **Shift-Tab** cycles backward, and any other keystroke
  breaks the cycle so the next Tab starts fresh.

Completion is runtime introspection, not a parser: only globals and their table
members are candidates, so a chunk-local `local x = …` never appears.

## Multi-line input

Pressing Enter on syntactically incomplete input switches to a continuation
prompt and buffers the next line onto the current one:

```text
myapp(tl)> function greet(name: string)
myapp(tl).   print("hi " .. name)
myapp(tl). end
myapp(tl)> greet("world")
hi world
```

Incomplete-input detection is heuristic: the REPL checks the parser error for
characteristic patterns (Teal's "to close construct" and unclosed brackets, Lua's
"at EOF"). A genuine syntax error on complete input still surfaces immediately.

Ctrl+C during continuation aborts the pending buffer and drops back to the main
prompt, following the Python REPL convention. Ctrl+C on an empty first line
quits.

## Embedding the REPL

The package is usable without the CLI. Construct a REPL over your own
environment:

```go
console, err := repl.NewConsole(env, repl.ModeTeal)
if err != nil {
	return err
}

defer console.Close()

if _, _, err := console.Eval("db.query('SELECT 1')"); err != nil {
	return err
}
```

- `repl.NewConsole(env, mode)` builds a persistent console; `Console.Eval`
  evaluates one line and reports whether the input needs a continuation.
- `repl.Eval(env, mode, line)` is the same evaluation without a console, for
  one-shot use.
- `repl.Run(repl.Options{...})` drives the full terminal UI: banner, history,
  completion, and mode switching. It wires `In`/`Out`/`ErrOut`, `AppName` (the
  prompt prefix), and an optional `Banner`. A nil `Env` gets a bare, private Lua
  environment; a scaffold passes its booted app environment instead, which is
  what makes its installed modules reachable.

## Production caveat

When the app's environment is Production, the REPL prints one extra banner line:

```text
⚠  connected to PRODUCTION — writes are real.
```

That is the only guardrail. There is no dry-run mode: every write is a real
write against the live database, cache, or queue. Prefer a read replica, or a
lower environment, when you only need to look.

## Limitations

- No Ctrl+R reverse history search.
- No syntax highlighting at the prompt.
- No fuzzy completion: Tab matches by prefix only.
- No dot-commands (`.help`, `.mode`, `.env`, `.reset`) — `exit`/`quit` and their
  `.exit`/`.quit` forms are the only directives.
- Events and queues are emit/publish-only from Lua. Subscribing still happens in
  Go, because callbacks into a Lua state need serialisation work that the
  runtime does not do yet.
