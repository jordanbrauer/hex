# Vendored assets

## flexsearch.bundle.min.js

- **Library:** FlexSearch.js (browser bundle, UMD)
- **Version:** 0.8.212
- **Upstream:** https://github.com/nextapps-de/flexsearch
- **License:** Apache-2.0 (see the header in the file)
- **Vendored:** 2026-12-05

Vendored rather than installed because hex/wiki ships prebuilt assets
inside the Go binary — there is no npm/esbuild step in this repository,
by design (see ADR-0022 and the no-build-step rule). The bundle is
served/exported as an engine asset (`vendor/flexsearch.bundle.min.js`)
and is theme-overridable.

**Updating:** install the pinned version with npm in a scratch dir
(`npm pack flexsearch@<version>`), copy `dist/flexsearch.bundle.min.js`
over this file unchanged, update the version above, and run the wiki
tests (the palette integration test asserts the asset is served).
