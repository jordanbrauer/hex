---
id: TASK-223
title: >-
  observability/docs: error reporting, logs/telemetry attributes, and
  error-model reference
status: Done
assignee: []
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-17T22:54:00Z'
labels:
  - observability
  - log
  - telemetry
  - docs
milestone: m-19
dependencies:
  - TASK-218
  - TASK-219
  - TASK-220
  - TASK-221
  - TASK-222
ordinal: 223000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Implement observability and user docs for the error model per ADR-0036/doc-15: boundary error reporter/helpers mapping canonical errors once into hex/log (stable error.code/error.kind/error.message/retryable/fields/attrs with cause/stack local/debug only) and hex/telemetry (bounded error code/kind/operation/model/action attributes/events, no high-cardinality labels; correlation/request/trace/principal metadata); docs/wiki guide/reference covering app-defined errors, kind/mapping, attrs/fields/envelope, Lua require("errors") ABI and limits/trusted Lua/panic boundaries, HTTP problem+json, MCP/REPL/BDD/CLI behavior, custom mapping/reporter, observability conventions, and non-goals (events/actors separate). Update CONTEXT/README/reference/man/TOC/search links as needed; add verified examples/snippets.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex/log and hex/telemetry integrate a boundary error reporter/helper with stable structured attributes (code/kind/message/retryable/fields/attrs; bounded metrics/traces; correlation metadata) and document safe/redacted cause-stack handling without leaking internal data.
- [x] #2 One boundary reports each error once (no duplicate adapter logging); logs/traces/metrics conventions are tested for HTTP/Lua/BDD/REPL/MCP paths and high-cardinality attrs are not metric labels.
- [x] #3 docs/wiki has a complete error guide/reference covering Go/Lua error definitions and attrs/templates, kind mapping/custom provider mapping, envelope/visibility, Lua error table ABI and raw error/panic limits/trusted Lua, HTTP problem+json/recovery, MCP/REPL/BDD/CLI behavior, reporter/log/telemetry conventions, and events/actors separation.
- [x] #4 Worked snippets/examples are verified against implemented APIs; CONTEXT/README/reference/TOC/search/graph links are updated; generated stubs/manpages/docs-site/example-site checks pass.
- [x] #5 gofmt/vet/build/race/arch/lint/lua-check/man-check/docs-site checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add canonical boundary error report types and instrumentation: telemetry.ErrorReport/Correlation/NewErrorReport/RecordError + bounded span attrs/events/metric labels, log.ErrorReport/ReportError/WithPrincipal + structured slog attributes, and duplicate-safe LogHandler correlation.
2. Wire boundaries to report once: web default reporter (with RequestContext/principal and exported DefaultErrorReporter), model/mcp error path + injectable ErrorReporter, repl/lua and lua/repl evaluation/callback logging, bdd/lua step failures + injectable reporter, site hooks and preview reload logging; verify view/site Lua adapters do not double-log.
3. Add black-box tests for reporter/log/telemetry attributes, correlation/redaction/no-stack-leak, metrics boundedness, and reporting-once across HTTP/Lua/BDD/REPL/MCP paths.
4. Write docs/wiki guides/error-handling.md and expand reference/errors.md plus web/model-mcp/repl/bdd-lua/lua-runtime/log/telemetry/events/CONTEXT/README links; verify snippets against temp module and run docs-site/example-site plus repo gates.
5. Independent reviewer subagent (resume round 2 if needed), check ACs with evidence, one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented canonical boundary error reporting for hex/log + hex/telemetry and complete error-model docs.

Observability: added telemetry/error.go (ErrorReport, Correlation, Severity, NewErrorReport/Normalized, RecordError, stable attr/metric constants, WithPrincipal/PrincipalFromContext) with bounded span attributes + error event and hex.errors counter labels code/kind/operation/model/action only; added log/error.go aliases + ReportError/NewErrorReport/WithPrincipal logging stable error.code/kind/message/retryable/fields/attrs/details/operation/model/action/recovered and local-only error.cause/error.stack plus request_id/trace_id/span_id/principal correlation; telemetry.LogHandler now skips duplicate trace_id/span_id/trace_flags.

Boundaries: web default reporter now delegates to log.ReportError via exported web.DefaultErrorReporter with RequestContext/Principal correlation and no double reporting from custom hooks; model/mcp has injectable ErrorReporter and reports failed/panicked tool calls once with bounded telemetry; repl/lua and lua/repl report evaluation/callback failures once (local traceback only); bdd/lua reports failed steps/validation once with WithErrorReporter; site/hooks action failures and site/preview reload failures report once; view/lua and site/lua filters/blocks return canonical errors without independent logging. CLI continues bubbling.

Tests: telemetry/error_test.go and log/error_test.go cover stable attrs, correlation, redaction, bounded spans/metrics, internal/plain generic messages, and duplicate correlation prevention; web/error_report_test.go, model/mcp/reporting_test.go, repl/lua/reporting_test.go, lua/repl/reporting_test.go, bdd/lua/reporting_test.go (embedded testdata fixture + metric/log assertions), site/lua/reporting_test.go cover reporting-once, injectable replacement, no-stack/secret leakage, and local diagnostics. No new dependencies.

Docs: added docs/wiki/content/guides/error-handling.md with verified runnable Go/Lua/HTTP/reporting snippets and outputs; expanded reference/errors.md and updated web, model/mcp, repl, bdd/lua, lua/runtime, log, telemetry, events references plus deploy guide, CONTEXT.md, and README.md; docs-site search/graph/section links include the new guide with no missing wikilinks.

Evidence: gofmt clean; go build ./...; go vet ./...; go test -race -count=1 ./...; go test -run '^TestArchitecture_' ./...; golangci-lint run ./... (0 issues); just lua-check; just man-check; just docs-site; just example-site; just examples. Reviewer round 1 found 4 documentation contradictions (public vs local diagnostics, request/trace visibility, panic-boundary coverage, view/lua reporting); fixed and re-verified. Round 2: 5/5 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: canonical hex/log + hex/telemetry boundary error reporter with stable structured attributes, bounded spans/events and hex.errors metric labels; wired once-reporting across web, model/mcp, repl/lua, lua/repl, bdd/lua, site/hooks, site/preview; black-box reporting/correlation/redaction/metric-boundedness tests; complete error-handling guide/reference and cross-doc/README/CONTEXT updates.

Why: ADR-0036/doc-15 require one reporting seam with safe/redacted cause-stack handling and complete user documentation of Go/Lua errors, projections, panic boundaries, and observability conventions.

Verification: gofmt, build, vet, race tests, architecture tests, golangci-lint (0 issues), lua-check, man-check, docs-site, example-site, examples; verified worked snippets against a temp module; reviewer round 2 5/5 ACs PASS with 0 blocking findings.

Risks/notes: event bus hardening/actor runtime remain out of scope (decision-20 proposed); CLI bubbles errors; view/site Lua adapters return errors and rely on owning boundaries to report once.
<!-- SECTION:FINAL_SUMMARY:END -->
