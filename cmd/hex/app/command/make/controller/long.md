Generate an HTTP controller at `app/controller/<name>.go` and wire its routes
into `app/provider/routes.go` above the `// hex:routes` marker.

By default a single `Index` handler with a `GET /<name>` route is scaffolded.
Use `--all` for full RESTful CRUD (index/show/store/update/destroy) or
`--actions` to pick a comma-separated subset.

Requires `--web` to have been enabled at `hex init` so the Routes provider and
the `app/controller/` package already exist.

Raw Echo controllers are the escape hatch for endpoints outside the model
action projection. Model CRUD and custom actions belong in registered models
and the model HTTP/OpenAPI adapter (`hex/model/http`, programmatic OpenAPI 3.1,
no Huma); raw controllers and their routes coexist on the same Echo server.
