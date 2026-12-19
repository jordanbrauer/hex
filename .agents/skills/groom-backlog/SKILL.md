---
name: groom-backlog
description: Groom this repo's backlog against its own sources of truth — tasks, milestones, decisions and docs checked against ADRs, manpages, site content, code and git history; finds stale, duplicate, already-implemented, decision-gated, under-specified and untracked work. Interactive and report-first; each finding is confirmed before anything changes, and every run writes a report doc. Top-level only — never load this from a subagent.
---

# Groom the backlog (hex)

You are reconciling `.backlog` state (`.backlog/`) with the repository. You do **not** implement
anything, write production code, or change ticket scope. You find discrepancies, evidence them, and ask
the owner what to do — one finding at a time.

## Recursion guard

Top-level only. If you are a subagent (spawned by `agent_spawn` or a parent agent), stop — do not run this
skill or edit the board. Implementers follow `ship-backlog-task`; the owner drives `drive-backlog-run`.

## Delegation (optional, breadth only)

Investigating is parallel; deciding is not. Fan out **only for a full-board sweep** (no `--milestone`): the
board plus docs/ADR history is more context than one pass should hold.

- One read-only `agent_spawn` subagent per audit lane (for example `tools: ["read", "bash"]`, or omit
  `tools` and require read-only behavior; issue independent spawns together and end your turn when they are
  the only work left — completion notifications resume you, no polling/sleeping): *task auditor* (per-milestone:
  refs exist, `git log --grep="TASK-N"`, ACs/status), *docs auditor* (doc-1 vs package tree, README matrix,
  `gen man` diff, ADR/decision cross-refs, site content naming), *decision auditor* (proposed/superseded
  decisions vs tickets depending on them, open items), *problem auditor* (`TODO/FIXME` sweep, docs
  limitations, ADR open consequences, CI/tooling gaps).
- Each returns **structured findings only** — type, subject, evidence command/path/commit, suggested action;
  no prose, no edits. Contract in every prompt: read-only; never edit the board; never load or run
  `groom-backlog` or `drive-backlog-run`; do not create tickets or commits.
- Keep it single-agent for `--milestone m-N` scopes (≤ ~8 tickets — fan-out overhead exceeds the work).
- **Re-verify every returned finding yourself** (run the cited command once) before it enters the Q&A. A
  hallucinated finding wastes the owner's time; drop or downgrade anything that does not reproduce.
- The interactive questions, all writes, and the report doc remain strictly top-level.

## Sources of truth to reconcile against

- `docs/adr/` (including "Superseded"/"Renamed" notes) and `.backlog/decisions/` (proposed vs accepted)
- `.backlog/docs/` — doc-1 (framework plan), doc-4 (static analysis), zine docs
- `docs/wiki/content/` (public docs), `docs/man/` (generated), `CONTEXT.md`, `AGENTS.md`
- Code reality: top-level package dirs, `cmd/hex` command tree/flags, `go.mod`, `justfile`,
  `.github/workflows/`
- History: `git log --all --grep="TASK-N"`, `git log -S`, `git show` for claimed implementations
- Board itself: `backlog task list --plain`, `backlog milestone list --plain`,
  `backlog decision list --plain`, `backlog doctor`

## Finding taxonomy (cite evidence for every one)

1. **Stale reference** — a path, package, flag, command or doc the ticket names no longer exists.
   Check `refs`, description, notes; `test -e <path>`; `grep -rn` for flags/commands. Known traps from
   past renames: `wiki/…` → `site/…`, `hex wiki` → `hex site`, `wiki.toml` → `site.toml`,
   `--wiki-*` → `--hex-*`, `docs/release.md` → `docs/wiki/content/operations/releasing.md`.
2. **Already implemented** — `git log --all --grep="TASK-N"` has a commit, or the described symbol/flag
   exists, while status is To Do. Code "seeming to exist" is not enough — need a commit or a live
   symbol/flag/behaviour.
3. **Duplicate / overlap** — two tickets with the same scope, a ticket duplicated by a decision, or
   `backlog doctor` findings (duplicate IDs, dependency cycles).
4. **Decision-gated** — depends on a `proposed` decision; or cites a decision/ADR that is superseded or
   whose "open items" are still unanswered (decision-12, decision-14, decision-9's default-theme clause,
   decision-10).
5. **Under-specified** — no ACs where the milestone implies done-ness, no refs, "TBD/decide later",
   a bug ticket without a reproduction, silently widened scope.
6. **Doc drift** — doc-1 scope table vs actual packages; README matrix missing packages; manpage drift
   (`go run ./cmd/hex gen man && git diff --exit-code -- docs/man`); ADR/site text naming removed things;
   stale milestone titles (e.g. a milestone still called "hex/wiki engine").
7. **Untracked known problem** — `grep -rn 'TODO\|FIXME'` in source; decision "open items"; ADR "open
   consequences"; docs limitations; CI/tooling gaps.
8. **Milestone hygiene** — completed milestone with non-Done tasks; tasks with no milestone; an
   "icebox" milestone acting as a dumping ground; open tasks blocked on owner-only actions.
9. **Status hygiene** — `In Progress` untouched for weeks; `Done` with unchecked ACs; notes contradicting
   status.

## Interactive protocol — nothing changes silently

Work through findings **one at a time** (worst evidence first). For each, present: the finding, its
evidence (command output/paths/commit), and a question with these actions:

- **apply bookkeeping** — fix refs/paths/flags/milestone/labels on the ticket, add a dated note.
- **propose ticket** — draft a new task/decision (title, description, milestone, refs); the owner accepts
  or rejects before you create it.
- **propose closure** — close as duplicate/already-implemented/won't-do; **every closure requires explicit
  approval**, with the evidence in the closing note.
- **needs-call** — the owner must decide something you cannot (scope, priority, whether a deferred idea is
  dead). Apply the `needs-call` label and note it in the report.
- **skip** — record it as seen and unchanged; do not re-raise identical findings in later runs unless the
  evidence changed.

Never close, create, or re-scope anything without that explicit answer. Never run `backlog doctor --fix`,
never edit production code, never rewrite ACs.

## Report doc (every run)

Write a record even when nothing changed:

```bash
backlog doc create "Backlog grooming YYYY-MM-DD" -p grooming
```

Contents: scope (all vs `--milestone m-N`), summary counts, the findings table (ID, type, evidence,
action taken/proposed), "Applied this run", "Proposed (awaiting approval)", and **"Needs your call"** —
the cross-grooming list of `needs-call` items. Idempotency: the report's date/ID is the run marker; on a
re-run, skip a finding already recorded with the same evidence, and re-raise it only if the evidence
changed (file reappeared, commit landed, decision flipped).

## Apply mode (only after confirmations)

- One commit, .backlog/docs only: `Groom backlog: <summary>`.
- Includes: approved bookkeeping edits, approved closures/creations, the report doc, dated
  `Groom YYYY-MM-DD:` notes.
- Excludes: production code, generated artifacts (`docs/man`, `dist/`), AC/scope rewrites, anything the
  owner answered "needs-call" on.
- If the working tree is dirty from outside the run, stop and ask before touching anything.
