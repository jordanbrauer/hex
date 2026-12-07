The site-wide context passed to site-scoped hooks.

`info` is the `site_info` record. `entries` holds one `entry_summary` per
published page: empty for `build.before`, the ordered corpus after
`site.entries` for `build.after` and `search.document`. The table is read-only
by convention — `site.entries` reorders the corpus by returning its slug
strings.
