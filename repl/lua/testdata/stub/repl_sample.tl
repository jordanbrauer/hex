-- Exercises every function in the generated repl/lua/repl.d.tl record.
local repl = require("repl")

local km_ok, km_err = repl.keymap("ctrl-r", function(ctx: any): string
    return "keymap"
end)

local cmd_ok, cmd_err = repl.command("model_brief", "Show model counts", function(ctx: any, args: {string}): string
    return "models"
end)

local hud_ok, hud_err = repl.hud("widgets", function(ctx: any): string
    return "widgets: 0"
end)

local on_ok, on_err = repl.on("submit", function(ev: any)
end)

local ok: boolean = km_ok and cmd_ok and hud_ok and on_ok

if ok and km_err == nil and cmd_err == nil and hud_err == nil and on_err == nil then
    return "registered"
end

return ""
