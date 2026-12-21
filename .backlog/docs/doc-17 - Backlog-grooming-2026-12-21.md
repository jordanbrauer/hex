---
id: doc-17
title: Backlog grooming 2026-12-21
type: other
created_date: '2026-12-21T19:56:00Z'
updated_date: '2026-12-21T19:56:00Z'
---
## Scope

Whole-board grooming of `/Users/jorb/Code/github.com/jordanbrauer/hex` (Backlog.md
CLI v1.55.3). Four read-only audit lanes (tasks, docs, decisions, problems);
every finding re-verified by the top-level agent before reaching the owner.
Findings walked one at a time; owner decisions recorded inline.

## Counts

- Tasks: 258 (249 pre-existing + 9 created this run)
- Milestones: 25 (2 active: m-1 Post-1.0 subsystems, m-24 Icebox / future; m-8 and m-9 closed)
- Decisions: 34 (4 created proposed this run)
- Docs: 17 (this report added)
- ADRs: 37

## Findings (F1–F27)

| # | Finding | Outcome |
|---|---------|---------|
| F1 | decision-13 names retired `hex site serve\|build` commands (TASK-164/doc-10) | Applied: dated annotation on decision-13; package/config/`--hex-*` stay in force |
| F2 | TASK-14 `hex/session` still To Do although shipped (TASK-225/226, ADR-0037) | Applied: closed Done with note |
| F3 | TASK-27 says "pending decision-5" but decision-5 accepted; WithConcurrency unimplemented | Applied: retitled, ACs from decision-5 Consequences, ref added |
| F4 | doc-2 lists shipped session/search/CSRF/static as deferred, "Auth (deferred)" | Applied: doc-2 rewritten (groomed 2026-12-21) |
| F5 | TASK-19 lists shipped CSRF + obsolete vite; TASK-20 lists shipped policy SQL adapter; TASK-26 includes rejected Testcontainers | Applied: TASK-19 narrowed to rate-limit + JWT wiring; TASK-20/26 edited |
| F6 | Dead paths: TASK-33 `docs/wiki/content/repl.md`, TASK-41 `DECISIONS.md`, TASK-94 `app/provider/ai.go` | Applied: rewritten against real paths/symbols |
| F7 | Duplicates: TASK-22 ~ TASK-242; TASK-52 accidental duplicate of Done TASK-53 | Applied: TASK-22 closed duplicate (folds into TASK-242); TASK-52 deleted |
| F8 | Superseded decisions still cited live (17, 28, 24, 10, 6, 10) | Applied: banners + citations repointed to decision-30/ADR-0037, 11, 29 |
| F9 | decision-14 cites wrong tasks (87/88 vs real 89/90) and stale "once open items answered" | Applied: corrected refs + settled sentence |
| F10 | Backlog docs stale status: doc-1, doc-6, doc-9, doc-10, doc-11, doc-12, doc-13/14/15/16 | Applied: status banners, doc-12 capability matrix refreshed, doc-1 roster/tree/status, doc-9 historical snapshot banner |
| F11 | Repo doc drift: wiki README `just docs`, ADR-0023 `man/`, doc-3 links, ADR-0005/0006 amendments, empty `concepts` section | Applied: all fixed; concepts section + links retargeted |
| F12 | Missing reference pages (`str,clock,id,hash,gen`) and concepts section | Proposed: TASK-250 (m-1) |
| F13 | AGENTS.md ADR sections mandated for all but 14 ADRs lack them | Applied: grandfather rule (applies from ADR-0018) |
| F14 | Generator bugs: `make command --group --dry-run` fails; `make controller` non-transactional | Proposed: TASK-251, TASK-252 (m-1) |
| F15 | Untracked small defects (webmanifest MIME, orphan-schema skip, lua-check orphan stubs, inline test fixtures) | Proposed: TASK-253..256 (m-1) |
| F16 | Untested packages: ai/anthropic, ai/openai, log/cron/featureflag/telemetry providers | Proposed: TASK-257 (m-1) |
| F17 | README `@latest` resolves old; CI has 9 jobs not 8; "Known flaky: None" vs browser retry | Applied: README pinned `v0.0.8-alpha`; AGENTS/CONTRIBUTING updated |
| F18 | db/postgres migrator lifecycle leak vs contradictory comments (TASK-137) | Proposed: TASK-258 (m-1) |
| F19 | 12 open tasks have no milestone; 27/40 open tasks are icebox-labelled To Do | Applied: created m-24 Icebox / future |
| F20 | 15 open tasks with 0 ACs (9 remaining after cleanups) | Applied: ACs written for TASK-13,15,16,17,21,33,41,207,208 |
| F21 | needs-decision tasks in m-8 with no decision record (110,121,122,127) | Proposed: decisions 31–34, linked from tasks |
| F22 | TASK-241..247 mega-ACs bundling 3–4 capabilities | Applied: each split into per-capability ACs |
| F23 | TASK-182/183 Done with unchecked ACs although examples ship | Applied: ACs ticked with dated note |
| F24 | Stale current-state text in accepted decisions 16, 18, 19, 22 | Applied: annotations |
| F25 | Orphaned proposals 15, 20, 21, 25; decision-27 still proposed | Applied: 15/20/21/25 parked via dated notes; decision-27 accepted with open items noted |
| F26 | Accepted decision-30 has zero task back-links | Applied: ref added to TASK-226..237 and TASK-241..247 |
| F27 | Active m-8/m-9 have only icebox tasks left | Applied: closed both, moved 7 tasks to m-24 (m-24 = 19 tasks) |

## Applied this run

- Closed TASK-14, TASK-22; deleted accidental duplicate TASK-52.
- Retitled/re-scoped TASK-19, TASK-20, TASK-26, TASK-27, TASK-33, TASK-41, TASK-94.
- Wrote ACs for TASK-13, TASK-15, TASK-16, TASK-17, TASK-21, TASK-33, TASK-41, TASK-207, TASK-208; split mega-ACs on TASK-241..247; ticked TASK-182/183 ACs.
- Created milestone m-24 Icebox / future; moved 19 tasks; m-8 and m-9 completed.
- Created decisions 31–34 (proposed), linked from TASK-110/121/122/127; decision-27 → accepted.
- Annotated decisions 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 25, 27, 28; superseded banners for 17/28; corrected decision-14 task refs.
- Rewrote doc-2; updated doc-1, doc-3, doc-6, doc-9, doc-10, doc-11, doc-12, doc-13, doc-14, doc-15, doc-16.
- ADR-0005, ADR-0006 amendments; ADR-0023 `docs/man/`; ADR-0036 citation fix.
- AGENTS.md (nine CI jobs + browser job, flake wording, ADR grandfather rule), CONTRIBUTING.md flake wording, README install pin.
- docs/wiki README, style-guide, site.toml concepts section removal, two `/concepts/` link retargets.

## Proposed

- TASK-250 docs reference pages + concepts index (m-1)
- TASK-251 `make command --group --dry-run` validation (m-1)
- TASK-252 `make controller` transactional preflight (m-1)
- TASK-253 asset `.webmanifest` MIME (m-1)
- TASK-254 config orphan-schema real test (m-1)
- TASK-255 lua-check orphan stub gate (m-1)
- TASK-256 plugin_test.go testdata fixtures (m-1)
- TASK-257 tests for ai adapters + provider packages (m-1)
- TASK-258 db/postgres migrator lifecycle (m-1)
- decision-31 Lua bindings assessment (TASK-110)
- decision-32 Teal record derivation (TASK-121)
- decision-33 Lua module gating config (TASK-122)
- decision-34 Lua/Teal formatter + linter toolchain (TASK-127)

## Needs your call

- decision-15 (container resource management), decision-20 (actors), decision-21
  (macOS desktop), decision-25 (hurl E2E) — parked with open questions untouched.
- decision-27 open items: `rand` vs `random`, `num` vs `number`, wrap-or-vendor.
- doc-2 config source-prefix sketch says unknown prefixes return zero silently
  while TASK-21 AC says validation error — resolve when implementing TASK-21.
- TASK-241..247 per-capability splits may each deserve their own ticket when
  scheduled.

## Maintenance candidates

- Re-run `backlog doctor` and check milestone/task counts after the commit.
- The five m-24 icebox tasks inherited from m-8/m-9 remain low-priority.
