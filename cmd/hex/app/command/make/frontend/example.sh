# Add the default frontend (tailwind, alpine + htmx, go templates, vitest)
hex make frontend

# TypeScript + Vite build variant
hex make frontend --ts

# Into another directory
hex make frontend --dir=./apps/docs
