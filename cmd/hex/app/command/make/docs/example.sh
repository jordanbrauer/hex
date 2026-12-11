# Scaffold the starter docs source into docs/wiki and wire the docs recipes
hex make docs

# Set the site title written to docs/wiki/content/site.toml
hex make docs --title "Acme Docs"

# Preview what would be written without touching the project
hex make docs --dry-run

# Re-run over an existing docs tree
hex make docs --force
