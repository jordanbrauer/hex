---
id: TASK-218
title: 'errors: canonical error contract, kinds, attrs, fields, and envelope'
status: Done
assignee: []
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-17T20:52:00Z'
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
- [x] #1 hex/errors exposes one-line immutable kind helpers returning real Go error values; .With(...) and .Wrap(cause) return new instances without mutating sentinels; errors.Is matches code/definition and Error() renders static/template messages from attrs.
- [x] #2 Error instances carry code, kind, message/template, typed attrs, structured Fields, safe Details, local Cause, visibility, and retryability; plain Go errors normalize to internal; validation helpers/model fields share one FieldError shape.
- [x] #3 Wire-safe ErrorEnvelope serializes only code/kind/rendered message/fields/public attrs/details/retryable (never cause/stack/internal fields); custom Coded/Fielded errors and optional advanced metadata/catalog work without mandatory ceremony or global mutable registry.
- [x] #4 Black-box tests cover kind helpers, immutability/concurrency, Is/As/Unwrap, templates/attrs/fields, visibility/retryability/envelope, custom typed errors, validation, normalization, compatibility, and architecture boundaries; docs reference updated.
- [x] #5 No new dependencies; gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Implement canonical hex/errors contract in errors/: Kind/Code/Visibility/FieldError/Error types, immutable New/Newf/Wrap + kind helpers, slog-style With/WithInternal, templates, fields, details, cause, retryable, messageKey/doc, visibility, Coded/Fielded/Kinded helpers, normalization, HTTPStatus compatibility, Catalog, and wire-safe ErrorEnvelope.
2. Share FieldError by aliasing model.FieldError to errors.FieldError and attach structured fields in validate.ToError; preserve existing model/validate semantics.
3. Add black-box tests in errors_test, validate_test, model tests, and errors architecture boundary test covering all AC behavior.
4. Update docs/wiki reference for errors (new reference page + validate/model cross-links), CONTEXT/README/package docs as needed.
5. Run gofmt/build/vet/race/architecture/lint/docs gates, independent reviewer, AC checkoff, single commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented canonical error contract in hex/errors: immutable kind-helper sentinels (Invalid/Unauthorized/Forbidden/NotFound/Conflict/RateLimited/Timeout/Unavailable/Internal), slog-style With/WithInternal attrs, {name} template rendering, WithFields/WithDetail(s), local Wrap cause, visibility/retryable/messageKey/doc, Coded/Fielded/Kinded extraction, Normalize, compatibility New/Newf/Wrap/CodeOf/HTTPStatus/Is/As/Unwrap/Join, optional immutable Catalog, and wire-safe ErrorEnvelope (JSON struct + Map) with internal attr/cause scrubbing. Shared model.FieldError by aliasing errors.FieldError; validate.ToError now attaches shared fields; model contextualization preserves canonical kind/visibility/message/attrs/details/retryable including custom PublicMessage/IsRetryable through Normalize. Added black-box errors/model/validate tests plus errors architecture boundary test and docs/wiki reference/errors.md with validate/model/model-http/CONTEXT cross-links.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: hex/errors canonical contract, Envelope/Catalog, model+validate shared FieldError and model projection preservation, docs reference. Why: ADR-0036/doc-15 foundation for structured errors across boundaries without mandatory registry/schema ceremony. Verification: gofmt clean, go build/vet, go test -race -count=1 ./... pass, architecture tests pass, golangci-lint 0 issues, just man-check/lua-check clean, just docs-site built and verified. Risks: transport mappings beyond HTTPStatus and Lua/HTTP/MCP boundaries intentionally left to TASK-219..223.
<!-- SECTION:FINAL_SUMMARY:END -->
