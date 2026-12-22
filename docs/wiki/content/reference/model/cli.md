---
title: Model CLI projection
summary: "The package-only Cobra CLI projection over model actions: generated collection command groups, action subcommands with cli-tag-driven flags and positional arguments, JSON output, and coexistence with hand-written commands and Lua plugins."
aliases: [model cli, hex/model/cli, model cli adapter, model cobra, model commands]
tags: [reference, model, cli]
verified_until: 2027-06-08
infobox:
  package: "`hex/model/cli`"
  related: "[[Model]], [[CLI]], [[Lua plugins]], [[Model HTTP and OpenAPI]], [[Model MCP projection]]"
---

# Model CLI projection

`hex/model/cli` (package `modelcli`) projects model actions onto Cobra command
groups. It builds an immutable command tree from the cached `ModelSchema` and
`Action` catalog: each model becomes one top-level command group named after
its collection (for example `widgets`) with one subcommand per enabled action —
the default `index`, `show`, `store`, `update`, `destroy` plus custom actions.
Flags and positional arguments derive from model/action metadata and the
`cli` surface tags (defaulting to snake_case); handlers bind inputs and invoke
the shared `model.Dispatcher` directly (ADR-0033,
`docs/adr/0033-model-cli-adapter.md`).

Model core never imports Cobra; this adapter imports only `hex/model`,
`hex/model/internal/clifield`, and Cobra/pflag. Validation, policy, hooks,
transactions, and typed errors stay in model core.

## When to use it

- You want a model's CRUD and custom actions available from your application's
  Cobra binary without hand-writing commands or duplicating dispatch.
- You want generated model commands to coexist with hand-written Cobra commands
  and `.hex/command` Lua plugins.
- You want CLI-tagged field names, hidden (`cli:"-"`) fields, and JSON output
  that follows the model surface rules rather than generic `json` tags.

Do not use it for rich interactive UX or non-model commands — hand-write those
with Cobra through `hex/cli` as usual. Do not use it from `hex` itself; model
commands belong to the application binary.

## Construction and mounting

```go
func Root(app *hex.App) *cobra.Command {
	root := cli.Root(cli.RootOptions{
		Name:  "widgets",
		Short: "widgets model example",
		App:   app,
	})

	catalog, err := container.Make[*model.Catalog](app, "models")
	if err == nil {
		_ = modelcli.Mount(root, catalog, modelcli.Options{
			Models: []string{"Widget"},
		})
	}

	root.AddCommand(replprovider.Command(app))
	root.AddCommand(luaprovider.RunCommand(app))
	root.AddCommand(webprovider.ServeCommand())

	return root
}
```

`replprovider.Command(app)` mounts the first-class `hex/repl` console; `run`
still comes from `hex/lua/provider` (`luaprovider.RunCommand`). See [[REPL]] and
[[Providers]].

`modelcli.New(catalog, opts)` builds the command tree; `Adapter.Mount(root)`
adds its groups to an existing Cobra root; the package-level
`modelcli.Mount(root, catalog, opts)` wraps both for `app/command/root.go`
wiring. Applications resolve the `*model.Catalog` after Bootstrap (for example
the `"models"` binding from `hex/model/provider`).

Handlers dispatch with `cmd.Context()`, so model authorization sees whatever
Principal and Authorizer the application installs on the Cobra context. Trusted
CLI model commands normally run with `auth.System()` via
`root.ExecuteContext(auth.WithPrincipal(ctx, auth.System()))`; a command acting
for a user can supply that user's principal instead. Without a principal, authz
policies see anonymous and deny (401). Authz denials bubble unchanged as
`*model.Error` with canonical `forbidden`/`unauthorized` metadata. See
[[Model authorization]].

| Option | Default | Meaning |
|---|---|---|
| `Dispatcher` | default over the catalog | Shared `*model.Dispatcher` to call. |
| `Models` | every registered model | Restrict which model names are exposed. |
| `Actions` | every enabled action | Map of model name to whitelisted action names. |
| `GroupNames` | model collection name | Map of model name to top-level command group name. |
| `ActionNames` | action name | Map of model name to action-name override map. |

`New` fails fast on a nil catalog, unknown or disabled model/action selections,
duplicate or invalid command names, and inputs that cannot be represented as CLI
flags. `Adapter.Groups()`, `Adapter.Group(modelName)`, and
`Adapter.Command(modelName, actionName)` inspect the built tree by original
names even after overrides.

`Adapter.Mount(root)` refuses to replace an existing command name: it checks
every generated group name before adding any command, leaving hand-written Cobra
commands and `.hex/command` Lua plugins untouched. A colliding name fails before
anything is added; manual and plugin commands with distinct names coexist in
either mounting order.

## Commands, flags, and arguments

Each model becomes a command group named by its collection (`widgets`) with the
enabled action subcommands (`index`, `show`, `store`, `update`, `destroy`, and
custom actions unless renamed).

| Action | Arguments and flags | Result |
|---|---|---|
| `index` | `--limit`, `--offset`, repeatable `--filter name=value`, repeatable `--sort name` (prefix `-` for descending), repeatable `--include relation`. | JSON `Page` object with `items`, `total`, `limit`, `offset`. |
| `show` | Required positional primary ID (under its `cli` name) plus repeatable `--include relation`. | JSON object. |
| `store` | One flag per writable visible model field (including the primary ID). | JSON object. |
| `update` | Required positional primary ID plus one flag per writable visible model field (primary excluded from flags). | JSON object. |
| `destroy` | Required positional primary ID. | JSON result. |
| custom action | Struct input → one flag per visible `cli` field; scalar/slice/time/bytes input → one required positional `value`; empty struct input → no flags or arguments. | JSON output. |

Flag and argument names derive from `cli` surface tags (defaulting to
snake_case): `cli:"name"` renames, `cli:"-"` hides. Readonly, transient,
relation, and `cli:"-"` fields are never writable flags. Flag types accept
strings, booleans, signed/unsigned integers, floats, `time.Time` (RFC 3339),
`[]byte` (base64), slices of scalar values, and nullable pointers. Positional
IDs and scalar arguments parse to the action input type; conversion failures
carry model/action context. Filter keys and sort names must be allowlisted by a
`query` struct tag, filter values parse to the field type, and includes must be
declared relations; invalid names fail with model/action context. JSON output
for a model struct uses `Page`'s `items`/`total`/`limit`/`offset` envelope for
index and the model object for show, store, update, and custom actions.

Handlers bind flags/arguments into the action's typed input and call
`model.Dispatcher.Invoke`; successful outputs are JSON encoded to
`cmd.OutOrStdout()` using `cli` surface names and visibility — never generic
`json`/`yaml`/`toml` tags. Cyclic pointer values return an error instead of
recursing forever. Dispatcher errors propagate unchanged as `*model.Error`
with canonical code/kind/message/fields/attrs and model/action context
(`errors.CodeOf`, `errors.EnvelopeOf`, and `errors.As` still work on the
bubbled error), so the application's root command error handling renders them
consistently. The cross-projection suite verifies this context matches HTTP,
Lua, and MCP.

Example generated shape (for the `Widget` model with `publish`):

```text
widgets index [--limit N] [--offset N] [--filter key=value] [--sort -name] [--include relation]
widgets show <id> [--include relation]
widgets store --id w1 --name Sprocket --price_cents 1200 --status draft
widgets update <id> --name Gear --price_cents 1500 --status published
widgets destroy <id>
widgets publish --widget_ids w1 --channel email
```

Command metadata (usage, short/long help, flag descriptions) is derived from
cached model/action metadata and `cli` field names.

## Coexistence with manual commands and plugins

Generated model commands compose with the rest of the app command tree:

- Hand-written Cobra commands built with `hex/cli`/`cobra` keep working; model
  groups are added alongside them without replacing names.
- Repo-local `.hex/command/` Lua plugins mounted by `hex/lua/plugin` keep
  working; conflicting names are rejected by the plugin discovery/root rules or
  by `Adapter.Mount` before model commands are added.
- The projection is package-only with no provider or config file; the
  application owns the wiring in `app/command/root.go`.

Manual Cobra commands remain fully supported and are the escape hatch for
non-model or hand-shaped commands. Model CLI commands are projections of the
same action dispatcher, not a separate implementation of CRUD.

## Failure modes

| Situation | Result |
|---|---|
| Nil catalog | `modelcli: nil catalog` at construction. |
| Unknown/disabled model or action selection | Construction error naming the model/action. |
| Invalid group/action name (empty, leading `-`, unsupported character) | Construction error. |
| Duplicate generated group/action name | Construction error naming both. |
| Input type cannot be represented as CLI flags | Construction error naming the model/action/flag. |
| Mount on nil root | `modelcli: nil root command`. |
| Existing root command has the same group name | Mount error; no groups are added. |
| Flag/argument binding fails | Error with model/action context. |
| Validation / policy / handler / rollback error | Dispatcher `*model.Error` returned unchanged with canonical code/kind/fields/attrs and model/action context; transaction rolled back. |
| Authz denial / unauthenticated caller | Bubbled `*model.Error` with canonical `forbidden` (403) or `unauthorized` (401) and safe auth attrs; no policy internals. |
| Hidden field (`cli:"-"`) | Omitted from flags and output. |
| Cyclic pointer output | Encode error with model/action context. |

## References

- GoDoc: [`hex/model/cli`](https://pkg.go.dev/github.com/jordanbrauer/hex/model/cli)
- ADR-0029 (`docs/adr/0029-model-and-operation-architecture.md`),
  ADR-0033 (`docs/adr/0033-model-cli-adapter.md`), ADR-0007
  (`docs/adr/0007-lua-runtime-only.md`)
- Tests: `model/cli/registration_test.go`, `model/cli/invocation_test.go`,
  `model/cli/coexist_test.go`, `model/cli/architecture_test.go`,
  `examples/parity/cli_test.go`
- Related: [[Model]], [[Model authorization]], [[CLI]], [[Lua plugins]],
  [[Model HTTP and OpenAPI]], [[Model MCP projection]]
