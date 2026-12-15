# jade-lua — fullstack Pug/Jade + Lua components

A small runnable fullstack hex app that shows the intended Jade/Pug + Lua
template-script workflow:

- **Pug templates** for the layout, page, and components via
  `github.com/jordanbrauer/jade` and `hex/view/jade`
- **colocated Lua data files** that expose template functions and map-root
  defaults from directory scopes
- **server-rendered component endpoints** fetched by a tiny hand-authored
  frontend script, with CSS served from `web/public`
- **no component registry**: a "component" is just a directory containing a
  `.pug` template and a `.lua` script, rendered directly so its directory scope
  applies

## Run

```bash
cd examples/jade-lua
go run .
```

Then open <http://localhost:8080>. Stop with Ctrl+C.

## What is demonstrated

```text
web/views/
├── site.lua                         # root scope: inherited everywhere
├── layouts/main.pug                 # Pug layout using root scope values
├── pages/
│   ├── home.pug                     # extends layout
│   └── home.lua                     # page-local helpers/data
└── components/
    ├── notification/
    │   ├── component.pug
    │   └── component.lua            # data defaults + functions
    ├── stat-card/
    │   ├── component.pug
    │   └── component.lua
    └── status-pill/
        ├── component.pug
        └── component.lua
```

- `web/views/site.lua` is the root scope. Its `site_name`, `site_tagline`, and
  `format_price` function are inherited by the layout, page, and component
  scripts.
- `web/views/pages/home.lua` lives in the `pages/` scope. `home.pug` calls its
  `page_heading`, `item_count`, and reads `page_subtitle`; its `local suffix` is
  private to that script.
- Each component directory has its own scope. Rendering
  `components/notification/component` sees only that directory's script plus
  its inherited scopes. Its `kind`/`message` globals become map-root defaults;
  query parameters from the route override them.
- Your controller passes a `map[string]any` so Lua values merge with handler
  data (handler values win). Script `local` definitions stay private.
- The page uses `data-component-src` slots; `web/public/js/app.js` fetches the
  server-rendered component snippets into them.

This is the directory-convention component model, not a widget runtime:
including a component's Pug source with `include` uses the caller's scope, so
render a component template directly when you want its own directory scope.

## Routes

| Route | Renders |
|---|---|
| `/` | The full Pug page using root + `pages/` Lua scripts |
| `/components/notification` | Notification component with its Lua defaults; `?kind=success&message=...` overrides |
| `/components/status-pill` | Status pill; `?status=active\|paused\|retired` |
| `/components/stat-card` | Stat card; `?label=...&value=...&note=...` |

## Tests

```bash
go test .
```

`main_test.go` boots the same providers as production and drives the page and
component routes through `hex/webtest`, including Lua defaults, handler
overrides, and the embedded CSS/JS.
