---
id: doc-9
title: Backlog grooming 2026-12-06
type: other
created_date: '2026-12-06T19:22:00Z'
---

> **Historical snapshot (2026-12-06):** the counts and decision statuses below
> (78 tasks, 6 milestones, 14 decisions, 23 ADRs; decisions 1–6 proposed) are
> from this run only. Current board: 249 tasks, 24 milestones, 30+ decisions,
> 37 ADRs.


## Scope

Full-board sweep (all tasks, milestones, decisions, docs), four read-only audit
lanes (tasks / docs / decisions / problems), every finding re-verified by the
top-level agent before reaching the owner. Owner decisions recorded inline.

## Summary

- 78 tasks (34 open), 6 milestones, 14 decisions (7 proposed), 23 ADRs.
- 30 consolidated findings (F1–F30) after de-duplication across lanes.
- Applied: bookkeeping batch F1–F15, closure F16, stub deletion F17, hygiene
  F18, rewrites F19.
- Created: TASK-79…TASK-85 (see below).
- Deferred to owner: 8 decisions (Q3 = groom only), one ADR deferral, two
  maintainer actions.

## Applied this run

- **F1** dead refs corrected repo-wide: `events/events.go`→`bus.go`,
  `tui/markup.go`→`tui/markup/markup.go` (incl. doc-4), `docs/static-analysis.md`→doc-4,
  `docs/repl.md`→`docs/wiki/content/repl.md` (TASK-29…33 refs), `FOLLOWUPS.md`→doc-2.
- **F2** milestone m-3 renamed `hex/wiki engine` → `site engine`.
- **F3** TASK-19 retitled/narrowed; ADR-0003→ADR-0018; "wiki plan DECISIONS"→zine doc-6.
- **F4** TASK-45 Done-body corrected (index v2 budget, `site.toml`).
- **F5** decision-13 duplicate `## Consequences` removed.
- **F6** decision-1: ADR-0018 collision corrected (next free 0024) and dead premise replaced.
- **F7** decision-8 closure condition corrected (TASK-56/57 done; real remainder listed).
- **F8** decision-9 annotated (engine ships no default theme after decision-11).
- **F9** decisions 7–12 carry a `Renamed (decision-13)` note; decision-12's live command reference fixed.
- **F10** doc-6 OPEN-5/8/9 struck/annotated as superseded (decision-10/11).
- **F11** `site/render` package doc and `"wiki.css"` example fixed; orphan `requireBuiltFrontend` comment and provider_test residue removed.
- **F12** serve/build `long.md`: hashed-asset wording corrected; `--theme`/`--assets` documented; manpages regenerated.
- **F13** examples/wiki README + theming doc "default theme" wording fixed; docs serve example carries flags.
- **F14** wrapped-libraries: added `hex/site`, `hex/config`, `hex/validate`; queue row corrected to `modernc.org/sqlite`; add-hex-package disk gap sentence updated.
- **F15** doc-1 (hex/site row + hex/asset row, adapter/command examples, make:event marked unbuilt, controller/frontend rows, scaffold-shape note), README rows (asset/ai/hextest) + broken link, CONTEXT.md Site/Entry/Page/Asset entries, docs/wiki repl tree-sitter link depth, THIRD_PARTY_NOTICES/SECURITY table pointers.
- **F16** TASK-31 closed (implemented in `d148f83`); stale limitation bullet removed from `docs/wiki/content/repl.md`.
- **F17** duplicate empty decision stubs for decision-7/8/9 deleted (real records kept).
- **F18** hygiene policy applied: TASK-78 gained five ACs; TASK-20 labelled `icebox`; TASK-13/26 carry the ACs-before-pickup note.
- **F19** TASK-51 rewritten (archive zine + delete obsolete engine docs; Track-3 trimming dead per decision-8); TASK-61 parked in icebox with an explicit fork trigger note.

## Created (approved)

- **TASK-79** CI site/frontend job + docs-site publishing path (TASK-69's missing CI half).
- **TASK-80** dependabot entries for the frontend projects.
- **TASK-81** standardise on pnpm across repo + scaffolds, commit lockfiles.
- **TASK-82** missing `hex/ai` ADR (AGENTS mandates ADRs for wrappers).
- **TASK-83** ADR consequence sweep: content disk source, web header-commit doc, gobdd fs-source revisit.
- **TASK-84** generated web-provider contradiction + example/code cleanups.
- **TASK-85** icebox: generator option matrix (scss/react/vue/jade/jest).

## Needs your call (not actioned)

- **Decisions 1–6** remain `proposed` and gate TASK-8, TASK-9, TASK-6, TASK-2, TASK-27, TASK-28.
- **Decision-12** (which computed stats the site surfaces) — proposed with a concrete split; no task exists yet.
- **Decision-14** (site hooks) — four open items unanswered; implementation must not start.
- **ADR-0013** OpenFeature-provider deferral — decide record-or-icebox.
- **TASK-51** archive zine (GitHub action) and **TASK-61** jade fork are owner/external actions.
- **Unknown count:** the tasks with zero ACs remain (policy: write ACs at pickup; TASK-13/26/61/78 noted).

## Verified clean

`gen-man` drift-free before/after; no live `hex wiki`/`wiki.toml`/`--wiki-*`/`hex/wiki`
references outside annotated history; no Done task with unchecked ACs; no
`In Progress` strays; every milestone count consistent; manpages and CI paths current.
