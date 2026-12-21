---
id: decision-27
title: >-
  Utility packages: flat Laravel-style helpers (str, arr, num, rand) under a
  purity contract
date: '2026-12-08T19:25:05Z'
status: accepted
---

## Context

hex has two de facto package kinds but only one documented taxonomy.
Container-bound subsystems (`db`, `cache`, `disk`, `queue`, `web`, `log`,
…) hold config, may have drivers, and live behind providers. Alongside them
sits an undocumented second camp of **free-standing libraries** — no
provider, no container, no drivers, imported and used as plain Go:

| Package    | Internal flavour                                                        |
|------------|-------------------------------------------------------------------------|
| `errors`   | Pure: typed errors, codes, HTTP mapping. Zero deps.                     |
| `retry`    | Pure: backoff helper. Zero deps.                                        |
| `clock`    | Pure-ish: `Real`/`Frozen` + a swappable package-level default           |
| `id`       | Thin facade over uuid/ulid/ksuid, stateless funcs                       |
| `hash`     | Pure: argon2id + HMAC funcs                                             |
| `env`      | Pure enum + detection; ships a `lua/` binding                           |
| `build`    | Pure: ldflags/buildinfo metadata                                        |
| `pool`     | Alias wrapper over alitto/pond (ADR-0010)                               |
| `ratelimit`| Alias wrapper over x/time/rate + `KeyedLimiter`                         |
| `validate` | Thin re-export of zog + `ToError` bridge into `hex/errors`              |
| `httpx`    | Composer: a client struct using `hex/retry` + `hex/log` internally      |

What's missing is (a) the taxonomy itself — the plan doc lists these flat
beside subsystems, so "utility" isn't a nameable thing — and (b) the
Laravel-`Support`-style data helpers: no `str`, no slice/map helpers, no
`Collection`. The stdlib-adjacency constraint is real: Go 1.21+ already
ships `slices`, `maps`, `strings`, `cmp`, and builtin `min`/`max`, so hex
versions must be strictly additive, never a synonym layer.

Owner direction (2026-12-08 discussion): broad, clearly-named utility
packages should replace hunting for hyper-specific package names like
`id`; utilities get Lua bindings like subsystems do; `pool`/`ratelimit`/
`validate` are utilities too even though they wrap libraries.

## Decision (proposed)

**Ship a flat set of Laravel-style utility packages under a documented
purity contract; re-categorise the existing free-standing packages as
utilities without moving any code.**

1. **Flat layout, no umbrella.** New packages live at top level
   (`hex/str`, `hex/arr`, `hex/num`, …) matching every other package —
   no `hex/util/...` namespace.
2. **One consumer-facing category: "Utility".** All utilities appear pure
   from the consumer's perspective. The internal flavours (pure /
   alias-wrapper / composer) survive only as documentation metadata and
   implementation rules — a composer's hex-internal deps (e.g. `httpx` →
   `retry`, `log`) are an implementation detail, not a taxonomy tier.
3. **Purity contract.** A utility has: no provider, no container bindings,
   no drivers, no `init`, no I/O at import time, no mutable package state.
   `clock.SetDefault` is the one grandfathered exception and is documented
   as such. Utilities may be catalogued for Lua bindings without becoming
   providers — Lua bindings are not a subsystem signal.
4. **Stdlib-first.** A utility only adds what the stdlib lacks (`slug`,
   `snake`, `GroupBy`, `Chunk`); it never re-wraps `slices.Contains`,
   `strings.Title`-equivalents, or builtin `min`/`max`.
5. **New packages:**

   | Package | Surface sketch |
   |---|---|
   | `hex/str` | case (snake/camel/kebab/pascal), slug, truncate, singular/plural via jinzhu/inflection, title |
   | `hex/arr` | GroupBy, KeyBy, Chunk, Partition, First, Pluck, Unique — strictly stdlib-additive |
   | `hex/num` | clamp, humanize (bytes, abbreviate), ordinal, percent |
   | `hex/rand` (name open — see Open items) | absorbs `hex/id`: UUIDv4/v7, ULID, KSUID, plus Token(n), Hex(n), Base64(n), format detection |

   `hex/collection` (eager `Collection[T]` + `iter.Seq` interop) is
   deliberately **deferred** — recorded here so the idea isn't lost, no
   package planned yet.
6. **`hex/id` merges into the rand package.** Broad names over specific
   ones: one obvious place for "make me an identifier/token/random bytes".
   The `Parse`/`Kind` detection API is renamed at merge time
   (`rand.Parse` reads wrong; e.g. `Detect`/`KindOf`). Breaking import
   path change, acceptable pre-1.0 with migration notes.
7. **Inflection and i18n stay in separate lanes.** jinzhu/inflection is
   English-only, stateless string rewriting; gettext plural selection is
   driven by each `.po` file's `Plural-Forms:` formula (Russian has three
   forms, Arabic six — no English ruleset can produce them). The rule:
   `str.Plural` is for code-level English (resource names, English
   fallback strings); anything user-facing and translatable goes through
   `hex/i18n`'s plural lookup (`t.N(locale, domain, msgid, n)`). Never
   derive msgids with `str.Plural`. The two systems meet only in the
   missing-msgid fallback path, where gotext returns the msgid and
   `str.Plural` may shape that English fallback. jinzhu/inflection is
   effectively frozen upstream — acceptable (inflection rules are stable
   grammar) but must be recorded in the wrapped-libraries table with that
   justification, or vendored with a NOTICE.md if preferred.
8. **Every utility gets Lua bindings**, following the existing rhythm:
   Go package first, `<pkg>/lua` descriptor + `gen/framework` catalogue
   entry + generated `.d.tl` + snake_case names (task-126) as a follow-up,
   mirroring how disk/search/i18n/policy got bindings (tasks 106–109).
9. **Existing utilities are re-categorised, not moved.** `errors`,
   `retry`, `clock`, `hash`, `env`, `build`, `pool`, `ratelimit`,
   `validate`, `httpx` are listed as utilities in docs and CONTEXT.md; no
   import paths change except `hex/id`'s merge.
10. **Process artefacts when accepted:** an ADR capturing this category
    decision (the first category-level ADR), a CONTEXT.md **Utility**
    glossary entry, backlog tasks per package + the `id` merge + Lua
    follow-ups, and a "Utilities" section in the docs reference IA
    alongside tasks 134–142.

## Open items

- **`rand` vs `random`.** `hex/rand` collides with `crypto/rand` —
  ID-generation code imports both today, forcing a compiler-mandated
  alias in exactly the files the package is about, and in any consumer
  file combining tokens with real crypto. `hex/random` avoids it at the
  cost of length. Lean: `random` for zero friction, `rand` for
  Laravel-short.
- **`num` vs `number`.** `num` matches the `str`/`arr` abbreviation
  rhythm; `number` matches `collection`. Pick once — import paths are
  forever-ish.
- **jinzhu/inflection: wrap or vendor.** Frozen upstream; either is
  defensible under the dependency policy. Decide in the implementing
  task's PR description or the ADR.
- **`clock.SetDefault`:** keep as the documented exception, or revisit
  (out of scope here; noted so the contract's one hole is explicit).

## Groom note (2026-12-21)

Accepted 2026-12-21: `hex/str` shipped (TASK-187, f22c152) in the purity
contract shape. The naming open items above (`rand`/`random`, `num`/`number`,
wrap-or-vendor) remain open and are settled by the implementing task/PR.
