-- A command registration returns (boolean, string); assigning that to string
-- must fail only if the generated stub declares the tuple correctly.
local repl = require("repl")

local wrong: string = repl.hud("bad", function(ctx: any): string
    return "x"
end)

return wrong
