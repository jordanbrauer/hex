---
name: drive-backlog-run
description: Orchestrate a bounded unattended run of this repo's Backlog tickets. Top-level only — the owner must invoke this; never load or run it from a subagent. Hands each eligible ticket to a fresh implementer subagent (which follows ship-backlog-task), verifies every commit independently, and stops at the milestone boundary or on a stop condition.
---

# Drive an unattended backlog run (hex)

You are the **orchestrator** for the `hex` repository. You do not implement tickets yourself. You select
work, delegate it, verify the result, and stop at the boundary.

Default run shape unless the owner says otherwise: **one milestone per run**, stopping at the milestone
boundary. Milestones in this repo (`backlog milestone list --plain`): `m-0` Pre-1.0 polish, `m-1`
Post-1.0 subsystems (speculative — never start it unasked), `m-3` hex/site engine, `m-5` docs site polish.
Completed milestones (`m-2`, `m-4`) are historical.

## Recursion guard — read this first

This skill runs **only** in the top-level agent the owner is talking to.

If you are a subagent (spawned by the `agent_spawn` tool or by a parent agent), **stop**: do not load,
follow, or imitate this skill, do not spawn orchestrators or implementers, and do not work any ticket
other than the one you were handed. Implementers follow `ship-backlog-task`; reviewers only review.

An implementer may spawn exactly **one** reviewer subagent (with `agent_spawn`'s `resume` for a second
round, or `persistent: true` + `agent_send`) — never a second implementer, never this skill.

## The loop

```
while the chosen milestone has an eligible ticket:
  1. pick it            backlog task list --plain   (filter to the milestone)
  2. delegate it        agent_spawn(label: "TASK-N implementer", prompt: ...)
  3. await + verify it  end turn to await completion; see "Verification" — never skip or trust the summary
  4. boundary?          backlog milestone list --plain → milestone complete ⇒ stop and report
```

Selection order inside the milestone:

1. Chores/tooling that unblock later work (CI, lint, docs tooling) first.
2. Highest-priority tickets (labels/`[HIGH]` if present).
3. Lowest task ordinal; for `m-3`, keep the dependency graph honest (`backlog task view TASK-N --plain`
   shows `Depends on`).
4. Never a ticket with an unmet dependency, and never a ticket gated on a **proposed** backlog decision
   (`backlog decision list --plain`) — those wait for the owner to accept the decision.

Name the ticket explicitly in the delegation prompt; the implementer must not choose for itself.

## Milestone consistency gate (before every delegation)

Before handing a ticket over, spend sixty seconds proving it is still real. For the chosen ticket:

```bash
backlog task view TASK-N --plain                 # deps all Done? ACs present?
git log --all --oneline --grep="TASK-N"          # already-implemented check (empty = not yet)
test -e <each path the ticket names>             # refs still exist post-rename
grep -rn '<each flag/command the ticket names>' --include='*.go'   # symbol still real
backlog decision list --plain                    # any gating decision still 'proposed'?
```

If any of those fails — broken dependency, dead path/flag, a `Closes TASK-N` commit that exists while the
ticket is To Do, or a gating decision still proposed — **do not delegate**. Stop the run and report the
staleness with its evidence; the owner runs `groom-backlog` (never do that from here).

## Delegation prompt

Every delegation is self-contained — the subagent has no conversation context. Include:

- repo path `/Users/jorb/Code/github.com/jordanbrauer/hex`, the single ticket ID + title;
- "read `.agents/skills/ship-backlog-task/SKILL.md` and follow it end to end, including spawning your own
  fresh reviewer subagent (whose final verdict must be sent to you via `agent_send @parent`), sending
  your final report to `@parent` via `agent_send` when done (or returning it as your final response if
  the root session has no parent), and making exactly one commit";
- the hex environment notes (below);
- the ticket's scope boundaries when they matter (e.g. "theme-only, no engine change" for `m-5` tickets);
- "do not load `.agents/skills/drive-backlog-run`; you are an implementer, not an orchestrator";
- "if genuinely blocked by a decision the repo does not settle, record the blocker with
  `backlog task edit TASK-N --notes ...` and stop — do not ask for permission to proceed otherwise".

Use the native `agent_spawn` tool: it returns an agent ID immediately and runs asynchronously. After
spawning, continue only if you have independent work; when the implementer is the only thing left, end
your turn and let the completion notification resume you — do not poll or sleep. Omit `tools` so the
implementer has all tools, or allowlist the read/edit/write/bash tools plus `agent_spawn`/`agent_send` so
it can spawn its own reviewer.

## Verification (your job, not the subagent's)

For every returned commit:

```bash
git log --oneline -1 && git status --short        # expected commit present, tree clean
git show --stat --oneline HEAD                    # only this ticket's files
backlog task view TASK-N --plain                  # status, AC checkboxes, notes
```

Gates for this repo (Go, no .NET):

```bash
gofmt -l .                                        # must print nothing (exclude vendor-free tree)
go vet ./...
go test -race ./...
```

`just check` is the real pre-commit gate, but it runs `golangci-lint`, which is **not installed** in this
environment — `just lint` will fail for toolchain reasons. Run the three commands above instead, and state
that lint was left to CI. If the ticket touched `cmd/hex`'s cobra tree, flags, or Teal stubs, also verify
manpage freshness: `go run ./cmd/hex gen man && git diff --exit-code -- docs/man` (see the
`regen-manpages` skill).

If the ticket touched `docs/wiki/` frontend sources, add:

```bash
cd docs/wiki && pnpm install --frozen-lockfile && pnpm run build && cd ../..
```

Do **not** run `just docs-site` as part of verification unless the ticket is about the site artifact
itself (it needs Node + a built binary and writes gitignored output).

Then read the non-test diff (`git show HEAD -- <source paths>`) and check it against the ACs, the ticket description, and the relevant
ADR/decision (e.g. ADR-0022/0023 for site/frontend work, decision-11 for anything touching themes or
builds). Re-run one claimed runtime check yourself — a `go test -run …`, a `curl` against a locally served
page, or a built-site grep — instead of accepting the ticket's word for it.

If verification disagrees with the subagent's report: stop the run and report the discrepancy. Do not fix
it yourself and do not amend the commit.

## Stop conditions — report and wait for the owner

- the milestone is complete;
- the reviewer cap (two rounds) is exhausted with findings still open;
- gates red after the implementer's fixes;
- a ticket's ACs contradict the repo, an ADR/decision, or another AC;
- a ticket needs scope beyond its ACs (extend or split is the owner's call);
- the ticket depends on a decision still `proposed`;
- the working tree is dirty from outside the run, or the owner has committed/edited concurrently;
- a ticket is inherently human (manual browser check, anything needing credentials or a remote push);
- the run's ticket budget is reached (default: one milestone).

Never: implement a ticket yourself, rewrite someone's commit, push to a remote, merge, pick up a ticket
outside the named milestone, or continue past a stop condition "because it is close".

## Report at the end of a run

Per ticket: ID, commit SHA/subject, ACs checked with the evidence you personally verified, reviewer
verdict, gates (and that lint was deferred to CI). Then: milestone progress, the stop reason (or that the
boundary was reached), carry-forward risks the subagents flagged, and the next eligible ticket.
