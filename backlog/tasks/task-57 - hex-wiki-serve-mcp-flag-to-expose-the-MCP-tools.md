---
id: TASK-57
title: 'hex wiki serve: --mcp flag to expose the MCP tools'
status: Done
assignee: []
created_date: '2026-12-05T16:42:00Z'
updated_date: '2026-12-05T21:00:00Z'
labels:
  - feature
  - wiki
milestone: m-3
dependencies: []
ordinal: 57000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
wiki/provider registers search_wiki/get_entry/list_sections/list_tags when an mcp.Server is bound (TASK-46), but the serve command boots no mcp provider — so the CLI-served site has no /mcp endpoint. Add a --mcp flag that registers mcp/provider (plus its config source) in the serve kernel; print the endpoint in the startup log when enabled.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex site serve accepts --mcp, registering mcp/provider and its embedded config source in the serve kernel so the served site exposes the MCP endpoint, and the startup log prints that endpoint
- [x] #2 The serve kernel registers providers in an order where the mcp server is bound before site/provider's Boot registers tools on it, and /mcp is mounted before web/provider's Boot starts accepting requests
- [x] #3 site/provider still registers search_wiki, get_entry, list_sections and list_tags when an *mcp.Server is bound, and an MCP client can list and call them through hex site serve --mcp
- [x] #4 With the flag off, serving is unchanged: no /mcp route (404) and no MCP log line
- [x] #5 Black-box tests in cmd/hex/app/command/site/serve cover flag off (no route, no log line), flag on (route present, four tools listed), and the mcp config namespace loading without error
- [x] #6 long.md/example.sh document --mcp and docs/man is regenerated with gen-man
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add the --mcp flag and Options.MCP to cmd/hex/app/command/site/serve, registering mcpprovider.Configs() as a config source and &mcpprovider.Provider{} in the serve kernel, ordered config -> search -> mcp -> site -> web so the server is bound before site Boot registers tools and /mcp is mounted before web Boot listens.
2. Resolve the bound *mcp.Server after Bootstrap and log the endpoint path in the startup log only when --mcp is set.
3. Verify site/provider tool registration survives the wiki->site rename (mcp tools search_wiki/get_entry/list_sections/list_tags).
4. Add black-box serve tests (package serve_test): flag off => POST/GET /mcp not served and no MCP log line; flag on => JSON-RPC initialize + tools/list + tools/call search_wiki through the real port, and the logged endpoint is the config default /mcp (proving the mcp namespace decoded).
5. Document --mcp in serve/long.md + example.sh, regenerate docs/man, run gofmt/build/vet/test -race, and exercise the built binary end to end.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented the --mcp flag on hex site serve (package cmd/hex/app/command/site/serve; names post-TASK-77 rename).

Design:
- Options.MCP plumbed from the --mcp flag. When set, Serve adds mcpprovider.Configs() to the hex/config sources (before the generated site.toml/server.toml overrides) and &mcpprovider.Provider{} to the kernel. When off, the source list and provider list are byte-for-byte the pre-change wiring.
- Registration order is config -> search -> mcp -> site -> web. Two-phase bootstrap runs every Register before any Boot, so mcp/provider binds 'mcp' before site/provider.Boot resolves it to register the four tools; and mcp/provider.Boot mounts GET/POST/DELETE at the path plus site/provider.Boot mounts its routes both before web/provider.Boot starts accepting requests (same class of race TASK-56 fixed for the listener).
- After Bootstrap, with --mcp only, Serve resolves *mcp.Server from the container and logs 'site: MCP endpoint exposed addr=<addr> path=<server.Path()>'; the path comes from the mcp config namespace (embedded default /mcp), so a missing config source would fail mcp/provider.Register with 'config: unknown namespace'.
- site/provider (TASK-46 wiring) still registers search_wiki/get_entry/list_sections/list_tags on the bound *mcp.Server after the rename; verified live through the CLI.

Evidence:
- Black-box serve tests (package serve_test): TestServe_mcpFlagOffLeavesNoMCPRoute (GET /mcp = 404, POST /mcp = 4xx, no 'MCP endpoint' log line) and TestServe_mcpFlagExposesTheSiteTools (startup log carries addr + path=/mcp, real mcp-go streamable client initializes, lists all four tools, tools/call search_wiki returns the served /guides/getting-started entry). A probe with mcpprovider.Configs() removed failed in 0.06s with 'Serve exited before becoming ready: ... config: unknown namespace mcp', which is what the startServe readiness loop surfaces.
- Manual, built with just bin: ./hex --verbose site serve <tmp content> --theme cmd/hex/app/command/site/testdata/theme --dev --mcp --addr 127.0.0.1:<free port> logged 'INFO site: MCP endpoint exposed addr=... path=/mcp'; POST initialize returned protocolVersion 2025-03-26 + serverInfo hex; tools/list = [get_entry list_sections list_tags search_wiki]; tools/call search_wiki {query:connection} returned /guides/getting-started. Without --mcp: GET /mcp = 404, POST /mcp = 405, no MCP log line. (hex/log defaults to FatalLevel, hence --verbose.)
- Docs: serve/long.md documents the flag and the four tools, serve/example.sh gains a --mcp example, and docs/man/hex.1.md was regenerated with 'go run ./cmd/hex gen-man' (re-running changes nothing).
- Gates: gofmt -l . clean, go build ./..., go vet ./..., go test -race ./... green (120 packages scanned: 83 ok + 37 no test files, exit 0); serve package -race -count=2 x2 green. golangci-lint is not installed locally: lint deferred to CI.
- Review: two rounds from independent subagents (fresh contexts), both 6/6 ACs PASS with 0 blocking findings; round-1 nits were applied (early Serve failure surfaced in tests, stricter flag-off POST assertion, bounded HTTP client in test helpers, help/long.md wording) and round 2 re-verified the whole diff.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: 'hex site serve' accepts --mcp; it registers mcp/provider and its embedded config source in the site kernel (order config -> search -> mcp -> site -> web) so the served site exposes the streamable-HTTP MCP endpoint with the site's four read-only tools (search_wiki, get_entry, list_sections, list_tags), and logs the endpoint (addr + path) at startup. long.md/example.sh/manpage document it.
Why: the CLI-served site had no /mcp endpoint even though site/provider registers MCP tools when an *mcp.Server is bound (TASK-46), so CLI-served docs could not be queried by an MCP client.
Verification: gofmt clean; go build ./...; go vet ./...; go test -race ./... green (83 ok / 37 no-test packages, exit 0); new black-box serve tests exercise flag off (404, no log line) and flag on (log line, initialize, tools/list of all four tools, tools/call search_wiki); a probe with the mcp config source removed fails fast with 'unknown namespace mcp'; manual ./hex site serve --dev --mcp run exercised /mcp over the real port and confirmed 404/405 + no log line without the flag; gen-man idempotent. golangci-lint unavailable locally (deferred to CI).
Risks: serve offers no CLI override for the MCP path (it follows the mcp config namespace's embedded default /mcp); the log line is only visible at info level or with --verbose, like the existing serve logs.
<!-- SECTION:FINAL_SUMMARY:END -->
