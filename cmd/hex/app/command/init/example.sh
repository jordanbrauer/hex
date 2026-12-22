# Interactive: prompts for module path, binary name, and components
hex init myapp

# Non-interactive with an embedded SQLite database and web server
hex init myapp --db sqlite --web --yes

# Set the compiled binary name independently of the project directory
hex init myapp --bin mycli --yes

# Omit the REPL/run commands and their provider/bindings/config
hex init myapp --repl=false --yes

# Scaffold into the current directory
hex init . --yes

# A batteries-on service: queue, cron, policy, i18n, flags, telemetry, AI
hex init myapp --web --queue memory --cron --policy --i18n \
  --featureflag --telemetry stdout --ai anthropic --yes

# Skip lint/goreleaser scaffolding; add a GitHub Actions release workflow
hex init myapp --lint=false --goreleaser=false --yes
hex init myapp --github --yes

# Frontend with Pug/Jade starter views
hex init myapp --web --frontend ts --templating jade --yes

# Session/password authentication with managed RBAC (SQLite + web implied)
hex init myapp --auth --rbac --yes

# Auth with HTTP Basic backed by config/users.htpasswd (Argon2id)
hex init myapp --auth --guard file --db none --yes
