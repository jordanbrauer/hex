---
id: TASK-160
title: 'scaffolder: collocate web frontend and build dist/web'
status: To Do
assignee: []
created_date: '2026-12-11T20:02:00Z'
updated_date: '2026-12-11T20:02:00Z'
labels:
  - scaffolder
  - frontend
milestone: m-11
dependencies:
  - TASK-159
type: feature
ordinal: 160000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The generated app should own one web source tree: web/views, web/resources and web/public, with package.json and Vite config beside them. Frontend source builds to dist/web; public/ is never generated output; templates use /assets via asset().
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Generated apps contain web/{views,resources,public,package.json,vite.config.js} and no root resources/public output tree.
- [ ] #2 build-fe emits dist/web; dist/ is generated and ignored; web/public is hand-authored and served at / by web.Static.
- [ ] #3 Generated provider wiring uses the configured disk source and asset() rather than PublicDir or hardcoded /css,/js,/vendor URLs.
- [ ] #4 A fresh scaffold builds, boots and renders its home page with frontend assets; generator tests cover the tree.
- [ ] #5 Examples, guides and scaffold fixtures are updated; gofmt, vet, build, race and generator tests are green.
<!-- AC:END -->
