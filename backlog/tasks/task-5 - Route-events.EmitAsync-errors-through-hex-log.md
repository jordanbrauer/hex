---
id: TASK-5
title: Route events.EmitAsync errors through hex/log
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
labels:
  - bug
milestone: m-0
dependencies: []
references:
  - events/events.go
ordinal: 5000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
events.EmitAsync logs handler errors via stdlib log/slog directly, bypassing the framework logger (hex/log wraps charmbracelet/log). Currently defensible (avoids an import cycle) but inconsistent — find a clean injection point.
<!-- SECTION:DESCRIPTION:END -->
