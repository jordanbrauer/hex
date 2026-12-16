---
id: TASK-25
title: Evaluate dupl + revive + gocritic linters
status: Done
assignee: []
created_date: '2026-12-04T20:53:00Z'
updated_date: '2026-12-07T15:00:00Z'
labels:
  - ci
milestone: m-6
dependencies: []
references:
  - .backlog/docs/doc-4 - Static-Analysis-Audit.md
ordinal: 25000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Static-analysis audit row 5: highest false-positive/bikeshed risk of the audit group; land last if at all.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Each of dupl, revive and gocritic has an explicit accept-or-decline decision recorded (in .golangci.yml comments and doc-4 row 5) with measured finding counts and a concrete rationale.
- [x] #2 Accepted linters are enabled with documented settings (thresholds, rule/check selection, test handling); every resulting finding is fixed or carries a line-scoped //nolint:<linter> // reason. No blanket path/module exclusions.
- [x] #3 Declined linters are documented with why (noise/bikeshed risk vs signal) and, where useful, a trigger for revisiting; they stay disabled rather than half-configured.
- [x] #4 golangci-lint v2.12.2 (GOTOOLCHAIN=go1.26.5) is clean on default and --build-tags=integration; config verify passes; --enable=nolintlint reports no dead directives.
- [x] #5 doc-4 row 5 updated; gofmt clean, go build/vet (incl. -tags=integration), go test -race ./..., just examples green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Measure dupl/revive/gocritic under the CI pin (default + integration tags + tuned settings); keep counts and samples.
2. Decide per linter: gocritic accepted with captLocal opted out (64/68 findings are gopher-lua `L`); revive accepted with unused-parameter disabled and stutter sub-check off (111 + 3 of 138); dupl declined on measured test-table noise. Record rationale inline in .golangci.yml.
3. Triage every accepted finding: 22 revive fixes (doc comments on exported symbols, de-shadow builtins, drop underscore names) and 4 gocritic fixes (single-case type switch, append aliasing, two unlambda wrappers). No new nolints.
4. Update doc-4 row 5 to the decided state.
5. Verify: golangci-lint v2.12.2 default + --build-tags=integration, config verify, nolintlint, gofmt, build/vet, go test -race, just examples, gen-man.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Written at pickup (2026-12-07) from doc-4 row 5. This is an evaluation ticket as much as an enablement ticket: "land last if at all" gives explicit permission to decline a linter with evidence. Use the matching lint toolchain: GOTOOLCHAIN=go1.26.5 go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.2 run --enable=dupl,revive,gocritic (and with tuned settings) to get realistic counts before deciding. Record counts/samples in the ticket notes either way.

## Evaluation (2026-12-07)

Tool: `GOTOOLCHAIN=go1.26.5 go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.2` (the CI pin). Counts are identical with `--build-tags=integration`; no integration-tagged files are affected. All counts were reproduced against the pre-change tree (`3060ef4`).

### dupl — DECLINED

- threshold 100 → 12 raw reports; 150 (default) → 2 raw reports = one clone pair (`tui/markup/markup_test.go:424-482` vs `484-542`); 200/250/300 → 0.
- The default-threshold hit is two deliberately parallel table-driven tests — identical table shapes are the point of this repo's dominant test idiom. At 100 the additional hits are ten test-table reports across `ai/provider`, `cmd/hex/app/command/make`, `lua/provider`, `tui/markup` plus one production pair (`lua/plugin/plugin.go:91-109` vs `112-130`, the per-type flag dispatch, an intentional parallel shape).
- Every threshold that produces signal here buys nolint churn. Revisit trigger: a hand-found production clone; re-run at the default 150 first.

### revive — ACCEPTED, tuned

- default → 138 raw: `unused-parameter` 111, `exported` 19, `redefines-builtin-id` 4, `var-naming` 2, `dot-imports` 2.
- Three adjustments, each documented inline in `.golangci.yml`: `unused-parameter` disabled (mostly interface-mandated signatures — Lua bindings, BDD steps, Bubble Tea methods, template funcs; the fix would be 111 `_` renames for no signal); `exported` with `disableStutteringCheck` (`hash.HashPassword`, `hash.HashPasswordWith`, `site.SiteInfo` are published API names, renaming is breaking); `dot-imports` allows `github.com/onsi/gomega` only (its documented assertion idiom, the only 2 hits).
- Remaining 22 findings all fixed, 0 nolints added: 16 exported doc comments (`tui/renderer` 11, `tui/components/progress` 3, `ai/tool.go`, `disk` visibility const), 4 builtin-shadow findings across three rename sites (`max` local in `queue/jobs`, `max` parameter in `backoff`, `close` parameter in the site build test), 2 `struct_`/`real_` renames.

### gocritic — ACCEPTED, tuned

- default → 68 raw: `captLocal` 64 (every one is `L`, gopher-lua's API convention used by all Lua bindings), `unlambda` 2, `singleCaseSwitch` 1, `appendAssign` 1. `enable-all` would report 270, so the default stable set stays.
- Opt-out documented inline: `disabled-checks: [captLocal]`.
- Remaining 4 fixed: `tui/components/repl` Update's single-case type switch → if-assertion; `append(initCmds, ...)` assigned to a different slice → `slices.Concat` (real aliasing smell); `strings.Join` and the memory test opener passed directly instead of wrapped.

### Verification

`config verify` OK; lint 0 issues default + `--build-tags=integration`; `--enable=nolintlint` 0 (113 directives repo-wide, unchanged); `gofmt -l .` clean; `go build ./...`; `go vet ./...` and `-tags=integration`; `go test -race ./...`; `just examples`; `gen-man` no drift.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: `.golangci.yml` now enables `gocritic` (default stable check set, `captLocal` disabled) and `revive` (default rules with `unused-parameter` disabled, `exported`'s stutter sub-check off, `dot-imports` allowing gomega), each with measured counts and rationale inline; `dupl` is explicitly declined with per-threshold evidence and a revisit trigger. The 26 resulting findings were fixed across 12 Go files — 16 exported doc comments, 6 identifier renames, a single-case type switch turned into an if-assertion, an aliasing `append` replaced with `slices.Concat`, and two func wrappers passed through — with zero new `//nolint` directives (113 before and after). doc-4 row 5 and its linter-overview sections now describe the real set.

Why: row 5 of the static-analysis audit was the last open item. Measurement under the CI pin showed the noise was concentrated in known false-positive classes (64/68 gocritic hits were gopher-lua's `L`; 111/138 revive hits were interface-mandated parameters; dupl only ever flagged parallel test tables), so two linters were accepted with documented tuning and dupl declined rather than half-configured.

Verification: `config verify`; lint 0 issues on default and `--build-tags=integration`; `--enable=nolintlint` 0 dead directives; `gofmt -l .` clean; `go build ./...`; `go vet ./...` and `-tags=integration`; `go test -race ./...`; `just examples`; `gen-man` no drift.

Risks: `revive`'s exported-comment rule will require docstrings on new exported symbols (consistent with AGENTS.md); stutter-y new API names are no longer flagged; code clones stay a hand-review concern because `dupl` is off.
<!-- SECTION:FINAL_SUMMARY:END -->
