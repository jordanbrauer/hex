---
id: TASK-95
title: 'hex/ai: persistent ConversationStore drivers (sqlite, postgres, redis, bbolt)'
status: To Do
assignee: []
created_date: '2026-12-06T21:53:00Z'
labels:
  - icebox
  - ai
  - storage
milestone: m-1
dependencies: []
ordinal: 95000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Follow-up from ADR-0025/TASK-91 (owner discussion 2026-12-06). Core keeps the `ai.ConversationStore` interface (Load/Save/Delete, opaque ID, []Message) and the in-memory implementation; persistence arrives as per-backend driver packages, not one generic SQL store: `ai/sqlite` (append-only rows, modernc driver, DDL applied via hex/db sqlite Migrate), `ai/postgres` (JSONB or append-only rows, db/postgres Migrate), later `ai/redis` and `ai/bbolt` (bbolt = single-file embedded store; Redis = lists/hashes with TTL). Delete removes a conversation; Load returns ordered history; Save replaces history transactionally. Design questions to settle at pickup: append-only rows vs whole-history blob per backend; trimming/token budget (Save currently replaces history, so unbounded growth is a real risk); concurrent writers across instances (last-write-wins vs append + sequence); schema ownership (ship embedded DDL for consumers to Migrate, consistent with db/*); config selector (`[store] driver = memory|sqlite|...`) and where it is wired (ai/provider vs ai/lua/provider.Store); whether memory stays in core or moves to ai/memory for symmetry. Do not change the ConversationStore interface without an ADR.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 At least ai/sqlite and ai/postgres ConversationStore drivers exist with black-box tests (fresh load, save/load round-trip, delete, concurrent writers, unknown IDs).
- [ ] #2 SQL drivers ship embedded migrations applied through the existing db/sqlite|db/postgres Migrate helpers; schema ownership documented.
- [ ] #3 History growth policy (trim/token budget) is decided and enforced by the driver or the caller, with tests.
- [ ] #4 Wiring is documented: which provider option/config key selects a store, and how consumers construct it from the db binding.
- [ ] #5 ADR-0025 (or a new ADR) records the per-backend driver decision and any interface changes; redis/bbolt remain tracked (icebox) with trigger conditions.
<!-- AC:END -->
