# pug — Pug with HTMX and Alpine hello world

A minimal fullstack hex app using Pug templates with HTMX and Alpine — no Lua
template scripts, no component registry, no wrapper response templates.

- **Pug layout/page**: server-rendered page with a reusable `feature` mixin
- **HTMX**: the time component is a normal Pug template included on the page
  and rendered directly by `GET /time`; its button targets itself with
  `hx-swap="outerHTML"` so it updates its own HTML
- **Alpine**: `web/resources/js/hello-demo.ts` exports the typed `HelloDemo`
  class; `web/resources/js/app.ts` imports it and registers an instance with
  `Alpine.data("helloDemo", () => new HelloDemo())`. The Pug markup references
  it with `x-data="helloDemo"` instead of inline state
- **Vite**: bundles `htmx.org`, `alpinejs`, and CSS into `dist/web`, mounted
  under `/assets` and referenced through `asset()`

## Run

```bash
cd examples/pug
pnpm --dir web install
pnpm --dir web run build
go run .
```

Then open <http://localhost:8080>. `go test .` does not require the built
frontend.

## Layout

```text
web/views/
├── layouts/main.pug                 # layout + asset()
├── pages/home.pug                   # page includes feature mixin + time component
└── components/
    ├── feature/component.pug        # parameterized Pug mixin
    └── time/component.pug           # routable, self-updating HTMX component
```

- **Mixins** (`feature`) are for parameterized inline markup, compiled in the
  caller’s scope.
- **Component templates** (`time`) can be included in a page and rendered
  directly by a route; `/time` renders the same template with fresh `Time`
  data for HTMX to swap into `#time-component`.

## Tests

```bash
go test .
```

`main_test.go` boots the app and drives `/` and `/time` through `hex/webtest`.
