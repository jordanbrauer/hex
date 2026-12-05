---
id: TASK-75
title: 'docs/wiki: favicons and web manifest'
status: To Do
assignee: []
created_date: '2026-12-05T19:19:00Z'
updated_date: '2026-12-05T19:32:00Z'
labels:
  - docs
  - wiki
milestone: m-5
dependencies: []
ordinal: 75000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
SITE-LEVEL ONLY (static files): favicon.ico/svg + 32/192/512 PNGs, apple-touch-icon, manifest.webmanifest for docs/wiki — hex-made hexagon mark, no borrowed artwork. Referenced from the theme header, served as theme assets.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Follow-up thought (2026-12-05): the *text* half of this is generator boilerplate — manifest.webmanifest plus the <link rel=icon/apple-touch-icon/manifest> head wiring, driven by the app name/theme the frontend generator already knows. Candidate for Generate correctly-placed, correctly-wired code for a hex project

Usage:
  hex make [command]

Available Commands:
  adapter     Generate an infrastructure adapter for a domain repository
  command     Generate a cobra command
  controller  Generate an HTTP controller
  domain      Generate a domain package
  migration   Generate a timestamped SQL migration
  provider    Generate a service provider

Flags:
  -h, --help   help for make

Global Flags:
  -e, --env string         override the environment for this command
      --log-level string   log level: debug, info, warn, error, fatal
  -v, --verbose            shortcut for --log-level=debug

Use "hex make [command] --help" for more information about a command./ later. The icon *binaries* are branding, not scaffolding: if it moves to the generator, emit a single editable placeholder favicon.svg (text) and leave PNG/apple-touch sets to the user (or a future Generate correctly-placed, correctly-wired code for a hex project

Usage:
  hex make [command]

Available Commands:
  adapter     Generate an infrastructure adapter for a domain repository
  command     Generate a cobra command
  controller  Generate an HTTP controller
  domain      Generate a domain package
  migration   Generate a timestamped SQL migration
  provider    Generate a service provider

Flags:
  -h, --help   help for make

Global Flags:
  -e, --env string         override the environment for this command
      --log-level string   log level: debug, info, warn, error, fatal
  -v, --verbose            shortcut for --log-level=debug

Use "hex make [command] --help" for more information about a command. from the SVG). Only worth doing once a second consumer needs it — docs/wiki is currently the only site. For now this task stays docs/wiki-only as written.
<!-- SECTION:NOTES:END -->
