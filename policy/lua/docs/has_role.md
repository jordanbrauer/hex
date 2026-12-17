Report whether a user holds a role.

```lua
local is_admin, err = policy.has_role("alice", "admin")
if err ~= nil then
    error(err)
end

if is_admin then
    print("administrator")
end
```

Pass `domain` for a domain-scoped model; omit it for a model without
domains. A user without the role returns `(false, nil)` — only a failed
query returns `(nil, errTable)`. On a domain-scoped model, omitting the
domain asks an unscoped question and answers `(false, nil)`.
