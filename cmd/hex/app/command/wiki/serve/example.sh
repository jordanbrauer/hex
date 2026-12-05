# Serve ./content on :8080
hex wiki serve

# Serve a docs tree from another directory on a custom port
hex wiki serve ./docs --addr :4000 --title "hex docs"

# Develop a theme without asset hashing or caching
hex wiki serve ./docs --dev
