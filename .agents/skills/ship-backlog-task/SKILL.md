---
name: ship-backlog-task
description: Run one hex Backlog task from picking it up to a single reviewed commit. Use when asked to take the next task, continue the backlog, or implement a specific TASK-N ticket; covers selection, repo research, planning, implementation, verification, an independent subagent review of the diff, and the per-ticket commit.
---

# Ship one backlog task (hex)

You are executing **exactly one** ticket from `.backlog/`. One ticket = one commit. Do not pick up a second
ticket in the same run.

This workflow **overrides** the `AGENTS.md` rule "do not run `git commit` unless explicitly asked": step 7
commits, because the project owner asked for one commit per reviewed ticket.

You may be running as a **subagent** (spawned by a driver via `agent_spawn`). If so: never load or follow
`.agents/skills/drive-backlog-run` — you are an implementer, not an orchestrator, and you must not spawn
further implementers. You may spawn exactly one reviewer (step 5), reusing it via `agent_spawn`'s `resume`
(or `persistent: true` + `agent_send`) for the second round. When you finish — clean commit, blocker, or
failure — send a concise final report (commit SHA, AC evidence, gates, reviewer verdict) to `@parent` via
`agent_send` before ending your turn; if the harness says the root session has no parent, return that
report as your final response instead so the driver receives the completion notification.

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
- `golangci-lint` is **not installed** locally — `just lint` fails on toolchain, not code. Use
  `gofmt -l .`, `go vet ./...`, `go test -race ./...` and note that lint is CI's job.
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

## 4. Self-verify before asking for review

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

`just check` is the full gate but needs `golangci-lint`; if it is unavailable, say so explicitly rather
than claiming it passed.

## 5. Independent review by a new subagent

Spawn a **fresh** reviewer with `agent_spawn` (omit `tools`, or allowlist read/bash plus test tools; it
must never edit files or commit) — never review your own diff. Give it
everything it needs, because it has no conversation context:

- repo path and the ticket ID (`backlog task view TASK-N --plain` is its source of truth);
- the **verbatim AC list** and the ADR/decision paths the ticket names;
- the diff command: `git diff` against the commit you started from (capture it first: `git rev-parse HEAD`);
- instructions: read the code and tests, **run** the gates and any per-AC command, and check for behaviour
  gaps, edge cases, test quality (do the tests actually fail if the behaviour regresses?), scope creep,
  convention drift (black-box tests, no import aliases, `testdata/` fixtures, provider lifecycle,
  `CONTEXT.md` vocabulary), and drift from settled decisions;
- output format: a table `AC | PASS/FAIL/UNVERIFIED | evidence`, then blocking findings with `file:line`
  and a one-line fix suggestion; no file edits, no commits;
- "do not load `.agents/skills/drive-backlog-run`; you are a reviewer, not an orchestrator";
- "before ending, send your final verdict to `@parent` with `agent_send` so the implementer resumes".

`agent_spawn` runs asynchronously. After spawning the reviewer, end your turn when it is the only work
left; do not poll or sleep while it runs. An idle persistent subagent is not reliably woken by a child's
plain completion notification, so the reviewer must `agent_send` its verdict to `@parent` (or the
supervisor must nudge you); never commit without receiving the verdict.

Fix every `FAIL` and every blocking finding, re-run step 4, then re-review. Use the same reviewer via
`agent_spawn({resume: "<session path>"})` (or `agent_send` if spawned with `persistent: true`) when
possible so it keeps its findings. **Cap at two review rounds**; if issues remain, stop and report
instead of committing.

## 6. Finalize the ticket

Only with a clean review and green gates:

```bash
backlog task edit TASK-N --check-ac 1 --check-ac 2 ...   # every AC, with evidence
backlog task edit TASK-N --notes "..."                   # what was built, key decisions, evidence
backlog task edit TASK-N --final-summary "..."           # changed / why / verification / risks
backlog task edit TASK-N -s Done
```

Do not check an AC you cannot point at evidence for. Do not mark Done when a finding is open.

## 7. One commit for the ticket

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
Review: subagent verdict <n>/<n> ACs pass, 0 blocking findings"
```

One commit per ticket, including the `.backlog/` files for that ticket. Imperative mood, present tense, no
conventional-commits prefix. No `--amend` of existing history, no squashing other work in, never a red
tree, no push.

## Report back

State: ticket ID and title, the commit SHA, which ACs were checked with what evidence, the reviewer's
verdict, the gates you ran (and that lint was deferred to CI), and anything you deliberately left out
(with the follow-up ticket if you created one).
