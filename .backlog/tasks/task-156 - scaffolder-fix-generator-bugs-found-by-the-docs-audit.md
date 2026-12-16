---
id: TASK-156
title: 'scaffolder: fix generator bugs found by the docs audit'
status: Done
assignee: []
created_date: '2026-12-08T19:33:00Z'
updated_date: '2026-12-08T20:25:00Z'
labels:
  - scaffolder
  - bug
milestone: m-10
dependencies: []
ordinal: 156000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Follow-up from m-9 docs QA. Real scaffolder/generator behavior fixes, each with a regression test and no unrelated features:

- `hex make frontend` appends `public/js/` to `.gitignore`, ignoring `public/js/app.js` it just wrote.
- `hex make command user:list` writes unparseable Go.
- Fresh `hex init` needs `data/` for the default sqlite DSN; decide create-at-init vs a clear first-run error/template docs.
- Scaffolded `main.go` defers `kernel.Shutdown` before `os.Exit`, so shutdown never runs.
- Scaffold `repl.toml` says Teal default while the value is fennel; `--mode` help omits fennel.
- `hex make domain` template comment promises `// hex:repl` wiring the generator does not do.
Keep generated projects building and `just examples` green; update templates/tests/docs accordingly.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Each listed bug is reproduced, fixed, and covered by a regression test or generator harness assertion.
- [x] #2 A fresh scaffold builds/runs (including the sqlite data path) and `repl` mode/help/docs agree.
- [x] #3 Generated projects remain gofmt-clean and no unrelated generator behavior changes.
- [x] #4 gofmt/build/vet/test-race, just examples, lua-check/man-check and lint green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Reproduce each symptom with repo-built ./hex in temp projects (frontend gitignore, make command user:list, fresh init sqlite data dir, scaffold main defer+os.Exit; verify repl.toml/help and the // hex:repl claim current state).
2. make frontend: one shared frontend .gitignore block for init + make frontend, JS vs TS entries matching the build outputs, append without requiring --force; regression tests in make/frontend and init.
3. init: create data/.gitkeep for the sqlite DSN and stop ignoring it (data/* + !data/.gitkeep); regression test; wiki/man updates.
4. init main.go template: os.Exit(run()) + deferred kernel.Shutdown so shutdown runs on every exit path; test; wiki update.
5. generator.ValidateName: reject names that cannot become Go identifiers/paths before writing; apply to command (+--group), domain, controller, provider, adapter, lua, migration; unit + cross-generator tests; wiki note.
6. Align // hex:repl marker docs (scaffold AGENTS template, repo AGENTS, add-generator markers.md) as reserved/not generator-wired; add a REPL mode/help regression test proving config+help agree.
7. gofmt/build/vet/test-race, just examples, lua-check/man-check/docs-site, GOTOOLCHAIN=go1.26.11 just lint; reproduce a fresh scaffold build/run incl. sqlite + shutdown; independent review; one commit.

Approach change: migration names stay free-form (they are labels, not Go identifiers), so ValidateName applies to command (+--group), domain, controller, provider, adapter and lua only; generated .go targets are run through go/format on write so templates cannot leave a scaffold non-gofmt.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Reproduction (repo-built ./hex at 6571ad8): make frontend appended public/js/ (and refused an existing .gitignore after writing the other files); make command user:list wrote 'func User:list(...)' and broke go build; a default sqlite init had no data/ so 'go run .' died with 'unable to open database file (14)'; init main.go deferred Shutdown then called os.Exit so only a probe provider's Shutdown proved it never ran; repl.toml/--mode help/docs already agreed on fennel (TASK-155), and no make-domain template ever mentioned hex:repl, so items 5/6 were verified-and-pinned rather than changed (residual stale claims were the marker lists in AGENTS.md, the scaffold AGENTS.md.tmpl and add-generator markers.md, now saying // hex:repl is reserved/hand-wired).

Fixes: (1) one shared frontend.AppendGitignore for init --frontend and make frontend, split by variant (js ignores public/css/app.css/vendor/install trees but not public/js/app.js; ts also ignores Vite's public/js/app.js and manifest), idempotent and never refuses an existing .gitignore; the init template no longer carries a second copy of the rules. (2) generator.ValidateName (chars/start/separators, plus Go keywords) rejects invalid names before any write; applied to command (+--group, with a --group hint only for colon input), domain, controller, provider, adapter, lua; migration names stay free-form. (3) init creates data/.gitkeep for sqlite only, .gitignore is /data/* + !/data/.gitkeep. (4) main.go is os.Exit(run()) with run() deferring a kernel.Shutdown that logs errors; examples/swapi and examples/bare-hex-app mains and the stale 'main is just os.Exit(command.Execute(kernel))' comments follow. (5) regression tests pin fennel config/help. (6) item-6 pin: generated domain files must not mention hex:repl. (7) extras: make frontend no longer partial-scaffolds on .gitignore; writeFile gofmts .go targets and rejects unparseable generated Go before writing; command/group roots use 'commands := []*cobra.Command{...}' so marker wiring stays gofmt-clean (the old comment-only AddCommand call was not); conditional import groups/order and doc-comment formatting in provider_config, database, ai and routes templates fixed; stale 'pnpm build' guidance -> just build-fe; example root.go command lists mirror the scaffold. Source-doc fixes from review: web/provider/serve.go no longer claims the scaffold skips Shutdown, and the shutdown/data/gitignore/telemetry prose in the init/make/web/telemetry/style-guide and guide pages now matches verified behaviour.

Evidence: fresh init --web --frontend js/ts (and a maximal --cache --cron --queue --telemetry --policy --i18n --featureflag --ai scaffold) is gofmt-clean, builds, and 'go run .' boots sqlite with no mkdir; a probe provider's Shutdown ran on exit 0 and on an unknown-command exit 1; git add stages data/.gitkeep and public/js/app.js while data/<binary>.db stays ignored; make command user:list leaves the tree byte-identical (exit 1) and list --group user builds; repl --help and config/repl.toml both name fennel. Tests: generator ValidateName table, cross-generator invalid-name/write-nothing, writeFormattedGo (all generators incl. post-wiring), RenderFile format/reject fixtures under testdata, init sqlite/no-data, main shutdown shape, frontend js/ts ignore rules + no-force append/idempotency, init 3-variant gofmt, repl help/config. Gates: gofmt clean, go build, go vet, go test -race ./... (all ok), just examples, just lua-check, just man-check, just docs-site, GOTOOLCHAIN=go1.26.11 just lint (golangci-lint 2.15.0, 0 issues). gen man rewrites nothing but the hand-authored hex.7 data/ note.

Review: round 1 (independent) AC1-AC4 PASS with 4 blocking docs/test-fixture findings, all fixed (serve help claim, deploy telemetry transcript, make frontend --force advice, inline .go.tmpl fixtures -> testdata). Round 2 (fresh independent) AC1-AC4 PASS, B1-B4 FIXED, 2 blocking doc inaccuracies (telemetry service.name value in the transcript, style-guide defer snippet), both fixed; remaining nits recorded/decided: uniform Go-keyword rejection is deliberate (documented rule) and migration stays free-form, WireMarker still does not reformat older consumer files, and AppendGitignore reports no Action.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Fixed the scaffolder/generator bugs the m-9 docs audit found, with regression tests and doc/template alignment.

Changed: one shared frontend .gitignore merge used by hex init --frontend and hex make frontend, split by js/ts variant so it never ignores public/js/app.js in the no-build variant, idempotent and no longer needing --force; generator.ValidateName rejects invalid/Go-keyword names before writing for command (+--group), domain, controller, provider, adapter and lua (migration labels stay free-form); sqlite scaffolds create data/.gitkeep and .gitignore keeps it while ignoring data/*; main.go uses os.Exit(run()) with a deferred, error-logging kernel.Shutdown; // hex:repl marker lists are honest about being reserved/hand-wired; generated .go targets are go/format'ed on write and rejected if unparseable, command/group roots use a cobra slice so wiring stays gofmt-clean, and the init docs/guides (data dir, frontend ignores, shutdown, repl default) now match verified behaviour. Examples' mains and command roots follow the new shape.

Why: the docs audit found real generator behaviour contradicting the documentation (self-ignored frontend assets, unparseable generated Go, missing sqlite data dir, shutdown skipped by os.Exit) plus stale marker/help claims.

Verification: fresh sqlite/frontend/minimal/maximal scaffolds are gofmt-clean, build, and boot without mkdir; a probe provider proved Shutdown runs on exit 0 and exit 1; git stages data/.gitkeep + public/js/app.js and ignores data/*.db; make command user:list leaves the tree unchanged, group commands build; repl config/help both say fennel; gofmt -l empty, go build, go vet, go test -race ./..., just examples, just lua-check, just man-check, just docs-site and GOTOOLCHAIN=go1.26.11 just lint (0 issues) all green. Two independent review rounds; final verdict AC1-AC4 PASS with no open blocking findings.

Risks: keyword rejection also refuses previously-valid names such as 'hex make command type' (uniform, documented rule); WireMarker does not reformat older consumer files, so pre-TASK-156 root.go shapes can still go gofmt-dirty after wiring; AppendGitignore only adds lines, so a TS->js flavour switch leaves the old public/js/app.js ignore line documented as a manual delete.
<!-- SECTION:FINAL_SUMMARY:END -->
