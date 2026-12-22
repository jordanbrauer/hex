---
name: ship-backlog-task
description: Run one hex Backlog task from picking it up to a single reviewed commit. Use when asked to take the next task, continue the backlog, or implement a specific TASK-N ticket; covers selection, repo research, planning, implementation, verification, an independent subagent review of the diff, and the per-ticket commit.
---

# Ship one backlog task (hex)

You are executing **exactly one** ticket from `.backlog/`. One ticket = one commit. Do not pick up a second
ticket in the same run.

This workflow **overrides** the `AGENTS.md` rule "do not run `git commit` unless explicitly asked": step 6
commits, because the project owner asked for one commit per reviewed ticket.

You may be running as a **subagent** (spawned by a driver via `agent_spawn`). If so: never load or follow
`.agents/skills/drive-backlog-run` — you are an implementer, not an orchestrator, and **you never spawn
subagents**. The independent reviewer is spawned by the driver as a sibling agent (not by you); the driver
relays review findings to you by resuming your session, and tells you when the review is clean.

Your run has two phases, separated by the driver's review:

1. **Implement** (steps 1–5): pick/read the ticket, implement, self-verify, then stop with a handoff
   report — **no ticket finalization, no commit**.
2. **Finalize** (step 6): only after the driver resumes you with a clean review verdict.

If you are resumed with review findings, fix every `FAIL` and every blocking finding, re-run step 4, and
reply with an updated handoff report — do not finalize or commit until you are told the review is clean.

Read before doing anything else:

- `AGENTS.md` — repo conventions, build/test recipes, traps
- `CONTEXT.md` — the vocabulary you must use in code, tests, docs, commits
- `backlog task view TASK-N --plain` — the whole ticket, including `Depends on`
- the ADR/decision the ticket names (e.g. ADR-0022/0023, decision-11/12); `docs/adr/`,
  `.backlog/decisions/`
- for the area you touch, the matching skill: `add-hex-package` (new package/driver/provider/Lua
  bindings), `add-generator` (scaffolder blueprints/templates/markers), `regen-manpages` (cobra tree
  changes), `cut-release` (release work)

Environment notes (this repo, not every shell):

- Go toolchain only; no .NET.
- `golangci-lint` is installed locally (pinned CI version). Run `just check` (lint + vet + race +
  examples) before handing off; only state lint was deferred to CI if the tool is genuinely unavailable.
- Node is needed only for `docs/wiki/` frontend work (`pnpm install --frozen-lockfile && pnpm run build` there).
- Build the CLI with `just bin` (→ `./hex`); the Homebrew `hex` on PATH is an old release — never use it.

## 1. Pick the task

```bash
git status --short          # must be clean; if not, stop and report
backlog task list --plain
backlog task view TASK-N --plain
```

Rules for selection:

- If the user named a ticket, that is the ticket — still verify its dependencies are `Done`.
- Otherwise take the earliest active milestone the owner designated (`m-0`, `m-3`, `m-5`; never `m-1`
  unasked) and within it the earliest chore/tooling or highest-priority ticket whose dependencies are all
  `Done`.
- Never start a ticket with an unmet dependency, and never one gated on a `proposed` backlog decision
  (`backlog decision list --plain`).
- If nothing is eligible, report the blockers and stop.

Capture the starting commit before any edit — the driver's reviewer needs it:

```bash
git rev-parse HEAD          # START: the base for the review diff
```

## 2. Research, then confirm doable

Read the ticket's description, ACs, references, and every file it names. Survey the current state:
`git log --oneline -10`, the relevant package/dirs, and existing tests for the behaviour you are about to
touch (black-box `_test` packages, `testdata/` fixtures).

Look for a reason **not** to start:

- **staleness**: a path/package/flag the ticket names no longer exists (`test -e`, `grep`), a
  `git log --all --grep="TASK-N"` commit already implements it, or a dependency/decision it needs is
  still open. Stale tickets are not implemented — record the blocker, report it, and let the owner groom
  the backlog (`groom-backlog` is owner-invoked; never load it yourself);
- an AC that contradicts the repo, an ADR/decision, or another AC;
- a decision the owner has not made (product behaviour, API shape, dependency choice);
- a missing capability held by an unfinished task, or a scope boundary the ticket states (e.g. "theme-only,
  no engine change" — honour it).

If any of that is true: do **not** start, do **not** guess. Record the blocker
(`backlog task edit TASK-N --notes "Blocked: ..."`) and report it with the specific question.

Otherwise:

```bash
backlog task edit TASK-N -s "In Progress"
backlog task edit TASK-N --plan $'1. ...\n2. ...\n3. Verify ...'
```

The plan is numbered, maps to the ACs, and names the tests you will add.

## 3. Implement

- Work in small slices; run the relevant gate after each slice.
- Tests are **black-box** (`package <pkg>_test`, exported API only) and must fail if the behaviour
  regresses. Fixtures are real files under `testdata/`, embedded with `//go:embed` — never inline schema,
  `.feature`, `.cue`, `.po`, `.toml`, or template fixtures as Go strings. Never add test-only exported
  methods, unexported seams, or mutable globals to make something testable; if the public surface cannot
  reach the behaviour, fix the API.
- No import aliases unless the compiler forces disambiguation. Package doc comments answer "what is this
  and when do you use it?"; exported symbols get full-sentence docstrings.
- Providers: Register = bindings only (no I/O, no goroutines, no `container.Make`), Boot = resources,
  Shutdown = cleanup. Embedded TOML + CUE defaults via `Configs()` for config-carrying providers.
- Stay inside the ticket. If you discover out-of-scope work, stop and ask whether to extend the ticket or
  create a follow-up; never expand scope silently.
- Update the plan when the approach changes (`--append-plan`), and record decisions and evidence
  (`--append-notes`).

## 4. Self-verify before handing off

From the repo root; all must pass:

```bash
gofmt -l .                  # must print nothing
go build ./...
go vet ./...
go test -race ./...
```

Add evidence whenever the AC talks about observable behaviour — never "the code exists":

- **site/CLI**: build the binary (`just bin`) and exercise it, e.g.
  `./hex gen docs --dir <content> --theme <theme> --out /tmp/x` then grep/serve the output; or
  `go run ./cmd/hex gen docs --dir <content> --serve --dev` and `curl` the route.
- **manpages**: `go run ./cmd/hex gen man && git diff --exit-code -- docs/man`.
- **docs/wiki frontend**: `cd docs/wiki && pnpm install --frozen-lockfile && pnpm run build`.
- **scaffolder**: run the generator against a temp dir and inspect the emitted tree + marker wiring.

`just check` is the full gate (fmt-check, lua-check, man-check, golangci-lint, vet, race, examples); run
it, or say explicitly that a gate could not run rather than claiming it passed.

## 5. Hand off for independent review (no commit yet)

The driver spawns a **fresh** reviewer subagent against your diff — you do not spawn it, and you must not
review your own diff. Before ending your turn:

- do **not** check ACs, mark the ticket `Done`, or commit — the review is the gate for step 6;
- leave the tree containing only this ticket's changes (`git status --short`);
- end your turn with a handoff report:

  - ticket ID + title, base commit `START` (`git rev-parse HEAD` from before your edits);
  - files changed (`git diff --stat START`);
  - gates run and their results (including any gate you could not run);
  - per-AC evidence: `AC #n | what proves it | command output / file:line`;
  - decisions or caveats the reviewer should know about.

The driver's reviewer gets the ticket (`backlog task view TASK-N --plain`), the verbatim ACs, the ADR /
decision paths, and `git diff START`; it checks behaviour gaps, edge cases, test quality (would the tests
fail on a regression?), scope creep, convention drift (black-box tests, no import aliases, `testdata/`
fixtures, provider lifecycle, `CONTEXT.md` vocabulary) and drift from settled decisions.

When the driver resumes you:

- **with findings** → fix every `FAIL` and every blocking finding, re-run step 4, reply with an updated
  handoff report (same shape). Do not commit or mark Done. The review is capped at two rounds.
- **with a clean verdict** → go to step 6.

## 6. Finalize and commit (only after a clean review)

Only with a clean review and green gates:

```bash
backlog task edit TASK-N --check-ac 1 --check-ac 2 ...   # every AC, with evidence
backlog task edit TASK-N --notes "..."                   # what was built, key decisions, evidence
backlog task edit TASK-N --final-summary "..."           # changed / why / verification / risks
backlog task edit TASK-N -s Done
```

Do not check an AC you cannot point at evidence for. Do not mark Done when a finding is open.

One commit for the ticket:

```bash
git status --short          # only this ticket's code, tests, docs and backlog files
git diff --stat
```

If unrelated changes are present, stop and ask — do not sweep them into the commit.

```bash
git add -A
git commit -m "TASK-N <imperative subject>" -m "<what changed and why>

ACs: <which criteria this proves>
Verification: gofmt clean, go vet, go test -race (N packages), <runtime evidence>
Review: independent reviewer verdict <n>/<n> ACs pass, 0 blocking findings"
```

One commit per ticket, including the `.backlog/` files for that ticket. Imperative mood, present tense, no
conventional-commits prefix. No `--amend` of existing history, no squashing other work in, never a red
tree, no push.

## 7. Report back

State: ticket ID and title, the commit SHA, which ACs were checked with what evidence, the reviewer's
verdict (from the driver's clean-review message), the gates you ran (and that lint was deferred to CI),
and anything you deliberately left out (with the follow-up ticket if you created one).
