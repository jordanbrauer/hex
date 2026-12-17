# bare-hex-app — the structural floor of a hex app

The smallest useful hex application: `main.go` and `app/` only — no
config, no migrations, no docs, no dev tooling, no empty placeholder
directories. If you want to see exactly what the framework needs before
you add anything, start here.

What it demonstrates:

- `hex.New()` plus `app.Bootstrap` — the Register → Boot lifecycle in
  about twenty lines, with `kernel.Shutdown` deferred from `main`.
- Two providers: `app/provider.Lua()` binds the shared
  `*hex/lua.Environment` as `"lua"`, and `app/provider.Repl()` wraps
  `hex/repl/provider` to wire the first-class REPL surface and hook scope.
- The commands every hex app gets for free: `run` (from `luaprovider`), `repl`
  (from `replprovider`), and `version` (backed by `app/build`, a re-export of
  `hex/build` metadata set via `-ldflags`).
- The `// hex:providers` and `// hex:commands` markers left in place, so
  `hex make provider` and `hex make command` have somewhere to wire new
  code.

## Run

```sh
cd examples/bare-hex-app

go run . version          # build metadata
go run . repl             # container-aware Teal/Lua/Fennel REPL
go run . run -c 'print("hi from Lua")'
```

`go run . run <file>` executes a `.lua`, `.tl`, or `.fnl` script against
the same shared environment the REPL uses. This example has no `serve`
command — there is no web provider and no listener.

The module `replace`s `github.com/jordanbrauer/hex` with `../..`, so it
tracks the framework checkout you are in. From the repository root,
`just examples` builds, vets, and tests it along with the other example
modules.
