---
id: TASK-218
title: 'errors: canonical error contract, kinds, attrs, fields, and envelope'
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-17T20:33:00Z'
labels:
  - errors
  - core
  - feature
milestone: m-19
dependencies: []
ordinal: 218000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Implement the canonical hex/errors contract from ADR-0036/doc-15: immutable Go error sentinels implementing error (e.g. errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}")), kind helpers (Conflict/Invalid/Unauthorized/Forbidden/NotFound/RateLimited/Timeout/Unavailable/Internal), slog-style With(...) attrs, Wrap(cause), static/template messages with named attrs, shared validation Fields, safe Details vs local Cause, visibility/retryable, Coded/Fielded custom error interfaces, and wire-safe ErrorEnvelope serialization. Keep plain fmt.Errorf normalization to internal; optional advanced metadata/MessageKey/Doc and optional Catalog; no mandatory schema/global registry. Maintain errors.Is/As/CodeOf compatibility and update docs/reference for app-defined errors.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/errors exposes one-line immutable kind helpers returning real Go error values; .With(...) and .Wrap(cause) return new instances without mutating sentinels; errors.Is matches code/definition and Error() renders static/template messages from attrs.
- [ ] #2 Error instances carry code, kind, message/template, typed attrs, structured Fields, safe Details, local Cause, visibility, and retryability; plain Go errors normalize to internal; validation helpers/model fields share one FieldError shape.
- [ ] #3 Wire-safe ErrorEnvelope serializes only code/kind/rendered message/fields/public attrs/details/retryable (never cause/stack/internal fields); custom Coded/Fielded errors and optional advanced metadata/catalog work without mandatory ceremony or global mutable registry.
- [ ] #4 Black-box tests cover kind helpers, immutability/concurrency, Is/As/Unwrap, templates/attrs/fields, visibility/retryability/envelope, custom typed errors, validation, normalization, compatibility, and architecture boundaries; docs reference updated.
- [ ] #5 No new dependencies; gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Design concrete Error fields/methods, kind helpers, attrs/fields/template rendering, and immutable copy semantics preserving existing errors APIs. 2. Add validation/detail helpers, Coded/Fielded interfaces, normalization, optional advanced metadata, and ErrorEnvelope projection. 3. Add black-box tests/docs and compatibility checks. 4. Run gates, review, commit.
<!-- SECTION:PLAN:END -->
