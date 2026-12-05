Boot a complete hex application in-process — config, web, search, and
wiki providers — pointed at a tree of markdown files, and serve it in
the foreground until Ctrl+C.

Content is read from DIR (default "content"). Sections are discovered
from the first-level directories, and every page's title comes from its
frontmatter `title` (falling back to the filename). Wikilinks
([[Page Name]]) resolve across the whole tree; backlinks, tags, the A-Z
lexicon, and fulltext search come for free.

Flags override the generated site config:

  --title    site title (default: humanized directory name)
  --addr     listen address (default ":8080")
  --dev      disable asset hashing and cache, for theme work
