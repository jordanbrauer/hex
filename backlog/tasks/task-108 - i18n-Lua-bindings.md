---
id: TASK-108
title: 'i18n: Lua bindings'
status: To Do
assignee: []
created_date: '2026-12-07T01:14:00Z'
updated_date: '2026-12-07T19:04:00Z'
labels:
  - lua
  - feature
milestone: m-8
dependencies:
  - TASK-103
ordinal: 108000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Milestone "Lua API parity": add Lua bindings for hex/i18n in the decision-18 module-descriptor shape (Translations — translate/plural/locale switching.). Follow the (value, err) tuple convention and ship a generated Teal stub; register from the package's provider in Register (soft no-op when no shared lua env). Do not add a new binding implementation style — extend the descriptor/builder if something is missing.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/i18n/lua exposes New(bindings) *lua.Module with documented functions and a generated stub.
- [ ] #2 Provider installs the module in Register and no-ops cleanly without a shared lua environment.
- [ ] #3 Black-box Lua tests cover each function and the error path; Teal type-check test passes.
- [ ] #4 wrapped-libraries/AGENTS/docs updated only if the surface changes them.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Design at pickup (2026-12-07): gotext vars are positional fmt args (FormatString), but Teal varargs are not expressible in the current descriptor/stub generator. Use an optional array table `vars: {any}` as the last argument and spread it into the gotext call; document the convention. Functions: t, tn, tc, tnc, td, tdn, use, current, fallback, languages, is_translated. Provider installs the module in Register after binding the translator, soft no-op without a shared lua env (main i18n/provider already owns the translator; no subprovider needed). Add to genlua catalog; generated stub only.
<!-- SECTION:NOTES:END -->
