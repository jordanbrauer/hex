# jade-lua — hello-world Pug/Jade + Lua + HTMX + Alpine

A minimal fullstack hex app showing:

- a Pug layout, page, and greeting **mixin**
- a root Lua **data file** (`web/views/hello.lua`) supplying greeting values
  and a `greeting_for(name)` helper
- an **HTMX** button that swaps a server-rendered greeting fragment
- an **Alpine** click counter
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
├── components/greeting.pug    # Pug mixin
├── pages/home.pug             # includes mixin; Alpine + HTMX demo
└── partials/greeting.pug      # HTMX fragment using the same mixin
```

- `/` renders the page with `greeting` from `hello.lua`, the `+greeting`
  mixin, an Alpine counter, and the HTMX button.
- `/fragment?name=hex` renders the greeting mixin with `greeting_for("hex")`;
  without `name`, the Lua default `name = "friend"` applies.
- Handler map data overrides Lua defaults, so `?name=hex` beats the script’s
  `name = "friend"`.

## Tests

```bash
go test .
```

`main_test.go` boots the app and drives `/` and `/fragment` through
`hex/webtest`, checking the Pug/Lua output, HTMX/Alpine attributes, and
`asset()` URLs.
