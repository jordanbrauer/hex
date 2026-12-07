-- policy.has_role declares role as a string in the module descriptor. Passing
-- a boolean must fail type-checking, which proves the script is checked
-- against the generated stub rather than accepting arbitrary arguments.
local policy = require("policy")

local ok: boolean = policy.has_role("alice", true)
