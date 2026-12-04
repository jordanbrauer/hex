# ADR format

ADRs live in `docs/adr/` and are locked once merged — they are history,
not project state. Pending/undecided questions belong in backlog decisions
(`backlog decision create`), not here.

- **Filename**: `NNNN-kebab-case-title.md`, numbered sequentially
  (check `ls docs/adr/` for the next number).
- **Sections**, in order: **Decision**, **Context**, **Consequences**.
- **Tense**: past — an ADR records a decision that *has been made*, not a
  proposal. Write it as if the decision is already in effect.
- **Superseding**: if a change invalidates an existing ADR, write a new ADR
  that supersedes it in the same PR, and mark the old one as superseded at
  the top. Never edit a merged ADR's substance.
- **Citations**: package doc comments cite their governing ADR
  (e.g. `queue/queue.go` cites ADR-0009). When your ADR governs a package,
  add the citation to that package's doc comment.
- If the ADR records a deliberate deferral (an "open consequence"), make
  sure it is tracked: a backlog decision or task referencing the ADR
  number, so the consequence cannot be forgotten.
