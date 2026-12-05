---
id: TASK-58
title: >-
  wiki/theme: load a theme from a directory (theme.toml tokens, templates/,
  assets/)
status: In Progress
assignee: []
created_date: '2026-12-05T16:58:00Z'
updated_date: '2026-12-05T16:58:00Z'
labels:
  - feature
  - wiki
milestone: m-3
dependencies: []
ordinal: 58000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Port zine's on-disk theme convention (theme spec: theme.toml tokens, templates/, assets/, overlayable over the default) into hex/wiki. theme.FromDirectory(fsys) parses theme.toml ([theme] name, [tokens] colour/font/spacing keys mapping onto theme.Tokens with unknown keys into Custom), requires templates/, treats assets/ as optional, and returns a Theme ready for theme.Overlay(theme.Default(), custom). This is what makes brand themes expressible outside Go code.
<!-- SECTION:DESCRIPTION:END -->
