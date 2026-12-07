Add a frontend toolchain to an existing hex project.

Emits the normal frontend project files — package.json, Vite/esbuild
build config, Tailwind input, JS entry, view templates, test config,
and the provider wiring — the same scaffolding `hex init --frontend`
writes, but into an existing project.

Options mirror the usual project-generator questions:

  --styling       tailwind (default)
  --interactivity alpine-htmx (default)
  --templating    gohtml (default)
  --testing       vitest (default)
  --ts            TypeScript + Vite build (otherwise plain JS, no build)

Files are written under --dir (default "."); existing files are left in
place unless --force is passed. The View provider is registered above
the `// hex:providers` marker in app/boot.go when present.

The emitted package.json pins pnpm through its packageManager field, so
Node 22's bundled corepack provisions that exact version. Install the
dependencies with `pnpm install` (or `just install-fe`), then commit the
pnpm-lock.yaml it writes — a generator cannot precompute a lockfile for
every frontend flavour.
