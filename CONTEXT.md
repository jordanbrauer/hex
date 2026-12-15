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

**Catalogue** (generation):
The explicit list of `gen.Entry` values that opts Lua modules into Teal stub generation and the lua-check drift gate. Each entry pairs a `func() *lua.Module` descriptor constructor with the stub's target path; an entry with no target is read-only — documented in the Lua reference but never written, because its stub is committed and embedded elsewhere. The framework's own catalogue lives in `hex/gen/framework` (`Catalog()` carries the committed targets, `ReadOnly()` drops them); a consumer app's catalogue is `app/lua/catalog.go`, which starts from `framework.ReadOnly()` and appends its own entries above the `hex:lua-modules` marker.
_Avoid_: Catalog in prose (the Go API is `Catalog()`), module list, registry (that's providers)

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
_Avoid_: Store (that's config), KV, Session (which is app-specific state).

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
A Go function registered against a Gherkin phrase (`the user is logged in`) that runs when the scenario reaches that line. Distinct from **Job** and **Task** — a step is a test hook, not a unit of work.
_Avoid_: Handler.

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
A Casbin model config — the DSL file (`.conf`) that declares request/policy shape, role definitions, matchers, and effect. Models are static (loaded at startup); policies are the dynamic rules evaluated against a model.
_Avoid_: Schema, Config (used for `hex/config`).

**Policy** (policy):
A rule row evaluated by an Enforcer against a Model, e.g. `p, alice, data1, read`. Policies live in an Adapter (memory, CSV file, SQL table). Not the same as a **Model** — the model defines the language, policies fill in the rules.
_Avoid_: Rule (used for validation elsewhere), Grant.

**Adapter** (policy):
The storage backend for policies. hex/policy ships memory + file adapters; SQL lands later via a subpackage. Different from **Provider** (framework-level lifecycle).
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
A Hook that performs a side effect at a lifecycle point (build.before/build.after, page.rendered, serve.started, site.reloaded). Tolerant: an error is logged and the build continues.
_Avoid_: Listener (that's the events Bus), callback
