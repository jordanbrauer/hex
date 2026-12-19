---
title: CSRF
summary: "Laravel-hybrid CSRF protection for cookie-authenticated requests: session-bound canonical tokens, hidden _csrf and X-CSRF-Token inputs, optional __Host-XSRF-TOKEN/X-XSRF-TOKEN support, safe/bearer exemptions, rotation, and canonical csrf.invalid errors."
aliases: [csrf, hex/web/csrf, csrf token, xsrf, X-CSRF-Token, X-XSRF-TOKEN, __Host-XSRF-TOKEN, csrf.invalid, 419]
tags: [reference, security, web]
verified_until: 2027-06-18
infobox:
  package: "`hex/web/csrf`"
  requires: "`hex/session/http`"
  config: "middleware `Options`; `web.ErrorMapping` for 403/419"
  related: "[[Session]], [[HTTP server]], [[Errors]], [[Store server-side sessions]]"
---

# CSRF

`hex/web/csrf` protects cookie-authenticated mutating requests on
[[HTTP server|hex/web]]. The canonical token is a crypto-random value stored
in the server-side [[Session]] carried by `hex/session/http`. The package
follows the Laravel hybrid model: use the token in a meta tag or `X-CSRF-Token`
header, or enable the optional JS-readable `__Host-XSRF-TOKEN` cookie and send
it back as `X-XSRF-TOKEN`.

The session token is the only trusted source. Cookie-only values are never
accepted, every candidate is compared in constant time against the session
token, and failures return canonical `csrf.invalid` errors without echoing the
token.

## When to use it

- Any HTML or SPA flow that authenticates with the session cookie and mutates
  state: login, logout, profile changes, form posts, HTMX/fetch mutations.
- Any route guarded by cookie auth where a cross-site form could trigger a
  state change.

Do not use CSRF for server-to-server bearer-token APIs (they are exempt), and
do not rely on it as authentication. It complements session auth and the
security headers/CORS stack; it does not replace `hex/auth`.

## Middleware order

Install the session middleware before CSRF so the canonical token is available:

```text
panic recovery → request ID/logger → security headers → CORS/preflight
    → session load → auth guard (when present) → CSRF → authz → handler
```

`GET`, `HEAD`, `OPTIONS`, and `TRACE` are exempt, so CORS preflight requests
short-circuit before session/auth/CSRF. Mutating requests with a non-empty
`Authorization: Bearer` header are exempt by default **when no session is
active**; if a session cookie is active, the request must still present a CSRF
token so cookie auth is never accepted without CSRF. The bearer guard must
still reject missing or invalid bearer credentials rather than falling back to
cookie auth. Applications with dedicated bearer-only routes can supply
`Options.IsBearer` to classify them explicitly.

```go
sessionMW, err := sessionhttp.New(sessionhttp.Options{Manager: manager})
if err != nil {
	return err
}

csrfMW, err := csrf.New(csrf.Options{
	XSRFCookie: true, // optional axios-style cookie
})
if err != nil {
	return err
}

srv := web.New(web.Options{
	ErrorMapping: csrf.ErrorMapping(csrf.StatusPageExpired), // 403 default; 419 Page Expired optional
})
srv.Echo().Use(sessionMW.Handler(), csrfMW.Handler())
```

The middleware itself returns `csrf.ErrInvalid` (code `csrf.invalid`, kind
`forbidden`). Without a mapping the shared HTTP boundary renders 403; use
`csrf.ErrorMapping(419)` to render Laravel's 419 "Page Expired" status through
the normal `web.ErrorMapping` path.

## Tokens and view helpers

| Symbol | Signature | Notes |
|---|---|---|
| `Token` | `func Token(c *echo.Context) (string, error)` | Returns the session-bound token, creating the session/token when needed. |
| `Field` | `func Field(c *echo.Context) (template.HTML, error)` | Returns `<input type="hidden" name="_csrf" value="…">` for HTML forms. |
| `Rotate` | `func Rotate(c *echo.Context) (string, error)` | Generates and stores a fresh token for the active session. |
| `Clear` | `func Clear(c *echo.Context) error` | Removes the session token and expires the optional XSRF cookie. |
| `GenerateToken` | `func GenerateToken() (string, error)` | Fresh 32-byte crypto-random token (43 base64url chars). |
| `ErrorMapping` | `func ErrorMapping(status int) map[errors.Code]web.ErrorMapping` | Maps `csrf.invalid` to 403 (default) or 419 "Page Expired". |

`hex/view/provider` injects request-scoped `csrfToken` and `csrfField`
template funcs for both Go `html/template` (`.gotmpl`) and Pug/Jade templates.
They resolve against the active render's Echo context: `csrfToken` returns the
canonical session token and `csrfField` renders the escaped hidden `_csrf`
input. Both are inert — empty token, no field markup, no cookies — when no
session middleware is installed, so templates in apps without auth still
render safely.

Use `csrfToken` in a meta tag and `csrfField` inside every mutating form:

```html
<meta name="csrf-token" content="{{ csrfToken }}">
<form method="post">
  {{ csrfField }}
  ...
</form>
```

Pug uses the same funcs with call syntax:

```pug
meta(name="csrf-token" content=csrfToken())
form(method="post" action="/logout")
  != csrfField()
```

Client code sends `X-CSRF-Token: <token>` on fetch/HTMX mutations. When
`Options.XSRFCookie` is enabled, the middleware sets a JS-readable
`__Host-XSRF-TOKEN` cookie (`Secure`, `Path=/`, `HttpOnly=false`, SameSite
matching the session cookie). Axios-style clients read it and send
`X-XSRF-TOKEN`; the header is accepted only when its value equals the canonical
session token. The cookie alone is never accepted.

### Generated frontend wiring

`hex init --auth --frontend js|ts`, `hex make auth` on a frontend app, and
`hex make frontend` on a session-auth app emit the hybrid wiring into the
generated app:

- `web/views/layouts/main.gotmpl` includes
  `<meta name="csrf-token" content="{{ csrfToken }}">`; the Pug layout uses
  `meta(name="csrf-token" content=csrfToken())`. The meta tag is present in
  no-auth frontends too and renders an empty value.
- The generated home page logs in and out through `POST /login` and
  `POST /logout` forms, each carrying `{{ csrfField }}` / `!= csrfField()`
  (the Pug form uses the same helper). The forms are inserted above the
  `<!-- hex:auth-forms -->` (or `// hex:auth-forms`) marker when session
  auth/CSRF is present.
- The JS entry loads `web/resources/js/csrf.js` before `app.js`; the TS entry
  imports `installCSRF` from `web/resources/js/csrf.ts`. The helpers are
  exported as `HexCSRF` in JS and named exports in TS:
  - `csrfToken()` reads the meta tag at runtime and `csrfFetch`/`apiFetch`
    sends `X-CSRF-Token` on mutating requests (never on safe methods or
    `Authorization: Bearer` requests).
  - `installCSRF()`/`installHTMXCSRF()` hooks HTMX's `htmx:configRequest`
    event and adds `X-CSRF-Token` to mutating request headers.
  - `xsrfHeaders()`/`xsrfToken()` read the optional `__Host-XSRF-TOKEN`
    cookie and add `X-XSRF-TOKEN` for axios-style clients; the fetch wrapper
    falls back to that header when no meta token exists.
  Tokens are read at runtime and never embedded in static assets or logged.
  Without auth/CSRF the empty meta tag and absent cookie make the helpers safe
  no-ops.

## Accepted inputs and exemptions

On mutating methods (`POST`, `PUT`, `PATCH`, `DELETE`, and other unsafe
methods), the middleware accepts a matching token from any of:

- `X-CSRF-Token` header;
- hidden `_csrf` form field (URL-encoded or multipart form);
- `X-XSRF-TOKEN` header (always compared to the canonical session token).

The request needs an active session containing the canonical token. A missing
session, empty token, wrong value, cross-session token, or cookie-only value
fails with `csrf.invalid`.

Exemptions:

- Safe methods `GET`, `HEAD`, `OPTIONS`, `TRACE`.
- Requests with a non-empty `Authorization: Bearer` header and no active
  session by default. Set `Options.IsBearer` to classify configured
  bearer-auth routes explicitly; an active session still requires a CSRF token
  under the default rule.
- Requests matched by `Options.Exempt` (for example signed webhook routes that
  authenticate themselves).

Login and logout handlers are not special-cased: a cookie-authenticated `POST
/login` or `POST /logout` must present a valid token.

## Rotation and logout

`sessionhttp.Regenerate` rotates the session ID on login/privilege changes.
The CSRF middleware registers request-scoped session hooks, so the canonical
token rotates immediately when the session rotates (before the handler commits
a redirect) and old tokens are rejected. `Rotate` remains available when a
handler wants an explicit rotation; calling it twice in one request is safe.

`sessionhttp.Logout` destroys the session; the same hooks remove the CSRF token
and expire the optional XSRF cookie immediately. A stale XSRF cookie presented
without an active session (for example after an auth guard clears an expired
session before CSRF runs) is expired before the handler responds. Logout
handlers that write a response themselves can also call `csrf.Clear` directly.

## Options

| Field | Default | Meaning |
|---|---|---|
| `XSRFCookie` | `false` | Enable the JS-readable XSRF cookie mirroring the canonical token. |
| `XSRFCookieName` | `__Host-XSRF-TOKEN` | Cookie name; validated as a cookie name. |
| `Exempt` | `nil` | Optional predicate skipping CSRF for matching requests. |
| `IsBearer` | `nil` | Optional bearer classifier; nil checks for a non-empty `Authorization: Bearer` header with no active session. |

## Errors

| Error | Code | Kind | When |
|---|---|---|---|
| `ErrInvalid` | `csrf.invalid` | `forbidden` | Missing, wrong, cross-session, or cookie-only token. Public message is generic and never contains a token. |
| `ErrInvalidConfig` | `csrf.invalid_config` | `invalid_argument` | Invalid XSRF cookie name. |
| `ErrRandom` | `csrf.random_failed` | `internal` | `crypto/rand` failed while generating a token. |

No error, log field, or HTTP problem response includes a submitted or canonical
token. The token is stored in the session under `SessionKey` (`_csrf_token`),
so session payload size bounds from [[Session]] still apply.

## Security notes

- Tokens carry 256 bits of randomness from `crypto/rand` and are compared with
  `crypto/subtle.ConstantTimeCompare`.
- The XSRF cookie is a transport convenience only; header/form values are
  always verified against the server-side session token.
- Keep session cookies `HttpOnly`, `Secure`, and `SameSite=Lax` for same-origin
  apps. Cross-origin cookie SPAs require `SameSite=None; Secure`, explicit-origin
  CORS with credentials (never wildcard), and the CSRF header.
- Do not expose tokens in URLs, query strings, error messages, or logs.

See [[HTTP server]] for security headers/CORS/middleware order, [[Session]] for
the session cookie adapter and stores, [[Store server-side sessions]] for a
walkthrough, and [[Threat model and security checklist]] for residual risks and
the security checklist.
