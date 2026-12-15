# Add the default frontend (tailwind, alpine + htmx, go templates, vitest)
hex make frontend

# TypeScript + Vite build variant
hex make frontend --ts

# Into another directory
hex make frontend --dir=./apps/docs

# Pug/Jade views with the FS-aware compiler wired into the view provider
hex make frontend --templating jade --ts
