-- Registers one hook before the next fixture script fails.
local repl = require("repl")

local ok_cmd, err_cmd = repl.command("partial", "Should be cleaned up after failure", function(ctx, args)
    return "partial"
end)
if not ok_cmd then error(err_cmd) end
