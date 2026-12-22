Generate a database seeder at `database/seeders/<snake>_seeder.go`.

The seeder is an app-owned type with `Run(ctx context.Context, deps Deps)
error`. Write seed data through domain repositories and the factories under
`database/factories` rather than raw SQL.

On first use the command creates `database/seeders/database_seeder.go` if it
does not exist. Later runs register the new seeder's `Run` call above the
`// hex:seeders` marker in `DatabaseSeeder`; the generated app's `seed` command
calls `DatabaseSeeder` after migrations. No provider seeds automatically on
boot.
