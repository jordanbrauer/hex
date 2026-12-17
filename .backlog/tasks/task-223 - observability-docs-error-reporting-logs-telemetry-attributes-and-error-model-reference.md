---
id: TASK-223
title: >-
  observability/docs: error reporting, logs/telemetry attributes, and
  error-model reference
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-17T20:33:00Z'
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
- [ ] #1 hex/log and hex/telemetry integrate a boundary error reporter/helper with stable structured attributes (code/kind/message/retryable/fields/attrs; bounded metrics/traces; correlation metadata) and document safe/redacted cause-stack handling without leaking internal data.
- [ ] #2 One boundary reports each error once (no duplicate adapter logging); logs/traces/metrics conventions are tested for HTTP/Lua/BDD/REPL/MCP paths and high-cardinality attrs are not metric labels.
- [ ] #3 docs/wiki has a complete error guide/reference covering Go/Lua error definitions and attrs/templates, kind mapping/custom provider mapping, envelope/visibility, Lua error table ABI and raw error/panic limits/trusted Lua, HTTP problem+json/recovery, MCP/REPL/BDD/CLI behavior, reporter/log/telemetry conventions, and events/actors separation.
- [ ] #4 Worked snippets/examples are verified against implemented APIs; CONTEXT/README/reference/TOC/search/graph links are updated; generated stubs/manpages/docs-site/example-site checks pass.
- [ ] #5 gofmt/vet/build/race/arch/lint/lua-check/man-check/docs-site checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add canonical error reporter/helpers for hex/log + telemetry with stable fields, correlation, bounded metrics/traces, and tests. 2. Audit boundaries to report once and remove/adjust duplicate logging. 3. Write docs/wiki error guide/reference and update CONTEXT/README/man/TOC/search links with verified examples/snippets. 4. Run docs-site/example-site/search/graph/lua-check/man-check and repo gates, review, commit.
<!-- SECTION:PLAN:END -->
