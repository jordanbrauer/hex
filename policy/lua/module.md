Answer authorization questions from Lua.

The module is a read-only view of the application's Casbin enforcer: it
enforces the model's request definition and reports a user's roles, but it
never adds or removes policies. Policy and role mutation stays Go-side on
the `*policy.Enforcer` (`AddPolicy`, `RemovePolicy`, `AddRoleForUser`, …), so
a script cannot rewrite the application's authorization rules.

The request arguments to `policy.enforce` are whatever the model declares —
usually subject, object and action, but the model decides the arity and
types. A denied request is `(false, nil)`; `(nil, errTable)` always means the
call itself failed, for example an argument count the model does not accept.

`policy.roles_for_user` and `policy.has_role` take an optional trailing
domain for domain-scoped RBAC models (`g = _, _, _`). Omit it for a model
without domains. On a domain-scoped model the domain is part of the
question: omitting it, or passing an empty string, asks an unscoped
question and answers "no roles" / `false` rather than failing.
