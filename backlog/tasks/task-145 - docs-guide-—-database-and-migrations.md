---
id: TASK-145
title: 'docs: guide — database and migrations'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T17:23:00Z'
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
- [x] #1 Guide is runnable end-to-end (sqlite at minimum) with verified commands and expected schema/output.
- [x] #2 Explains migration ownership, down/steps and the integration suite gate.
- [x] #3 Links/style/build/search correct.
- [x] #4 Independent reviewer verifies claims.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Verify SQLite end-to-end in a fresh temp scaffold: init --db sqlite --web, data dir, boot migrations, inspect script.
2. Verify generator output for make domain/account, make adapter --dialect sqlite|postgres, make migration, make command migrate; write the repository, route, migrate command and repository test in the temp project and capture real output for every command.
3. Verify the Postgres path: init --db postgres files (database.toml, lib/pq blank import, postgres.Migrate), migration dialect rewrite, and the integration conventions (build tag, HEX_TEST_POSTGRES_DSN skip, per-test database, compose/just/CI) against the repo fixture and db/postgres suite; vet the tagged gate snippet.
4. Write docs/wiki/content/guides/database-and-migrations.md following reference/style-guide.md: frontmatter, task-oriented headings, verified snippets with expected output, pitfalls, next links.
5. Verify just docs-site builds, the page appears in the guide index/search/graph with zero wikilinks--missing, and lua-check/man-check stay green.
6. Independent reviewer subagent on the diff; fix findings; one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented 2026-12-08.

Guide: `docs/wiki/content/guides/database-and-migrations.md` (Database and migrations). Flow: init --db sqlite --web, data/ + boot migration, database provider lifecycle and config, Postgres scaffold differences, make domain + adapter (sqlite/postgres), make migration with the real DDL, boot-applied migrations inspected through a Lua db script, repository implementation, a GET /accounts route that resolves 'db' per request (Register runs before Boot), make command migrate implementing Migrate/MigrateDown/MigrateSteps with a version print, a SQLite repository test over t.TempDir() + embedded migrations, and the Postgres integration conventions (build tag, HEX_TEST_POSTGRES_DSN skip, per-test database, testdata fixtures, compose 5433, just recipes, CI job). Pitfalls cover the data directory, migration ownership, dirty versions, down/steps, driver registration, the Postgres connection lease, and SQLite's single writer.

Evidence: every command/snippet ran in a fresh temp scaffold (/tmp/hexdbguide/final/ledger) with the repo-built ./hex, and captured output is pasted into the page: init generator lines, boot INFO line, 'tables: accounts, schema_migrations' + version 20261208170418 (dirty: 0), GET /accounts JSON, go test -v (2 PASS), migrate -> 20261208170418, --steps -1 -> 0, --down -> -1, past-end errors ('file does not exist', 'limit 1 short'), the broken-migration + Dirty database version errors, and the 'connection not yet opened (Boot has not run)' Register error. The Postgres scaffold's database.toml, lib/pq blank import and postgres.Migrate closure were verified in a --db postgres scaffold; the integration gate snippet was gofmt/vet-checked under -tags=integration.

Gates: gofmt -l . empty; go build ./...; go vet ./...; go vet -tags=integration ./...; go test -race ./... 129 packages, 0 FAIL; just docs-site exits 0 with the page in the guide index, search-index.json and graph.json (9 outgoing links, 0 wikilink--missing site-wide); just lua-check and just man-check clean. No Go changes; golangci-lint unavailable locally, so lint is CI's.

Review: two independent reviewer rounds. Round 1 found three blocking inaccuracies (a missing .up/.down half is silently an empty migration, not a load failure; the adapter does not blank-import a driver; Boot order is BeforeOpen -> Open/ping -> AfterOpen -> BeforeMigrate -> Migrator), all fixed. Round 2 verified those and found two more (the app's blank import is not load-bearing because hex/db/{sqlite,postgres} register the driver through golang-migrate's dialect packages, and Postgres serialises concurrent migrations with pg_advisory_lock rather than double-running), both fixed by checking golang-migrate v4 source and the provider code. Review cap reached, so the final two fixes were verified by source inspection plus a re-run of the load-bearing commands rather than a third round.

Follow-up (out of scope): reference/db.md's MigrateSteps row says a no-op returns nil, but stepping past either end returns an error ('file does not exist' / 'limit N short'); the guide documents the observed behaviour. Reconcile that page in docs QA.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added docs/wiki/content/guides/database-and-migrations.md, a runnable database walkthrough — SQLite scaffold and Postgres switch, make domain/adapter/migration/command, boot-applied embedded migrations, a repository implementation, a GET /accounts route, and a SQLite repository test — plus the Postgres integration-suite conventions and the operational pitfalls (data dir, migration ownership, dirty state, down/steps, driver registration, connection lease, single writer). No code or config changes.

Why: the guides section had no database path; readers had to assemble the provider, migration and adapter pieces from the reference page.

Verification: every command ran in a fresh temp scaffold with the repo-built CLI and the captured output is in the page; gofmt clean, go build, go vet, go vet -tags=integration, go test -race (129 packages, 0 FAIL), just docs-site (guide in index/search/graph, zero red wikilinks), just lua-check and just man-check.

Risks: Postgres migration runs were not executed locally (no Docker/Postgres); the compose/CI text is read from the repo fixture and the skip gate was verified. reference/db.md's MigrateSteps no-op row is inaccurate and is flagged for docs QA.
<!-- SECTION:FINAL_SUMMARY:END -->
