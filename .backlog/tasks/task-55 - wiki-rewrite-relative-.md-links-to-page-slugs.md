---
id: TASK-55
title: 'wiki: rewrite relative .md links to page slugs'
status: Done
assignee: []
created_date: '2026-12-05T16:42:00Z'
updated_date: '2026-12-05T16:45:00Z'
labels:
  - bug
  - wiki
milestone: m-3
dependencies: []
ordinal: 55000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Real markdown links to sibling pages (e.g. ADR-0017 links [ADR-0007](0007-lua-runtime-only.md); docs/wiki/content/repl.md links ../.backlog/docs/designs/doc-3...md) render as literal .md hrefs and 404 on a served/static wiki. Add a goldmark transformer (or renderer-level link rewrite) in wiki that maps relative *.md targets — resolved against the current page source path — to the target page slug when it exists (leave unknown targets untouched, or mark them as missing links). Register it in wiki.Build pipeline so both serve and build benefit. Tests: sibling link, ../ relative link, URL-encoded path, unknown target untouched.
<!-- SECTION:DESCRIPTION:END -->
