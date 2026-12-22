---
title: Model HTTP and OpenAPI
summary: "The package-only Echo v5 HTTP projection over model actions: schema-driven request binding, automatic routes, RFC 9457 problem+json errors, and a programmatic OpenAPI 3.1 document served at /openapi.json — no Huma, no DTO codegen."
aliases: [model http, model openapi, hex/model/http, hex/model/openapi, model api, model http adapter, openapi 3.1, model routes]
tags: [reference, model, http, openapi]
verified_until: 2027-06-08
infobox:
  package: "`hex/model/http`"
  subpackages: "`hex/model/openapi`"
  spec: "`GET /openapi.json` (configurable; `-` disables)"
  related: "[[Model]], [[HTTP server]], [[MCP]], [[Site engine]], [[hex make]]"
---

# Model HTTP and OpenAPI

`hex/model/http` (package `modelhttp`) projects model actions onto an Echo v5
server. It builds routes and request bindings from the cached model/action
metadata and `httpx` tags, calls the shared `model.Dispatcher`, maps failures to
RFC 9457 `application/problem+json`, and serves a programmatically generated
OpenAPI 3.1 document at `/openapi.json` (configurable). `hex/model/openapi`
builds that document from the same metadata with standard library JSON only.

There is **no Huma dependency**, no external operation/DTO framework, no Huma
docs UI or docs route, and no generated Go DTO/codegen component in the model
path. The adapter is package-only: it ships without a provider or config file,
and applications wire it from their own provider against the container's
`*model.Catalog`, optional shared `*model.Dispatcher`, and `*web.Server`. Core
`hex/model` stays transport-free (ADR-0030,
`docs/adr/0030-model-http-openapi-adapter.md`).

## When to use it

- You want CRUD and custom model actions exposed over HTTP with validation,
  problem+json errors, and an OpenAPI 3.1 spec from one source of truth.
- You want to feed a docs site's API tab from the generated spec.
- You need model routes beside existing raw Echo routes and middleware on the
  same `*web.Server`.

Do not use it as an external API gateway or security layer: the adapter does
not invent authentication or security schemes. Wrap adapter routes with Echo
middleware through `Mount` (or global middleware) and keep raw Echo controllers
as the escape hatch for low-level, streaming, or hand-shaped endpoints.

For model authorization, attach a `modelauthz.Policy` to the model definition
so collection actions (`index→viewAny`, `store→create`) and named metadata
checks run in the dispatcher, and mount authentication middleware so the
request context carries the `auth.Principal` and `auth.Authorizer`. Resource
actions (`show`/`update`/`destroy` and resource custom actions) need the
resource loaded before ownership checks: use `authhttp.Can` on raw Echo
controller routes (404 on missing before 403, `authhttp.ResourceFrom[T]` for
the loaded instance) or restrict adapter actions. The dispatcher never fetches
resources for ownership policy and defers defined resource abilities to the
controller so checks are not duplicated or contradictory. See
[[Model authorization]].

```go
mw := func(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		ctx := auth.WithAuthorizer(c.Request().Context(), authorizer)
		ctx = auth.WithPrincipal(ctx, principalFromRequest(c))
		c.SetRequest(c.Request().WithContext(ctx))
		return next(c)
	}
}
if err := adapter.Mount(srv, mw); err != nil {
	return err
}
```

## Construction and mounting

```go
catalog, err := container.Make[*model.Catalog](app, "models")
if err != nil {
	return err
}

adapter, err := modelhttp.New(catalog, modelhttp.Options{
	Dispatcher: dispatcher, // optional; nil builds a default dispatcher
	Prefix:     "/api",     // optional; independent of SpecPath
	SpecPath:   "/api/openapi.json",
	Title:      "Widgets Model API",
	Version:    "1.0.0",
})
if err != nil {
	return err
}

if err := adapter.Mount(server); err != nil {
	return err
}
```

`Options` covers:

| Field | Default | Meaning |
|---|---|---|
| `Dispatcher` | default over the catalog | Shared `*model.Dispatcher`; pass the app's binding so HTTP shares validation, hooks, and transactions with other surfaces. |
| `Prefix` | none | URL prefix prepended to model action routes (for example `/api`). The spec path is independent. |
| `SpecPath` | `/openapi.json` | Where the spec is served. `"-"` disables the spec route; relative paths gain a leading `/`. |
| `Title`, `Version`, `Description` | `hex API`, `1.0.0`, empty | OpenAPI `info` object. |
| `Servers` | none | OpenAPI `servers` entries (`[]openapi.Server`). |
| `Models` | every registered model | Restrict which model names are exposed. |
| `Actions` | every enabled action | Map of model name to whitelisted action names. |

Construction fails fast on a nil catalog, an invalid spec path, unknown model or
action selections, invalid custom action input tags, or conflicting operations.
The adapter is immutable and safe for concurrent requests once mounted.

`Adapter.Mount(server, middleware...)` accepts any value with
`Echo() *echo.Echo` — `*web.Server` satisfies it without importing `hex/web`
into the adapter. Middleware passed to `Mount` wraps every route the adapter
registers (for example auth or request context). Raw Echo routes and middleware
remain untouched on the same server. `Adapter.Spec()` returns a copy of the
generated OpenAPI JSON for callers that want to write or inspect it directly.

## Routes and binding

Default actions map to:

| Action | Route | Success | Dispatch input |
|---|---|---|---|
| `index` | `GET /<collection>` | `200` | `limit`/`offset`, allowlisted `filter.<query>` parameters, repeatable `sort` (`-` descending), and repeatable `include` query parameters; returns `model.Page[T]` |
| `show` | `GET /<collection>/:<primary>` | `200` | Primary ID from the path parameter named by the primary field's `httpx` name plus repeatable `include` query parameters |
| `store` | `POST /<collection>` | `201` | JSON body from visible, writable model fields |
| `update` | `PATCH /<collection>/:<primary>` | `200` | Path primary ID plus JSON body from visible, writable model fields (primary is not bound from the body) |
| `destroy` | `DELETE /<collection>/:<primary>` | `204` | Primary ID from the path |
| custom action | `POST /<collection>/<action>` | `200` | Custom input struct fields by location, or a single body value |

`:<primary>` is the `httpx` name of the field tagged `model:"primary"` (falling
back to its canonical snake_case name). Disabled model actions are absent;
`Options.Models`/`Options.Actions` filter the surface further.

Request binding is schema-driven from cached metadata and `httpx` tags:

- Hidden (`httpx:"-"`), readonly, transient, and relation fields are never
  bound from JSON bodies.
- Index `filter.<query>` names must be allowlisted by a `query` struct tag
  (`query:"name"`); values parse to the field type. `sort` accepts an
  allowlisted query name with an optional leading `-` for descending, and
  `include` accepts declared relation names or dotted relation paths. Unknown
  filters, sorts, includes, or unparsable values fail as `400` invalid-request
  problems. OpenAPI documents each allowlisted filter plus the repeatable
  `sort`/`include` parameters and the `Page` response schema.
- Custom action input structs use plain field names for JSON body members;
  prefixes select other locations: `httpx:"query:<name>"`,
  `httpx:"header:<name>"`, `httpx:"path:<name>"`, and `httpx:"body:<name>"`.
  Query, header, and path fields are extracted from the request; body fields
  form the request body. Plain `query`/`header`/`path` values appear as
  parameters in the OpenAPI document.
- Validation uses the `validate` tags once, inside the dispatcher.
- Responses encode model/custom output using `httpx` names and visibility —
  never generic `json`/`yaml`/`toml` tags. `time.Time` serializes as RFC 3339,
  `[]byte` as base64, and relation targets recursively. Hidden and
  relation-projected fields follow the same surface rules as the model schema.

## Errors and problem+json

Every adapter route calls the shared dispatcher, so validation, policy, hooks,
transactions, and typed model errors stay in model core. Failures are written as
RFC 9457 `application/problem+json` with this shape:

```json
{
  "type": "about:blank",
  "title": "Validation Failed",
  "status": 422,
  "detail": "model Widget action store: validation failed: name: ...",
  "instance": "/widgets",
  "code": "invalid_argument",
  "kind": "invalid_argument",
  "retryable": false,
  "fields": [
    { "field": "name", "path": ["name"], "code": "required", "message": "..." }
  ],
  "attrs": { "sku": "A-1" },
  "details": { "hint": "retry later" },
  "model": "Widget",
  "action": "store",
  "request_id": "req-123",
  "trace_id": "0102030405060708090a0b0c0d0e0f10"
}
```

`Model`, `Action`, and `Fields` are populated from `*model.Error`; `Instance` is
the request path; `Code`, `Kind`, `Retryable`, `Attrs`, and `Details` come from
the canonical `hex/errors` envelope; and `RequestID`/`TraceID` carry request
correlation. `Fields` uses the shared `hex/errors.FieldError` shape
(see [[Errors]]). Binding failures (malformed JSON, wrong types, missing path
parameters, non-object bodies) are canonical invalid-argument errors that render
`400`. Status mapping follows `hex/errors` and the shared [[HTTP server]]
boundary: validation failures with fields are `422`, typed codes map to `400`,
`401`, `403`, `404`, `409`, `429`, `500`, `503`, or `504`, unknown failures fall
back to `500`, and application code mappings configured on the server/provider
override those defaults.

The adapter does not own a separate problem writer: its `Problem` type is a
type alias for `web.Problem`, and route handlers return typed errors to the
`hex/web` boundary so normalization, custom mapping, panic recovery, and the
single per-error report run through the same path as every other route. The
generated OpenAPI operations document these problem responses through the
shared `Problem` and `FieldError` component schemas.

## Programmatic OpenAPI 3.1

`hex/model/openapi` (package `openapi`) is a small dependency-free document
model plus a schema projection. `modelhttp.New` uses it to build the document;
applications that need a standalone spec can use it directly:

```go
builder := openapi.NewBuilder(openapi.Options{
	Title:   "Widgets API",
	Version: "1.0.0",
}, catalog)

builder.AddOperation("get", "/widgets", &openapi.Operation{
	OperationID: "Widget_index",
	Responses: map[string]openapi.Response{
		"200": {Description: "OK"},
	},
})

doc := builder.Document()
```

The builder derives:

- paths, operations, parameters, request bodies, and responses for every
  projected action (including documented `problem+json` error responses);
- `components.schemas` for output models (`Widget`), writable input models
  (`WidgetInput`), relation targets (cycle-safe), custom action inputs/outputs
  (`PublishInput`/`PublishOutput`), and `Problem`/`FieldError`;
- required flags, enums, formats, bounds, readonly/transient markers, and
  relation visibility from `httpx`/`model`/`validate` tags and rules.

| Symbol | Signature | Notes |
|---|---|---|
| `NewBuilder` | `func NewBuilder(opts Options, catalog *model.Catalog) *Builder` | Construct once at startup; not safe for concurrent mutation. |
| `Builder.AddOperation` | `func (b *Builder) AddOperation(method, path string, op *Operation) error` | Add an operation; a duplicate method+path entry fails. |
| `Builder.Document` | `func (b *Builder) Document() *Document` | The OpenAPI 3.1 document (`openapi: "3.1.0"`). |
| `Builder.SchemaForModel` / `InputSchemaForModel` | `(*model.ModelSchema) *Schema` | Component refs for output and writable input. |
| `Builder.SchemaForField` / `SchemaForRules` | schema helpers | Inline schemas with validation metadata. |
| `Builder.SchemaForType` | `func (b *Builder) SchemaForType(t reflect.Type) *Schema` | Inline for scalars/anonymous types; named structs register a component and return a `$ref`. |
| `Builder.SchemaForCustomInput` / `SchemaForCustomOutput` | `(reflect.Type) *Schema` | Custom action body/response schemas. |
| `Builder.ProblemSchema` | `func (b *Builder) ProblemSchema() *Schema` | Registers and returns the `Problem` component ref. |
| `Ref` | `func Ref(name string) *Schema` | A `$ref` to `#/components/schemas/<name>`. |
| `Version`, `DefaultTitle`, `DefaultVersion` | constants | `3.1.0`, `hex API`, `1.0.0`. |

The adapter serves the spec at `SpecPath` (default `GET /openapi.json`, JSON
content type, `HEAD` supported). `SpecPath: "-"` disables the route. It is not
an interactive docs UI — use the [[Site engine]]'s optional API docs tab
(`[api] spec`) to render it with the site's Scalar bundle.

## Wiring with the site API tab

`hex/model/http` generates the spec; a docs site consumes it. Point the content
site's `site.toml` at the served or exported spec:

```toml
[api]
spec = "openapi.json"   # local file relative to the content tree, or an http(s) URL
```

`hex gen docs` then exports `/api` and `/api/openapi.json` (or `.yaml`) beside
the rest of the artifact, and `hex gen docs --serve` serves them. The tab, page,
and spec artifact stay absent while `[api]` is unset. To publish a live spec in
a docs tree, export the adapter's spec (for example from a build task or an
`http(s)` URL) into the content tree as `openapi.json` before running the site
build. See [[Site engine]] and [[Build and style a docs site]].

## Example wiring

`examples/widgets/app/provider/http.go` wires the adapter on the app's web
server after the catalog, repository, and shared dispatcher boot:

```go
func (*HTTPProvider) Boot(_ context.Context, app provider.Application) error {
	server, err := container.Make[*web.Server](app, "http")
	if err != nil {
		return fmt.Errorf("model http: resolve server: %w", err)
	}

	catalog, err := container.Make[*model.Catalog](app, "models")
	if err != nil {
		return fmt.Errorf("model http: resolve model catalog: %w", err)
	}

	dispatcher, err := container.Make[*model.Dispatcher](app, DispatcherBinding)
	if err != nil {
		return fmt.Errorf("model http: resolve model dispatcher: %w", err)
	}

	adapter, err := modelhttp.New(catalog, modelhttp.Options{
		Dispatcher:  dispatcher,
		Title:       "Widgets Model API",
		Version:     "1.0.0",
		Description: "Programmatic OpenAPI 3.1 generated from the consumer Widget model metadata.",
	})
	if err != nil {
		return fmt.Errorf("model http: build adapter: %w", err)
	}

	return adapter.Mount(server)
}
```

Try it from `examples/widgets`:

```bash
cd examples/widgets
go run . serve
```

```bash
curl -s -X POST http://127.0.0.1:8080/widgets \
  -H 'content-type: application/json' \
  -d '{"id":"w1","name":"Sprocket","price_cents":1200,"status":"draft"}'

curl -s http://127.0.0.1:8080/widgets/w1
curl -s http://127.0.0.1:8080/openapi.json
```

Raw Echo controllers from `hex make controller` remain the escape hatch for
endpoints outside the model action projection; their routes and middleware
coexist with adapter routes on the same Echo instance. See [[hex make]] and
[[HTTP server]].

## Failure modes

| Situation | Result |
|---|---|
| Nil catalog | `modelhttp: nil catalog` at construction. |
| Unknown model/action selection | Construction error naming the model/action. |
| Invalid custom action `httpx` tag | Construction error with model/action/field context. |
| Duplicate method+path operation | `openapi.Builder.AddOperation` error wrapped at construction. |
| Invalid `SpecPath` (spaces, `:`, `?`, `#`) | Construction error. |
| `Mount` on nil server or server without `Echo()` | Mount error. |
| Route collision on the Echo instance | Mount error naming method and path. |
| Malformed/typed-wrong JSON body or query value | `400 application/problem+json`. |
| Validation failure | `422 application/problem+json` with `model`, `action`, `fields`. |
| Missing row / not found | `404 application/problem+json` from the typed `ErrNotFound`; with `authhttp.Can`, loader 404 runs before 401/403. |
| Unauthenticated authz check | `401 application/problem+json` (`unauthorized`). |
| Denied authz check | `403 application/problem+json` (`forbidden`) with safe `action`/`resource_type`/`resource_id` attrs, no policy internals. |
| Hook, policy, transaction, or handler failure | Mapped typed error status with model/action context; transaction rolled back. |
| Hidden field in response or body | Never bound or encoded on the HTTP surface. |

## Threading and ownership

- An `Adapter` is immutable after `New` and safe for concurrent request
  handling. The generated spec bytes are cached at construction.
- `Mount` registers routes on the Echo instance; do it during provider Boot
  before the server starts accepting requests.
- Routes share the dispatcher's validation, hooks, policy, and transaction
  behavior; do not call action handlers directly from a route.
- The adapter imports neither `hex/web` nor application code; it resolves
  `*model.Catalog` and `*web.Server` in the application provider.
- Middleware passed to `Mount` runs only on adapter routes; global Echo
  middleware and raw routes keep their existing behavior.
- Route-level resource ownership guards belong on raw Echo controller routes
  with `authhttp.Can`; the shared dispatcher checks collection/named abilities
  and never fetches resources for ownership policy. See [[Model authorization]].

## References

- GoDoc: [`hex/model/http`](https://pkg.go.dev/github.com/jordanbrauer/hex/model/http),
  [`hex/model/openapi`](https://pkg.go.dev/github.com/jordanbrauer/hex/model/openapi)
- ADR-0029 (`docs/adr/0029-model-and-operation-architecture.md`),
  ADR-0030 (`docs/adr/0030-model-http-openapi-adapter.md`)
- Tests: `model/http/http_test.go` (adapter and generated OpenAPI document)
- Example: `examples/widgets/` (`http_test.go`, `app/provider/http.go`),
  `examples/parity/` (`http_test.go`, `app/provider/projections.go`)
- Related: [[Model]], [[Model authorization]], [[Auth]], [[HTTP server]],
  [[MCP]], [[Site engine]], [[hex make]]
