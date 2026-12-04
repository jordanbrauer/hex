---
id: TASK-34
title: Framework-side agent skills for hex contributors
status: In Progress
assignee: []
created_date: '2026-12-04T21:23:00Z'
updated_date: '2026-12-04T21:31:00Z'
labels:
  - agents
  - docs
milestone: m-0
dependencies: []
ordinal: 34000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Author Agent Skills spec (agentskills.io) SKILL.md directories for working ON the hex repo, discoverable via .agents/skills/. Candidates: add-a-new-package (ADR-first, provider subpackage, PLAN doc-1 table, README matrix), write-an-adr (numbering, past tense, Decision/Context/Consequences, supersede-in-same-PR), cut-a-release (docs/release.md flow, goreleaser, brew bump), regenerate-manpages (just man, drift check). AGENTS.md keeps the flat rules; skills carry the multi-step workflows. Cross-tool: spec-compliant SKILL.md works in pi (.agents/skills/) and Claude Code (.claude/skills/ shim); AGENTS.md stays the universal fallback for codex/opencode. Keep tool-neutral: no tool-specific frontmatter beyond the spec.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Skills live in .agents/skills/<name>/SKILL.md, spec-compliant frontmatter
- [ ] #2 Each skill verified loadable in at least pi and Claude Code
- [x] #3 AGENTS.md links to the skills directory
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Skills authored: add-hex-package (+references: adr-format, provider-lifecycle, wrapped-libraries), add-generator (+references: markers), cut-release, regen-manpages. AGENTS.md shrunk 224->176 lines; moved content lives in skill references. .claude/skills symlink -> ../.agents/skills for Claude Code. AC2 (live load verification): frontmatter is spec-compliant and locations match pi (.agents/skills) and Claude Code (.claude/skills) discovery paths; confirm in a live session before closing.
<!-- SECTION:NOTES:END -->
