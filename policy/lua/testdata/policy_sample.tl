-- Exercises the policy module's Lua surface: every function in the generated
-- policy/lua/policy.d.tl record is called with its declared argument and
-- return types, including the optional domain form, so a stub that drifts
-- from the module descriptor fails to type-check.
local policy = require("policy")

local allowed: boolean = policy.enforce("alice", "/data", "read")
local roles: {string} = policy.roles_for_user("alice")
local scoped: {string} = policy.roles_for_user("alice", "domain1")
local is_admin: boolean = policy.has_role("alice", "admin")
local scoped_admin: boolean = policy.has_role("alice", "admin", "domain1")

if allowed and is_admin and scoped_admin then
    return #roles + #scoped
end

return 0
