---
id: TASK-79
title: 'CI: site/frontend job + docs-site publishing path'
status: To Do
assignee: []
created_date: '2026-12-06T19:21:00Z'
updated_date: '2026-12-07T00:30:00Z'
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
- [ ] #1 CI job builds docs/wiki + examples/wiki frontends with pnpm and builds both sites with the freshly-built binary.
- [ ] #2 Artifact assertions cover index.html, search-index.json, graph.json, css and js.
- [ ] #3 A documented publishing path exists (artifact/Pages) or the parked docs-site block is removed.
- [ ] #4 ADR-0023, decision-11, justfile, AGENTS.md and docs/wiki/README no longer claim CI does something it does not.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Publishing decided 2026-12-06: release artifact only — CI builds the docs site on every push, the release workflow builds it and attaches a versioned archive (e.g. hex-docs-site-<tag>.tar.gz) to the GitHub Release. No GitHub Pages, no repo settings, no gh-pages branch; Pages can be added later without rework.
<!-- SECTION:NOTES:END -->
