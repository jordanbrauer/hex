---
id: TASK-85
title: 'Scaffolder: add Jade/Pug templating option to init and make frontend'
status: Done
assignee: []
created_date: '2026-12-06T19:21:00Z'
updated_date: '2026-12-15T22:50:00Z'
labels:
  - scaffolder
  - frontend
milestone: m-1
dependencies: []
ordinal: 85000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Promoted from the generator option matrix for the Jade integration loop. Keep Go html/template (.gotmpl) as the default, but let `hex init` and `hex make frontend` opt into Pug/Jade starter views (`--templating jade`) with FS-aware preprocessors wired into the generated view provider. Other axes (scss, react, vue, jest, vite) remain future icebox work.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex init --web --frontend js|ts --templating jade emits Pug layout/page/partial starter views and wires the FS-aware .pug/.jade preprocessors into app/provider/view.go; gohtml stays the default.
- [x] #2 hex make frontend --templating jade emits the same frontend views and provider wiring; unsupported templating values are rejected before writing and init validates the flag.
- [x] #3 Generated Pug views compile and render through hex/view + jordanbrauer/jade with asset(), HTMX, Alpine and Tailwind attributes; web/views/views.go still embeds all files.
- [x] #4 Interactive init prompts, flag help, generated README/AGENTS/controller guidance, CLI reference docs and manpages document the Jade option.
- [x] #5 gofmt, go vet, go build, go test -race, docs-site, example-site and man-check pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Add jade to makefrontend Options.Validate/FileSpecs/TemplateData; generate Pug layout/page/partial templates plus FS-aware provider wiring; expose --templating jade in init flags, prompt, validation; update generated docs/help/CLI reference/manpages; add tests that render generated Pug through view/jade and verify init/make output.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented Jade/Pug templating in the shared frontend scaffold: makefrontend accepts Templating jade, emits Pug layout/page/partials instead of gotmpl, and the generated view provider imports jade.New(views.Files) with .pug/.jade preprocessors. init exposes --templating jade in flags/interactive prompt/validation; generated README/AGENTS/controller/package comments and CLI reference docs/manpages updated. Tests in make/frontend render generated JS and TS Pug views through view+jade (assets/HTMX/Alpine/Tailwind intact), and init tests cover jade scaffold, provider wiring, and unsupported templating rejection. Gates: gofmt, go vet, go build, go test -race ./..., just docs-site, just example-site; manpages regenerated.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added --templating jade to hex init and hex make frontend while keeping gohtml/.gotmpl as the default. Jade scaffolds Pug layouts/pages/partials and wires the FS-aware jade compiler for .pug/.jade; generated docs, help, manpages and tests updated.
<!-- SECTION:FINAL_SUMMARY:END -->
