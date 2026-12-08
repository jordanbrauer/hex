---
id: TASK-145
title: 'docs: guide — database and migrations'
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
ordinal: 145000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Worked path for db setup: choose sqlite/postgres, config, migrations (embed/testdata, Migrate/MigrateDown/Steps), repositories/adapters via make generators, integration-testing setup with compose/DSN, and pitfalls. Link to db/reference and TASK-2 conventions.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Guide is runnable end-to-end (sqlite at minimum) with verified commands and expected schema/output.
- [ ] #2 Explains migration ownership, down/steps and the integration suite gate.
- [ ] #3 Links/style/build/search correct.
- [ ] #4 Independent reviewer verifies claims.
<!-- AC:END -->
