---
id: TASK-152
title: 'docs: QA — build, links, snippets and search'
status: To Do
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T00:07:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
  - TASK-132
  - TASK-133
  - TASK-134
  - TASK-135
  - TASK-136
  - TASK-137
  - TASK-138
  - TASK-139
  - TASK-140
  - TASK-141
  - TASK-142
  - TASK-143
  - TASK-144
  - TASK-145
  - TASK-146
  - TASK-147
  - TASK-148
  - TASK-149
  - TASK-150
  - TASK-151
ordinal: 152000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Final documentation QA once the reference/guides batches land: run `just docs-site`, check graph dead links/stats, verify every page is in the search index and reachable from nav, check aliases/redirects, compile/run representative snippets, scan for stale command/config/reference names, and fix or file follow-ups. Also confirm the docs remain honest pre-1.0 and that no README/manpage canonical links were changed yet (hosting later).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 just docs-site passes and the promised build outputs exist; dead links reported by site stats are zero or explicitly triaged.
- [ ] #2 Every new page is reachable from a section index and present in search/graph; aliases work.
- [ ] #3 Representative commands/snippets from the guides compile/run; stale spellings (gen-man/gen-lua, agent, old config keys) are gone.
- [ ] #4 Final report lists any remaining gaps/follow-ups; no README/manpage link changes.
<!-- AC:END -->
