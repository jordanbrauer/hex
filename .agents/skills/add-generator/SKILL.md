---
name: add-generator
description: Add or modify a hex make generator in the scaffolder (cmd/hex). Use when touching blueprints, templates, marker wiring, or the generator domain — covers the Blueprint/WireSpec model, the marker-comment contract, and where tests live.
---

# Add or modify a hex generator

The scaffolder is a hexagonal domain inside `cmd/hex`. Read this before
editing anything under `cmd/hex/domain/generator`,
`cmd/hex/infrastructure/embedfs`, or `cmd/hex/app/command/make`.

## Architecture map

- `cmd/hex/domain/generator/` — pure domain, no I/O:
  - `Blueprint` = `[]FileSpec` (template → target path, both
    `text/template`-rendered) + `[]WireSpec` (file, marker, insertion).
  - `Service` — `Apply`, `RenderFile`, `WireMarker`, `WireBefore`,
    `WireImport`, `PromoteImport`, `PreflightWire`, `Mkdirp`; every mutation
    returns an `Action` record so `--dry-run` and `--json` reporting work
    uniformly. `WireBefore` is the order-sensitive variant: it inserts above a
    bare code line when a registration must precede another (see
    `references/markers.md`).
  - `Repository` — port for blueprint/template lookup.
  - Template funcs: `pascal`, `camel`, `snake`, `pluralise`, …
- `cmd/hex/infrastructure/embedfs/` — the built-in adapter: the
  `blueprints` map in `generator_repository.go` plus `//go:embed`
  `templates/` (and `mantemplates/` for manpages).
- `cmd/hex/app/command/make/<gen>/` — one cobra command package per
  generator, each embedding its own `long.md` (help prose) and
  `example.sh` (usage examples) for agent-legible help.

## Adding a generator

1. Write the template(s) under
   `cmd/hex/infrastructure/embedfs/templates/`.
2. Add a `Blueprint` entry to the `blueprints` map keyed by generator ID —
   Files as `FileSpec{Template, Target}` pairs, wiring as
   `WireSpec{File, Marker, Insertion, Detail}`.
3. Add the cobra command under `app/command/make/<gen>/` with `long.md` +
   `example.sh`, and register it in the make group.
4. **Conditional/multi-target wiring is not modeled by Blueprint** — see
   the comment on the `blueprints` map. `make command --group` and
   `make controller`'s route wiring call `Service` methods directly from
   the command package; follow that pattern rather than bending the
   Blueprint model.
5. Custom generators are CLI-only filesystem entries under
   `.hex/generator/<id>/` (m-26 TASK-274, ADR-0038); the built-in `Repository`
   Store/Delete stay unsupported. See doc-19/ADR-0038 before touching discovery.

## Marker contract

Wiring is marker-driven — see `references/markers.md` for the marker
list and the exact matching rules. The short version: the marker must be
the first non-whitespace token on its own line, and `WireMarker` is
idempotent (re-running a generator must not double-insert).

## Tests

- Domain logic: table-driven tests in `domain/generator/service_test.go`,
  `cli_test.go`, `case_test.go`. Test against a temp dir, never the real
  tree.
- Command layer coverage is thin (TASK-12) — new generators should come
  with an end-to-end test that runs the command against a scaffolded temp
  project.
- `hex init` output is exercised by `app/command/init` tests; changes to
  `templates/init/**` must keep those green, and the scaffolded tree must
  keep its `// hex:*` markers intact.
