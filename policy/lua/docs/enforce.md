Decide whether the request is allowed by the policy model.

The arguments are the model's request definition, in order — typically the
subject, object and action, but the model owns the shape. The matcher,
effect and role definitions decide the answer.

```lua
local allowed, err = policy.enforce("alice", "/data", "read")
if err ~= nil then
    error(err)
end

if not allowed then
    print("denied")
end
```

A denied request is `(false, nil)`: a denial is an answer, not a failure.
`(nil, errTable)` means the enforcer could not evaluate the request — for
example the number of arguments does not match the model's request
definition.
