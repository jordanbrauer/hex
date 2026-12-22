# Scaffolder marker comments

The `hex make` generators insert new registrations above magic comments
in the scaffolded app's tree:

- `// hex:providers` in `app/boot.go`
- `// hex:commands` in `app/command/root.go`
- `// hex:routes` in `app/provider/routes.go`
- `// hex:events` in `app/provider/events.go` (`hex make listener` entries;
  `app/provider/events.go` itself is created on first use and its
  `provider.Events()` registration is wired above `// hex:providers`)
- `// hex:models` in `app/provider/models.go` (`hex make model` entries;
  `app/provider/models.go` itself is created on first use and its
  `provider.Models()` registration is wired above `// hex:providers`)
- `// hex:seeders` in `database/seeders/database_seeder.go` (`hex make seeder`
  entries; `database_seeder.go` itself is created on first use when missing)
- `// hex:web-provider` in `app/provider/web.go` (fields on the web
  provider's literal, written by `hex make frontend`)
- `// hex:lua-modules` in `app/lua/catalog.go` (`hex make lua` app entries;
  framework modules arrive from `framework.ReadOnly()` and are filtered
  rather than commented out)

- `<!-- hex:auth-forms -->` in `web/views/pages/home.gotmpl` and
  `// hex:auth-forms` in `web/views/pages/home.pug`/`.jade` — where the
  frontend template renders the marker and `hex make auth` /
  `hex make frontend` insert the CSRF login/logout forms (`csrfField`)
  above it when session auth/CSRF is configured

`// hex:repl` in `app/provider/repl_bindings.go` is **reserved**, not
wired: no generator writes above it yet, so consumer apps add Lua module
bindings (`require("name")`) there by hand. REPL UI hooks are separate
hand-authored `app/repl/*.{lua,tl,fnl}` scripts embedded via a small
package at `app/repl` and passed with `provider.WithHooks` — also not
generated. Do not list `// hex:repl` as a generator target until one
writes to it.

Rules:

- The marker must be the **first non-whitespace token on its own line**.
  Go docstrings do not qualify — a marker mentioned in prose is not a
  marker.
- `Service.WireMarker` matches bare marker lines only and preserves the
  line's indentation on the inserted code.
- Wiring is **idempotent**: re-running a generator must not insert a
  duplicate. If you change `WireMarker`, verify this property explicitly.
- If a marker is missing from the target file, the generator reports it
  and tells the user to wire manually — it never guesses a location.
- `Service.WireBefore` inserts above a bare **code line** anchor instead of
  a marker comment. Use it only when registration order is a hard
  requirement rather than a convention — e.g. `hex make frontend` puts
  `provider.Disk(),` above `provider.Web(),` because the web provider
  resolves that disk during its own `Register`, and `// hex:providers`
  sits at the end of the list.
- When editing scaffolder templates, keep each marker on its own line,
  unindented from the pattern the generator expects. When editing a
  scaffolded app (including `examples/swapi`), never delete the markers —
  they are the generator's insertion contract.

`hex make docs` wires no Go marker: its output is non-Go source. It appends one
managed block to `justfile`, identified by the `# hex:docs recipes` line, and
merges ignore lines into `.gitignore`. Both are presence-checked, so a rerun is
a no-op rather than a duplicate; deleting the block lets the generator add it
again. A justfile that already defines one of the block's recipes is refused
before any docs file is written; the scan reads the project's own justfile, so
a recipe imported from another justfile is left for `just` to report.
