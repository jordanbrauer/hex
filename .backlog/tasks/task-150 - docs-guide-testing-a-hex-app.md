---
id: TASK-150
title: 'docs: guide — testing a hex app'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T18:42:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 150000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Worked path for testing: unit/black-box conventions, hextest app boot, webtest HTTP/DOM, bdd/Gherkin features, testdata fixtures, integration suites (postgres), race/CI gates. Link to testing reference.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Guide shows runnable examples for unit, hextest, webtest and one bdd scenario.
- [x] #2 Explains the black-box test package rule and fixtures/embed conventions.
- [x] #3 Links/style/build/search correct.
- [x] #4 Independent reviewer verifies claims.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Verify the testing surfaces in this tree: black-box conventions, hextest, webtest, bdd/webtest/bdd, sqlite and the tagged Postgres suite. Build one scratch module (replace → this checkout) with a unit test, a hextest/webtest acceptance test, and an embedded Gherkin feature plus a POST-form custom step; capture real output.
2. Write docs/wiki/content/guides/testing.md from the verified run: conventions, hextest, webtest (cookies/redirects/forms/JS boundary), bdd (missing steps), database conventions, CI/race/coverage, pitfalls, next links.
3. Add reciprocal links from reference/hextest.md, webtest.md, bdd.md, webtest/bdd.md (and db.md where useful); confirm no red wikilinks.
4. Verify just docs-site, the guide appears in guides index/search/graph, just lua-check and just man-check are unaffected. Record evidence in the ticket.
5. Independent reviewer subagent on the diff; fix findings; one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built docs/wiki/content/guides/testing.md (987 lines) as a task-oriented walkthrough: black-box package/fixture conventions, a runnable unit test, hextest.NewApp + app.Providers(), webtest forms/cookies/redirects/htmx boundary, a bdd suite with an embedded feature and a custom POST-form step, SQLite and tagged Postgres suites, race/coverage/CI gates, fixture hygiene, and pitfalls. Added [[Testing a hex app]] to the Related list of reference/hextest, webtest, bdd, webtest/bdd and db. No production code changed.

Verification harness: /tmp/hex-testing-guide/notes (module example.com/notes, replace -> this checkout). The six full Go blocks in the guide are byte-identical to its note.go, note_test.go, app.go, provider/web.go, app_test.go, acceptance_test.go, and the Gherkin block matches notes.feature. Reproduced from scratch (go mod init + go mod edit -replace + extracted guide blocks only) in /tmp/verify-guide and independently by both reviewers in /tmp/review-guide and /tmp/review-guide-2: go test ./domain/note, go mod tidy, go test ./..., go test -v -run TestApp ./app, go test -v -run TestAcceptance ./app, go test -race -count=1 ./... all pass. Documented failure transcripts reproduced exactly: app_test.go:29 count mismatch, gobdd.go:566 missing POST-form step, webtest LocationIs on a followed redirect, and the HEX_TEST_POSTGRES_DSN skip message in db/postgres. go vet -tags=integration ./... passes. Docs: just docs-site exit 0; guide renders at /guides/testing/, is listed in guides/index.html, has search-index id /guides/testing, graph node with 11 outbound and 5 inbound links, and stats reports 0 red links (59 nodes / 357 links). just lua-check and just man-check pass. Repo gates: gofmt -l empty, go build ./..., go vet ./..., go test -race ./... (100 ok, 0 FAIL). Docker is unavailable locally, so just postgres-up/down/test-integration were not run; the compose and CI wiring was cross-checked against compose.yaml and .github/workflows/ci.yml, and TASK-2 records CI as the first real compose-equivalent run. Out of scope / follow-up candidate: webtest/bdd/bdd.go's package doc still says the Client factory runs once per scenario; the code (and reference/webtest/bdd.md, and this guide) build one client per suite. Reviewer round 1: AC1 PASS, AC2 FAIL (B1, migrations fixture wording), AC3 PASS, AC4 PASS. B1 fixed in the database section; reviewer round 2: 4/4 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added guides/testing.md (black-box unit tests, hextest app boot with app.Providers(), webtest HTTP/DOM including forms/cookies/redirects/htmx, a bdd Gherkin suite with an embedded feature and custom POST-form step, SQLite and HEX_TEST_POSTGRES_DSN-gated Postgres conventions, race/coverage/CI gates, fixture hygiene, pitfalls, and next links). Added a reciprocal [[Testing a hex app]] link to five testing/database reference pages. Why: the testing tier had reference pages but no worked path; the guide is the runnable walkthrough that ties them together. Verification: all snippets extracted into a fresh module and run (unit, hextest, webtest, bdd, race); failure/skip transcripts reproduced; just docs-site exit 0 with the guide in the index, search and graph and 0 red links; just lua-check/man-check pass; gofmt/build/vet/race clean. Risks: compose recipes not run locally (no Docker); CI is the real integration run. Follow-up: stale webtest/bdd package docstring says the client factory is per-scenario, but the code is per-suite.
<!-- SECTION:FINAL_SUMMARY:END -->
