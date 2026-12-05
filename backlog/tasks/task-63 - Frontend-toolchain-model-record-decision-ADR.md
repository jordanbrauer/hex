---
id: TASK-63
title: 'Frontend toolchain model: record decision + ADR'
status: In Progress
assignee: []
created_date: '2026-12-05T18:09:00Z'
updated_date: '2026-12-05T18:11:00Z'
labels:
  - docs
  - adr
milestone: m-4
dependencies: []
ordinal: 63000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Record the aligned model before any code: (1) hex embeds nothing — no docs content, no built assets; hex's own wiki site is a release artifact like rendered manpages, built/served in CI by the freshly-built binary from docs/wiki; (2) consumers may embed their own content/assets — optional, never required by the framework; (3) the frontend toolchain is generator scaffolding (package.json, esbuild, tailwind, js/css, views, test config) emitted like any other generator — no bespoke hex manifest or asset pipeline; (4) hex/asset is a thin fs.FS serving/URL layer, consuming bundler-standard output only; (5) hex/wiki is mechanism only — theme contract yes (Theme/Tokens/Overlay/FromDirectory), theme files no; docs/wiki owns templates, css, js, package.json.

Deliverables: backlog decision (accepted) superseding decision-10's vendored-bundle approach; ADR-0023 in docs/adr (past tense, Decision/Context/Consequences); annotate decision-10 and doc-5/doc-6 as superseded where relevant. No code.
<!-- SECTION:DESCRIPTION:END -->
