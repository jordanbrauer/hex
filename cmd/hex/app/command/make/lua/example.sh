# Scaffold payment/lua with the greet example and embedded docs
hex make lua payment

# Also scaffold payment/lua/provider and wire it into app/boot.go
hex make lua payment --provider

# Preview the files, catalogue entry, and marker wiring without touching disk
hex make lua payment --provider --dry-run

# Machine-readable output for tooling / agents
hex make lua payment --provider --dry-run --format json

# Then, from the project root, regenerate this app's own Teal stubs
myapp gen lua
