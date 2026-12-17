Create a page object table bound to the bound driver.

`path` is the URL path `page:visit()` navigates to; `root` is an optional CSS
selector that scopes the page's `find` and browser-only selector operations. A
blank `root` searches the whole document.

The returned `page` table carries the portable page methods (`visit`,
`component`, `find`, `fill`, `submit`, `submit_form`, `see`, `not_see`,
`current_path`, `status`, `body`, plus the HTTP `header`) and the
capability-gated browser methods. It is a plain Lua table: add custom methods
with ordinary assignment (`function page:create(...)`), compose actions from
`features/actions/*` modules, and return `self` for chaining.

Returns `(page, nil)` on success or `(nil, errTable)` when no driver is
configured or an argument has the wrong type.
