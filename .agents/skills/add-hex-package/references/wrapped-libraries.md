# Wrapped libraries & dependency policy

Every `hex/<pkg>` that wraps a well-known library is deliberate and
documented in an ADR:

| Package | Wraps | ADR |
|---|---|---|
| `hex/cron` | `robfig/cron` | — |
| `hex/log` | `charmbracelet/log` | — |
| `hex/web`, `hex/auth/http`, `hex/auth/basic`, `hex/session/http`, `hex/web/csrf` | `labstack/echo/v5` | 0006 / 0037 |
| `hex/auth/file` | `golang.org/x/crypto/bcrypt` (htpasswd bcrypt compatibility; new hashes use `hex/hash` Argon2id) | 0037 |
| `hex/lua` | `yuin/gopher-lua` | 0007 |
| `hex/queue` | (bespoke; sqlite backend via `modernc.org/sqlite`) | 0009 |
| `hex/pool` | `alitto/pond` | 0010 |
| `hex/policy` | `casbin/casbin` | 0011 |
| `hex/policy/sql`, `hex/session/sql` | `doug-martin/goqu/v9` (SQL query building; sqlite3/postgres dialects) | 0037 / doc-1 Goqu decision |
| `hex/i18n` | `leonelquinteros/gotext` | 0012 |
| `hex/featureflag` | `thomaspoignant/go-feature-flag` | 0013 |
| `hex/telemetry` | OpenTelemetry SDK | 0014 |
| `hex/bdd` | `go-bdd/gobdd` | 0015 |
| `hex/ai` | `charm.land/fantasy` | 0025 |
| `hex/view` | `yuin/goldmark` (+ highlighting/chroma, `yaml.v3`) | 0028 |
| `hex/content` | `yuin/goldmark` (through `hex/view`; `yaml.v3` for `Unmarshal`) | 0028 |
| `hex/search` | `modernc.org/sqlite` FTS5 (sqlite driver; memory driver is bespoke) | 0020 |
| `hex/mcp` | `mark3labs/mcp-go` | 0021 |
| `hex/site` | `yuin/goldmark` (through `hex/view`) | 0022/0028 |
| `hex/config` | `spf13/viper` + `cuelang.org/go` | 0005 |
| `hex/validate` | `Oudwins/zog` | — |
| `hex/ratelimit` | `golang.org/x/time/rate` (used by `hex/auth/http` login throttle) | 0037 |
| `hex/webtest/browser/chromedp` | `github.com/chromedp/chromedp` (installed Chrome-family browser over CDP; no bundled browser) | 0035 (decision-16) |
| `hex/str` | `github.com/jinzhu/inflection` v1.0.0 (English singular/plural; frozen upstream, stable grammar) | decision-27 (proposed) |
| `hex/view/md` | `yuin/goldmark` (compatibility adapter over `hex/view`) | 0028 |
| `hex/view/jade` | `github.com/jordanbrauer/jade` v0.2.0 (maintained fork of `Joker/jade`) | decision-9 |
| `hex/lua/fennel` | vendored `fennel-1.6.1.lua` | — |

`hex/webtest/browser/chromedp` pins `github.com/chromedp/chromedp` under
ADR-0035 (decision-16) for TASK-97: the browser acceptance tier drives an
installed Chrome/Chromium/Edge/Brave over the Chrome DevTools Protocol and
never bundles or downloads a browser. The dependency is pure Go; the adapter
also imports `github.com/chromedp/cdproto` (chromedp's required protocol
bindings, used for dialog handling), whose own transitive is the protocol's
JSON helper. Browser tests skip cleanly when no browser is installed; CI's
`browser` job verifies Chrome availability and applies the documented
one-retry screenshot-trace policy.

`hex/view/jade` pins `github.com/jordanbrauer/jade` v0.2.0 under decision-9
(TASK-61): the maintained fork replaces `Joker/jade`, whose loop emission was
unusable, and supplies working `each`, FS-aware includes/extends, retained
HTMX/Alpine/Tailwind attributes, and `RuntimeFuncMap()` runtime helpers.

## Wrapper philosophy

- Wrappers stay **thin**. Escape hatches to the underlying type are
  expected (`web.Server.Echo()`, `db.DB()`).
- Do not fork; do not vendor unless the upstream is unmaintained and
  pinned (only `fennel-1.6.1.lua` qualifies today, with a NOTICE.md).
- Type aliases + hex-owned constructors are the preferred binding style
  (see `hex/bdd`, `hex/validate`).

## Dependency policy

- New direct dependencies require justification in the PR description or
  a follow-up ADR.
- Wrapping a well-known library is strongly preferred over hand-rolling.
- Prefer pure-Go libraries. Cgo is acceptable when there's no viable
  alternative (`modernc.org/sqlite` is the go-to over `mattn/go-sqlite3`
  for cross-compilation reasons).
- Deprecated / unmaintained libraries get vendored with a NOTICE.md, not
  imported.
