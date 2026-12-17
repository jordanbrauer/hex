// Package lua is the Lua/Teal/Fennel adapter for hex/repl (ADR-0034).
//
// It provides four seams:
//
//   - Adapter wraps a shared *hex/lua.Environment and lua/repl's evaluator,
//     persistent Teal session, completion, modes, and history helpers behind
//     hex/repl.Evaluator/Resetter types. The REPL core never imports a Lua
//     runtime.
//   - require("repl") installs a small UI-only registration module exposing
//     keymap, command, hud, and on. Callbacks are stored as Lua functions,
//     invoked protectively, and errors surface in the REPL transcript instead
//     of crashing the UI.
//   - Scope is the Go provider hook seam plus lifecycle owner: Go code can
//     register the same keymaps/commands/HUD segments/lifecycle hooks, and
//     Close removes everything a scope registered without closing the shared
//     Lua environment.
//   - LoadFS executes embedded app/repl/*.{lua,tl,fnl} scripts from an fs.FS
//     before the UI starts, mirroring the config/template FS convention. No
//     hook-script scaffolding or generation is performed.
//
// # Shared-environment trust and UI-only boundary
//
// Hook scripts run in the trusted shared application Lua environment
// (decision-6), so they may require and call application modules and models.
// The require("repl") surface is deliberately registration-only: keymaps,
// colon commands, HUD segments, and UI lifecycle events. It exposes no
// business-runtime entry point and cannot register domain operations,
// transports, or background work. Callbacks are expected to be fast and
// non-blocking; asynchronous hook execution is future work. Application
// adapters call business operations through their own Lua modules, not through
// this UI module.
//
// # Callback errors, serialization, and limits
//
// Stored Lua callbacks (keymap, command, hud, on, and evaluated lines) run
// through hex/lua's protected call plus a last-resort recover. Lua errors, Go
// binding panics, and returned error values become canonical Go errors with
// local tracebacks; the transcript/HUD receives a compact code/kind/message/
// fields/attrs view (exposed structurally on Result/CommandResult) while the
// full report, cause, fields, attrs, and traceback are logged locally
// (tracebacks are never dumped into the Bubble Tea UI). Scope.call serializes
// every callback and load/close with invokeMu so the
// shared *lua.LState is never used concurrently; asynchronous event/actor
// handlers must not call Lua directly without an owner loop/serialization. Lua
// is trusted per decision-6; recover cannot catch infinite loops, OOM, or fatal
// runtime errors, which need execution budgets or process isolation.
//
// The shared environment is owned by hex/lua/provider and outlives any REPL
// session. Scope.Close only removes this scope's registrations and preloaded
// module binding; it never calls Environment.Close.
package lua
