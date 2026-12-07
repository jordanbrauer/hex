---
id: TASK-108
title: 'i18n: Lua bindings'
status: Done
assignee: []
created_date: '2026-12-07T01:14:00Z'
updated_date: '2026-12-07T19:13:00Z'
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
- [x] #1 hex/i18n/lua exposes New(bindings) *lua.Module with documented functions and a generated stub.
- [x] #2 Provider installs the module in Register and no-ops cleanly without a shared lua environment.
- [x] #3 Black-box Lua tests cover each function and the error path; Teal type-check test passes.
- [x] #4 wrapped-libraries/AGENTS/docs updated only if the surface changes them.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add i18n/lua descriptor (Bindings{Translator}), module.md + docs/<fn>.md for t/tn/tc/tnc/td/tdn/use/current/fallback/languages/is_translated, with the optional trailing vars array table spread into gotext.
2. Add a small embedded testdata gettext tree (en/es/fr, messages+errors, plurals and contexts) and Lua/Teal sample scripts.
3. Add black-box lua_test.go covering every function, vars-table formatting, plural/context/domain variants, use/current/fallback/languages/is_translated, bad language, missing translator and argument errors; stub_test.go type-checks the generated stub and a sample script (and rejects a mistyped one).
4. Wire i18n/provider Register to install the module softly (no-op without a shared lua env); test install during Register + no-op path.
5. Add i18n to the genlua catalog and regenerate i18n/lua/i18n.d.tl; update the catalog comment.
6. Verify gofmt, build, vet, test -race, just examples, just lua-check, gen-man, lint; then independent review and one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Design at pickup (2026-12-07): gotext vars are positional fmt args (FormatString), but Teal varargs are not expressible in the current descriptor/stub generator. Use an optional array table `vars: {any}` as the last argument and spread it into the gotext call; document the convention. Functions: t, tn, tc, tnc, td, tdn, use, current, fallback, languages, is_translated. Provider installs the module in Register after binding the translator, soft no-op without a shared lua env (main i18n/provider already owns the translator; no subprovider needed). Add to genlua catalog; generated stub only.

Implemented i18n/lua in the decision-18 shape: New(Bindings{Translator}) with embedded module.md + docs/<fn>.md for t, tn, tc, tnc, td, tdn, use, current, fallback, languages, is_translated. Because Teal cannot express Go varargs, gotext positional arguments travel as an optional trailing vars: {any} array table spread into the translator; TN/TNC validate integral n (fractional, NaN, huge and out-of-range counts are script errors). Stub generated from the descriptor via the genlua catalog (plus a drift test) and hex.3 regenerated.
i18n/provider now installs the module in Register after building/binding the translator, with a silent no-op when no shared "lua" environment is bound. Tests prove the install happens during Register (Boot-phase probe) and that the no-lua path still binds a usable translator.
Fixtures: i18n/lua/testdata/locales (en/es/fr, messages+errors, plural/context entries) and Lua/Teal sample scripts. Black-box Lua tests cover every function, vars-table formatting, plural/context/domain variants, use/current/fallback/languages/is_translated, bad language, non-table vars, non-integral counts and missing arguments; Teal sample type-checks against the generated stub and a mistyped sample is rejected.
Evidence: gofmt clean, go build ./..., go vet ./..., go test -race ./... (96 packages ok), just examples, just lua-check, go run ./cmd/hex gen-man (hex.3 gains the i18n section), GOTOOLCHAIN=go1.26.11 just lint (golangci-lint v2.15.0, 0 issues). Independent reviewer: 4/4 ACs pass, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added hex/i18n/lua, a descriptor-shaped "i18n" module with a generated Teal stub, and wired hex/i18n/provider to install it in Register (soft no-op without a shared lua env). The vars-table convention gives Teal-safe positional formatting for gotext messages; use/current/fallback/languages/is_translated expose language state. Verification: gofmt, build, vet, race tests (96 packages), examples, lua-check, gen-man and lint all clean; fresh reviewer 4/4 ACs. Risks: numeric strings accepted for n via the shared Call.Number accessor (documented as integer, consistent with accessor coercion), and the stub-only bootstrap file was generated once by the catalog.
<!-- SECTION:FINAL_SUMMARY:END -->
