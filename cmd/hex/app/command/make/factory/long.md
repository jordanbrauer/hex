Generate a typed model factory at `database/factories/<snake>_factory.go`.

The factory is app-owned Go code, not a framework runtime package. It imports
`github.com/brianvoe/gofakeit/v7` for seeded fake defaults and the domain
package's `Repository` port for persistence:

  Definition()    generated field defaults from the seeded gofakeit.Faker
  State(...)      fluent mutators overriding fields after Definition
  Count(n)        fluent batch size (default 1)
  Make()          unpersisted values, filling empty string IDs and timestamps
  Create(ctx)     persist through Repository.Create or an injected create func

The model is inferred from the factory name (`widget` -> `domain/widget`) or
supplied with `--model=<model>`. Fields are read from the generated model
struct's tags: primary keys and readonly timestamps are filled by Make, and
`oneof` validation values become deterministic fake choices. Fields with
unsupported types stay zero for you to fill.

Run `go mod tidy` after the first factory in a project so gofakeit is recorded
in go.mod/go.sum.
