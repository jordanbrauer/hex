---
id: TASK-10
title: Add govulncheck and CodeQL to CI
status: Done
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-07T03:28:00Z'
labels:
  - ci
milestone: m-6
dependencies: []
references:
  - .backlog/docs/doc-4 - Static-Analysis-Audit.md
ordinal: 10000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
.backlog/docs/doc-4 - Static-Analysis-Audit.md lists govulncheck and CodeQL as planned but not started.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A `just vuln` recipe runs govulncheck over ./... using a pinned version (via go run outside go.mod or the official action), documented in the recipe comment; it fails on findings.
- [x] #2 A CI job runs govulncheck on push to main and PRs (ubuntu, Go from go.mod), pinned, with the same behaviour as the local recipe; workflow YAML passes actionlint.
- [x] #3 .github/workflows/codeql.yml exists with the standard Go query pack: triggers on push/PR to main plus a weekly schedule, permissions security-events: write, init → autobuild → analyze pinned to github/codeql-action v3.
- [x] #4 doc-4 status table marks rows 1-2 done, and AGENTS.md/CONTRIBUTING.md CI job lists mention the security workflows; no stale "planned but not started" claims remain.
- [x] #5 No new module dependencies; gofmt/vet/race still green; the workflow files are valid YAML and actionlint-clean.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add `vuln` recipe to justfile (pinned govulncheck v1.10.0 via `go run`, outside go.mod), deliberately not folded into `check` (network).
2. Add `vuln` job to .github/workflows/ci.yml running `just vuln` (ubuntu, Go from go.mod, setup-just pinned 1.59.0) so local and CI share one pin.
3. Add .github/workflows/codeql.yml: Go, default query pack, push/PR to main + weekly cron, security-events: write, init -> autobuild -> analyze on github/codeql-action v3.
4. Update doc-4 rows 1-2 to Done and remove "not started"/"not wired up" prose; add `just vuln` + the security jobs to AGENTS.md and CONTRIBUTING.md; mention codeql.yml in dependabot.yml comment.
5. Verify: gofmt/go build/go vet/go test -race green, go.mod untouched, actionlint clean on both workflows, run `just vuln` for evidence.
No new tests: this is CI/tooling YAML + recipes, no Go behaviour to test.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Written at pickup (2026-12-06) from doc-4 rows 1-2. Keep this ticket to CI/tooling: no application code changes, no go.mod additions (govulncheck runs via the pinned action or go run outside the module graph).

Implemented 2026-12-07 (ci/tooling only; no Go source, no go.mod/go.sum changes).

WHAT LANDED
- `just vuln` (justfile): `go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...`. Pinned in the recipe and run outside the module graph, so govulncheck is a dev/CI tool and never a hex dependency. Exits non-zero on any reachable vulnerability.
- `vuln` job in .github/workflows/ci.yml: ubuntu-latest, actions/setup-go@v6 with go-version-file: go.mod, setup-just@v4 (1.59.0), then `just vuln`. Runs on the existing workflow triggers (push to main + every PR).
- .github/workflows/codeql.yml: Go only, default (security) query pack (no `queries:`/`packs:` override), triggers push/PR to main + weekly cron (Mon 06:17 UTC), `permissions: security-events: write` (+ contents/actions read), github/codeql-action init -> autobuild -> analyze @v3. Results go to Security -> Code scanning; nothing depends on the job.
- doc-4 rows 1-2 -> Done, and its "not started"/"not wired up"/"not yet added" prose de-staled; AGENTS.md + CONTRIBUTING.md recipe lists and CI job lists updated (seven -> eight jobs in ci.yml, plus the separate codeql workflow); dependabot.yml actions comment now names codeql.yml.

DECISIONS
- CI runs the recipe (`just vuln`) instead of `golang/govulncheck-action`. The action is a composite that runs `go install golang.org/x/vuln/cmd/govulncheck@latest` with no version input, so it cannot satisfy "pinned" and would drift from the local pin; running the recipe keeps one pin and identical behaviour (same reasoning the `examples` and `integration` jobs use).
- `vuln` is deliberately NOT part of `just check`: govulncheck needs the network for vuln.go.dev, and `check` is hermetic (like `examples`). It is a CI job of its own.
- Scope: root module only. The nested example modules (`examples/*/go.mod`) are not scanned; they would need a per-module loop and no ticket asks for it.

EVIDENCE
- `just vuln` -> exit 1, "Your code is affected by 18 vulnerabilities from 4 modules" on 2026-12-07 (symbol-level reachability, not module-level noise; the module count varies with how the vuln DB groups the advisories that day, the 18 findings below are what matters):
  * github.com/labstack/echo/v4 v4.15.4 -> v4.16.3 (GO-2026-6872/6873/6875/6876/6877/6879/6881/6883)
  * golang.org/x/net v0.57.0 -> v0.62.0 (GO-2026-6603/6610/6611/6612/6617/6860)
  * google.golang.org/grpc v1.81.1 -> v1.83.1 (GO-2026-6061/6348)
  * go.opentelemetry.io/otel/{sdk,trace} v1.44.0 -> v1.47.0 (GO-2026-6974)
  * go.opentelemetry.io/otel/exporters/otlp/{otlptrace,otlptracegrpc} v1.44.0 -> v1.45.0 (GO-2026-6505)
- Consequence, stated plainly: the new `vuln` job will be RED on main until those dependency bumps land. That is the gate working, not a regression - it is reported here, not suppressed (no continue-on-error, no output format that always exits 0). Fixing the CVEs is out of this ticket per the owner (and NOT trivial: a probe bumping echo/x-net/grpc/otel-core in a scratch worktree still left GO-2026-6505 because the otel exporters have to move to >= v1.45.0 together, so it needs one coordinated otel module upgrade plus a full race run). Follow-up filed as TASK-113 (bump the five module families above, then confirm `just vuln` is clean).
- Gate: `gofmt -l .` empty, `go build ./...` ok, `go vet ./...` ok, `go vet -tags=integration ./...` ok, `go test -race ./...` ok (86 packages, 0 failures). `git diff cbb117e -- go.mod go.sum` empty (also empty after running `just vuln`).
- YAML: actionlint 1.7.12 on ci.yml + codeql.yml + release.yml -> exit 0, no findings; all three workflows plus dependabot.yml parse as YAML.
- `just lint` / `just check` NOT run: golangci-lint cannot typecheck on this machine (export-data mismatch). Lint/gofmt/man-check are deferred to the CI `qa`/`docs` jobs.

REVIEW
- Independent reviewer round 1: 5/5 ACs PASS, 1 blocking finding (the codeql.yml concurrency comment claimed the weekly scan had its own group, but the group key was ref-only, so a push to main could cancel it) plus a wrong `examples` cross-reference in the justfile comment. Both fixed: the concurrency group now includes github.event_name, and the justfile comment states the opposite-of-examples rationale correctly. timeout-minutes raised 30 -> 60 for cold CodeQL runs.
- Independent reviewer round 2 (fresh agent, same AC list): 5/5 ACs PASS, 0 blocking findings; re-ran actionlint, gofmt, build, vet (both tags), go test -race, `just vuln`, and the repo-wide stale-claim grep.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added a `just vuln` recipe (govulncheck v1.10.0 pinned in the recipe, run via `go run` outside go.mod) and a `vuln` CI job that runs that same recipe on push to main and every PR; added .github/workflows/codeql.yml (Go, default security pack, push/PR to main + weekly cron, security-events: write, github/codeql-action v3 init -> autobuild -> analyze). Updated doc-4 rows 1-2 to Done and de-staled its prose, listed `just vuln` and the security jobs in AGENTS.md and CONTRIBUTING.md (seven -> eight ci.yml jobs), and named codeql.yml in dependabot.yml.

Why: doc-4 rows 1-2 were the two cheapest, highest-signal static-analysis gaps left. govulncheck matches dependencies against the Go vuln DB *and* the call graph; CodeQL adds taint/dataflow coverage that the lenient golangci set cannot approximate.

Verification: gofmt -l . empty; go build ./...; go vet ./... and go vet -tags=integration ./...; go test -race ./... (86 packages ok); actionlint 1.7.12 on ci.yml + codeql.yml + release.yml exit 0; all workflows parse as YAML; `git diff cbb117e -- go.mod go.sum` empty. `just lint`/`just check` not run locally (golangci-lint cannot typecheck on this machine) - lint is deferred to the CI qa job. Independent review: round 1 found one blocking codeql.yml concurrency defect (fixed), round 2 clean, 5/5 ACs PASS.

Risk / follow-up: `just vuln` currently reports 18 reachable vulnerabilities (echo v4.15.4, x/net v0.57.0, grpc v1.81.1, otel core/exporters v1.44.0 - all have fixed versions), so the new `vuln` job will be RED on main until they are bumped. Deliberate: failing on findings is the point, and nothing is suppressed. Tracked as TASK-113. Secondary gap: govulncheck scans only the root module; the nested example modules are not scanned (documented in the recipe/job comments).
<!-- SECTION:FINAL_SUMMARY:END -->
