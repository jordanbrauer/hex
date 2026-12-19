# hex

A Go application framework that provides the foundational building blocks — IoC container, service providers, event bus, config, database, logging — and a scaffolding CLI to generate projects and code following hex conventions.

## Language

**App**:
The application kernel. Owns the container, provider registry, and event bus. One per process.
_Avoid_: Kernel, runtime

**Container**:
The IoC dependency injection container. Holds named bindings (factories) and resolves them by name with type-safe generics.
_Avoid_: Registry (when referring to DI), injector, locator

**Binding**:
A named factory registered in the container. Either transient (new instance per resolution) or singleton (cached after first resolution).
_Avoid_: Registration, entry

**Provider**:
A service provider — a struct that registers bindings into the container during startup. Lifecycle: Register → Boot → Shutdown.
_Avoid_: Module, plugin, bundle

**Registry**:
The ordered collection of providers that the app bootstraps in sequence. Not the container — the provider list.
_Avoid_: Provider list, provider set

**Bootstrap**:
The startup sequence: Register all providers, then Boot all providers, in registration order. Providers registered first are booted first.
_Avoid_: Init, startup, setup

**Application**:
The interface that providers interact with during lifecycle hooks. Exposes container methods (Bind, Singleton, Make) and event bus methods (On, Emit). Satisfied by `*App`.
_Avoid_: Context, kernel interface

**Generator**:
A `hex make` CLI command that produces correctly-placed source files following hex conventions.
_Avoid_: Scaffold (when referring to a single file), template (that's what generators use internally)

**Scaffold**:
The full project structure created by `hex init`. A scaffold is a complete, runnable project.
_Avoid_: Skeleton, boilerplate, starter

**Model** (domain):
An application-owned Go struct with declarative tags in its own domain package (`domain/<name>/`) that owns identity, fields, relations, validation, lifecycle hooks, and a repository port. Registered with `model.Define[T]()` in the model catalog and operated on through actions. Distinct from a Casbin **Model** (policy) and from a frontend `resources/` file.
_Avoid_: Resource, entity, record, schema (that is a ModelSchema)

**ModelSchema**:
The immutable metadata built once by reflecting a **Model** and its tags: fields, primary ID, relations, surface names/visibility, validation rules, actions, hooks, policy, and repository. Cached by `reflect.Type`; accessors return copies.
_Avoid_: Schema (when a ModelSchema is meant), descriptor (no descriptor file exists)

**Model tags**:
The declarative struct tags read by **Model** reflection — `model` (`primary`, `readonly`/`immutable`, `transient`, relations, `-`), `httpx`, `lua`, `cli`, `db`, and `validate`. Generic `json`/`yaml`/`toml` tags are never read or written by models; surface tags name and hide fields per surface.
_Avoid_: Serialization tags, JSON tags (for model surfaces)

**Action** (model):
One operation over a **Model** — the default `index`, `show`, `store`, `update`, `destroy` (Laravel-style names, generated but not enforced) or a custom Go action with typed input/output. Every Action dispatches through the **Dispatcher** and surfaces are projections of it. Distinct from **Action** (site), which is a build-pipeline Hook.
_Avoid_: Resource action, endpoint, controller action, operation (generic)

**Repository** (model):
The domain-owned persistence port declared beside a **Model** (`List`, `Get`, `Create`, `Update`, `Delete` by convention; any matching capability set works). Persistence adapters in `infrastructure/<dialect>/` implement it; the domain never imports them. A repository may implement **Transactor**.
_Avoid_: DAO, store (that is cache/config), adapter (the adapter implements the port)

**Catalog** (model):
The app-level registry of **Model** definitions and schemas (`*model.Catalog`), bound as `"models"` by `hex/model/provider`. Plugin/domain providers contribute definitions through the model provider's contribution seam; models register once and invalid definitions fail Bootstrap. Not the generation **Catalogue** (Lua stubs) and not the provider **Registry**.
_Avoid_: Model registry, model list

**Dispatcher** (model):
The transport-neutral action boundary (`*model.Dispatcher`) that coerces and validates input, checks the policy seam, opens a write transaction when applicable, runs hooks and the action handler, commits or rolls back, and wraps errors with model/action context. Every surface projection calls it.
_Avoid_: Handler, controller, service

**Hook** (model):
A lifecycle callback on a **Model** action (`BeforeCreate`, `AfterCreate`, `BeforeUpdate`, `AfterUpdate`, `BeforeDestroy`, `AfterDestroy`, `BeforeAction`, `AfterAction`, `AfterCommit`, `AfterRollback`). Before/after hooks run inside the write transaction; `AfterCommit`/`AfterRollback` run outside it with a nil `HookCall.Transaction`. Distinct from **Hook** (site), which extends the docs build pipeline.
_Avoid_: Callback (generic), event listener (that is the App bus)

**Transactor** / **Transaction** (model):
`model.Transactor` is the optional repository capability that opens a transaction (`Begin`); `model.Transaction` is the in-flight handle with `Commit`/`Rollback`. The dispatcher uses it automatically for transactional write actions; `RunInTransaction` is the explicit escape hatch for multi-step handlers and joins the active context transaction when nested.
_Avoid_: Unit of work, session

**Policy seam** (model):
The `model.Policy` interface (`Authorize(ctx, PolicyRequest)`) called after validation and before transactions/hooks. `PolicyRequest` carries model, action kind, and input but no principal. `hex/model/authz` adapts `auth.Authorizer` to this seam for collection/named ability checks and defers resource abilities to resource-loading route/controller guards. Distinct from **Policy** (policy), the Casbin rule layer.
_Avoid_: Authorization (generic), Guard, Gate

**Projection** (model):
A surface adapter over the shared **Dispatcher**: HTTP/OpenAPI (`hex/model/http`), Lua/REPL (`hex/model/lua`), CLI (`hex/model/cli`), or MCP (`hex/model/mcp`). A projection binds/encodes its surface and maps errors but does not reimplement action logic. Distinct from a persistence adapter and from rendering (**Views**, **Site**).
_Avoid_: Controller, binding (that is DI), endpoint

**Error** (errors):
A canonical `*hex/errors.Error` value: an immutable structured error carrying a stable `Code`, bounded `Kind`, static/template message, typed `Attrs`, structured `FieldError`s, safe `Details`, local Go `Cause`, `Visibility`, and `Retryable` metadata. App code defines one-line sentinels with kind helpers (`errors.Conflict(...)`, `errors.NotFound(...)`, and so on); `.With(...)` and `.Wrap(cause)` return new instances without mutating the sentinel. Plain Go errors normalize to `internal`. Distinct from `*model.Error`, which adds model/action context around a canonical error.
_Avoid_: Error code string, exception, throwable

**Kind** (errors):
The bounded error taxonomy (`invalid_argument`, `unauthorized`, `forbidden`, `not_found`, `conflict`, `rate_limited`, `timeout`, `unavailable`, `internal`) used for default mapping, policy, and retryability hints. Distinct from `Code`, which is the stable app-defined identifier.
_Avoid_: Error type, category, class

**FieldError**:
One structured validation failure (`field`, `path`, `code`, `message`) shared by `hex/errors`, `hex/validate`, and `hex/model` (`model.FieldError` is a type alias for `errors.FieldError`).
_Avoid_: Validation error string, issue (that is zog's raw `Issue`)

**Lua error table** (errors):
The structured Lua value hex produces for an error in the `(value, err)` tuple and the `require("errors")` module: an immutable table carrying `code`, `kind`, `message`, `attrs`, `fields`, `details`, `retryable`, and `visibility`, with a metatable providing `__tostring`, `:with(attrs)`, and `:wrap(cause)`. `hex/lua` converts between it and canonical `*hex/errors.Error`; `err` moving from string to table is the pre-1.0 ABI change. Distinct from `ErrorEnvelope`, the wire-safe Go projection.
_Avoid_: Error object, exception, error string.

**ErrorEnvelope**:
The wire-safe projection of an error (`code`, `kind`, rendered public `message`, `fields`, public `attrs`/`details`, `retryable`) produced by `hex/errors.EnvelopeOf`. It never carries Go cause chains, stacks, internal-only attributes, or internal metadata; adapters serialize this shape rather than `err.Error()`. Model/action context (`model`/`action`) is projected alongside the envelope where a surface has a place for it (HTTP problem, MCP structured tool error, Lua public `attrs`/message, REPL/BDD views, bubbled CLI error).
_Avoid_: Error response body (transport-specific), error payload

**Error report** (observability):
The canonical boundary record built with `log.NewErrorReport` /
`telemetry.NewErrorReport` and delivered once through `log.ReportError` (or an
injectable `web`, `model/mcp`, or `bdd/lua` reporter). Carries the wire-safe
`ErrorEnvelope`, operation/model/action context, and request/trace/principal
correlation; local cause and stack stay in logs only. Logs use stable `error.*`
attributes; spans/events are bounded; the `hex.errors` metric uses only bounded
`code`/`kind`/`operation`/`model`/`action` labels.
_Avoid_: Error handler, error logger, telemetry event

**Catalog** (errors):
An optional, immutable `*errors.Catalog` collection of error definitions for docs, REPL introspection, or API listings. Hex creates no global error catalog and requires no registration. Not the model **Catalog** or the generation **Catalogue**.
_Avoid_: Error registry, error list

**Catalogue** (generation):
The explicit list of `gen.Entry` values that opts Lua modules into Teal stub generation and the lua-check drift gate. Each entry pairs a `func() *lua.Module` descriptor constructor with the stub's target path; an entry with no target is read-only — documented in the Lua reference but never written, because its stub is committed and embedded elsewhere. The framework's own catalogue lives in `hex/gen/framework` (`Catalog()` carries the committed targets, `ReadOnly()` drops them); a consumer app's catalogue is `app/lua/catalog.go`, which starts from `framework.ReadOnly()` and appends its own entries above the `hex:lua-modules` marker.
_Avoid_: Catalog (that's the model **Catalog**; the generation list is Catalogue), module list, registry (that's providers)

**Env Map**:
A YAML file (`config/env.yaml`) that declaratively maps config keys to environment variable names. Not app config — it's a binding declaration that tells Viper which env vars override which config keys.
_Avoid_: Env config, environment file (that's `.env`)

**Disk**:
A named backend for reading and writing files (local filesystem, S3, MinIO, GCS). A hex app can have several disks configured concurrently and address each by name (`disk.Get("uploads")`). Interface lives in `hex/disk`; concrete backends live in subpackages.
_Avoid_: Storage, Bucket, Filesystem (the last is what the local backend wraps, not the abstraction).

**Mount**:
The configuration-time identity of one configured disk: a name, a driver, and the `Disk` itself. `disk.Mounts` resolves a mount by name or by a `<driver>://<name>/<path>` DSN, and Lua's `disk.mount(name)` returns a handle table bound to one mount. Mounts are fixed at boot — there is no runtime remounting.

**Cache**:
A named key-value store with TTL semantics. Backends (memory, redis, valkey, memcached) implement the same `Cache` interface. Consumers resolve caches by name from the container.
_Avoid_: Store (that's config), KV, Session (that's server-side session state).

**Session**:
Server-side application state addressed by an opaque, crypto-random identifier and persisted through a Store driver. Holds JSON-serializable values plus creation, last-seen, and expiry timestamps; rotated on privilege changes and destroyed on logout. Distinct from a Cache (TTL key-value data with no session lifecycle) and from the cookie that carries its ID (owned by the HTTP adapter).
_Avoid_: Auth token, cookie (the cookie carries the session ID), user (auth identity is separate).

**Session Store**:
The persistence driver behind `hex/session` (`file` for local/demo, `sql` over `hex/db` when a database is configured). Drivers persist a hash of the session ID alongside the encoded payload and timestamps; stores provide Create/Load/Save/Destroy/GC. `hex/session/provider` selects one at Boot. No shipped memory driver.
_Avoid_: Cache backend, repository (that's domain persistence), adapter (generic).

**CSRF** (web):
Laravel-hybrid cross-site request forgery protection in `hex/web/csrf`: a crypto-random token stored in the server-side Session is the canonical source, rendered as `csrfToken`/`csrfField` (meta tag and hidden `_csrf`) and accepted via `X-CSRF-Token`, `_csrf`, or `X-XSRF-TOKEN`. The optional JS-readable `__Host-XSRF-TOKEN` cookie mirrors the session token and is never trusted alone; tokens rotate on login, clear on logout, and failures map to canonical `csrf.invalid` (403/419). Safe methods and bearer requests without an active session are exempt.
_Avoid_: XSRF cookie (it is only a mirror), CSRF token in a static asset, session token (the CSRF token is separate from the session ID).

**User provider** / **Password provider** (auth):
The application-owned identity ports in `hex/auth`: `UserProvider[T]` supplies `FindByID`, and `PasswordProvider[T]` adds `Authenticate` and `SetPasswordHash`. Providers map application records or IdP claims into `(*T, Principal)`; guards and middleware depend on the ports, not on a framework user table or `AuthRoles()` interface.
_Avoid_: User repository (that is domain persistence), auth adapter (the provider implements the port), Auth facade.

**Principal** (auth):
The framework identity carried in request context: `ID`, `Kind` (`user`/`service`/`system`/`anonymous`), `Roles` claims, and cheap `Attributes`. Policies, audit, and error correlation read the principal without a database query; it pairs with the application's typed user record loaded by a guard/provider (`auth.User[T](ctx)`), never an `AuthRoles()` interface. Distinct from the application user and from error-report principal correlation strings.
_Avoid_: User (that is the application record), token, session.

**Authorizer** (auth):
The immutable, concurrency-safe policy registry built with `auth.NewAuthorizer` from typed `CollectionAbilities[T]`, `ResourceAbilities[T]`, and named abilities, then installed in context with `auth.WithAuthorizer`. Evaluates Go policies with default deny and canonical 401/403 errors; no HRN, resource registry, resolver, or global mutable facade. `hex/model/authz` maps model actions (index→viewAny/store→create collection; show→view/update→update/destroy→delete/custom resource) to these abilities.
_Avoid_: Gate, guard (a guard authenticates; the Authorizer authorizes), policy engine (that is `hex/policy`/Casbin).

**Guard** (auth):
An HTTP authentication adapter that verifies credentials and binds the framework `Principal` plus the application's typed user into request context, and attaches the Principal ID to log/error-report correlation. Session guards use `hex/auth/http` over `hex/session` + `hex/session/http` and rotate/destroy sessions on login/logout; HTTP Basic guards use `hex/auth/basic` with TLS defaults and `WWW-Authenticate` challenges; htpasswd credentials come from `hex/auth/file`. Guards authenticate (401); the `Authorizer` authorizes (403). Default login throttling uses `hex/ratelimit` inside the session guard, not auth core.
_Avoid_: Gate, Authorizer (a guard authenticates; the Authorizer authorizes), login handler.

**Ability** (auth):
One typed authorization rule. Collection abilities (`viewAny`, `create`, custom) receive a Principal and no resource; resource abilities (`view`, `update`, `delete`, custom) receive the loaded `*T` and never a nil resource; named abilities cover standalone actions. Matching is by Go map key, not HRN strings.
_Avoid_: Permission (RBAC), rule (Casbin policy), scope.

**RBAC service** (auth):
The optional managed authorization layer in `hex/auth/rbac` over `hex/policy`/Casbin. It owns role assignment (`AssignRole`/`RemoveRole`, Casbin `g` rows), resource/action permission grants (`Grant`/`Revoke`, Casbin `p` rows with `allow`/`deny` effects and exact `*` wildcards), effective role/permission queries, and `Principal.Roles` enrichment from `authz_rules`. Option A is locked: typed `auth.Authorizer` abilities remain the single enforcement spine and RBAC only answers permission questions inside abilities; ownership/domain checks stay Go. When enabled it is the single role source (no `user.roles`/`user_roles`/`--roles`); disabled or non-RBAC apps keep provider/IdP `Principal.Roles` claims.
_Avoid_: Authorizer (that is the typed enforcement spine), guard, policy engine (that is `hex/policy`), roles column.

**Role** (auth/rbac):
A named grouping subject in `hex/auth/rbac` stored as a `kind = 'role'` `authz_rules` row (Casbin `g`); roles may be assigned to principals or to other roles for hierarchy and carry permission grants. Distinct from **Ability** (typed Go rule), **Policy** (Casbin row), and app-owned role claims.

**Permission** (auth/rbac):
A resource/action grant with an explicit effect (`allow`/`deny`) in `hex/auth/rbac`, stored as a `kind = 'grant'` `authz_rules` row (Casbin `p`). Resource and action accept only the exact wildcard `*`; `deny` takes precedence over `allow`. Distinct from **Ability** (typed Go rule) and **Policy** (generic Casbin row).
_Avoid_: Ability, scope, role (that is the grouping subject).

**authz_rules** (policy/sql):
The neutral SQL table owned by `hex/policy/sql` (columns `kind`, `subject`, `object`, `action`, `effect`) that stores Casbin `p`/`g` rules without Casbin table/column names (`casbin_rule`/`ptype`/`v0..v5` never appear in app migrations). Backed by embedded SQLite/Postgres migrations and `policy.Adapter`; applications own the table and run migrations, while `hex/auth/rbac/provider` loads/reloads it.
_Avoid_: casbin_rule, user_roles, policy store (generic).

**Keyring** (crypt):
The immutable set of AES-256-GCM keys `hex/crypt` encrypts and decrypts with: one current key for new encryptions plus zero or more previous keys for rotation. Ciphertext envelopes name their key ID so a previous key keeps decrypting until retired; `hex/crypt/provider` binds the configured keyring under `"crypt"`. Distinct from password salts (internal to `hex/hash`) and from JWT/OAuth signing keys.
_Avoid_: Key chain, key set, secret store (that is a KeySource/secret manager).

**Job** (cron):
A named, scheduled unit of work registered with the `hex/cron` scheduler. Jobs have a cron expression and a run function; the scheduler owns tick timing and lifecycle. Not the same as **Job** (queue) or **Task** (pool) — all three are units of work but they differ in trigger and semantics.
_Avoid_: Task (too generic), Cron (that's the whole scheduler subsystem).

**Pool**:
A bounded worker pool for running tasks concurrently in-process. Distinct from a **Queue** (no delivery, no persistence, in-memory only) and from **Cron** (no schedule). Backed by alitto/pond.
_Avoid_: Pool alone can mean database connection pool; refer to those by their concrete type (`*sql.DB`).

**Feature** (bdd):
A Gherkin `.feature` file describing one or more Scenarios in given/when/then form. Different from `Feature` colloquially (product feature) and from **Flag** (featureflag) which is a runtime toggle.
_Avoid_: Spec, Test file.

**Scenario** (bdd):
A single given/when/then example inside a Feature file. Each step in a scenario is matched to a Go step function by expression or regex.
_Avoid_: Case, Example (though Scenario Outline uses "Examples" for parameter tables).

**Step** (bdd):
A Go function, or a Lua/Teal/Fennel function registered through `hex/bdd/lua`'s global `Given`/`When`/`Then`/`Step` DSL (or the advanced `require("bdd")` module), matched to a Gherkin phrase (`the user is logged in`) and run when the scenario reaches that line. Go steps stay typed and coexist with Lua steps in one suite. Distinct from **Job** and **Task** — a step is a test hook, not a unit of work.
_Avoid_: Handler.

**Browser driver**:
The real-browser implementation of `hex/webtest/browser.Driver` (first adapter: `hex/webtest/browser/chromedp`, driving an installed Chrome-family browser over CDP). Embeds `webtest.Driver` so portable page objects and Gherkin steps target either the HTTP tier or a browser; browser-only operations are gated by declared **Capabilities**, and `Dump` returns a bounded diagnostic exposed through the Lua page `dump` method. `hex/webtest/browser/lua` binds a browser driver to the portable `webtest` Lua module for the browser tier. Distinct from `webtest.Client` (the in-process HTTP tier).
_Avoid_: WebDriver, headless client (only Chrome-family CDP is supported today).

**Capability** (browser):
An explicit browser-only operation advertised by a `webtest/browser.Driver` — `wait_for`, `interactions` (click/fill), `javascript`, `dialogs`, `screenshot`, `html`. Missing capabilities return `ErrUnsupportedCapability` and browser BDD steps skip clearly instead of failing; portable actions are not capabilities.
_Avoid_: Feature, flag, permission.

**Page object** (webtest):
A reusable test-owned page wrapper over the portable `webtest.Driver`/`webtest.Element`/`webtest.Page` seam — an ordinary Go struct or a plain Lua module/table whose custom methods compose shared action modules and return self for chaining. `hex/webtest/lua` exposes the same page API as the descriptor-backed `webtest` Lua module and `hex/webtest/browser/lua` binds a browser driver to that module, so one page object can run over the HTTP or browser tier by choosing the module installation; it is not a framework class system or registry and is loaded from the test-owned suite `fs.FS`, never embedded in production.
_Avoid_: Page builder, screen, component registry.

**Tracer** (telemetry):
An OpenTelemetry tracer that emits spans for a bounded unit of work (usually one instrumented library, package, or component). Consumers request tracers by name from the provider hex/telemetry sets up.
_Avoid_: Trace (a trace is a tree of spans, not the emitter).

**Meter** (telemetry):
An OpenTelemetry meter that emits metrics (counters, histograms, gauges). Analogue of Tracer for metrics; consumers request meters by name.
_Avoid_: Metric (that is the emitted value), Recorder.

**Flag** (featureflag):
A named boolean/int/string/float/JSON value evaluated against an EvaluationContext. Flag config lives in a data file (YAML/JSON/TOML) loaded by a **Retriever**. Different from a CLI flag (`--verbose`) — when both concepts appear together, disambiguate with "feature flag" and "CLI flag."
_Avoid_: Toggle (some tools call these toggles), Switch.

**Retriever** (featureflag):
The source of flag definitions — file, embed.FS, HTTP, S3, K8s ConfigMap, etc. Different from **Adapter** (policy) even though both are pluggable storage: retrievers are read-only and polling-based, adapters are read/write and event-driven.
_Avoid_: Loader, Source.

**Locale** (i18n):
A language-scoped bundle of translations backed by one or more PO files. Loaded from disk or `fs.FS`. Different from a **Model** (policy) even though both hold configuration — a locale carries translations, a model carries authorisation DSL.
_Avoid_: Language (means the ISO code, not the loaded bundle), Bundle.

**Domain** (i18n):
A PO file's logical grouping (e.g. `messages`, `errors`, `emails`). One Locale can hold multiple domains, addressed by name at lookup time.
_Avoid_: Namespace (used for config), Scope.

**Translator** (i18n):
A hex-owned container that holds several **Locale**s and picks one per call based on a language code the caller supplies. Not the same as gotext's `Translator` interface (which represents a single locale) — hex/i18n's `Translator` is a multi-locale layer above it.
_Avoid_: I18n, TranslationSet.

**Model** (policy):
A Casbin model config — the DSL file (`.conf`) that declares request/policy shape, role definitions, matchers, and effect. Models are static (loaded at startup); policies are the dynamic rules evaluated against a model. Distinct from a **Model** (domain), the application's model/action layer.
_Avoid_: Schema, Config (used for `hex/config`).

**Policy** (policy):
A rule row evaluated by an Enforcer against a Casbin Model, e.g. `p, alice, data1, read`. Policies live in an Adapter (memory, CSV file, SQL table). Not the same as a Casbin **Model** (policy) — the model defines the language, policies fill in the rules — and distinct from the **Policy seam** (model) on model actions.
_Avoid_: Rule (used for validation elsewhere), Grant.

**Adapter** (policy):
The storage backend for policies. hex/policy ships memory + file adapters; SQL lives in the hex/policy/sql subpackage over the neutral authz_rules table. Different from **Provider** (framework-level lifecycle).
_Avoid_: Store, Backend.

**Enforcer** (policy):
A runtime Casbin engine bound to a Model and an Adapter. `enforcer.Enforce(sub, obj, act)` returns whether the tuple is permitted.
_Avoid_: Guard, Gate (Laravel terminology that does not match Casbin's model).

**Task** (pool):
A function submitted to a Pool for execution. Different from a queue **Job** (no envelope, no persistence, no retry policy) and from a cron **Job** (no schedule). Runs in a pool worker goroutine.
_Avoid_: Work, Unit.

**Environment** (Lua):
An isolated Lua VM (`*lua.LState`) that compiles and executes scripts. hex/lua provides the primitive; consumers attach whatever Go→Lua bindings they want.
_Avoid_: VM (implementation detail), Sandbox (implies stronger isolation guarantees than we make).

**Module** (Lua):
The Cobra-shaped descriptor of one Lua module's surface: name, short/long docs, non-function fields (`env.name`), functions with argument/return schema metadata, auxiliary Teal record declarations for the table shapes those functions accept and return, and the Teal type stub. Binding packages expose one as `New(bindings) *lua.Module` and providers install it. Distinct from a **Provider** (framework lifecycle) even when a provider installs the module.
_Avoid_: Bridge, Binder, Registry.

**Field** (Lua):
A non-function member of a Lua module table, declared with `lua.Module.Field`: a Lua-visible name, its Teal type, and the Go value the loader converts with `lua/conv`. `env.name` is the canonical example. Static metadata, not a **Function** — it takes no arguments and cannot fail.
_Avoid_: Property, Attribute, Constant (all used elsewhere for different concepts).

**Variadic** (Lua):
A function's trailing Lua `...` arguments, declared with `lua.Variadic` and a Teal type that defaults to `any`. Rendered as `...: <type>` in the generated stub; handlers read the tail with `Call.Args`/`Call.ArgValues`. Not a **Param** (a fixed, named argument), and not a table convention like `lua.Values`.
_Avoid_: Rest parameter, spread (Lua and Teal call the runtime value the vararg).

**Decode** (Lua):
The typed table→Go direction: `conv.Decode`/`Call.Decode` bind a Lua table into a struct, map, slice or pointer using `lua` tags, a case-insensitive field-name fallback and strict unknown-key checking, with path-aware errors. Distinct from `conv.ToGo`, which is untyped (tables become `map[string]any`/`[]any`).
_Avoid_: Unmarshal, Mapper (implies an external mapper library, which decision-18 rejects).

**Renderer** (TUI):
A component that converts hex markup into a target output format (ANSI terminal, plain text, Slack blocks, HTML). Different consumers pick different renderers; the markup is the shared IR.
_Avoid_: Formatter, Printer (both used elsewhere for different concepts).

**TUI**:
The generic terminal UI package set in `hex/tui`: inline styling markup, the slot-based markup layout DSL, generic Bubble Tea components (spinner, progress), and renderer utilities. It knows nothing about Lua, models, or the REPL.
_Avoid_: Console (that is `hex/tui/console`), REPL (that is `hex/repl`).

**Console** (CLI):
The Cobra/CLI structured-output and interactive-prompt API in `hex/tui/console` (Artisan-console style): markup-aware printing, tables/JSON/YAML/TOML/CSV rendering, prompts, spinners, and progress. Distinct from the Bubble Tea **REPL** component.
_Avoid_: REPL, interactive shell.

**REPL**:
The first-class console/TUI surface and embeddable Bubble Tea component in `hex/repl` (ADR-0034). Renders a compact inline transcript/prompt/input view by default and expands to a full-screen markup layout with HUD, key hints, and a hidden model/action browser. Wired into apps by `hex/repl/provider` and adapted to Lua by `hex/repl/lua`. Distinct from **Console** (`hex/tui/console`) and from the `hex/lua/repl` evaluation/session adapter.
_Avoid_: Console (when the REPL surface is meant), TUI shell.

**REPL Component**:
The reusable Bubble Tea model returned by `repl.New` (`repl.Model`) implementing `Init`/`Update`/`View`, with focus/blur, window sizing, compact/full views, and evaluator/command/HUD/hook/keymap/browser seams for host embedding.
_Avoid_: Widget, pane.

**Evaluator** (REPL):
The `hex/repl` seam (`repl.Evaluator`) that evaluates one submitted line in the active mode and returns `Result` (output, error, exit, incomplete). An evaluator may also implement `repl.Resetter` for `:reset`. `hex/repl/lua.Adapter` wraps `hex/lua/repl`'s persistent console behind this seam.
_Avoid_: Runtime, interpreter (the adapter wraps the runtime; it is not one).

**UI Hook** (REPL):
The UI-only extension surface installed in the shared Lua environment as `require("repl")`, plus its Go equivalent `repl/lua.Scope`: global keymaps, colon commands, HUD segments, and UI lifecycle subscriptions. Hook scripts live under embedded `app/repl/*.{lua,tl,fnl}` (not generated); they run in the trusted shared application environment but register UI affordances only, never a second business runtime.
_Avoid_: Plugin, Hook (model/site), event listener.

**HUD**:
The REPL's statusline registry (`repl.HUDRegistry`): named segments with render callback, `Order`, `Align` (left/center/right), and `Update` caching policy. Rendered only in full view; built-in segments show app/environment, mode, and optional model/action catalog counts, plus provider/Lua-contributed segments. Data comes from interfaces/cached metadata, never database polling per render.
_Avoid_: Status bar, header.

**Markup layout** (TUI):
The slot-based XML layout tree parsed by `hex/tui/markup.ParseLayout`: fixed layout tags (`screen`, `header`, `body`, `footer`, `row`, `col`, `slot`), fixed popup overlay tag (`popup`), fixed component tags (`console`, `hud`, `keyhints`, `panel`), static attributes (`id`, `name`, `width`, `height`, `focus`, plus popup `anchor`, `placement`, `align`, `max-height`, `border`), and dynamic inline-markup content supplied at render time. Popups render after flow layout as viewport-clamped ANSI-safe overlays without consuming flow space; empty popups are omitted. No expressions, loops, conditionals, or component registry. Distinct from **Layout** (site) and HTML/web templates.
_Avoid_: Template, layout (when the site **Layout** is meant).

**Queue**:
A named channel to which producers publish byte messages and from which consumers receive them, backed by a durable store (sqlite, redis, sqs) or in-process memory. Distinct from **Bus** (events): the bus is synchronous in-process pub/sub; a queue is asynchronous, durable, and cross-process.
_Avoid_: Channel (means Go primitive), Topic (used inside a queue to name partitions).

**Topic** (queue):
A named partition of a Queue that consumers subscribe to independently. Every published message belongs to a topic; a queue backend routes it to zero or more subscribers of that topic.
_Avoid_: Channel, Subject.

**Job**:
A typed unit of async work dispatched to a queue. Different from the cron **Job** (which is a scheduled trigger) — a queue job carries a payload, has retry semantics, and is executed by a worker consumer. When both concepts appear together in a codebase, prefer `queue.Job` and `cron.Job` explicitly.
_Avoid_: Task, Message (a message is the raw envelope; a Job is the structured payload inside it).

**Route** (web):
An HTTP endpoint registered with the echo server. hex/web owns the server, middleware stack, and lifecycle; consumers own the routes.
_Avoid_: Endpoint (used for connection targets), Handler (that's the func under the route).

**Site**:
A built, immutable documentation site — pages, sections, tags, lexicon, stats and search index produced from view pages by `hex/site`. Served by `hex gen docs --serve`, exported by `hex gen docs`. It is a docs profile over `hex/view`'s page pipeline; the pipeline is a mechanism, not a repository directory convention.
_Avoid_: Wiki (pre-decision-13 name), docs app

**Entry**:
One rendered page in a Site, carrying its decoded frontmatter, HTML, plaintext, TOC, outgoing/missing links and backlinks. An Entry is a `view.Page` plus site semantics.
_Avoid_: Page (reserved for `hex/view`'s loaded page), document

**Redirect** (site):
A retired URL route declared with an entry's `redirect_from` frontmatter, a `site.toml` `[[redirects]]` declaration (content tree or app `site` config namespace), or `site.Options.Redirects`, permanently pointing at a published entry or section. Routing metadata, not content: it never enters entries, search, the graph, lexicon, or stats, and it never resolves a wikilink — that is what `aliases` are for. A redirect source may not collide with content, another redirect, or the site's configured asset prefix (`asset.DefaultPrefix` unless overridden).
_Avoid_: Alias (a wikilink/search name, not a route), rewrite (that is the markdown link fixer)

**Page** (view):
One markdown file loaded by `hex/view`'s two-phase page loader — path, slug, untyped `Meta` plus raw `Frontmatter` bytes, rendered HTML, plaintext and TOC. `hex/content` re-exports it as an opinion-free compatibility alias; an Entry is a Page plus site semantics.
_Avoid_: Entry, content model

**Bundle** (view):
The declarative description of one template set — template FS (overlay-capable), raw extensions, preprocessors, funcs, injected asset resolver, and options — built by `view.NewBundle`. `hex/view/provider` and `hex/site/render` both construct engines through it.
_Avoid_: Template config, engine options (that is `view.Option`)

**Profile** (site):
The resolved unified docs configuration shared by `hex gen docs` export and `--serve` preview: content source, `site.toml` identity/sections/redirects/markdown/search, theme, assets and prefix, hook registry, and Lua blocks/scripts. Built by `sitecfg.ResolveProfile` and path-agnostic — any content directory or `fs.FS`, theme, asset directory, and script source is accepted; the export or CLI owns the output path.
_Avoid_: Site (a Profile produces a Site), layout (that is just the theme/assets paths)

**Asset**:
A built frontend file (JS/CSS/image) served through `hex/asset` from an application-supplied `asset.Source` — a `hex/disk` disk or an `fs.FS` adapter — with `asset()` resolution for templates. `hex/web/provider` mounts the configured set under its prefix and binds it as `"assets"`; `hex/view/provider` injects `asset()` from that binding, and `hex/site/provider` serves its docs site from it (explicit `Assets` first, then the binding, then the theme's files alone), layering theme assets underneath so the project frontend wins. A docs project's `asset_prefix` (content `site.toml`, default `/assets/`) is the same URL prefix its static export writes under and redirect validation reserves. The resolved prefix and URL function feed the site's view bundle through `asset.ResolvePrefix`/`asset.URLFunc`; `site/render` has no hard-coded `/assets/` fallback. `web.Static` is the separate hand-authored public-files and SPA path. The generated scaffold builds to `dist/web` (the app-owned `disk.web` disk) and serves hand-authored `web/public` files at `/`; nothing under `dist/` is committed.
_Avoid_: Static file, resource

**Layout** (site):
A content tree's resolved theme and built-frontend (assets) directories. One resolution — `--theme`/`--assets` flag, then the content `site.toml`'s `theme`/`assets` keys, then the conventional sibling dirs — feeds `hex gen docs --serve` and `hex gen docs`. The content `site.toml`'s `asset_prefix` sets the shared URL prefix assets are served and exported under (default `/assets/`).
_Avoid_: Config (the Layout is resolved paths, not the file), theme dir / assets dir (those are its parts)

**Hook** (site):
A build-pipeline extension point registered in the `site/hooks` registry — either a **filter** (receives a value plus context, returns a replacement) or an **action** (receives context, returns nothing). Hooks run at build and reload time, never per request, and apply in every build path including static export and preview. In an app kernel the registry freezes at Boot; a standalone docs Profile builds a fresh registry and loads Lua scripts from its script source (defaulting to the content source FS).
_Avoid_: Plugin (the registry is the seam, not a plugin system), middleware (that's request-time), event (that's the Bus)

**Filter** (site):
A Hook that transforms a pipeline value — page inclusion, frontmatter, markdown source/HTML, TOC, plaintext, finalized page, site order, or a search document. Strict: an error fails the build.
_Avoid_: Transformer, middleware

**Action** (site):
A Hook that performs a side effect at a lifecycle point (build.before/build.after, page.rendered, serve.started, site.reloaded). Tolerant: an error is logged and the build continues. Distinct from **Action** (model), an operation on a domain Model.
_Avoid_: Listener (that's the events Bus), callback
