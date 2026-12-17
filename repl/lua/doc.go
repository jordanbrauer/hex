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
// The shared environment is owned by hex/lua/provider and outlives any REPL
// session. Scope.Close only removes this scope's registrations and preloaded
// module binding; it never calls Environment.Close.
package lua
