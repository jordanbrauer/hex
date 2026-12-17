Register a build-pipeline action for one lifecycle hook in decision-14's
catalogue.

`name` must name an **action** hook (`build.before`, `build.after`,
`page.rendered`, `serve.started`, `site.reloaded`). An unknown name or a filter
hook is a script error: the call returns `(nil, errTable)`.

The callback receives the hook's context table and returns nothing:

```lua
local ok, err = site.action("build.before", function(ctx)
  print("building " .. #ctx.entries .. " pages")
end)
```

`priority` is an optional integer: lower runs earlier, equal priorities keep
registration order, and the default is 10.

Actions are **tolerant**. A Lua error (`error("boom")`) is logged against the
hook name and the remaining actions still run — an action cannot corrupt the
corpus, so its failure cannot fail the build.
