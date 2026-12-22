---
title: Model
summary: "The model-first domain layer: ordinary Go structs with declarative tags, cached schemas, Laravel-style default actions, repository ports, hooks, transactions, the policy seam, structured errors, and the shared dispatcher every surface calls."
aliases: [model, models, hex/model, domain model, model layer, model actions, model catalog, model schema, repository port, hex/model/provider]
tags: [reference, model]
verified_until: 2027-06-08
infobox:
  package: "`hex/model`"
  provider: "`hex/model/provider`"
  generator: "`hex make model`"
  related: "[[Model SQL read builder]], [[Model HTTP and OpenAPI]], [[Model Lua projection]], [[Model MCP projection]], [[Model CLI projection]], [[Providers]], [[Validation]], [[Database]]"
---

# Model

`hex/model` is the transport-neutral domain layer for hex applications. A
**Model** is an ordinary Go struct with declarative tags in its own domain
package (`domain/<name>/`). It owns identity, fields, relations, validation,
lifecycle hooks, and a repository port. **Actions** are operations over a model;
the shared dispatcher runs them, and HTTP, Lua/REPL, CLI, and MCP are
projections over the same catalog and dispatcher.

The public term is **Model**. "Resource" is not used for this layer — in hex,
`resources/` is frontend source (`web/resources/`) and MCP has its own static
resources. The default action names follow Laravel's vocabulary, but the
domain unit is the Model.

The framework ships the runtime, provider, projections, generator templates,
and adapters. Applications own their concrete model structs and repository
ports; no application model type ships in `hex` itself. `examples/widgets/`
is a focused consumer vertical slice, and `examples/parity/` is the canonical
typical-app fixture exercising the model layer across every surface.

## When to use it

- You are building a domain entity with CRUD or custom operations and want one
  schema to drive HTTP/OpenAPI, Lua/REPL, CLI, and MCP without duplicating
  validation, hooks, or persistence logic.
- You want persistence behind a repository port in `infrastructure/<dialect>/`
  while the domain package depends only on `hex/model` and standard library
  types.
- You want validation, write transactions, lifecycle hooks, and structured
  errors to run identically no matter which surface invoked the action.

Do not use `hex/model` as an ORM — it has no SQL dependency; the `Query[T]` read contract lives in the model layer while concrete query execution belongs to adapters such as `hex/model/sql`. Do not use it for rendering: models and actions produce data;
controllers and adapters hand that data to [[Views]], whose docs profile is
[[Site engine|hex/site]]. Do not use it as an authorization principal system:
the policy seam exists, and the package-only `hex/model/authz` adapter wires
`hex/auth` typed abilities into it (see [[Model authorization]]), while model
core remains auth-free.

## The hexagonal layout

Models live in their domain package; persistence adapters live in
`infrastructure/`.

```text
app/
├── provider/
│   ├── models.go                 # default model catalog provider
│   └── adapters.go               # optional adapter providers (sql, http, lua, …)
├── command/                      # Cobra tree + generated model commands
└── controller/                   # generated/manual HTTP controllers (thin)
domain/
└── widget/
    ├── widget.go                 # struct + tags (+ custom actions/hooks)
    └── repository.go             # WidgetRepository port
infrastructure/
└── sqlite/
    └── widget_repository.go      # SQLite adapter implementing the port
database/
└── migrations/
    ├── 20261216120000_create_widgets.up.sql
    └── 20261216120000_create_widgets.down.sql
```

The dependency direction is strict:

```text
app/provider -> domain/widget + infrastructure/sqlite
infrastructure/sqlite -> domain/widget (port)
domain/widget -> hex/model only (no SQL, HTTP, Lua, CLI, MCP, or infrastructure imports)
model/http, model/lua, model/cli, model/mcp -> shared model.Dispatcher (never app code)
```

- `hex/model` imports only kernel utilities such as `hex/errors` and
  `hex/validate`. It stays transport-free; the repository architecture test
  enforces that boundary.
- The repository port is declared in the domain package. A SQL adapter lives in
  `infrastructure/<dialect>/` and imports the domain package; the domain never
  imports it.
- `app/provider/models.go` registers `model.Define[T]()` entries. Models are
  ordinary domain packages, not providers, so a model needs no per-model
  provider boilerplate.
- Surface adapters are package-only projections wired from application
  providers. They resolve `*model.Catalog` (bound as `"models"`) and optionally
  a shared `*model.Dispatcher` from the [[Container]].
- Raw SQL migrations are standalone generated or hand-edited files under
  `database/migrations/`. Running migrations never reflects a model.

## Defining a model

A model is a named struct with exactly one field tagged `model:"primary"`. No
descriptor file is required. `model.Define[T]()` reflects the type once, at
catalog registration, into an immutable `ModelSchema`.

```go
package widget

import "time"

// Widget is a hex model persisted in the widgets table.
type Widget struct {
	ID         string    `model:"primary" httpx:"id" lua:"id" db:"id"`
	Name       string    `httpx:"name" lua:"name" db:"name" validate:"required,min=2"`
	PriceCents int       `httpx:"price_cents" lua:"price_cents" db:"price_cents" validate:"min=0"`
	Status     string    `httpx:"status" lua:"status" db:"status" validate:"required,oneof=draft published"`
	Secret     string    `httpx:"-" lua:"-" db:"secret"`
	CreatedAt  time.Time `model:"readonly" httpx:"created_at" lua:"created_at" db:"created_at"`
	UpdatedAt  time.Time `model:"readonly" httpx:"updated_at" lua:"updated_at" db:"updated_at"`
}
```

Register definitions with the catalog provider:

```go
func Models() *modelprovider.Provider {
	return &modelprovider.Provider{
		Models: []model.Definition{
			model.Define[widget.Widget](
				model.WithRepository(repo),
				model.WithHooks(hooks),
				widget.PublishAction(repo, time.Now),
			),
			// hex:models
		},
	}
}
```

`model.Define[T]()` alone registers the default actions. Options are only for
customisation that tags cannot express: a repository, hooks, a policy, custom
actions, action selection, or table/collection overrides. The raw generated
file returns `*modelprovider.Provider` with plain `model.Define[T]()` entries;
an app that needs to attach a repository after Boot (as `examples/widgets` does)
can wrap it in its own provider with the same `Models` field. The schema is built
once and cached by `reflect.Type` (through `SchemaCache`); bad definitions fail
catalog registration during Bootstrap, not at request time. The schema retains
no sample values, and accessors return deep copies.

### Tags

The struct is the source of field metadata. Model tags are deliberately separated
from generic serialization tags: **hex never reads or writes `json`, `yaml`, or
`toml` tags**. Leave those for your own serializers.

| Tag | Responsibility |
|---|---|
| `model` | Model semantics only: `primary`, `readonly`/`immutable`, `transient`, relation kind/key mapping (`belongs_to=...`, `has_many=...`, `many_to_many=...`), and skip (`model:"-"`, hidden from the model entirely). |
| `httpx` | HTTP/JSON/OpenAPI surface name and visibility: `httpx:"name"`, `httpx:"-"` hidden, or custom-action location prefixes `query:<name>`, `header:<name>`, `path:<name>`, `body:<name>`. |
| `lua` | Lua surface name and visibility (`lua:"name"`, `lua:"-"`). Existing `lua/conv` honours the same convention. |
| `cli` | CLI surface name and visibility (`cli:"name"`, `cli:"-"`). |
| `db` | SQL adapter column mapping and visibility (`db:"column"`, `db:"-"` skips only the SQL adapter). Prefer `model:"transient"` for storage-agnostic non-persistence. |
| `query` | Default-deny query-surface allowlist for generic HTTP/CLI/Lua/MCP filter/sort binding (`query:"name"`, or `query:"-"`). Only persisted fields may carry a visible query tag; concrete Go code using `Query[T]` directly may filter/sort any persisted column. |
| `validate` | Comma-separated validation rules parsed into `hex/validate` (zog) schemas. |

Missing or empty surface tags default to the snake_case of the Go field name via
[[String helpers|hex/str]]. A surface tag overrides the name for that surface only; `model:"-"`
hides the field from every surface. Duplicate visible names on one surface fail
registration. Embedded structs are flattened in declaration order; a flattened
embedded struct cannot carry its own field surface/validate tags.

### IDs and naming

IDs are declarative: mark exactly one field with `model:"primary"`. There is no
implicit ID field and no ID-generation sugar. A primary field must be a string
or integer type; it cannot be transient or a relation. Generate string keys in
your application with [[Identifiers|hex/id]] (UUID v7, ULID, KSUID, or UUID v4)
or any string source — the framework adds no generator of its own.

Naming follows Laravel conventions through [[String helpers|hex/str]] and
`github.com/jinzhu/inflection`:

| Thing | Convention | Example |
|---|---|---|
| Package | lower-case model name | `Widget` -> `domain/widget` |
| Type | PascalCase | `BlogPost` |
| Table / collection | plural snake_case | `Widget` -> `widgets`, `BlogPost` -> `blog_posts` |
| Foreign key | singular snake_case + `_id` | `Customer` -> `customer_id` |
| Pivot table | singular alphabetical pair | `Role` + `User` -> `role_user`, `Post` + `Tag` -> `post_tag` |

`WithTable` and `WithCollection` override the table or collection name with a
snake_case name. Explicit relation keys and pivots override the defaults on the
relation directive (`model:"belongs_to=customer_id"`,
`model:"has_many=widget_id"`, `model:"many_to_many=post_labels"`).

### Field and relation rules

Supported v1 field kinds are enforced at registration with a field-level error:

- **Persisted scalars**: strings, booleans, signed/unsigned integers, floats,
  `time.Time`, and `[]byte`. Named string/int types work as enums with
  `validate` rules.
- **Nullable pointers**: a pointer to a supported persisted scalar leaf (not a
  nested pointer).
- **Transient fields**: `model:"transient"` marks model/surface data that is not
  persisted. Transient fields may be maps with string keys, slices, pointers,
  `time.Time`, or scalar values. They are never bound from HTTP bodies or
  written to SQL.
- **Slices and maps**: a persisted slice is supported only as `[]byte` or as a
  relation; maps and other slices must be marked `model:"transient"` (the model
  schema validates field kinds even when `db:"-"` hides a field from the SQL
  surface). Structs are supported only as `time.Time`, embedded structs, or
  relation targets.
- **Relations**:
  - `belongs_to` is a struct or pointer-to-struct field whose foreign key lives
    on this model. The key defaults to `<target>_id` and must name a persisted
    string/integer field on the same model.
  - `has_many` is a slice of structs/pointers; the key lives on the target and
    defaults to `<owner>_id`.
  - `many_to_many` is a slice of structs/pointers joined through a pivot table
    (`<singular-a>_<singular-b>`, alphabetical by default).
  - A relation field is not itself persisted (its key or pivot is), and cannot
    be primary, readonly, or transient.
- **Validation rules**: `required`, `min`, `max`, `len`, `email`, `url`,
  `uuid`, `oneof`, and numeric comparisons `gte`, `gt`, `lte`, `lt`, `eq`.
  Rules are type-checked at registration (for example `email` is string-only and
  `min`/`max` mean length on strings and value bounds on numbers). Relation and
  map fields carry no built validation schema. See [[Validation]] for the
  underlying library.

Unsupported kinds, duplicate names, invalid relation keys, and invalid rules
fail registration rather than panicking mid-request.

## Actions

`model.Define[T]()` enables five default actions unless options say otherwise:

| Action | Repository call | Default HTTP route | Transactional |
|---|---|---|---|
| `index` | `Query(ctx)` → `Query[T].Paginate(...)` | `GET /<collection>` | no |
| `show` | `Query(ctx)` → `Query[T].WhereEq(...).First()` | `GET /<collection>/:<primary>` | no |
| `store` | `Create(ctx, input)` | `POST /<collection>` | yes |
| `update` | `Update(ctx, id, input)` | `PATCH /<collection>/:<primary>` | yes |
| `destroy` | `Delete(ctx, id)` | `DELETE /<collection>/:<primary>` | yes |

The repository capabilities are structural interfaces (`Querier[T]`,
`Creator[T]`, `Updater[T, ID]`, `Deleter[ID]`, or `CRUDRepository[T, ID]`) so a
domain package can declare its own port with matching method signatures.
Read capabilities are `Query(ctx) model.Query[T]`; `WithRepository` checks
enabled default actions against the attached port at registration, and a
missing or wrong-signature capability fails fast.

`model.Query[T]` is the chainable read builder over repository ports. Builder
methods are `WhereEq`, `WhereNe`, `WhereGt`, `WhereGe`, `WhereLt`, `WhereLe`,
`WhereIn`, `WhereNotNull`, `WhereNull`, `OrderBy`, `OrderByDesc`, `Latest`,
`With`, `Limit`, and `Offset`; terminals are `Get`, `First`, `Paginate`, and
`Count`. Column names validate against persisted schema fields and relation
paths (including dotted paths such as `"comments.user"`) validate against
declared relations at the terminal, returning an `invalid_argument` error
instead of panicking. `Paginate(limit, offset)` returns
`model.Page[T]{Items, Total, Limit, Offset}` with default limit 20, max 100,
and offset 0 (`model.NormalizePage` shares the clamping rule).

`With` eager-loads declared `belongs_to`, `has_many`, and `many_to_many`
relations in batched queries (no per-row N+1 loads), populating ordinary
relation fields including pointer fields, slices, and flattened embedded
struct fields. Dotted paths such as `With("comments.author")` load nested
targets recursively. `hex/model/sql` runs relation queries over the same
connection as the root read, so loading joins an active transaction bound to
the context; `many_to_many` joins resolve through the pivot table with
`<singular-owner>_id` and `<singular-target>_id` columns. Unknown, malformed,
and non-relation include paths fail at the terminal with `invalid_argument`.

`Query[T]` is repository/adapter/custom-handler DX only and never appears in
`Action.InputType`, custom action input types (including nested fields), or a
surface signature. `WithRepository` requires `Define[T]`; the non-generic
`ReflectType` rejects it because it cannot type-check `Query[T]`. Default read actions accept
primitive inputs: `index` takes limit/offset/filters/sorts/include parameters
and returns `model.Page[T]`; `show` takes the primary ID plus optional include
parameters and returns `T`. Surfaces accept primitive names only: filter/sort
keys map through the field's `query` tag allowlist and includes map through
declared relation paths. No public Filter/Sort/GetQuery/LoadRelations DTOs
exist. Domain ports declare `Query(ctx context.Context) model.Query[T]` alongside the write
methods; the SQL helper lives in `hex/model/sql` (see
[[Model SQL read builder]]).

Default actions are generated defaults, not a required interface. Options change
them:

| Option | Effect |
|---|---|
| `OnlyActions(names...)` | Whitelist default/custom actions by name. |
| `DisableActions(names...)` | Remove named default/custom actions. |
| `WithoutDefaultActions()` / `WithoutCRUD()` | Drop all default CRUD actions. |
| `WithAction(spec)` / `NewAction(name, handler)` | Add or replace a custom Go action. |
| `WithTable(name)` / `WithCollection(name)` | Override the default table or collection name. |
| `WithRepository(repo)` | Attach the domain repository port and check capabilities. |
| `WithHooks(hooks)` | Attach lifecycle hooks (multiple calls merge field-by-field). |
| `WithPolicy(policy)` | Attach the authorization seam. |

Custom actions are Go functions with typed input and output structs:

```go
type PublishInput struct {
	WidgetIDs []string `httpx:"widget_ids" lua:"widget_ids" validate:"required,min=1"`
	Channel   string   `httpx:"channel" lua:"channel" validate:"required,oneof=email sms"`
}

type PublishOutput struct {
	Published []string `httpx:"published" lua:"published"`
	Channel   string   `httpx:"channel" lua:"channel"`
}

spec := model.ActionSpec[PublishInput, PublishOutput]{
	Name:          "publish",
	Description:   "Publish one or more widgets",
	Transactional: model.Transactional(true),
	Handler: func(ctx context.Context, input PublishInput) (PublishOutput, error) {
		// call the repository port; errors propagate with model/action context
		return PublishOutput{Published: input.WidgetIDs, Channel: input.Channel}, nil
	},
}
```

Custom action inputs are reflected for validation and surface binding the same
way model fields are. Custom actions default to transactional; set
`ActionSpec.Transactional` to `model.Transactional(false)` to opt out for
single-statement, idempotent, or bulk work. Lua-defined custom actions are not
implemented — custom actions are Go-first, and Lua calls them.

## Provider and catalog registration

`hex/model/provider` binds the app-level catalog:

```go
func Boot(kernel *hex.App) error {
	return kernel.Register(
		provider.Config(),
		provider.Log(),
		provider.Database(),
		provider.Models(),
		provider.Dispatcher(),
		provider.Web(),
		// hex:providers
	)
}
```

- `modelprovider.Provider` reflects and validates its `Models` in `Register`
  and binds the resulting `*model.Catalog` as a singleton under `"models"`
  (override with `Binding`). A bad model fails Bootstrap.
- `modelprovider.Contribute(defs...)` and `ContributeTo(binding, defs...)`
  return a `*Contribution` provider for plugins or domain packages that own
  additional models. Its `Boot` resolves the catalog and appends the definitions.
  Because every provider has completed `Register` before any `Boot`, contribution order is flexible;
  contributions just need to boot before surface providers that build their
  adapters from the catalog.
- Catalog registration is atomic: duplicate types or names, or any invalid
  definition, leave the catalog unchanged.

Surface adapters are package-only: applications resolve the `*model.Catalog`
(and optionally a shared `*model.Dispatcher`) from the container in their own
provider's `Boot`, then construct and mount the adapter. See [[Model HTTP and OpenAPI]], [[Model Lua projection]], [[Model CLI projection]], and [[Model MCP projection]].

## The dispatcher and lifecycle

Every projection calls `*model.Dispatcher`, never an action handler directly.
`Dispatcher.Invoke(ctx, model.Invocation{Model, Action, Input})` resolves the
model schema and action, coerces and validates input, checks the policy, and
runs the lifecycle. `model.InvokeAs[Out](ctx, dispatcher, inv)` returns a typed
output.

```text
Invoke(Invocation)
  ├─ resolve catalog schema + action
  ├─ coerce input to Action.InputType
  ├─ validate input (zog schemas)            → *model.Error, fields
  ├─ policy.Authorize(ctx, PolicyRequest)    → deny error
  ├─ runActionLifecycle
  │    ├─ begin transaction (write actions; repo Transactor) → before hook
  │    ├─ execute handler (repository persistence)
  │    ├─ after hook
  │    ├─ commit (on success) / rollback (on failure)
  │    └─ after_commit / after_rollback (outside the transaction)
  └─ context: model/action error envelope
```

Interceptors registered with `WithInterceptor` wrap the lifecycle boundary
after validation and policy; they see the resolved `ActionCall` and can observe
or replace the result. The default lifecycle order is:

```text
validate
  -> policy check
  -> begin transaction (writes only)
  -> before_create / before_update / before_destroy / before_action
  -> repository persistence
  -> after_create / after_update / after_destroy / after_action
  -> commit
  -> after_commit
  -> after_rollback (on failure, outside the transaction)
```

## Hooks and transactions

`Hooks` has ten optional callbacks. Store, update, and destroy use their
kind-specific before/after hooks; custom actions and default read actions use
`BeforeAction`/`AfterAction`. `AfterCommit` runs on success and `AfterRollback`
runs on failure after the transaction has finished (for every action), with
`HookCall.Transaction` nil. In `HookCall`, before hooks may replace `Input`;
after hooks and `AfterCommit` may replace `Output`; `AfterRollback` carries
`Err`.

```go
hooks := model.Hooks{
	BeforeCreate: func(_ context.Context, call *model.HookCall) error {
		widget := call.Input.(Widget)
		widget.CreatedAt = now().UTC()
		widget.UpdatedAt = widget.CreatedAt
		call.Input = widget
		return nil
	},
	AfterCommit: func(_ context.Context, call *model.HookCall) error {
		return emit("widget.committed", call.Action.Name)
	},
	AfterRollback: func(_ context.Context, call *model.HookCall) error {
		return emit("widget.rolled_back", call.Action.Name, call.Err)
	},
}
```

- Validation and policy run **before** `BEGIN`; invalid or denied input never
  opens a transaction.
- Write actions (`store`, `update`, `destroy`, and custom actions by default)
  are transactional when the repository implements `model.Transactor`:
  `Begin(ctx)` returns a context carrying the `model.Transaction` and repository
  operations route through `model.TransactionFromContext(ctx)`. Repositories
  without `Transactor` run in autocommit mode.
- Hooks inside the transaction must stay local, fast, and database-safe — no
  HTTP, LLM/tool calls, queue waits, or email. Side effects and domain events
  belong in `AfterCommit`; compensating cleanup belongs in `AfterRollback`.
  `model` core deliberately imports neither `hex/events` nor `hex/queue`; wire
  them at the application boundary.
- Use `model.RunInTransaction(ctx, repo, fn)` from multi-step custom actions,
  especially ones that opted out with `Transactional(false)`. Nested calls join
  the active transaction instead of opening a second one. A dispatcher action
  refuses to start inside an already-active transaction; compose inside the
  handler with `RunInTransaction`.
- Per-write transactions are short, local, DB-only units, so `BEGIN`/`COMMIT`
  adds little over a single-row statement/network cost. Keep transactions short
  to avoid lock contention and pool exhaustion; use a documented per-action
  opt-out where benchmarks show a real bottleneck.

The **policy seam** runs after validation and before the transaction or hooks:

```go
type Policy interface {
	Authorize(ctx context.Context, request model.PolicyRequest) error
}
```

`PolicyRequest` carries the model name, action name, action kind, and coerced
input; it deliberately carries no principal. Returning a non-nil error denies
the action (for example a `hex/errors` error with `CodeForbidden`). A definition
without a policy allows actions and keeps existing behavior for apps that do
not enable authorization.

The optional `hex/model/authz` adapter implements `model.Policy` from an
`auth.Authorizer`: `index→viewAny` and `store→create` are checked as collection
abilities with no resource, custom actions map by action name, and resource
actions (`show→view`, `update→update`, `destroy→delete`, resource custom) are
deferred to resource-loading controllers or `authhttp.Can` route guards so the
dispatcher never fetches resources for ownership policy or double-checks a
controller decision. Missing collection/named abilities deny by default
(anonymous 401, authenticated 403) with safe metadata. See
[[Model authorization]] and [[Auth]].

## Validation and errors

Field `validate` tags build `hex/validate` (zog) schemas at registration and are
run by the dispatcher before policy or persistence. Model input validation
produces structured `FieldError` values (`field`, `path`, `code`, `message`);
`model.FieldError` is a type alias for `hex/errors.FieldError`, so validation
helpers, model actions, and wire envelopes share one field shape.
Lua rejects unknown input fields, HTTP and MCP ignore unknown JSON body/argument
keys not described by the schema, and CLI relies on Cobra rejecting unknown
flags. Validation failures carry every field issue rather than stopping at the
first.

Errors returned from actions are wrapped in `*model.Error`, which embeds a
`hex/errors` error while preserving `CodeOf`, `HTTPStatus`, `errors.Is`, and
`errors.As`. It exposes:

| Method | Meaning |
|---|---|
| `Code()` | The underlying `hex/errors.Code` (for example `invalid_argument`, `not_found`, `conflict`). |
| `Model()`, `Action()` | Model and action context. |
| `Fields()` | Copy of structured validation `FieldError`s, or nil; also extracted by `hex/errors.FieldsOf`. |
| `PublicMessage()`, `Visibility()`, `Attrs()`, `Details()`, `IsRetryable()` | Wire-safe projection helpers delegating to the canonical error. |
| `Data()` | Fresh map with `model`, `action`, `fields` (when present), and optional data — ready for RFC 9457 extension members. |
| `Unwrap()` | The underlying `hex/errors` error. |

Each projection maps this taxonomy to its own response shape: HTTP returns
`application/problem+json` through the shared `hex/web` boundary with `code`,
`kind`, `fields`, public `attrs`/`details`, and `model`/`action` context; Lua
returns `(nil, errTable)` with canonical code/kind/message/fields/attrs and
model/action context (also in the rendered message); MCP returns a structured
tool error (`IsError: true`) whose `structuredContent` and JSON text fallback
carry the envelope plus `model`/`action`; CLI bubbles the `*model.Error` with
all canonical metadata intact. The model layer never imports a transport to do
that. `model/conformance_test.go` exercises validation, not-found, conflict,
readonly/transient/relations, hook/transaction failures, and policy denial
shapes across HTTP, Lua, MCP, and CLI; `model/authz_conformance_test.go` and
`model/authz_http_conformance_test.go` add authz allow/deny/tenant/default-deny/
ownership/401-403-404 conformance; REPL and BDD project the same canonical
metadata through `hex/repl` and `hex/bdd/lua`.

## Repository ports

The domain package declares the port it needs. A CRUD port looks like:

```go
type Repository interface {
	Query(ctx context.Context) model.Query[Widget]
	Create(ctx context.Context, input Widget) (Widget, error)
	Update(ctx context.Context, id string, input Widget) (Widget, error)
	Delete(ctx context.Context, id string) error
}
```

Use `hex/errors` sentinels so every surface maps missing rows consistently:
prefer kind helpers such as `errors.NotFound("widget.not_found", "widget not found")`
or `errors.Conflict(...)`; legacy `errors.New(errors.CodeNotFound, ...)` remains
supported. See [[Errors]] for the canonical contract, attributes, and
`ErrorEnvelope`. Adapters live in
`infrastructure/<dialect>/`, may implement `model.Transactor`, and compile-check
the port with `var _ widget.Repository = (*WidgetRepository)(nil)`. `hex make
model` scaffolds this port and, with `--adapter sqlite|postgres`, a
modelsql-backed SQL adapter that implements `model.Transactor`. See [[hex make]]
and [[Database]].

## API summary

| Symbol | Signature | Notes |
|---|---|---|
| `Define[T]` | `func Define[T any](opts ...Option) Definition` | Reflective model definition; no descriptor required. |
| `ReflectType` | `func ReflectType(t reflect.Type, opts ...Option) (*ModelSchema, error)` | Build a schema directly without a catalog. |
| `NewCatalog`, `Catalog.Register` | `func NewCatalog(defs ...Definition) (*Catalog, error)`, `Register(defs ...Definition) error` | Atomic registration, registered order preserved, duplicates rejected. |
| `NewDispatcher`, `Dispatcher.Invoke`, `InvokeAs` | dispatcher constructors and call boundary. | Shared by every projection. |
| `WithRepository`, `WithHooks`, `WithPolicy`, `WithAction`, `OnlyActions`, `DisableActions`, `WithoutDefaultActions`, `WithoutCRUD`, `WithTable`, `WithCollection` | `Option` constructors. | Options customise beyond tags. |
| `NewAction`, `ActionSpec`, `Transactional` | custom action helpers. | Go-first custom operations. |
| `Hooks`, `HookCall`, `HookFunc` | lifecycle callbacks. | Before/after inside transaction; after_commit/rollback outside. |
| `Transactor`, `Transaction`, `TransactionFromContext`, `RunInTransaction` | transaction boundary. | Optional repository capability. |
| `Query[T]`, `Page[T]`, `Querier[T]`, `NormalizePage` | read builder, page result, read capability, page clamp helper. | Repository/adapter DX; never an action input. |
| `QueryableFields`, `QueryField`, `QueryColumn`, `ValidateQueryRelation` | query-surface allowlist and validation helpers on `ModelSchema`. | Shared by adapters and builders. |
| `Policy`, `PolicyFunc`, `PolicyRequest` | authorization seam. | Called after validation, before transaction/hooks. |
| `hex/model/authz` | `modelauthz.NewPolicy[T]`, `WithBindings`, `Binding`, `Scope` | Adapts `auth.Authorizer` to the policy seam; split collection/resource/named mapping, default deny, no resource fetch. |
| `Error`, `FieldError` | structured model error and field issues. | Wraps `hex/errors`; `FieldError` aliases `errors.FieldError`; JSON-ready extension data. |
| `provider.Provider`, `provider.Contribution` | catalog provider and contribution seam. | `*model.Catalog` bound as `"models"`. |

The `ModelSchema` accessors (`Name`, `Table`, `Collection`, `Fields`, `Field`,
`GoField`, `Primary`, `Relations`, `Actions`, `Action`, `ValidationShape`) all
return copies; treat the schema as immutable metadata.

## Failure modes

| Situation | Result |
|---|---|
| Model is not a named struct | Registration error naming the type. |
| No `model:"primary"` field, or more than one | Registration error: exactly one primary is required. |
| Unsupported field type or invalid relation key | Registration error naming model and field. |
| Duplicate field or surface name | Registration error naming both fields. |
| Invalid tag or validate rule | Registration error naming the directive/rule and field. |
| Repository lacks an enabled default capability | Registration error when the definition is built. |
| Model not registered for a dispatcher call | `*model.Error` with `CodeNotFound`, model/action context. |
| Action disabled or unknown | `*model.Error` with `CodeNotFound`, model/action context. |
| Input fails validation | `*model.Error` with `CodeInvalidArgument`, `Fields()` populated. |
| Policy denies action | Wrapped error with the policy's code and model/action context; no transaction opened. |
| Handler or commit fails | Transaction rolled back; `AfterRollback` runs; error carries model/action context. |
| Action invoked inside an active transaction | Conflict error; use `RunInTransaction` inside the handler. |

## References

- GoDoc: [`hex/model`](https://pkg.go.dev/github.com/jordanbrauer/hex/model),
  [`hex/model/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/model/provider),
  [`hex/model/authz`](https://pkg.go.dev/github.com/jordanbrauer/hex/model/authz),
  [`hex/model/sql`](https://pkg.go.dev/github.com/jordanbrauer/hex/model/sql)
- ADR-0029 (`docs/adr/0029-model-and-operation-architecture.md`) — the
  model-first architecture and tag/action/naming contract.
- Generator: `cmd/hex/app/command/make/model/` (the `hex make model` source)
- Tests: `model/definition_test.go`, `model/schema_test.go`,
  `model/tags_test.go`, `model/naming_test.go`, `model/actions_test.go`,
  `model/dispatcher_test.go`, `model/lifecycle_test.go`,
  `model/validation_test.go`, `model/conformance_test.go`,
  `model/provider/provider_test.go`
- Example: `examples/widgets/` (vertical slice),
  `examples/parity/` (canonical typical-app fixture)
- Related: [[Model SQL read builder]], [[Model HTTP and OpenAPI]],
  [[Model Lua projection]], [[Model MCP projection]], [[Model CLI projection]],
  [[Model authorization]], [[Providers]], [[Validation]], [[Policy]],
  [[Database]]
