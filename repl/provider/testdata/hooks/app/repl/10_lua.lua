-- Lua hook fixture loaded by the REPL provider during Boot.
local repl = require("repl")

local ok_cmd, err_cmd = repl.command("hello", "Greet from provider fixture", function(ctx, args)
    return "hello " .. (args[1] or "world") .. " (" .. ctx.mode .. ")"
end)
if not ok_cmd then error(err_cmd) end

local ok_hud, err_hud = repl.hud("fixture_hud", function(ctx)
    return "fixture: " .. ctx.app_name
end)
if not ok_hud then error(err_hud) end

local ok_key, err_key = repl.keymap("ctrl-r", function(ctx)
    return "keymap:" .. ctx.mode
end)
if not ok_key then error(err_key) end

local ok_on, err_on = repl.on("submit", function(ev)
    last_submit = ev.input .. "|" .. ev.mode
end)
if not ok_on then error(err_on) end
