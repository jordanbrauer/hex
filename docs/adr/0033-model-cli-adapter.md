# ADR 0033 — Model CLI Cobra projection

- **Status:** Accepted
- **Packages:** `hex/model/cli`, `hex/model/internal/clifield`
- **Related:** ADR-0029, ADR-0007, doc-13

## Decision

Hex adopted a package-only Cobra CLI projection over model actions in
`hex/model/cli` (package `modelcli`), with a shared internal `clifield`
reflection helper. It programmatically builds Cobra command groups and action
subcommands from the cached `ModelSchema` and `Action` catalog and invokes the
shared `model.Dispatcher` directly, so model core stays Cobra-free and no action
logic is duplicated.

- **Construction and selection.** `modelcli.New(catalog, Options)` builds an
  immutable command tree in model registration order. Options cover an optional
  shared dispatcher, model/action selection (`Models`, `Actions`), top-level
  command group names (`GroupNames`), and action subcommand names
  (`ActionNames`). Each model becomes one command group named after its
  collection (for example `widgets`) with one subcommand per enabled action:
  default `index`, `show`, `store`, `update`, `destroy` plus custom actions.
  Disabled and unselected actions are absent; unknown, disabled, unselected,
  duplicate, or invalid selections and name overrides fail at construction.
- **Flags, arguments, and command metadata.** Command usage and help derive from
  cached model/action metadata plus the settled `cli` surface tags (default
  snake_case, `cli:"-"` hidden) through `clifield.ReflectStruct`. `index`
  exposes `--limit` and `--offset`; `show`, `update`, and `destroy` take the
  primary ID as a required positional argument under its CLI name; `store` and
  `update` expose writable visible model fields as flags (the primary ID is
  included for `store` and excluded from `update` flags); custom struct inputs
  become flags; custom scalar, slice, time, or bytes inputs become a single
  positional `value` argument; empty struct inputs take no flags or arguments.
  Readonly, transient, relation, and `cli:"-"` fields stay out of writable
  commands. Flag types accept strings, booleans, signed/unsigned integers,
  floats, `time.Time` (RFC 3339), `[]byte` (base64), slices of scalar values,
  and nullable pointers.
- **Dispatch, output, and errors.** Handlers bind flags and positional
  arguments into the action's typed input and call `model.Dispatcher.Invoke`, so
  validation, policy, hooks, transactions, interceptors, and typed model errors
  stay in model core. Bind failures and encode/write failures carry
  model/action context; dispatcher errors propagate unchanged with model/action
  and field context. Successful outputs are JSON encoded to
  `cmd.OutOrStdout()` using CLI surface names and visibility — hidden and
  relation-projected fields follow the same model surface rules, generic
  `json`/`yaml`/`toml` tags are never consulted, and cyclic pointer values
  return an error instead of recursing forever.
- **Mounting and coexistence.** `Adapter.Mount(root)` adds the generated command
  groups to an existing Cobra root and refuses to replace an existing command
  name, leaving hand-written Cobra commands and `.hex/command` Lua plugins
  untouched. `modelcli.Mount(root, catalog, opts)` wraps construction and
  mounting for app/command/root.go wiring, where the application resolves the
  `*model.Catalog` from the container (for example the `models` binding from
  `hex/model/provider`) after bootstrap. The adapter ships without a provider or
  config file; manual and plugin commands with distinct names coexist in either
  mounting order.

## Context

ADR-0029 and doc-13 made model actions the shared operation catalog and defined
CLI as another projection over the same dispatcher. The existing Cobra command
tree and `lua/plugin` discovery already own application command building and
repo-local plugins, so generated model commands need to compose with them
rather than replace them. Building commands from cached schema/action metadata
keeps the CLI surface aligned with `cli` tags, visibility, action selection,
and validation without reimplementing dispatch. Keeping the adapter free of
`hex/cli`, `hex/lua/plugin`, and provider imports preserves the repository
architecture boundaries; applications wire the adapter in their own command
root.

## Consequences

- Model CRUD and custom actions become Cobra subcommands with help, flags,
  positional arguments, JSON output, and contextual errors, executed through the
  shared dispatcher with consistent validation, hooks, transactions, policy, and
  error taxonomy.
- Hidden fields and generic serialization tags never leak through CLI output or
  writable flags; naming follows the settled `cli` surface contract.
- `hex/model` remains transport-free and `hex/model/cli` imports only model, its
  `clifield` helper, and Cobra/pflag; architecture fitness checks pass without
  path-specific exceptions.
- Applications retain full control of command wiring and can hand-write or
  plugin other commands alongside model commands; colliding names fail before
  any command is added.
