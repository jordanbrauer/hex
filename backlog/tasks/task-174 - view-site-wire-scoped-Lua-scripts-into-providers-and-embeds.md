---
id: TASK-174
title: 'view/site: wire scoped Lua scripts into providers and embeds'
status: To Do
assignee: []
created_date: '2026-12-15T17:15:00Z'
labels:
  - view
  - site
  - scaffolder
  - feature
milestone: m-12
dependencies:
  - TASK-171
  - TASK-172
  - TASK-173
type: feature
ordinal: 174000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Connect the scoped script loader to the view provider, site renderer/provider, preview and gen docs, including theme overlay FS resolution. Update generated app view embeds and scaffold templates so .lua/.tl/.fnl files are embedded with templates at arbitrary depths.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 view/provider and site/render construct scoped script loaders before template parsing; site theme scripts resolve through the merged theme overlay FS.
- [ ] #2 Generated web/views/views.go embeds arbitrary script files at any depth, not only layouts/pages; make frontend/init templates and examples are updated.
- [ ] #3 The same script funcs are available to .gotmpl, Markdown and Pug templates where those preprocessors are enabled; jade.RuntimeFuncMap merging is supported.
- [ ] #4 Site preview/gen docs and provider tests cover scripts and scope behavior; no script execution in the browser.
- [ ] #5 gofmt, vet, build, race tests, docs-site/example-site and examples pass.
<!-- AC:END -->
