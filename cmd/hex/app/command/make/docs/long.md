Add a documentation site source tree to an existing hex project.

Emits the collocated docs source hex's own documentation uses, as a small
starter you own from here on — not a copy of hex's site:

  docs/wiki/content/       Markdown pages and site.toml (title, sections, layout)
  docs/wiki/content/start/overview.md  one starter page
  docs/wiki/theme/         theme.toml tokens and one template per page kind
  docs/wiki/resources/     frontend CSS and JS
  docs/wiki/package.json   the Vite build (pnpm)
  docs/wiki/vite.config.js builds straight into dist/wiki/assets
  docs/wiki/README.md      the build workflow, next to the source

The generated site depends on no framework theme, content, or assets:
everything is copied into docs/wiki and owned by hand. The theme templates are
plain html/template and the frontend depends only on Vite, so the starter is a
working site rather than a framework default.

Wiring: the command adds a managed block of docs recipes to the project
justfile (docs-install, docs-fe, docs-build, docs-serve) and the docs frontend
outputs to .gitignore. Both merges are idempotent: a rerun never duplicates a
recipe block or an ignore line. A project without a justfile is left alone, and
a missing .gitignore is created. The justfile check reads the project's own
justfile; a conflicting docs-* recipe imported from another justfile is not
detected, so `just` reports the duplicate when it parses the tree.

The build workflow:

  cd docs/wiki && pnpm install && pnpm run build   # → dist/wiki/assets
  hex gen docs                                     # → dist/wiki (preserves assets)
  hex gen docs --serve --dev                       # live preview on :8080

hex gen docs reads docs/wiki/content by default and writes dist/wiki, so no
flags are needed from the project root. dist/wiki is generated output and is
never committed.

Re-running over existing docs files needs --force. The generated site.toml
takes its title from the module name unless --title overrides it; the title is
written into quoted TOML, JSON, and YAML strings, so quotes, backslashes, and
control characters are rejected.
