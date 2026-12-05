---
id: TASK-18
title: hex/search (sqlite FTS first)
status: In Progress
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-05T00:22:00Z'
labels:
  - feature
  - search
milestone: m-2
dependencies: []
references:
  - docs/adr/0020-hex-search.md
ordinal: 18000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Fully specified by ADR-0020 (docs/adr/0020-hex-search.md, already landed). Driver-agnostic fulltext search: Document{ID, Fields}, Schema{Fields[]Field{Name,Weight}, Stem, Strict}, Query{Text, Mode(All/Any/Phrase), Limit/Offset, Fields, Raw escape hatch}, Index iface (Add/Update/Delete/Search/Close), Opener (no I/O until Open — cheap to bind at Register). Driver registry (Register/Open) mirroring hex/db; search/memory (stdlib, weighted term-freq, deterministic tie-break — for tests/small corpora) + search/sqlite (FTS5 via modernc.org/sqlite, BM25 with field weights, snippet()/highlight(), NO new module dep) both self-register via init(); search/provider selects via search.driver config (default sqlite), binds Opener as "search", Configs() (search.toml/cue). Contract semantics fixed by the ADR (no-match ≠ error, scores relative-only, schema fixed at Open). Consumers open their own indexes with their own schemas. Sequencing step 4; the zine engine dogfoods this (drops its NaiveSearcher). Follow add-hex-package skill.
<!-- SECTION:DESCRIPTION:END -->
