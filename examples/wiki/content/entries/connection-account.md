---
title: Connection Account
summary: An entry demonstrating the infobox, aliases, ownership, and freshness signals.
aliases: [connection, conn_acct]
tags: [Entries, domain model]
owner: "@org/platform"
verified_until: 2020-01-01
infobox:
  kind: Domain entity
  identifier: "`connection_account_id` (ULID)"
  states: "pending, connected, reauth_required, disconnected"
  scopes: "one [[Theming]]-independent unit"
---

# Connection Account

Entries are the reference side of a docs site: denser, infobox-driven,
cross-linked. The infobox above is authored as ordered YAML and rendered
with wikilinks resolved.

## Freshness

`verified_until` in the past marks the page **expired** — the site stats
count it, and the page shows an expired pill. `owner` feeds the owner
leaderboard. Set a future date to mark it verified.

## Links

This page is linked from [[Getting Started]]; check its *Linked from*
section. Aliases also resolve: `[[conn_acct]]` finds this page.
