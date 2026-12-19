Add a frontend toolchain to an existing hex project.

Emits the normal frontend project files — package.json, Vite/esbuild
build config, Tailwind input, JS entry, view templates, test config,
and the provider wiring — the same scaffolding `hex init --frontend`
writes, but into an existing project.

The frontend source is collocated under web/:

  web/package.json        pnpm dependencies + build tooling
  web/biome.json          lint/format config
  web/vitest.config.js    test config
  web/vite.config.js      Vite config (--ts only)
  web/tsconfig.json       TypeScript config (--ts only)
  web/resources/          CSS and JS/TS source
  web/views/              view templates (embedded; gohtml default, Pug/Jade optional)
  web/public/             hand-authored static files, served at / by web.Static
  config/disk.toml        the "disk.web" disk rooted at dist/web
  dist/web                build output (`just build-fe`), gitignored

Nothing is written to a root resources/ or public/ tree, and public/ is
never build output: `just build-fe` writes dist/web, which the web
provider mounts under /assets. Views reference files with asset(...),
e.g. asset("css/app.css"), rather than hard-coded /css, /js or /vendor
URLs.

With --templating gohtml (the default) the starter views are .gotmpl files
under web/views/ and app/provider/view.go uses the default html/template
engine. With --templating jade it emits .pug layout/page/partial files
instead, and wires the FS-aware jade compiler into app/provider/view.go so
.pug (and the .jade alias) preprocessors resolve includes and extends over
the embedded views filesystem. Existing files are only replaced with
--force.

The generated layout always includes a CSRF meta tag rendered by the
view/provider helper (`{{ csrfToken }}` in gohtml,
`meta(name="csrf-token" content=csrfToken())` in Pug), and the JS/TS entry
carries a `web/resources/js/csrf.js` or `csrf.ts` helper that adds
`X-CSRF-Token` (or the optional `__Host-XSRF-TOKEN` cookie as
`X-XSRF-TOKEN`) to mutating HTMX `configRequest` and `csrfFetch`/`apiFetch`
requests without logging tokens. Without auth/CSRF the empty meta and absent
cookie make the helper inert. When the project already has session auth/CSRF
(config/auth.toml with guard = "session" or app/provider/auth.go wiring
hex/web/csrf), the generator inserts login/logout forms with hidden
`{{ csrfField }}` / `!= csrfField()` fields above the home template's
`hex:auth-forms` marker.

Wiring: the disk provider that serves dist/web must register before the
web provider, so `hex make frontend` inserts provider.Disk() above
provider.Web() in app/boot.go, sets AssetsFrom and Configure above the
`// hex:web-provider` marker in app/provider/web.go, and registers
provider.View() above the `// hex:providers` marker. The project needs
the web provider — a `hex init --web` scaffold — because the frontend
mounts its build through it; without app/provider/web.go, or with
either marker missing, the generator stops before writing anything.

config/disk.toml is your app's own disk configuration: an existing one is
kept even with --force, so add a [disks.web] entry rooted at dist/web to
it yourself. The justfile recipes (build-fe, dev-fe, install-fe, ...)
come from `hex init --frontend`; in an adopted project run
`pnpm --dir web ...` directly or copy the recipes in.

Options mirror the usual project-generator questions:

  --styling       tailwind (default)
  --interactivity alpine-htmx (default)
  --templating    gohtml (default) or jade (Pug)
  --testing       vitest (default)
  --ts            TypeScript + Vite build (otherwise plain JS, no build)

Files are written under --dir (default "."); re-running over existing
files needs --force.

The emitted package.json pins pnpm through its packageManager field, so
Node 22's bundled corepack provisions that exact version. Install the
dependencies with `pnpm install --dir web` (or `just install-fe`), then
commit the web/pnpm-lock.yaml it writes — a generator cannot precompute
a lockfile for every frontend flavour.
