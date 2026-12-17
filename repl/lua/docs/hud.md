Register a HUD segment whose callback returns inline markup text.

`name` uniquely identifies the segment and `fn` receives a context table with
`app_name`, `env`, `mode`, `width`, and `models` counts (`models.count` and
`models.actions` when a catalog is configured). Return a string (markup is
allowed) to render in the HUD, or an empty string/nil to omit the segment for
that render. A HUD callback error is rendered inline as an error segment rather
than crashing the UI.

The optional `options` table controls placement and caching:

- `order` (integer): sorts the segment within its alignment group; lower values
  render first and ties keep registration order.
- `align` (`"left"`, `"center"`, `"right"`): selects the HUD group; defaults to
  `"left"`.
- `update` (`"change"`, `"render"`): `"change"` (the default) caches the
  segment until the HUD context changes, the registry is updated/invalidated, or
  a REPL lifecycle event fires; `"render"` recomputes on every render.

```lua
local repl = require("repl")

local ok, err = repl.hud("widgets", function(ctx)
  return "<bold>mode</bold>: " .. ctx.mode
end, { order = 10, align = "right", update = "change" })
if err ~= nil then error(err) end
```

HUD segments render only in the full layout; compact mode stays hidden. Keep
callbacks fast and cached: never query a database per render.

Returns `true` and `nil` on success; `(nil, errTable)` for an empty/duplicate
name, a non-function callback, invalid options, or an unconfigured HUD registry.
