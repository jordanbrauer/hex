Return the roles a user holds.

```lua
local roles, err = policy.roles_for_user("alice")
if err ~= nil then
    error(err)
end

for _, role in ipairs(roles) do
    print(role)
end
```

The result is an array table of role names, empty when the user holds none.
Pass `domain` for a domain-scoped model; omit it for a model without
domains. On a domain-scoped model, omitting the domain is not an error —
the query matches no domain, so the result is empty.
