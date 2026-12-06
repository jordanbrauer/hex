Boot a complete hex application in-process — config, web, search, and
site providers (plus mcp/provider with --mcp) — pointed at a tree of
markdown files, and serve it in the foreground until Ctrl+C.

Content is read from DIR (default "content"). Sections are discovered
from the first-level directories, and every page's title comes from its
frontmatter `title` (falling back to the filename). Wikilinks
([[Page Name]]) resolve across the whole tree; backlinks, tags, the A-Z
lexicon, a /stats report, and fulltext search come for free.

Flags override the generated site config:

  --title    site title (default: site.toml, else the humanized directory name)
  --theme    theme directory (default: site.toml theme, else <dir>/theme,
             else <dir>/../theme)
  --assets   built frontend directory served under /assets/ (default:
             site.toml assets, else <dir>/../public, else <dir>/public)
  --addr     listen address (default ":8080")
  --dev      watch content by default and serve assets uncached (for theme work)
  --watch    rebuild when content changes (default: on with --dev)
  --mcp      expose the site's read-only MCP tools on /mcp

Theme and assets

A content tree carries its own layout when it wants one: site.toml may
set `theme` and `assets`, with paths relative to the content directory
(not the working directory):

  theme = "../theme"
  assets = "../public"

Every input resolves the same way `hex site build` resolves it — one
shared path, so served and exported output cannot disagree: the flag
wins, then the site.toml key, then the conventional sibling layout
(<dir>/theme then <dir>/../theme, <dir>/../public then <dir>/public).
A project with no theme anywhere is an error; a project with no built
frontend is not — without an assets directory the theme's own files are
served and any /assets/ URL the frontend bundle would provide 404s.

Both are resolved once at startup, and --watch does not watch either: it
reloads the markdown content, so editing site.toml or moving the theme
and frontend directories needs a restart. Files inside the resolved
directories are not watched either: a rebuild that rewrites public/
shows up on reload, and theme templates are re-read on the next content
rebuild.

Live rebuilds

Assets are always served revalidating (no-cache) because their URLs are
not content-hashed yet, so theme/CSS edits show up on reload. With --watch
(or --dev, which turns it on unless --watch=false is
passed), the command polls the markdown tree's mtimes and sizes every
500ms. An edit starts a rebuild only after 300ms of quiet, so saving a
handful of files at once coalesces into one rebuild instead of several;
a burst that never goes quiet still rebuilds at least every 2 seconds.

Each rebuild re-renders the site and its search index and atomically
swaps them in behind the running routes, so in-flight requests finish
against the page they started with. Rebuilds log the number of files
changed and the resulting entry count. If a rebuild fails — malformed
frontmatter, for example — the error is logged and the previous site
keeps serving; fixing the file and saving again rebuilds normally.

Watching covers markdown edits, additions, and deletions. Sections (the
generated site config) and the theme/assets layout are resolved at
startup, so adding a new top-level section directory, moving the theme,
or editing site.toml needs a restart.

MCP tools

With --mcp, the command registers hex/mcp's provider in the site kernel
and exposes a streamable-HTTP MCP endpoint at /mcp (the path comes from
the mcp config namespace). The site provider mounts four read-only
tools on it:

  search_wiki     fulltext search, returning matching pages and snippets
  get_entry       one page by slug: title, summary, text, tags, links
  list_sections   the configured sections and their entry counts
  list_tags       every tag with how many pages carry it

Clients connect to http://<host>:<port>/mcp; the startup log prints
the endpoint when it is enabled. Without --mcp the site serves no MCP
endpoint and exposes no tools.
