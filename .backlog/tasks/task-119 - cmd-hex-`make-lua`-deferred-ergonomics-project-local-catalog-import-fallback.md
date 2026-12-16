---
id: TASK-119
title: 'hex/gen: reusable generators and `<bin> gen man|lua` commands'
status: Done
assignee: []
created_date: '2026-12-07T18:39:00Z'
updated_date: '2026-12-07T22:59:00Z'
labels:
  - lua
  - scaffolder
milestone: m-8
dependencies:
  - TASK-105
ordinal: 119000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Split from the original TASK-119 (2026-12-07). Build the reusable generation layer: `hex/gen` exposes the framework catalogue and renderers for (a) Lua/Teal stubs from descriptor entries and (b) manpages from a Cobra root command tree. `cmd/hex` is rewired to use it through hidden `hex gen man` / `hex gen lua` commands; consumer apps can mount the same commands (visible by default, hidden configurable) with their own catalog/root tree. Do not scaffold app catalogs or touch app/boot.go here - those are TASK-129 and TASK-130. The refactor must keep `hex.1.md`/`hex.3.md` byte-identical.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 `hex/gen` exposes the framework catalogue plus renderers for Lua stub source and manpage markdown; cmd/hex uses the same code as consumer apps.
- [x] #2 `hex gen man` / `hex gen lua` are hidden on the hex CLI and remain available to apps via exported command constructors with hidden/visible and name/section/intro options.
- [x] #3 gen-man walks the passed root tree and gen-lua uses the passed catalogue/entries; no repo-root globbing or hardcoded hex paths remain in the library.
- [x] #4 Refactor preserves current outputs byte-for-byte (`hex.1`, `hex.3`) and tests cover a generic app tree/catalogue plus the hidden/visible option.
- [x] #5 No new dependencies; gofmt/vet/race/examples/lua-check/lint green.
- [x] #6 `gen-man` is renamed to `gen man` (and `gen-lua` to `gen lua`) with no alias; every internal reference is updated: justfile (`man`, `lua`, `check`), CI workflows, AGENTS/CONTRIBUTING, the regen-manpages/manpage skill, and generated manpages (`hex.1`).
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add top-level gen package: Text/Entry/ManOptions/LuaOptions types, RenderStub (from genlua.Render), RenderManpage (from genman.RenderHex1), RenderLuaManpage + stub parser (from genman/teal.go), and New(Options) mounting hidden/visible `gen man` + `gen lua`.
2. Add gen/framework catalogue (explicit module constructor + target per entry) and move stub drift tests there.
3. Rewire cmd/hex root.go to mount the hidden gen group with its own name/section/intro/footer templates + docs/man output dir; delete genlua/genman; add hex.1/hex.3 footer templates to embedfs.
4. Rename every internal reference: justfile, CI, goreleaser, AGENTS, CONTRIBUTING, .agents/skills, docs/wiki, Go doc comments, make lua long.md; regenerate docs/man/hex.1.md with `gen man`.
5. Tests: generic app tree + catalogue goldens, hidden vs visible, renamed command tree, byte parity of hex.1/hex.3 against docs/man, stale-literal sweep.
6. Verify: gofmt, build, vet, race, examples, lua-check, man-check, lint.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built hex/gen (gen.go, man.go, stub.go, teal.go) + hex/gen/framework.

What moved: genlua.Render -> gen.RenderStub; genman.RenderHex1 + the command-section writer -> gen.RenderManpage(root, intro, footer); genman's hex.3 renderer + Teal stub parser -> gen.RenderLuaManpage(entries, intro, footer) (parses in-memory RenderStub output, no file globbing or reads); genlua's catalogue -> framework.Catalog() []gen.Entry with an explicit Target per module.

Key decisions: (1) the catalogue is a subpackage (gen/framework) so importing hex/gen does not import all 13 bindings; (2) Entry carries an explicit target path, so TASK-129 can add app entries whose directory differs from the module name, and gen lua refuses absolute or root-escaping targets; (3) hex.3 now renders from descriptors rather than committed stub files (same bytes, single source of truth); (4) hex.1/hex.3 intros AND footers (SEE ALSO, ENVIRONMENT) moved to embedfs mantemplates so the library holds no hex-specific prose or paths; (5) the DO NOT EDIT header text is frozen at "hex gen-lua" so every committed .d.tl keeps its exact bytes (documented in gen/stub.go and exempted in the reference sweep); (6) Options.Hidden drives the group and both subcommands (hidden on the hex CLI, visible for apps).

Evidence: `go run ./cmd/hex gen man --out tmp` diffs identical to docs/man/hex.{1,3}.md; git diff shows hex.3.md untouched, hex.1.md only the make-lua prose hunk, and no .d.tl changes; `hex --help` has no gen, `hex gen man|lua --help` work (hidden), `hex gen-man`/`gen-lua` are unknown commands. Tests: generic acme app tree + catalogue goldens (gen/testdata/app.{1,3}.md), hidden vs visible sections, custom name/section, --out override, empty catalogue, target-escape/incomplete-entry rejection, catalogue order independence, framework target + on-disk stub drift, hex.1/hex.3 byte parity against docs/man, renamed command tree, and a repo reference sweep for gen-man/gen-lua (verified live with planted stale mentions in docs/man, skills, workflows, templates).

Deliberately left out: app catalogue scaffolding, app/boot.go wiring, and a visible `<bin> gen` mount (TASK-129/130). ADR-0026 and decision-18 still say gen-lua: they are historical records, so the sweep exempts docs/adr and backlog.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added top-level hex/gen (renderers + `gen man`/`gen lua` command group) and hex/gen/framework (the 13-module catalogue with explicit stub targets); deleted cmd/hex/app/command/{genman,genlua}; cmd/hex mounts a hidden gen group with its own name, sections, intro/footer templates and docs/man output; added hex.1/hex.3 footer templates to embedfs; renamed every internal gen-man/gen-lua reference.

Why: make manpage and Teal stub generation reusable by consumer apps (TASK-129) instead of CLI-only code, without changing any generated output.

Verification: gofmt clean, go build, go vet, go test -race ./... (all packages), just examples, just lua-check, just man-check, GOTOOLCHAIN=go1.26.11 just check (fmt+lua+man+golangci-lint 0 issues, vet, race, examples); hex.1/hex.3 byte-identical apart from the rename; committed .d.tl bytes unchanged.

Risks: hex.3 now derives from descriptors, so a stale committed stub no longer changes hex.3 (lua-check still catches stale stubs); generated stubs keep the frozen "hex gen-lua" header text until a deliberate regeneration; ADR-0026/decision-18 mention the old command as historical record.
<!-- SECTION:FINAL_SUMMARY:END -->
