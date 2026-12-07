---
name: regen-manpages
description: Regenerate hex manpages and fix man-check drift. Use when the lint/CI docs job fails with stale manpage markdown, or after changing the cmd/hex cobra command tree, flags, help text, or Teal type stubs.
---

# Regenerate hex manpages

## Layout

- `docs/man/hex.1.md` — CLI reference, **generated** from the cobra
  command tree.
- `docs/man/hex.3.md` — Lua API reference, **generated** from the Teal
  `.d.tl` type stubs.
- `docs/man/hex.5.md`, `docs/man/hex.7.md` — **hand-authored** markdown;
  edit these directly.
- `man/` — rendered roff, **gitignored** (pandoc output varies by
  version, so it is never committed).

## When regeneration is needed

Any change to: cobra commands/flags/help in `cmd/hex/app/command/**`,
each command's embedded `long.md`/`example.sh`, or the Teal stubs that
feed hex.3. The CI `docs` job and `just lint` both run `man-check`, which
fails with "Generated manpage markdown is stale" when the committed
markdown no longer matches what the generator produces.

## Fix

```sh
go run ./cmd/hex gen man   # regenerates docs/man/hex.{1,3}.md
git diff -- docs/man       # review, then commit the result
```

`just man` does the same plus renders roff into `man/` via pandoc for
local inspection — the roff is not committed.

## Gotchas

- Never hand-edit `docs/man/hex.1.md` or `hex.3.md`; the next
  `gen man` run overwrites your edit and the drift check fails again.
  Fix the source (command help text or Teal stubs) instead.
- hex.3 renders from the same Lua module descriptors as the Teal stubs
  (`<pkg>/lua/<module>.d.tl`), not from the committed files. When hex.3
  drift traces to a stub, run `just lua` first (or
  `go run ./cmd/hex gen lua`), then `gen man` — `lua-check` guards the
  same files one step earlier.
- The generators are the hidden `hex gen man` and `hex gen lua` commands
  (the `hex/gen` package, mounted in `cmd/hex/app/command/root.go`), which
  is why the fix always goes through `go run ./cmd/hex` — no separate
  tool.
