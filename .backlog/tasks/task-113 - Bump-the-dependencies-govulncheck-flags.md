---
id: TASK-113
title: Bump the dependencies govulncheck flags
status: Done
assignee: []
created_date: '2026-12-07T03:27:00Z'
updated_date: '2026-12-07T03:48:00Z'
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
- [x] #1 go.mod/go.sum bump github.com/labstack/echo/v4 to >= v4.16.3 (still v4), golang.org/x/net to >= v0.62.0, google.golang.org/grpc to >= v1.83.1, go.opentelemetry.io/otel core to >= v1.47.0 and the otlp trace exporters to >= v1.45.0, then go mod tidy.
- [x] #2 just vuln exits 0, and the vuln job in .github/workflows/ci.yml goes green.
- [x] #3 No application code changes unless an upstream API forces them; list any that were needed in the notes.
- [x] #4 gofmt -l . is empty, go build/vet ./... pass, go test -race ./... passes, and just examples passes.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Record baseline: `go list -m all`, `just vuln` (18 reachable vulns, 5 modules).
2. Bump echo/v4 (>=v4.16.3, stay v4), x/net (>=v0.62.0) + x/* siblings, grpc (>=v1.83.1) and genproto if required.
3. Bump the whole otel set (core/sdk/sdk/metric/metric/trace, otlpmetric*, otlptrace*, stdout*) as one coordinated train to >=v1.47.0 / otlptrace >=v1.45.0, with the contrib modules on the matching release; `go mod tidy`.
4. Iterate `just vuln` until it exits 0 with no reachable vulnerabilities (AC2). One module-level advisory stays after the AC set (GO-2026-5932, x/crypto/openpgp), so take the x family to its latest (crypto v0.60.0) and make the scan fully clean.
5. `go mod tidy` the two example modules, whose go.mod/go.sum go stale against the bumped root; run `just examples` (AC4).
6. Gates: gofmt -l ., go build ./..., go vet ./... (+ -tags=integration), go test -race ./..., just examples, just vuln, manpage drift (AC3/AC4).
7. Independent reviewer subagent on the diff; fix findings and re-review (cap two rounds).
8. Record notes/final summary, check every AC with evidence, mark Done, one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Bumped in one coordinated pass; no application code changes were forced (AC3).

Direct (root go.mod):
- github.com/labstack/echo/v4 v4.15.4 -> v4.16.6 (still v4; latest patch on the fixed v4.16 line). Clears GO-2026-6872/6873/6875/6876/6877/6879/6881/6883.
- golang.org/x/net v0.57.0 -> v0.63.0 (>= the v0.62.0 the ticket names; latest on the x/net line). Clears GO-2026-6603/6610/6611/6612/6617/6860.
- golang.org/x/crypto v0.54.0 -> v0.60.0. Not in the ticket's AC list, but govulncheck reported module-level GO-2026-5932 ("golang.org/x/crypto/openpgp is unmaintained, unsafe by design") against the v0.58.0 that x/net v0.62.0 alone resolves to. hex never imports openpgp (only x/crypto/argon2, in hash/password.go), so it was never reachable, but v0.60.0 clears the last module-level line and makes the scan fully clean. The rest of the x family moved with it: text v0.40.0 -> v0.44.0, sys v0.47.0 -> v0.50.0, sync v0.22.0 -> v0.25.0 (plus test-only x/mod, x/term, x/tools).
- google.golang.org/grpc v1.81.1 -> v1.83.2 (still an indirect requirement; the AC's v1.83.1 clears GO-2026-6061/6348, but go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc v0.72.0 and otlptracegrpc/otlpmetricgrpc v1.47.0 each pin grpc v1.83.2, so MVS floors it there; otel core itself carries no grpc requirement).
- Full otel train v1.44.0 -> v1.47.0: otel, otel/sdk, otel/sdk/metric, otel/metric, otel/trace, exporters/otlp/otlpmetric/otlpmetricgrpc, exporters/otlp/otlptrace, exporters/otlp/otlptrace/otlptracegrpc, exporters/stdout/stdoutmetric, exporters/stdout/stdouttrace. Clears GO-2026-6974 and GO-2026-6505 (the residual TASK-10's probe hit when only otel core moved).
- go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp and .../google.golang.org/grpc/otelgrpc v0.69.0 -> v0.72.0, the contrib release cut against otel v1.47.0. v0.73.0 pins otel v1.48.0 and was deliberately not taken: the ticket names v1.47.0 and moving further only adds unrequested churn.

Transitive churn (MVS only; no new direct dependency, no new require line beyond the indirect otel/log):
- genproto/googleapis/{api,rpc} -> v0.0.0-20260928230214-8a89bd6388cc; protobuf v1.36.12-0.20260120151049-f2248ac996af -> v1.36.12; grpc-gateway/v2 v2.29.0 -> v2.30.0; go-logr/logr v1.4.3 -> v1.4.4; go.yaml.in/yaml/v3 v3.0.4 -> v3.0.5; testify v1.11.1 -> v1.12.1 (test-only).
- go.opentelemetry.io/otel/log v0.20.0 -> v1.47.0 (the log module graduated to v1 on the same train; still indirect) and go.opentelemetry.io/proto/otlp v1.10.0 -> v1.11.0.
- go-openapi/* gained newer submodules in the module graph only (`go mod why -m` reports the main module does not need them); nothing hex imports changed.
- x/time v0.15.0 and x/oauth2 v0.36.0 deliberately left alone: nothing requires them to move and neither is flagged.

Examples: examples/bare-hex-app and examples/swapi are separate modules with `replace github.com/jordanbrauer/hex => ../..`, so the root bump left their go.mod/go.sum stale (`go build` failed with "updates to go.mod needed"). Ran `go mod tidy` in each; both picked up the same versions. The `go` directive is unchanged (1.26.5) in the root module and in both examples — no bump in this set demanded a newer language version.

Evidence (all from the repo root):
- before: `just vuln` -> exit 1, "Your code is affected by 18 vulnerabilities from 5 modules."
- after: `just vuln` -> exit 0, "No vulnerabilities found.", with no module-level residual line either; a `-scan package` run also reports 0.
- gofmt -l . -> empty; go build ./... -> ok; go vet ./... and go vet -tags=integration ./... -> ok; go test -race ./... -> every package passes; just examples -> both example modules build/vet/test green.
- `go run ./cmd/hex gen-man` + `git diff -- docs/man` -> no drift (no command-tree change).
- .github/workflows/ untouched; the `vuln` job runs `just vuln`, the same recipe that is now green. actionlint on .github/workflows/*.yml -> clean.
- golangci-lint v2.12.2 is installed locally but cannot typecheck against this go1.27.4 toolchain (`cannot decode "internal/goarch", export data version 5 is greater than maximum supported version 4`), so `just lint`/`just check` remain CI's job; its other two legs, `fmt-check` and `man-check`, both pass locally.

Deliberately out of scope (recorded, not fixed):
- Echo v4.16 hardened `Context.RealIP()`: it now returns the connection peer and ignores X-Forwarded-For/X-Real-IP unless `Echo.IPExtractor` is set (that is the GO-2026-687x fix). hex's access log emits `remote_ip` from `c.RealIP()` (web/middleware.go:51), so behind a reverse proxy that field now logs the proxy address instead of the client's. Nothing forced a code change (AC3) and the escape hatch already exists (a consumer sets `srv.Echo().IPExtractor = echo.ExtractIPFromXFFHeader(...)`), but hex should document this and/or offer a trusted-proxy option. Follow-up worth filing when the owner grooms the backlog.
- .backlog/decisions/decision-17 and TASK-98 mention "echo/v4 v4.15.4" incidentally while arguing v4 vs v5; the substance (hex stays on the v4 line) still holds, so those records were left untouched.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: root go.mod/go.sum and the two example modules (examples/bare-hex-app, examples/swapi) — echo/v4 v4.15.4 -> v4.16.6 (still v4), golang.org/x/net v0.57.0 -> v0.63.0 with x/{crypto,text,sys,sync} on the same set, google.golang.org/grpc v1.81.1 -> v1.83.2, the whole opentelemetry train v1.44.0 -> v1.47.0 (core, sdk, sdk/metric, metric, trace, otlp metric + trace + stdout exporters, log, proto/otlp) and otel/contrib otelhttp + otelgrpc v0.69.0 -> v0.72.0; genproto, protobuf, grpc-gateway and logr moved transitively through MVS. No .go file changed.

Why: TASK-10's vuln job runs govulncheck, which reported 18 reachable vulnerabilities from five module families and kept CI red on main and every PR. The otel modules had to move as one coordinated train — bumping only otel core left GO-2026-6505, exactly as TASK-10's probe found. x/crypto goes further than x/net strictly needs (v0.60.0) because the only remaining finding was module-level GO-2026-5932 on the unmaintained x/crypto/openpgp package; hex only imports x/crypto/argon2, so it was never reachable, but the bump leaves the scan fully clean.

Verification: just vuln exits 0 with 'No vulnerabilities found.' (was: exit 1, 18 vulnerabilities from 5 modules); gofmt -l . empty; go build ./... ok; go vet ./... and go vet -tags=integration ./... ok; go test -race ./... all packages pass; just examples passes for both example modules; manpages unchanged (gen-man + git diff -- docs/man clean); actionlint clean; no go directive change (1.26.5 everywhere). Independent reviewer: 4/4 ACs pass, 0 blocking findings over two rounds. just lint/just check remain CI's job — the local golangci-lint v2.12.2 cannot decode this go1.27.4 toolchain's export data.

Risks: Echo v4.16 hardened Context.RealIP() to ignore X-Forwarded-For/X-Real-IP unless Echo.IPExtractor is set, so hex's remote_ip access-log field now reports the proxy address behind a reverse proxy; recorded in the notes as an out-of-scope follow-up (consumers can already set srv.Echo().IPExtractor). otel v1.47 raises the default attribute-value depth limit to 64 — no hex call site is near it.
<!-- SECTION:FINAL_SUMMARY:END -->
