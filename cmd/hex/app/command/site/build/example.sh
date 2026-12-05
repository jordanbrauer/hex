# Build ./content into ./dist
hex site build

# Build a docs tree to a custom output directory
hex site build ./docs --out public --title "hex docs"
