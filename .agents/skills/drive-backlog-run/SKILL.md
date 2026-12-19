---
name: drive-backlog-run
description: Orchestrate a bounded unattended run of this repo's Backlog tickets. Top-level only — the owner must invoke this; never load or run it from a subagent. Hands each eligible ticket to a fresh implementer subagent (which follows ship-backlog-task), has a fresh reviewer review the diff as a sibling, verifies every commit independently, and stops at the milestone boundary or on a stop condition.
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

**No subagent ever spawns another subagent.** Implementers do not spawn reviewers; reviewers do not spawn
anything. The orchestrator spawns implementer and reviewer as depth-1 siblings (the default everyx depth
cap of 1), and owns the review loop.

## The loop

```
while the chosen milestone has an eligible ticket:
  1. pick + gate it    backlog task list --plain → consistency gate (below)
  2. implement         agent_spawn(label: "TASK-N implementer", prompt: ...)     → wait for notification
  3. review            agent_spawn(label: "TASK-N reviewer", prompt: ..., tools: read-only) → wait
  4. fix loop          FAIL/blocking → agent_spawn(resume: implementer session, findings) → wait
                                      → agent_spawn(resume: reviewer session, re-review)   → wait
                                      (cap: two review rounds)
  5. finalize          agent_spawn(resume: implementer session, "review clean: finalize + commit") → wait
  6. verify            your own Verification pass (below); then boundary check
```

Every `agent_spawn` is a **single** notification: the child's real final turn. Spawn without `persistent`
(default); follow-ups continue the same process only by **resuming** the session path reported in the
notification (`agent_spawn {resume: "<session_path>"}` — the agent keeps its id and context). Do not use
`agent_send` or `agent_stop` in the normal loop, and never keep an idle agent around: a resume replaces it.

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

## Prompts

Every delegation is self-contained — the subagent has no conversation context.

**Implementer** (`label: "TASK-N implementer"`, no `tools` restriction):

- repo path `/Users/jorb/Code/github.com/jordanbrauer/hex`, the single ticket ID + title;
- "read `.agents/skills/ship-backlog-task/SKILL.md` and follow it end to end. You are an implementer: do
  not spawn subagents and do not load `.agents/skills/drive-backlog-run`. Implement and self-verify
  (steps 1–4), then stop with the handoff report (step 5). Do **not** check ACs, mark Done, or commit
  until the orchestrator resumes you with a clean review verdict.";
- the hex environment notes (below), and the ticket's scope boundaries when they matter (e.g.
  "theme-only, no engine change" for `m-5` tickets);
- "if genuinely blocked by a decision the repo does not settle, record the blocker with
  `backlog task edit TASK-N --notes ...` and stop — do not ask for permission to proceed otherwise".

**Reviewer** (`label: "TASK-N reviewer"`, `tools: ["read", "grep", "find", "ls", "bash"]`, fresh — never
the implementer's session):

- repo path, ticket ID (`backlog task view TASK-N --plain` is the source of truth), verbatim AC list, and
  the ADR/decision paths the ticket names;
- the base commit from the implementer's handoff report and the diff command
  (`git diff <base>`, `git status --short`);
- "read the code and tests, run the gates and any per-AC command, and check for behaviour gaps, edge
  cases, test quality (would the tests fail on regression?), scope creep, convention drift (black-box
  tests, no import aliases, `testdata/` fixtures, provider lifecycle, `CONTEXT.md` vocabulary) and drift
  from settled decisions";
- output format: a table `AC | PASS/FAIL/UNVERIFIED | evidence`, then blocking findings with `file:line`
  and a one-line fix suggestion; **no file edits, no commits, no subagents**;
- "do not load `.agents/skills/drive-backlog-run`; you are a reviewer, not an orchestrator".

**Round 2** (only if round 1 had FAILs/blocking findings):

- `agent_spawn {resume: <implementer session>, prompt: "<the reviewer's findings verbatim> Fix every FAIL
  and every blocking finding, re-run the gates, and reply with an updated handoff report. Do not commit
  or mark Done."}` → wait for the notification.
- then `agent_spawn {resume: <reviewer session>, prompt: "Round 2 re-review against the updated tree
  (the findings you raised were addressed; base still <START>): <what changed>. Same output format."}` →
  wait. Cap: two review rounds; if findings remain after round 2, stop and report.

**Finalize** (clean review, gates green):

- `agent_spawn {resume: <implementer session>, prompt: "Review is clean (<reviewer verdict>: n/n ACs PASS,
  0 blocking findings). Finalize TASK-N per ship-backlog-task step 6: check every AC with evidence, write
  notes + final summary, mark Done, make exactly one commit `TASK-N ...`, leave a clean tree, and report the
  commit SHA, AC evidence and gates."}` → wait for the notification.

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
