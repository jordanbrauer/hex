Generate a code-first model package, raw SQL migration pair, model catalog
registration, and optional SQL adapter using the hexagonal layout.

Files:

- `domain/<name>/<name>.go` — a model struct with `model:"primary"` on `ID`,
  `db` column tags, `validate` rules, relation tags, and readonly timestamps.
- `domain/<name>/repository.go` — the `Repository` persistence port
  (`Query(ctx) model.Query[T]`, `Create`, `Update`, `Delete`) and
  `ErrNotFound`. Read inputs stay primitive on actions; `Query[T]` is the
  repository/adapter read contract.
- `database/migrations/<timestamp>_create_<table>.{up,down}.sql` — standalone,
  hand-editable raw SQL with columns, primary key, timestamps, and foreign
  keys/pivot tables for relations. Skip with `--migration=false`.
- `app/provider/models.go` — the application model catalog provider, created
  on first use or updated above the `// hex:models` marker, and registered in
  `app/boot.go` above `// hex:providers`. The generated `model.Define[T]()`
  needs no descriptor.
- `infrastructure/<dialect>/<name>_repository.go` — optional SQL adapter,
  requested with `--adapter sqlite|postgres`. It implements the domain port:
  reads delegate to `hex/model/sql` (`modelsql`) with filters, sorts, paging,
  counts, and relation includes; writes use goqu and the model's `db` tags; and
  the adapter implements `model.Transactor` so action writes and reads share
  one SQL transaction. No adapter is generated in the domain.

Declare fields with repeatable `--field name:type[:rules]` flags. Types are
`string`, `int`, `int64`, `float64`, `bool`, `time`, and `bytes`; append `?`
for a nullable pointer (except bytes). Rules use the model `validate` tag
grammar, for example `--field email:string:required,email`.

Declare relations with repeatable `--relation field:kind[:target[:pivot]]`
flags, where kind is `belongs_to`, `has_many`, or `many_to_many`. Targets are
model type names in sibling `domain/<target>/` packages; `belongs_to` adds a
foreign-key field and column, and `many_to_many` adds a pivot table (singular
alphabetical name by default, or an explicit pivot).

Names follow `hex/str` inflection: the package is the lower-case model name,
the type is PascalCase, tables are plural snake_case, and foreign keys are
singular snake_case `_id`. Use `--table` to override the table name, and
`--dialect sqlite|postgres` to choose migration SQL when no adapter dialect is
given.

Before writing anything the command preflights target file conflicts and every
marker wiring; a run that cannot parse or wire leaves the project untouched.
`--dry-run` previews files and wiring, `--force` overwrites generated files
(never existing catalog entries), and `--format json` emits machine-readable
actions.
