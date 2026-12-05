# Serve ./content on :8080
hex site serve

# Serve a docs tree from another directory on a custom port
hex site serve ./docs --addr :4000 --title "hex docs"

# Develop a theme without asset hashing or caching
hex site serve ./docs --dev

# Rebuild while editing content (keeps asset hashing/caching on)
hex site serve ./docs --watch

# Expose the site's read-only MCP tools at /mcp
hex site serve ./docs --mcp
