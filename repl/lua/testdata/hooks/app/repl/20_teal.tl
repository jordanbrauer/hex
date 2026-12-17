-- Teal hook fixture: typechecks against the embedded repl.d.tl stub.
local repl = require("repl")

local ok_cmd, err_cmd = repl.command("tealcmd", "Command registered from Teal", function(ctx: any, args: {string}): string
    return "teal-command"
end)
if not ok_cmd then error(err_cmd) end

local ok_hud, err_hud = repl.hud("teal_hud", function(ctx: any): string
    return "teal-hud"
end, { order = 30, align = "center", update = "render" })
if not ok_hud then error(err_hud) end
