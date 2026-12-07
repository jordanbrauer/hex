Scaffold a decision-18 Lua binding package for an existing hex package at
`<package>/lua`.

The generated module is Cobra-shaped: `module.go` exports
`New(bindings) *lua.Module`, private handlers use the shared `(value, err)`
convention, and module metadata lives in real embedded files (`module.md`,
`docs/<func>.md`). The scaffold starts with one documented example function,
`greet`, that shows typed arguments and a typed options table decoded with
`Call.OptDecode`.

Teal stubs are generated, never hand-written: the module must be added to the
hex CLI's framework catalogue (`gen/framework`) first — a manual framework
step, because the scaffolder never edits the catalogue — and then
`hex gen lua` writes the stub at its catalogued target, normally
`<package>/lua/<module>.d.tl`. In the hex repository `just lua` wraps that
command and `just lua-check` fails on drift. A placeholder stub carrying the
example function's signature is scaffolded so the package builds and Teal
type-checks before that step.

With `--provider`, the command also writes `<package>/lua/provider` — the
module installed in `Register`, a silent no-op when no shared lua environment
is bound — and registers it above `// hex:providers` in `app/boot.go`. When the
marker is missing it prints the import and registration snippet instead of
editing arbitrary Go.

Before writing anything, `--provider` preflights `app/boot.go`: a file that
carries the marker but cannot take the wiring — a single-line `import` with no
import block, or the marker above a one-line `func Boot(...) error { ... }` — is
rejected with an error and the run stops with nothing written, so no partial
scaffold is left behind. Reshape `Boot` into the multi-line `Register(...)` form
`hex init` scaffolds (or register the provider by hand) and rerun. `--dry-run`
runs the same preflight and reports the same rejection without touching disk.
