---
id: TASK-113
title: Bump the dependencies govulncheck flags
status: To Do
assignee: []
created_date: '2026-12-07T03:27:00Z'
labels:
  - security
  - ci
milestone: m-6
dependencies:
  - TASK-10
ordinal: 113000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The `vuln` job added by TASK-10 runs govulncheck over the root module and currently fails: 18 reachable vulnerabilities across five module families, all with fixed versions available upstream. Until they are bumped, CI is red on main and every PR. Go module hygiene only — stay on echo v4 (the Echo v5 upgrade is TASK-98's scope, not this ticket).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 go.mod/go.sum bump github.com/labstack/echo/v4 to >= v4.16.3 (still v4), golang.org/x/net to >= v0.62.0, google.golang.org/grpc to >= v1.83.1, go.opentelemetry.io/otel core to >= v1.47.0 and the otlp trace exporters to >= v1.45.0, then go mod tidy.
- [ ] #2 just vuln exits 0, and the vuln job in .github/workflows/ci.yml goes green.
- [ ] #3 No application code changes unless an upstream API forces them; list any that were needed in the notes.
- [ ] #4 gofmt -l . is empty, go build/vet ./... pass, go test -race ./... passes, and just examples passes.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Filed by TASK-10 (which added the gate that catches these). Findings as of 2026-12-07 from `just vuln`: echo/v4 v4.15.4 -> v4.16.3 (GO-2026-6872/6873/6875/6876/6877/6879/6881/6883); x/net v0.57.0 -> v0.62.0 (GO-2026-6603/6610/6611/6612/6617/6860); grpc v1.81.1 -> v1.83.1 (GO-2026-6061/6348); otel sdk+trace v1.44.0 -> v1.47.0 (GO-2026-6974); otel otlptrace+otlptracegrpc v1.44.0 -> v1.45.0 (GO-2026-6505). A probe bumping only echo/x-net/grpc/otel-core in a scratch worktree still left GO-2026-6505, so the otel modules (core, sdk, sdk/metric, metric, trace and every exporter) have to move as one coordinated set. Hex's own code rarely calls these paths directly, but govulncheck reports them reachable through disk.Copy, web compress, telemetry setup and lua's embedded runtime.
<!-- SECTION:NOTES:END -->
