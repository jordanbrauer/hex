---
id: TASK-274.3
title: >-
  cmd/hex: dispatch custom generator templates through text and CLI view
  pipelines
status: To Do
assignee: []
created_date: '2026-12-28T19:53:00Z'
labels:
  - scaffolder
milestone: m-26
dependencies:
  - TASK-274.2
references:
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
  - view
  - view/jade
  - cmd/hex/domain/generator
documentation:
  - doc-19
  - decision-37
parent_task_id: TASK-274
priority: high
type: feature
ordinal: 299000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Custom generator templates need an explicit extension-to-pipeline contract: plain text/template for source templates and the existing CLI-wide hex/view pipeline for view extensions, with no app Go boot/preprocessor involvement. Per decision-37/ADR-0038/doc-19.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Extension mapping is defined and tested: .tmpl/plain source uses text/template; .gotmpl uses html/template/view rendering as configured; .pug/.jade use the built-in jade compiler/view preprocessing; unknown/mixed extensions have documented deterministic behavior.
- [ ] #2 Template lookup is confined to the generator tmpl/ directory; include/extends resolution and available template funcs are documented and tested for view templates; plain templates keep existing generator funcs/gofmt behavior.
- [ ] #3 HTML escaping expectations for view output and no-escaping for source code are covered; no custom app view preprocessors are invoked (tests prove a CLI-only pipeline without app boot).
- [ ] #4 Fixtures cover gotmpl, pug/jade, plain source, missing include/extends error, and mixed-extension behavior; error cases leave no partial output.
<!-- AC:END -->
