---
id: TASK-155
title: 'docs-sync: align source doc comments and CLI help with verified behavior'
status: To Do
assignee: []
created_date: '2026-12-08T19:33:00Z'
labels:
  - docs
  - adr
milestone: m-10
dependencies: []
ordinal: 155000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Follow-up from m-9 docs QA (TASK-152 notes). Documentation-only changes inside the code tree: verify each claim against source/tests/probes, then correct the comment/help text and regenerate generated docs. No behavior changes.

Items: `webtest/bdd` once-per-scenario/client and unimplemented-step claims; `telemetry.Options.Exporter` stdout-default comment; `web/provider/serve.go` deferred-shutdown help; `web.Options` CORS/health comments; `view.Names` sorted claim; `httpx` package doc (Retry-After/request idempotent-only); stale `disk/disk.go`, `cron/cron.go`, `cron/provider` comments; `ai/tool.go`, `site/domain.go`; `lua/provider/config/repl.toml` "Teal by default" + `--mode` help; `hex make domain` template comment promising `// hex:repl` wiring. Add a short rename note to ADR-0026 for the `gen-lua` → `gen lua` spelling (do not rewrite its substance). Leave real behavior bugs to TASK-156/TASK-157.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Every listed comment/help/ADR/template item is verified against source/tests and corrected; no production behavior changes.
- [ ] #2 Generated artifacts stay in sync: `just man-check`, `just lua-check`, and `gen man`/`gen lua` produce no unintended drift.
- [ ] #3 No stale claims remain for the listed items; source-doc drift discovered beyond the list is recorded, not silently fixed.
- [ ] #4 gofmt/build/vet/test-race and just docs-site/lint stay green.
<!-- AC:END -->
