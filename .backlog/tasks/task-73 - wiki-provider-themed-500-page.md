---
id: TASK-73
title: 'wiki/provider: themed 500 page'
status: Done
assignee: []
created_date: '2026-12-05T19:19:00Z'
updated_date: '2026-12-05T21:28:00Z'
labels:
  - feature
  - wiki
  - sitet
milestone: m-3
dependencies: []
ordinal: 73000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
WIKI-PROVIDER (not hex/web, not a framework primitive): render a theme "500" template for 5xx responses on served wiki sites — HTTPErrorHandler for 5xx plus the recover→500 path, falling back to echo's default when the theme has no 500 template. Tests: themed 500 renders; missing template falls back.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 site/render exposes the themed 5xx page: a "500" template rendered with the same BaseView (site identity, tokens, nav) plus the response status, and a presence check serving layers use to decide whether a theme ships one
- [x] #2 site/provider installs an echo HTTPErrorHandler that renders the theme 500 page for 5xx responses with the correct status code, text/html; charset=utf-8 and Cache-Control: no-cache, and recovered panics take the same path
- [x] #3 A theme without a 500 template falls back to echo default error handling (no boot error), and themed 404 behaviour (/nope renders the notfound page with 404) stays exactly as it is
- [x] #4 Black-box tests cover the themed 500 for an error route and a panic route (status, content-type, themed markers, no-cache), the default fallback for a theme without a 500 template, 4xx not swallowed by the 500 page, and render ServerError/HasPage
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. site/render: add ServerErrorView + Renderer.ServerError (renders the "500" theme page with BaseView and the response status) and Renderer.HasPage for presence checks.
2. site/provider: in Boot install an echo HTTPErrorHandler when the theme has a 500 page — 5xx (including panics recovered by hex/web Recover, which reach the handler as plain errors) render the themed page with the error status, text/html; charset=utf-8 and Cache-Control: no-cache; non-5xx and render failures delegate to the previously installed handler.
3. Fixtures: site/render/testdata/theme500 and site/provider/testdata/theme500 carry a 500.html template layered with theme.Overlay over the existing fixture themes, leaving the shared fixtures (and their other tests) untouched.
4. Tests: render_test for ServerError content/HasPage; provider_test for a themed 500 on an error route and a panic route (status, content-type, no-cache, site title/tokens/nav markers), a plain-fixture theme fallback to echo default JSON with boot still succeeding, and a 4xx error not rendering the 500 page; keep the existing /nope 404 assertion.
5. Verify: gofmt, go build ./..., go vet ./..., go test -race ./...; just bin plus a throwaway /tmp app (web + site provider, fixture theme with 500, an error route and a panic route) curled to confirm the served 500 page.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built: site/render gained ServerErrorView{BaseView; Status} + Renderer.ServerError (renders the "500" theme page with the shared BaseView) and Renderer.HasPage(name) (presence check over the parsed theme). site/provider Boot installs an echo HTTPErrorHandler when the theme ships a 500 page: status from errors.As(*echo.HTTPError) (500 for plain errors), body rendered into a buffer before WriteHeader so a broken 500 template degrades to the previous handler instead of a half-written page, response commits text/html; charset=UTF-8 + Cache-Control: no-cache, HEAD skips the body; non-5xx errors delegate to the handler installed before ours. Recovered panics take the same path because hex/web Recover calls c.Error, which invokes the handler with the plain panic error. A theme without 500 leaves the server error handling untouched (no boot error); the catch-all 404 path is unchanged. hex/web was not modified.

Fixtures: site/provider/testdata/theme500 and site/provider/testdata/theme500-broken (plus site/render/testdata/theme500) are layered with theme.Overlay over the existing fixture themes, so testdata/theme stays 500-free for the fallback test and the other tests are unaffected.

Evidence: provider tests cover the themed 500 for a handler error, a panic and an explicit 503 (status, content-type, no-cache, 500 page + BaseView markers: site title, :root tokens, nav section), the 404 catch-all and a returned 4xx HTTPError staying off the 500 path, the echo-default JSON fallback for a theme without 500, and a 500 template that fails at execution falling back cleanly. Render tests cover ServerError output/BaseView and HasPage true/false. Full gates: gofmt -l . (clean), go build ./..., go vet ./..., go test -race ./... (83 ok / 37 no-test, 0 failures). Runtime: just bin, then a throwaway /tmp app (config + site + web providers, fixture theme with 500.html) served /boom and /panic as HTTP 500 text/html; charset=UTF-8 + Cache-Control: no-cache with the themed body, /nope 404 unchanged, and the same routes with a theme lacking 500.html returned echo default application/json 500; ./hex site serve on the same theme booted and served / (200) and /nope (404). golangci-lint is not installed locally, so lint runs in CI.

Review: independent subagent, 2 rounds; round 1 = 4/4 ACs PASS, 0 blocking findings (7 optional nits); round 2 verified the added render-failure test and reconfirmed 4/4 PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: site/render renders a themed "500" page through the shared BaseView and reports template presence (ServerError/ServerErrorView/HasPage); site/provider installs an echo HTTPErrorHandler in Boot for themes that ship a 500 page, so returned 5xx errors and recovered panics render it with the original status, text/html; charset=UTF-8 and Cache-Control: no-cache. Why: served sites had only a themed 404; server errors fell through to echo JSON. Without a 500 template the provider leaves error handling as it was, so nothing errors at boot and echo defaults apply. Verification: gofmt/go build/go vet clean, go test -race ./... green (83 ok), plus a real served smoke test against a throwaway app and the built CLI. Risks: the handler is global to the echo instance, so non-HTML site routes (/search-index.json, /api/graph) also render an HTML 500 when the theme has a 500 page — accepted, per the ticket, and reversible by removing the theme template; repo-shipped themes (docs/wiki, examples/wiki) have no 500.html yet (dogfooding them is a separate ticket).
<!-- SECTION:FINAL_SUMMARY:END -->
