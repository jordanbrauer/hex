-- Teal hook fixture typechecked against the embedded repl stub.
local repl = require("repl")

local ok_cmd, err_cmd = repl.command("tealcmd", "Command from Teal provider fixture", function(ctx: any, args: {string}): string
    return "teal-command"
end)
if not ok_cmd then error(err_cmd) end

local ok_hud, err_hud = repl.hud("teal_hud", function(ctx: any): string
    return "teal-hud"
end)
if not ok_hud then error(err_hud) end
