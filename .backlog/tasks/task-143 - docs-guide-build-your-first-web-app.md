---
id: TASK-143
title: 'docs: guide — build your first web app'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T16:42:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
  - TASK-132
ordinal: 143000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Step-by-step tutorial after quickstart: `hex init` with web, controllers/routes via `hex make controller`, views, static assets, running the app, testing it. Each step shows the command, the generated/changed files, the HTTP request/response, and links to the HTTP/web/view/asset/test reference.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A reader can follow the guide from an empty dir to a running app using current commands; every snippet/command verified in a temp project.
- [x] #2 Explains generated files and marker wiring, not just commands; links to reference and next guides.
- [x] #3 Frontmatter/style/aliases follow the docs style guide; just docs-site builds and search indexes it.
- [x] #4 Independent reviewer checks accuracy against the current scaffolder/runtime.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Re-run the current scaffolder in a throwaway project: hex init with --web/--frontend js and --db sqlite; capture the generated tree, markers, serve output, health/root/404 responses.
2. Re-run hex make controller and inspect the emitted controller plus routes.go marker wiring; verify /notes and /notes/:id.
3. Verify views/layouts, the view provider, PublicDir static serving, and the frontend build (just install-fe/build-fe + /css/app.css).
4. Add and run a webtest in the temp project; capture the passing output.
5. Write docs/wiki/content/guides/build-your-first-web-app.md with frontmatter, TOC steps, exact outputs, traps (data dir, version pin, shutdown defer), and next-step links.
6. Verify just docs-site, zero red wikilinks, guide index/search/graph; just man-check and just lua-check; repo gofmt/build/vet/test-race.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built docs/wiki/content/guides/build-your-first-web-app.md and added a next-step wikilink from install-and-init. Verified the full flow in a throwaway project with the repo-built ./hex: init webapp --module example.com/webapp --db sqlite --web --frontend js --yes; go mod edit -replace + go mod tidy; mkdir -p data; go run . serve; /healthz 200; / renders pages/home (200); /notes 404 before the controller; hex make controller notes --actions index,show; /notes -> Notes.Index and /notes/42 -> Notes.Show; /js/app.js 200; just install-fe + just build-fe; /css/app.css and /vendor/htmx.min.js 200; the guide's main_test.go passes (go test ./... -> ok example.com/webapp). Documented the verified traps: missing data/ -> unable to open database file (14), checkout CLI pseudo-version vs go mod tidy, os.Exit skipping deferred kernel.Shutdown, single content block collision across pages, generator output needing gofmt, and hex make frontend --force / partial-file behaviour on a --web-only scaffold. Next-step links use reference pages plus /guides/ because the config/db/testing/deploy guides do not exist in the tree yet, keeping zero red wikilinks. Verification: just docs-site exit 0; guide at /guides/build-your-first-web-app, in the guide index, search-index.json and graph.json (plus an inbound edge from install-and-init); 0 wikilink--missing; just man-check and just lua-check clean; repo gofmt clean, go build, go vet, go test -race all pass. Review round 1 found two blockers (hex make frontend on a web-only project; init transcript tail); both fixed. Round 2: all 4 ACs PASS, 0 blocking findings. Out-of-scope, not changed: hex make frontend appends public/js/ to .gitignore, which ignores the public/js/app.js it writes (cmd/hex/app/command/make/frontend/cmd.go:226); needs its own ticket.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added docs/wiki/content/guides/build-your-first-web-app.md (scaffold -> run -> controller/routes -> views/assets -> webtest) and a [[Build your first web app]] next-step link from install-and-init. Why: the task-oriented tutorial after quickstart, with every command and response verified against the current scaffolder/runtime in a fresh temp project. Verification: just docs-site (guide indexed and in the graph, 0 red wikilinks), just man-check, just lua-check, gofmt clean, go build, go vet, go test -race; temp-project flow incl. go test. Risks: no config/database/testing/deploy guides exist yet, so next steps link those reference pages plus /guides/ to avoid red links; an unrelated scaffolder .gitignore bug was found and noted for a follow-up ticket.
<!-- SECTION:FINAL_SUMMARY:END -->
