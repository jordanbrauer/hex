# ADR 0027 — hex/web/provider mounts built assets; PublicDir is removed

- **Status:** Accepted
- **Packages:** `hex/web/provider` (asset mounting, `PublicDir` removal), `hex/view/provider` (optional `asset` func), `hex/asset` (the served set)
- **Supersedes:** ADR-0018's "The existing OS-path `PublicDir` behavior remains for dev" clause only; the rest of ADR-0018 stands
- **Tracker:** milestone m-11, TASK-158, TASK-159; `.backlog/docs/doc-10` §4.1

## Decision

We gave built frontend output exactly one owner in the web stack:

- `hex/web/provider` accepts the application's `*asset.Assets` through an
  `Assets` field, or constructs it during `Register` through an `AssetsFrom`
  factory when the source is itself a container binding (a configured
  `hex/disk` disk rooted at `dist/web`, for example). An explicit `Assets`
  wins.
- When a set is configured, `Register` mounts its handler under
  `Assets.Prefix()` for `GET` and `HEAD` and binds the set into the container
  as `"assets"`. The provider mounts; `hex/asset` still owns serving, cache
  headers, MIME types, and manifest/URL resolution.
- `web/provider.PublicDir` was removed. The provider owns no public directory.
- `web.Server.Static` remains the hand-authored public-files and SPA-fallback
  path, serving an application-supplied `fs.FS` (an embedded tree or
  `os.DirFS` at the app's choice).
- `hex/view/provider` optionally resolves the `"assets"` binding during its
  `Register` and injects the standard `asset` template func from
  `Assets.URL`. `hex/view` itself stays unaware of asset storage: the func is
  a plain `template.FuncMap` entry. `view.WithFuncs` calls accumulate so an
  app's own funcs do not silently drop the injected one.
- With no asset set configured, the provider mounts nothing and binds no
  `"assets"`. That is a valid app, not an error: templates get no `asset`
  func, and a template that calls it fails at parse time rather than resolving
  a wrong URL.

Provider order is part of the contract: `hex/web/provider` registers before
anything that resolves `"http"` or `"assets"` during its own `Register`
(`hex/view/provider` does both).

## Context

The framework had three overlapping static paths: `web.Static` from an
`fs.FS`, `web/provider.PublicDir` from the OS filesystem, and
`hex/asset.Assets` for built frontend output. Only `asset` understood the
bundler manifest, the production/dev cache distinction, and the `/assets/`
URL prefix; the scaffold served its build output through `PublicDir` and
therefore bypassed all of it. The owner-aligned frontend contract in
`doc-10` settled the split: `/assets/*` is built output, `/` is hand-authored
public files and SPA fallback. TASK-158 first gave `asset` the narrow
disk-backed `Source` this wiring needed.

The two static servers also disagreed about portability: `PublicDir` read the
working directory, so a single-binary deploy could not use it, while
`Static` was the only path that accepted an embedded FS. Owning both in
separate places kept the scaffold on the weaker one.

## Consequences

- Removing `PublicDir` is a breaking provider API change (hex is pre-1.0).
  Apps migrate by mounting `web.Static` over their public tree, or by
  configuring an `asset.Assets` for built output; `web/provider` now mounts
  and binds that set for them.
- Apps that configure an asset set get one contract: the frontend build
  writes its output, the provider mounts it at `/assets/`, and templates use
  `asset()`.
- The `"assets"` binding is shared state: `hex/view/provider` reads it for the
  `asset` template func, and `hex/site/provider` serves its docs site from it,
  layering the theme's own assets underneath the app's built frontend.
  Explicit fields continue to win where a provider has one.
- Apps without a built frontend keep working unchanged; they simply never see
  the `"assets"` binding or the `asset` func.
- `AssetsFrom` constructs the set during `Register`, so a source it resolves
  from the container (a configured disk) must be bound by an earlier provider.
  Construction reads the bundler manifest through the source when one is
  configured, so a bad manifest fails startup rather than the first request.
  That is a deliberate, documented exception to the "Register does no I/O"
  guideline: the alternative is a lazy factory that cannot fail `Register`.
- The scaffolder's frontend layout migration (TASK-160) and the docs artifact
  pipeline (TASK-161+) are follow-ups; this ADR settles only the provider
  ownership and bindings.
