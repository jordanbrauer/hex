---
id: TASK-79
title: 'CI: site/frontend job + docs-site publishing path'
status: Done
assignee: []
created_date: '2026-12-06T19:21:00Z'
updated_date: '2026-12-07T00:38:00Z'
labels:
  - ci
  - site
milestone: m-6
dependencies: []
ordinal: 79000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Groom finding F24. TASK-69 is Done but its CI half never landed: `.github/workflows/ci.yml` has no Node/npm step, and the `docs-site` job sits commented out in `release.yml`. Add a CI job that runs `npm ci && npm run build` in docs/wiki (and examples/wiki), then `go run ./cmd/hex site build docs/wiki/content --theme docs/wiki/theme --assets docs/wiki/public --out dist/wiki` and asserts index.html, search-index.json, graph.json and the built css/js exist; decide the publishing path (upload artifact / Pages) or delete the parked block. Amend the claims in ADR-0023, decision-11, justfile comments, AGENTS.md and docs/wiki/README to match whatever is true afterwards.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 CI job builds docs/wiki + examples/wiki frontends with pnpm and builds both sites with the freshly-built binary.
- [x] #2 Artifact assertions cover index.html, search-index.json, graph.json, css and js.
- [x] #3 A documented publishing path exists (artifact/Pages) or the parked docs-site block is removed.
- [x] #4 ADR-0023, decision-11, justfile, AGENTS.md and docs/wiki/README no longer claim CI does something it does not.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Extend the justfile: build both wikis' frontends (frontend, frontend-example) from one place, and make `docs-site` build from scratch and assert index.html, search-index.json, graph.json, assets/css/app.css, assets/js/app.js, stats/index.html.
2. Add a `docs-site` CI job (Node + Go + just) that runs `just frontend-example` and `just docs-site`; no publish/upload artifact, no committed dist/public.
3. Enable the parked release `docs-site` job: run `just docs-site`, tar dist/wiki as hex-docs-site-<tag>.tar.gz, `gh release upload --clobber` (not GoReleaser extra-files: --clean owns dist/ and Node does not belong in before hooks).
4. Update ADR-0023, decision-11, AGENTS.md CI/job list + recipe list, justfile comments, docs/wiki/README.md, docs/wiki/content/release.md and README.md so they describe validate-on-push / attach-on-release, not a deployed site.
5. Verify: gofmt -l ., go vet ./..., go test -race ./..., just docs-site locally with each asserted file checked, actionlint on both workflows, dry-run the tar/gh command shape (no network), independent review, one commit.

Plan update (as built): the example wiki build became `just example-site` (frontend-example + bin + example site + the shared `assert-site` helper) so CI runs two recipes — `just example-site`, `just docs-site` — and the artifact checks are one private recipe, not inline in `docs-site`. The justfile relies on `hex site build` wiping --out instead of `rm -rf`; the release job uploads via `gh release upload --clobber --repo "$GITHUB_REPOSITORY"`. Independent review rounds 1 and 2: 4/4 ACs PASS, 0 blocking.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Publishing decided 2026-12-06: release artifact only — CI builds the docs site on every push, the release workflow builds it and attaches a versioned archive (e.g. hex-docs-site-<tag>.tar.gz) to the GitHub Release. No GitHub Pages, no repo settings, no gh-pages branch; Pages can be added later without rework.

Built:
- .github/workflows/ci.yml gains a `docs-site` job (setup-go, setup-node@v7 with npm cache over both wiki lockfiles, setup-just 1.59.0) that runs `just example-site` then `just docs-site`. No upload/commit step: the artifact is release-only.
- justfile is the single home of the build sequence: `frontend` / `frontend-example` (npm ci + vite), `docs-site` (frontend + bin + `./hex site build docs/wiki/content --out dist/wiki` + assertion), `example-site` (same for examples/wiki), and `[private] assert-site dir` asserting index.html, search-index.json, graph.json, assets/css/app.css, assets/js/app.js and stats/index.html are non-empty (exit 1 otherwise). `hex site build` wipes --out, so the assertions only see this run's output.
- .github/workflows/release.yml: the parked docs-site block is enabled (needs: [release]), runs `just docs-site`, tars dist/wiki to hex-docs-site-<tag>.tar.gz (archive root = site root), and attaches it with `gh release upload --clobber --repo $GITHUB_REPOSITORY` using the existing contents: write token. Chose gh over GoReleaser extra-files: --clean owns goreleaser's dist/ and extra-files would drag Node/Vite into its before hooks and break --snapshot for anyone without Node.
- Claims fixed in ADR-0023, decision-11, justfile comments, AGENTS.md, CONTRIBUTING.md, README.md, docs/wiki/README.md and docs/wiki/content/release.md (the ticket said docs/release.md; the real file is docs/wiki/content/release.md). All now say validate-on-push (main + PRs) / attach-on-release, never a Pages deploy. The release doc also notes the tarball is not in GoReleaser's checksums.txt.

Evidence: actionlint clean on both workflows; gofmt -s -l . empty; go build ./...; go vet ./...; go test -race ./... green; `just docs-site` and `just example-site` build and verify (dist/wiki and dist/wiki-example); negative assertion `just assert-site` on a copy with assets/js/app.js removed exits 1; `tar -czf ... -C dist/wiki .` lists ./index.html at the archive root; git status shows only the intended files (dist/, public/, ./hex, man/ gitignored). golangci-lint cannot typecheck here (export-data mismatch) and the diff has no Go files, so just lint/check is deferred to CI. GitHub Actions cannot be run locally; workflow YAML was validated with actionlint plus review.

Left out: npm stays per the owner decision (TASK-81 switches npm->pnpm), so AC #1's "pnpm" wording is stale ticket text and was not edited; the CI job builds both frontends and both sites with the freshly built binary under npm. No Pages, no gh-pages, no published site.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added the missing CI half of TASK-69 and settled the docs-site publishing path as release-artifact-only. A new `docs-site` CI job builds both wiki frontends and both sites from a clean checkout via `just example-site` + `just docs-site`, and fails if index.html, search-index.json, graph.json, assets/css/app.css, assets/js/app.js or stats/index.html is missing or empty. The parked release `docs-site` job is enabled: it reuses `just docs-site`, packs dist/wiki as hex-docs-site-<tag>.tar.gz, and attaches it to the GitHub Release with `gh release upload` (not GoReleaser extra-files, because --clean owns dist/ and Node does not belong in its before hooks). The build sequence and assertions live in the justfile only, so TASK-81's npm->pnpm switch does not touch build commands in YAML. ADR-0023, decision-11, justfile comments, AGENTS.md, CONTRIBUTING.md, README.md, docs/wiki/README.md and docs/wiki/content/release.md now describe validate-on-push (main + PRs) and attach-on-release, with no Pages/gh-pages claims. Verification: actionlint clean, gofmt/go build/go vet clean, go test -race ./... green, real `just docs-site`/`just example-site` runs with assertions (failure path proven), local tar root check. Risks: GitHub Actions cannot run locally (YAML validated by actionlint + review); the tarball is not in GoReleaser's checksums.txt (documented).
<!-- SECTION:FINAL_SUMMARY:END -->
