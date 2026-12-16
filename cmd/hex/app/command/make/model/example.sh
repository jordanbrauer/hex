# Generate domain/widget, raw SQL migrations, catalog wiring, and a SQLite adapter
hex make model widget --field name:string:required --field price_cents:int --adapter sqlite

# Nullable fields, validation rules, and a custom table name
hex make model article --field title:string:required --field body:string? --table articles

# Relations: belongs_to/foreign key and many_to_many pivot
hex make model post --field title:string:required \
  --relation author:belongs_to:Author \
  --relation tags:many_to_many:Tag \
  --adapter postgres

# Skip migrations and preview the generated files without touching disk
hex make model widget --field name:string --migration=false --dry-run

# Machine-readable output for tooling / agents
hex make model widget --field name:string --adapter sqlite --dry-run --format json
