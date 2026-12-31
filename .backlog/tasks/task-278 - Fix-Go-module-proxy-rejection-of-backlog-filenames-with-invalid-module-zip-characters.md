---
id: TASK-278
title: >-
  Fix Go module proxy rejection of backlog filenames with invalid module-zip
  characters
status: Done
assignee: []
created_date: '2026-12-31T16:28:00Z'
updated_date: '2026-12-31T16:39:00Z'
labels: []
milestone: m-22
dependencies: []
references:
  - >-
    https://github.com/jordanbrauer/hex/actions/runs/52679200745/job/163028923969
  - https://proxy.golang.org/github.com/jordanbrauer/hex/@v/v0.0.9-alpha.info
priority: high
type: bug
ordinal: 304000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The v0.0.9-alpha release published to GitHub, but proxy.golang.org returns "not found: create zip: ... malformed file path ... invalid char" for 24 tracked .backlog/tasks/*.md files whose names contain backticks or em dashes. pkg.go.dev indexing never completes because the Go module zip cannot be built.

See https://github.com/jordanbrauer/hex/actions/runs/52679200745/job/163028923969 and https://proxy.golang.org/github.com/jordanbrauer/hex/@v/v0.0.9-alpha.info
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 No file path under the Go module root contains characters rejected by the Go module zip spec, so building the module zip succeeds for the next release tag
- [x] #2 The release workflow or an earlier CI gate fails before publishing when a tracked path would make the module zip unbuildable
- [x] #3 Backlog task filenames are compatible with Go module zip paths, including for existing tracked backlog files and future task creation
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Rename the 24 tracked .backlog/tasks/*.md files with backtick/em-dash names to module-zip-safe slugs.
2. Add repo path gate test over git ls-files using golang.org/x/mod/module.CheckFilePath (with self-test proving it rejects invalid paths).
3. Add release preflight step running the gate before GoReleaser.
4. Verify: gofmt, go build, go vet, go test -race ./..., just check, confirm all tracked paths pass CheckFilePath.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
## Triage findings

### Root cause
Tag tree contains 24 tracked paths rejected by Go module zip validation, so proxy.golang.org cannot build the module zip; `.info` returns 404 and the release workflow "Trigger pkg.go.dev indexing" step fails.

- Both `v0.0.9-alpha` and `v0.9.0-alpha` contain the 24 bad paths (`v0.0.8-alpha` predates the tracked `.backlog/` contents and indexes fine).
- Proxy scans **all tracked files at the tag**, including hidden dirs like `.backlog`; it is not a nested module, so every `.backlog/tasks/*.md` enters the zip.
- Go rule (`golang.org/x/mod/module.CheckFilePath`): allows only Unicode letters, ASCII digits, ASCII space, and `!#$%&()+,-.=@[]^_{}~`. Rejects backtick (U+0060) and em dash U+2014 (Unicode category Pd, not a letter).
- Affected: 24 files, all under `.backlog/tasks/`: 4 with backticks (`task-105`, `task-119`, `task-129`, `task-130`) and 20 with em dashes (`task-71`, `task-134`..`task-152`). Git core.quotePath hid the em-dash paths in terminal output.

### Why the release check was too late
`.github/workflows/release.yml` runs GoReleaser first (`Run GoReleaser`, step 5 succeeds), then `curl -fsSL .../v0.0.9-alpha.info` (step 6 fails on 404). By then GoReleaser already uploaded release assets and pushed formula bump `94a502d` to `main`; `docs-site` was skipped because `needs: [release]`. No preflight in `.goreleaser.yaml` `before.hooks`, CI `qa`/`just check`, or releasing docs.

### Backlog.md CLI behavior
Backlog.md 1.55.3 preserves backticks, em dashes, `.`, `_`, `~` in generated task filenames; no config option sanitizes filenames. Renaming existing files to sanitized slugs preserves `backlog task 105`, `task list`, `search`, and `edit` (tested on a copy); edit does not rename files. Titles/frontmatter can stay unchanged.

### Possible fixes (ranked)
1. **Rename 24 files to module-zip-safe slugs + add CI path gate** (preferred): replace backticks/em dashes in filenames, keep `task-<id> - ` prefix; add `just check`/CI `qa` check over tracked paths using the exact Go path rule (e.g. `module.CheckFilePath` from `golang.org/x/mod`, or stdlib equivalent). Satisfies all ACs.
2. **Nested `.backlog/go.mod`** (Go-supported exclusion, verified via `GOPROXY=direct`): hides `.backlog` from parent module zip, zero renames, but leaves invalid paths tracked, is surprising metadata, and does not protect other paths or AC1.
3. **Release preflight before GoReleaser + CI gate**: validate module zip / paths before uploading assets or bumping formula; note release workflow triggers `on: release: published`, so tag/release already exists, but preflight avoids misleading assets/formula bump.
4. **Avoid `.gitattributes export-ignore` / `.gitignore`**: Go disables export-ignore during git fetch (`ensureGitAttributes`) and tracked files always archive; verified non-working.

### Tag recovery
Modules/proxy caches are immutable; do not move/retag `v0.0.9-alpha` or `v0.9.0-alpha`. After fixing, cut a new tag greater than `v0.9.0-alpha` (e.g. `v0.10.0-alpha`). Old tags stay unindexed; optionally note in releasing docs.

### Local repro
```sh
d=$(mktemp -d) && cd "$d" && go mod init tmp >/dev/null
GOSUMDB=off go mod download github.com/jordanbrauer/hex@v0.0.9-alpha
# => not found: create zip: .backlog/tasks/task-105 ... invalid char '`'
```

Path scan: `git ls-files -z | python3 -c 'import sys; [print(f) for f in sys.stdin.read().split("\0") if "`" in f or "\u2014" in f]'` (24 files).

Relevant refs: `.github/workflows/release.yml:33-49`, `.goreleaser.yaml`, `docs/wiki/content/operations/releasing.md`, `justfile:200,311`, `.github/workflows/ci.yml`, `golang.org/x/mod@v0.27.0/module/module.go:491`, `zip/zip.go:212,656`, `$GOROOT/src/cmd/go/internal/modfetch/codehost/git.go:939`.

### Implementation
- Renamed all 24 invalid `.backlog/tasks/*.md` files to zip-safe slugs via `git mv` (frontmatter/titles untouched; backlog CLI lookups verified).
- Added `modzip_paths_test.go` (package `hex_test`): checks every `git ls-files -z` path with `module.CheckFilePath`; self-test guards rejection of backtick and em-dash names; skips outside a git worktree.
- Promoted `golang.org/x/mod v0.42.0` to a direct dependency in `go.mod` (already in module graph/checksums).
- `.github/workflows/release.yml` runs `go test . -run TestModuleZipPaths -count=1` before GoReleaser, so bad paths fail before assets upload/formula bump.
- Verification: `just check` passed (gofmt, lua-check, man-check, golangci-lint 0 issues, vet, race, examples); independent review clean, 3/3 ACs pass.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Renamed 24 backlog task filenames containing backticks/em dashes to Go-module-zip-safe slugs, added a tracked-path CheckFilePath gate test, and added a pre-GoReleaser release preflight. Future Backlog.md task names with invalid chars will be rejected by CI/release gates. Old tags v0.0.9-alpha/v0.9.0-alpha stay unindexed; cut the next tag above v0.9.0-alpha.
<!-- SECTION:FINAL_SUMMARY:END -->
