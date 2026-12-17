# hex/bdd wraps gobdd

## Decision

`hex/bdd` wrapped github.com/go-bdd/gobdd — a BDD test runner for Go that reads standard Gherkin `.feature` files and matches step definitions to expressions. Same pattern as our other wraps (cron, log, web, casbin, gotext, gobdd): type aliases for the upstream types, hex-owned constructors, and direct `fs.FS` feature loading so consumers can ship feature files inside binaries.

## Scope

- Type aliases: `Suite`, `SuiteOptions`, `Context`, `TestingT`, `StepTest`.
- Option re-exports so consumers do not need to import gobdd directly for typical usage: `RunInParallel`, `WithFeaturesPath`, `WithFeaturesFS`, `WithTags`, `WithIgnoredTags`, `WithBefore/After Scenario/Step`.
- Constructors: `NewSuite(t, opts...)` for the standard on-disk shape, and `NewSuiteFS(t, fs, glob, opts...)` for consumers who `//go:embed` feature files. `WithFeaturesFS` was re-exported so `NewSuite` consumers can hand gobdd an `fs.FS` directly too.
- Feature files were read directly from the caller's `fs.FS`: `NewSuiteFS` passed the filesystem and glob to gobdd's `WithFeaturesFS` source. Nothing was materialised into a temp directory. Each match kept its full path, so nested globs with colliding leaf names all ran.
- gobdd's fs source silently yielded zero features when a pattern matched nothing, so `NewSuiteFS` validated with `fs.Glob` first and failed the test with `Fatalf` on an unmatched glob.

## Context

The original FS variant materialised features into a `t.TempDir()` because gobdd's feature loader was filesystem-path oriented and its `featureSource` interface was unexported. That bridge flattened paths to `filepath.Base`, silently overwriting colliding leaf names for nested globs such as `features/*/*.feature`. gobdd v1.1.4 exported `WithFeaturesFS(fs fs.FS, patterns ...string)`, so the bridge was no longer required; TASK-93 (raised by TASK-83) moved hex to the fs source.

## Consequences

- `NewSuiteFS` needs only gobdd's `TestingT` surface; the extra `TempDir` method from the temp-directory bridge was no longer required.
- Nested globs preserve each file's path, including duplicate leaf names in separate directories.
- The explicit no-match `Fatalf` stayed hex-side; it can be dropped if a later gobdd release reports unmatched globs itself.

## Meta note

hex itself does not adopt gobdd for its own tests. Its own tests remain standard `go test`. hex/bdd is a library hex applications may choose to use — same relationship as hex/lua (framework ships the runtime, consumers use it or not).
