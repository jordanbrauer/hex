Register a `:::name` block handler.

The handler receives a `block_context` table (`name`, `args`, `body`) and must
return the block's HTML as a string. The HTML replaces the block verbatim inside
the rendered page, and the `:::` fence never reaches the output.

```lua
local ok, err = site.block("greeting", function(ctx)
  return "<p>Hello " .. ctx.args .. "</p>"
end)
```

Blocks render at build time inside `site.Build`'s single-goroutine pass. They are
trusted repo-local code (decision-6): returned HTML is injected verbatim, so a
script can emit markup the markdown pipeline would otherwise escape.

Registering the same name twice replaces the earlier handler.
