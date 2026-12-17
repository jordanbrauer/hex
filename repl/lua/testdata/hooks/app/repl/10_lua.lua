-- Lua hook fixture: exercises every require("repl") registration function.
local repl = require("repl")

local ok_cmd, err_cmd = repl.command("greet", "Greet from a Lua hook", function(ctx, args)
    local who = args[1] or "world"
    return "hello " .. who .. " (" .. ctx.mode .. ")"
end)
if not ok_cmd then error(err_cmd) end

local ok_hud, err_hud = repl.hud("script_hud", function(ctx)
    return "<bold>script</bold>: " .. ctx.app_name .. "/" .. ctx.env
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
