---
id: TASK-174
title: 'view/site: wire scoped Lua scripts into providers and embeds'
status: Done
assignee: []
created_date: '2026-12-15T17:15:00Z'
updated_date: '2026-12-15T19:50:00Z'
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
- [x] #1 view/provider and site/render construct scoped script loaders before template parsing; site theme scripts resolve through the merged theme overlay FS.
- [x] #2 Generated web/views/views.go embeds arbitrary script files at any depth, not only layouts/pages; make frontend/init templates and examples are updated.
- [x] #3 The same script funcs are available to .gotmpl, Markdown and Pug templates where those preprocessors are enabled; jade.RuntimeFuncMap merging is supported.
- [x] #4 Site preview/gen docs and provider tests cover scripts and scope behavior; no script execution in the browser.
- [x] #5 gofmt, vet, build, race tests, docs-site/example-site and examples pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Wire scoped script loading into view/provider (with Dir support, ownership/close), site/render (merged theme overlay FS, close), and ensure preview/gen docs/export/provider share it via sitecfg.ResolveProfile.
2. Add jade RuntimeFuncMap merging seam and apply it in view/provider and site/theme/render bundles.
3. Update generated web/views embed templates, init/frontend/docs scaffolds, and examples for arbitrary-depth script embedding; update fixture tests.
4. Add black-box testdata fixtures/tests for provider + site/render script loading, overlay scopes, gotmpl/Markdown/Pug sharing, Jade runtime merging, concurrency/reload, and preview/export/gen docs parity.
5. Run gofmt, go build, go vet, race tests, just docs-site, just example-site, just examples; independent review; check ACs and commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Wired view/lua into view/provider (LoadDir over the template scan root, loader lifecycle/Shutdown, error cleanup) and site/render (load over the merged theme overlay FS before view.NewBundle, Renderer.Close; site/provider reload/Shutdown and export close it). Added jade.RuntimeFuncMap/MergeFuncs seam and merged it in provider/theme/render bundles. Scoped scripts now serve .gotmpl, opted-in Markdown, and Pug through the shared bundle, with preview/gen docs/export parity via sitecfg.ResolveProfile. Updated init/frontend/docs scaffold templates and swapi example to //go:embed all:* for arbitrary-depth scripts, and updated example go.mod/go.sum for transitive view packages. Made statePool.close wait for active borrowed states before closing Lua environments, and cleaned up failed-Boot snapshots in site/provider. Added black-box testdata fixtures/tests for provider/render script loading, Dir scan-root scopes, overlay script resolution/shadowing, subdirectory scope shadowing, gotmpl/Markdown/Pug sharing, Jade merge layering, concurrent renders, theme-script watch reload, preview/export/gen docs parity, and scaffold embed output. Evidence: gofmt clean; go build ./...; go vet ./...; go test -race ./...; just examples; just docs-site; just example-site; go run ./cmd/hex gen man + clean docs/man diff. Independent review round 2: 5/5 ACs PASS, 0 blocking findings. golangci-lint on changed packages shows only the 6 pre-existing baseline funlen/gocognit findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: wired directory-scoped Lua/Teal/Fennel template scripts into view/provider and site/render (including merged theme overlay FS), added renderer/provider loader cleanup and graceful pool close, added jade RuntimeFuncMap/MergeFuncs merging, updated generated web/views embeds and docs/frontend/init scaffolds plus swapi example, and added fixture-driven tests for script loading, scopes, preprocessors, concurrency/reload, and docs/export/preview parity. Why: TASK-174 connects the TASK-171..173 script/scope/bridge work to all served, previewed, and exported view paths without path-specific docs exceptions or browser script execution. Verification: gofmt, go build, go vet, go test -race ./..., just examples, just docs-site, just example-site, man-check; reviewer verdict 5/5 ACs PASS, 0 blocking findings. Risks: user-facing docs/reference still show the old embed directive and remain for TASK-175; shutdown-window new requests after view/provider starts closing Lua pools can receive a clean closed-pool error while the web provider drains.
<!-- SECTION:FINAL_SUMMARY:END -->
