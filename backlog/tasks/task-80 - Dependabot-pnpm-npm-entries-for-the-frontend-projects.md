---
id: TASK-80
title: 'Dependabot: pnpm/npm entries for the frontend projects'
status: Done
assignee: []
created_date: '2026-12-06T19:21:00Z'
updated_date: '2026-12-07T15:05:00Z'
labels:
  - ci
milestone: m-6
dependencies: []
ordinal: 80000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Groom finding F25. `.github/dependabot.yml` covers gomod + github-actions only; docs/wiki, examples/wiki and examples/swapi frontends (alpinejs, htmx, flexsearch, tailwind, vite, vitest, biome) are never updated or alerted. Add weekly `npm` ecosystem entries for each frontend dir (dependabot reads pnpm-lock.yaml under the npm ecosystem).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 dependabot.yml has one npm-ecosystem entry per frontend project directory (docs/wiki, examples/wiki, examples/swapi), weekly, with the existing repo conventions (open-pull-requests-limit, minor/patch grouping where it matches the gomod entry).
- [x] #2 Entries point at pnpm lockfiles (directory-based detection), use the npm ecosystem as GitHub requires for pnpm, and do not reference npm-only artifacts (package-lock.json) that no longer exist.
- [x] #3 Config is valid YAML in Dependabot v2 shape; docs (AGENTS/CONTRIBUTING or the file comments) note that frontend deps are covered. State explicitly that PR generation is only verifiable on GitHub after merge.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add three weekly npm-ecosystem entries to .github/dependabot.yml for docs/wiki, examples/wiki, examples/swapi (directory detection of pnpm-lock.yaml, open-pull-requests-limit 10, grouped minor/patch like go-dependencies) with comments explaining npm-covers-pnpm and no package-lock.json.
2. Note the frontend coverage and the default-branch-only PR visibility in AGENTS.md and CONTRIBUTING.md.
3. Verify: YAML parses (python3 yaml), Dependabot v2 shape check, gofmt -l ., go vet ./..., go test -race ./..; record that PR generation is only verifiable on GitHub after merge.

3 (actual). Verify: yq + ruby psych parse the YAML (python3 PyYAML unavailable); npm dirs and grouped minor/patch confirmed via yq JSON; keys checked against schemastore dependabot-2.0.json; gofmt/vet/race green; record that PR generation is only verifiable on GitHub after merge.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Written at pickup (2026-12-07). All three frontends now commit pnpm-lock.yaml (TASK-81), which Dependabot handles under the npm ecosystem. AC "produces PRs" cannot be exercised locally — verify config shape and say so; GitHub only runs Dependabot on the default branch schedule.

Implemented 2026-12-07.
- .github/dependabot.yml: three new weekly `npm` entries — /docs/wiki, /examples/wiki, /examples/swapi — each with open-pull-requests-limit: 10 and a `frontend-dependencies` group covering minor+patch (majors stay separate), mirroring the root gomod `go-dependencies` convention. The comment block says the projects are pnpm, that `npm` is the ecosystem name GitHub requires for pnpm (directory detection finds the committed pnpm-lock.yaml), and that Dependabot only schedules on the default branch.
- AGENTS.md (Building and testing) and CONTRIBUTING.md (Node requirement bullet) now note the frontend lockfile coverage and the default-branch-only PR visibility.

Verification: `yq -o=json '.' .github/dependabot.yml` and `ruby -ryaml -e 'YAML.load_file(...)'` both parse it (python3 has no PyYAML in this env); 7 updates, npm directories == /docs/wiki, /examples/wiki, /examples/swapi; keys/enums cross-checked against schemastore dependabot-2.0.json (no JSON-Schema validator installed, so a documented-key + enum check, not a validator run). All three pnpm-lock.yaml are tracked; no package-lock.json/yarn.lock exists or is named in the config. actionlint does NOT validate dependabot.yml (workflow files only) — deliberately not used as evidence. Gates: gofmt -l . empty, go vet ./... clean, go test -race ./... exit 0 (87 packages ok). PR generation cannot be proven locally: GitHub only runs Dependabot against the default branch, so the entries are observable only after this lands on main. just check/lint deferred to CI (no local golangci-lint).
Review: independent subagent rounds 1 and 2 both 3/3 ACs pass, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: `.github/dependabot.yml` gained three weekly `npm`-ecosystem entries (directory /docs/wiki, /examples/wiki, /examples/swapi), each with open-pull-requests-limit 10 and a `frontend-dependencies` group for minor+patch so routine bumps arrive as one PR per project while majors stay separate; file comments explain that these are pnpm projects and that GitHub has no separate pnpm ecosystem — the npm name is what Dependabot requires for pnpm, and its directory detection reads the committed pnpm-lock.yaml; comments also state that Dependabot only schedules on the default branch. AGENTS.md and CONTRIBUTING.md now document the frontend coverage and that PRs are only observable after merge.

Why: the three Vite/Tailwind frontends (alpinejs, htmx, flexsearch, tailwind, vite, vitest, biome) were invisible to Dependabot — only gomod and github-actions were covered — so frontend vulnerabilities and stale pins were never surfaced.

Verification: yq and Ruby psych both parse the file; 7 updates with npm directories exactly the three frontends; keys/enums match schemastore dependabot-2.0.json (documented-key check, no JSON-Schema validator installed); all three pnpm-lock.yaml tracked and no npm-only lockfile exists or is referenced; gofmt -l . empty, go vet ./... clean, go test -race ./... exit 0 (87 packages ok). actionlint validates workflow files only, not dependabot.yml, so it was not used as evidence.

Risks: Dependabot PR generation (scheduling, pnpm lockfile parsing, group coalescing) cannot be proven locally — GitHub only schedules on the default branch, so the entries are observable only after this merges to main. just check/lint deferred to CI: no local golangci-lint.
<!-- SECTION:FINAL_SUMMARY:END -->
