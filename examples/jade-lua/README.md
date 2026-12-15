# jade-lua — hello-world Pug/Jade + Lua + HTMX + Alpine

A minimal fullstack hex app showing:

- a Pug layout, page, and greeting **mixin**
- a root Lua **data file** (`web/views/hello.lua`) supplying the greeting
- a self-updating **HTMX time component**: the route renders the component Pug
  template directly and HTMX swaps it with `outerHTML`; Alpine drives a counter
  and toggle
- a **Vite** frontend bundling `htmx.org` + `alpinejs` into `dist/web`, served
  through `asset()` under `/assets`

## Run

```bash
cd examples/jade-lua
pnpm --dir web install
pnpm --dir web run build
go run .
```

Then open <http://localhost:8080>. `go test .` does not require the built
frontend.

## Layout

```text
web/views/
├── hello.lua                  # root Lua scope: data + helper
├── layouts/main.pug           # Pug layout + asset()
├── components/
│   ├── greeting/component.pug # greeting mixin (inlined with an argument)
│   └── time/component.pug     # time component template, included + route-rendered
└── pages/home.pug             # includes components; HTMX + Alpine demo
```

- `/` renders the page with `greeting` from `hello.lua`, the `+greeting`
  mixin, an Alpine counter/toggle, and the `components/time/component.pug`
  template included directly.
- `/time` renders that same `components/time/component` template with fresh
  time data; its button targets `#time-component` with `hx-swap="outerHTML"`,
  so the component updates its own HTML.

Pug mixins are compile-time inlining, so they need a wrapper template if a
route must render them. A component that a route should render directly should
be a normal Pug template (it can still be included elsewhere).

## Tests

```bash
go test .
```

`main_test.go` boots the app and drives `/` and `/time` through
`hex/webtest`, checking the Pug/Lua output, HTMX/Alpine attributes, and
`asset()` URLs.
