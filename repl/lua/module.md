Register REPL UI affordances from the shared application Lua environment.

`require("repl")` exposes the UI-only hook surface: global keymaps, colon
commands, ordered/aligned HUD segments, and UI lifecycle event subscriptions. Hook scripts run
as trusted repo-local code in the shared application environment (decision-6),
so callbacks may require and use application modules and models. The module
itself registers UI affordances only; it is not a second business runtime and
does not expose evaluation, transport, or background-work entry points.

Callbacks are stored as Lua functions and invoked protectively. A Lua error in
a callback surfaces in the REPL transcript (or inline for HUD segments) instead
of crashing the UI. Keep callbacks fast and non-blocking: the interactive
update loop is synchronous; async hook execution is future work.

Scripts live under `app/repl/*.{lua,tl,fnl}` and load before the UI starts from
an embedded `fs.FS` via `repl/lua.LoadFS`, or Go providers register the same
hooks through `repl/lua.Scope`. Registrations belong to a REPL lifecycle and
are removed when the scope closes; the shared Lua environment stays open.

Every function returns the `(value, err)` tuple (ADR-0026): `true` and `nil`
on success, `nil` and a structured error table on failure.
