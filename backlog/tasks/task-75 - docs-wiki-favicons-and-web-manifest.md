---
id: TASK-75
title: 'docs/wiki: favicons and web manifest'
status: To Do
assignee: []
created_date: '2026-12-05T19:19:00Z'
updated_date: '2026-12-05T19:32:00Z'
labels:
  - docs
  - wiki
milestone: m-5
dependencies: []
ordinal: 75000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
SITE-LEVEL ONLY (static files): favicon.ico/svg + 32/192/512 PNGs, apple-touch-icon, manifest.webmanifest for docs/wiki — hex-made hexagon mark, no borrowed artwork. Referenced from the theme header, served as theme assets.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Follow-up thought (2026-12-05): the text half of this is generator
boilerplate — manifest.webmanifest plus the head-link wiring
(<link rel="icon"|"apple-touch-icon"|"manifest">), driven by the app
name/theme the frontend generator already knows. Candidate for the
make-frontend/init generators later.

The icon binaries are branding, not scaffolding: if it ever moves to
the generator, emit a single editable placeholder favicon.svg (text)
and leave PNG/apple-touch sets to the user (or a future "hex make
icons" from the SVG).

Only worth doing once a second consumer needs it — docs/wiki is
currently the only site. For now this task stays docs/wiki-only as
written.
<!-- SECTION:NOTES:END -->
