// Package csrf provides Laravel-hybrid CSRF protection for cookie-authenticated
// mutating HTTP requests on hex/web.
//
// The canonical token is a crypto-random value stored in the server-side
// hex/session session carried by sessionhttp. Tokens are rendered for views
// with Token (meta/JS usage) and Field (a hidden _csrf input), and accepted on
// mutating requests via X-CSRF-Token, the hidden _csrf form field, or an
// optional X-XSRF-TOKEN header. When enabled, a JS-readable __Host-XSRF-TOKEN
// cookie mirrors the session token for axios-style clients; cookie-only values
// are never trusted and every candidate is compared in constant time against
// the session token.
//
// Safe methods (GET, HEAD, OPTIONS, TRACE) and configured bearer-token requests
// are exempt. Login and logout routes remain protected whenever they mutate
// state with cookie authentication. Failures return the canonical csrf.invalid
// error (forbidden kind, mapped to 403 by default; use ErrorMapping to map it
// to 419 Page Expired) and never include a token in errors, logs, or responses.
//
// Example:
//
//	protector, err := csrf.New(csrf.Options{XSRFCookie: true})
//	if err != nil {
//	    return err
//	}
//	srv.Echo().Use(sessionmw.Handler(), protector.Handler())
package csrf

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"html"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/session"
	"github.com/jordanbrauer/hex/session/http"
	"github.com/jordanbrauer/hex/web"
)

const (
	// FieldName is the hidden form field carrying the CSRF token.
	FieldName = "_csrf"

	// HeaderName is the request header carrying the CSRF token.
	HeaderName = "X-CSRF-Token"

	// XSRFHeaderName is the axios/Laravel-style header accepted only when its
	// value equals the canonical session token.
	XSRFHeaderName = "X-XSRF-TOKEN"

	// DefaultXSRFCookieName is the default JS-readable CSRF cookie name.
	DefaultXSRFCookieName = "__Host-XSRF-TOKEN"

	// SessionKey is the session value key holding the canonical CSRF token.
	SessionKey = "_csrf_token"

	// DefaultErrorStatus is the default HTTP status for csrf.invalid.
	DefaultErrorStatus = http.StatusForbidden

	// StatusPageExpired is Laravel's 419 status for an expired/missing CSRF
	// token, available through ErrorMapping.
	StatusPageExpired = 419

	tokenBytes = 32
)

// CodeInvalid is the canonical error code for CSRF validation failures.
const CodeInvalid errors.Code = "csrf.invalid"

// Canonical CSRF errors. The public failure message never carries a token,
// cookie value, or comparison detail.
var (
	// ErrInvalid means a mutating request lacked a valid CSRF token.
	ErrInvalid = errors.Forbidden(CodeInvalid, "invalid or missing CSRF token")

	// ErrInvalidConfig means the CSRF middleware options are invalid.
	ErrInvalidConfig = errors.Invalid("csrf.invalid_config", "invalid CSRF configuration")

	// ErrRandom means crypto/rand failed while generating a CSRF token.
	ErrRandom = errors.Internal("csrf.random_failed", "generate CSRF token")
)

// Options configures the CSRF middleware. Zero values use the secure defaults:
// safe/bearer exemption enabled and the optional XSRF cookie disabled.
type Options struct {
	// XSRFCookie enables the JS-readable __Host-XSRF-TOKEN cookie mirroring the
	// canonical session token. The cookie is Secure, Path=/, and SameSite
	// matching the session cookie.
	XSRFCookie bool

	// XSRFCookieName overrides the XSRF cookie name. Empty uses
	// DefaultXSRFCookieName.
	XSRFCookieName string

	// Exempt skips CSRF validation for matching requests. Nil exempts only
	// safe methods and bearer requests.
	Exempt func(c *echo.Context) bool

	// IsBearer reports whether a request carries bearer-token authentication
	// and is exempt from CSRF. Nil uses the default check for a non-empty
	// Authorization: Bearer header. Returning true never makes downstream
	// cookie auth acceptable; the bearer guard must authenticate the token.
	IsBearer func(c *echo.Context) bool
}

// Middleware is the immutable Echo CSRF middleware.
type Middleware struct {
	opts Options
}

// New validates opts and returns a CSRF middleware.
func New(opts Options) (*Middleware, error) {
	if opts.XSRFCookieName == "" {
		opts.XSRFCookieName = DefaultXSRFCookieName
	}

	if opts.XSRFCookie {
		cookie := http.Cookie{Name: opts.XSRFCookieName, Value: "token", Path: "/"} //nolint:gosec // G124: validation-only cookie; value is not sent.

		if err := cookie.Valid(); err != nil {
			return nil, ErrInvalidConfig.With("field", "xsrf_cookie_name")
		}
	}

	return &Middleware{opts: opts}, nil
}

// Options returns a copy of the normalized middleware options.
func (m *Middleware) Options() Options {
	if m == nil {
		return Options{}
	}

	return m.opts
}

type contextKey struct{}

type requestState struct {
	middleware     *Middleware
	startSessionID string
	startToken     string
	hadXSRFCookie  bool
}

func stateFromEcho(c *echo.Context) *requestState {
	if c == nil || c.Request() == nil {
		return nil
	}

	state, _ := c.Request().Context().Value(contextKey{}).(*requestState)

	return state
}

// Handler returns the Echo middleware function enforcing CSRF on mutating
// requests. It requires the sessionhttp middleware to run before it.
func (m *Middleware) Handler() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			req := c.Request()

			var startID, startToken string

			if sess, ok := sessionhttp.FromContext(req.Context()); ok {
				startID = sess.ID()

				if token, ok := tokenFromSession(sess); ok {
					startToken = token
				}
			}

			state := &requestState{
				middleware:     m,
				startSessionID: startID,
				startToken:     startToken,
				hadXSRFCookie:  requestHasCookie(req, m.opts.XSRFCookieName),
			}

			c.SetRequest(req.WithContext(context.WithValue(req.Context(), contextKey{}, state)))

			_ = sessionhttp.AddRegenerateHook(c, func(_ context.Context, sess *session.Session) error {
				return m.rotateSessionToken(c, sess)
			})
			_ = sessionhttp.AddDestroyHook(c, func(_ context.Context, sess *session.Session) error {
				return m.clearSessionToken(c, sess)
			})

			// Expire a stale XSRF cookie before the handler commits a response
			// when no server-side session backs it (for example a stale session
			// cleared by the auth guard before CSRF ran).
			if m.opts.XSRFCookie && startID == "" && state.hadXSRFCookie {
				m.expireXSRFCookie(c)
			}

			if m.requiresToken(c) {
				if err := m.validate(c); err != nil {
					return err
				}
			}

			err := next(c)
			if err != nil {
				return err
			}

			return m.after(c, state)
		}
	}
}

// Token returns the canonical session-bound CSRF token, creating the session
// and token when needed. It is safe to call from view helpers on safe requests.
func Token(c *echo.Context) (string, error) {
	sess, err := sessionhttp.GetOrCreate(c)
	if err != nil {
		return "", err
	}

	if token, ok := tokenFromSession(sess); ok {
		if state := stateFromEcho(c); state != nil && state.middleware.opts.XSRFCookie {
			state.middleware.writeXSRFCookie(c, token)
		}

		return token, nil
	}

	token, err := GenerateToken()
	if err != nil {
		return "", err
	}

	if err := sess.Set(SessionKey, token); err != nil {
		return "", err
	}

	if state := stateFromEcho(c); state != nil && state.middleware.opts.XSRFCookie {
		state.middleware.writeXSRFCookie(c, token)
	}

	return token, nil
}

// Field returns the hidden _csrf input element for HTML forms, using Token to
// obtain or create the canonical token.
func Field(c *echo.Context) (template.HTML, error) {
	token, err := Token(c)
	if err != nil {
		return "", err
	}

	return template.HTML(`<input type="hidden" name="` + FieldName + `" value="` + html.EscapeString(token) + `">`), nil //nolint:gosec // token is crypto-random base64url and HTML-escaped
}

// Rotate generates, stores, and returns a fresh CSRF token for the active
// session. Call it on login after sessionhttp.Regenerate when rotating
// explicitly; the middleware also rotates automatically when the session ID
// changes.
func Rotate(c *echo.Context) (string, error) {
	sess, err := sessionhttp.GetOrCreate(c)
	if err != nil {
		return "", err
	}

	token, err := GenerateToken()
	if err != nil {
		return "", err
	}

	if err := sess.Set(SessionKey, token); err != nil {
		return "", err
	}

	if state := stateFromEcho(c); state != nil && state.middleware.opts.XSRFCookie {
		state.middleware.writeXSRFCookie(c, token)
	}

	return token, nil
}

// Clear removes the CSRF token from the active session and expires the
// optional XSRF cookie. Logout handlers call it alongside sessionhttp.Logout.
func Clear(c *echo.Context) error {
	if state := stateFromEcho(c); state != nil {
		if sess, ok := sessionhttp.FromContext(c.Request().Context()); ok {
			sess.Delete(SessionKey)
		}

		if state.middleware.opts.XSRFCookie {
			state.middleware.expireXSRFCookie(c)
		}

		return nil
	}

	if sess, ok := sessionhttp.FromContext(c.Request().Context()); ok {
		sess.Delete(SessionKey)
	}

	return nil
}

// GenerateToken returns a fresh crypto-random CSRF token: 32 bytes encoded as
// 43 unpadded base64url characters.
func GenerateToken() (string, error) {
	buf := make([]byte, tokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", ErrRandom.Wrap(err)
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// ErrorMapping returns a web.ErrorMapping map for csrf.invalid with the given
// HTTP status. Zero selects 403 Forbidden; 419 produces the Laravel-style
// "Page Expired" title.
func ErrorMapping(status int) map[errors.Code]web.ErrorMapping {
	if status == 0 {
		status = DefaultErrorStatus
	}

	title := "Forbidden"
	if status == StatusPageExpired {
		title = "Page Expired"
	}

	return map[errors.Code]web.ErrorMapping{
		CodeInvalid: {Status: status, Title: title},
	}
}

func (m *Middleware) requiresToken(c *echo.Context) bool {
	req := c.Request()

	switch req.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return false
	}

	if m.opts.Exempt != nil && m.opts.Exempt(c) {
		return false
	}

	if m.opts.IsBearer != nil {
		return !m.opts.IsBearer(c)
	}

	// A bearer request is exempt only when no session is active. An active
	// session cookie means the request could authenticate with cookie auth, so
	// it must still present a CSRF token (never accept cookie auth without CSRF).
	if hasBearerToken(req) {
		_, hasSession := sessionhttp.FromContext(req.Context())

		return hasSession
	}

	return true
}

func requestHasCookie(req *http.Request, name string) bool {
	if req == nil || name == "" {
		return false
	}

	for _, cookie := range req.Cookies() {
		if cookie.Name == name {
			return true
		}
	}

	return false
}

func hasBearerToken(req *http.Request) bool {
	if req == nil {
		return false
	}

	fields := strings.Fields(req.Header.Get("Authorization"))

	return len(fields) == 2 && strings.EqualFold(fields[0], "Bearer") && fields[1] != ""
}

func (m *Middleware) validate(c *echo.Context) error {
	req := c.Request()

	sess, ok := sessionhttp.FromContext(req.Context())
	if !ok {
		return ErrInvalid
	}

	canonical, ok := tokenFromSession(sess)
	if !ok {
		return ErrInvalid
	}

	var candidates []string

	for _, header := range []string{HeaderName, XSRFHeaderName} {
		if value := req.Header.Get(header); value != "" {
			candidates = append(candidates, value)
		}
	}

	if len(candidates) > 0 {
		for _, candidate := range candidates {
			if tokenEqual(candidate, canonical) {
				return nil
			}
		}

		return ErrInvalid
	}

	token, err := formToken(req)
	if err != nil || token == "" || !tokenEqual(token, canonical) {
		return ErrInvalid
	}

	return nil
}

func formToken(req *http.Request) (string, error) {
	contentType := req.Header.Get(echo.HeaderContentType)

	base, _, _ := strings.Cut(contentType, ";")
	base = strings.ToLower(strings.TrimSpace(base))

	switch base {
	case echo.MIMEMultipartForm:
		if err := req.ParseMultipartForm(32 << 20); err != nil {
			return "", err
		}

		if req.MultipartForm == nil {
			return "", nil
		}

		values := req.MultipartForm.Value[FieldName]
		if len(values) == 0 {
			return "", nil
		}

		return values[0], nil
	case "", echo.MIMEApplicationForm:
		if req.Method != http.MethodPost && req.Method != http.MethodPut && req.Method != http.MethodPatch {
			return formTokenFromBody(req)
		}

		if err := req.ParseForm(); err != nil {
			return "", err
		}

		if req.PostForm == nil {
			return "", nil
		}

		return req.PostForm.Get(FieldName), nil
	default:
		return "", nil
	}
}

func formTokenFromBody(req *http.Request) (string, error) {
	if req.Body == nil {
		return "", nil
	}

	data, err := io.ReadAll(io.LimitReader(req.Body, 1<<20))
	if err != nil {
		return "", err
	}

	_ = req.Body.Close()
	req.Body = io.NopCloser(bytes.NewReader(data))

	values, err := url.ParseQuery(string(data))
	if err != nil {
		return "", err
	}

	req.PostForm = values
	req.Form = values

	return values.Get(FieldName), nil
}

func (m *Middleware) after(c *echo.Context, state *requestState) error {
	sess, ok := sessionhttp.FromContext(c.Request().Context())
	if !ok {
		if m.opts.XSRFCookie && state.startSessionID != "" {
			m.expireXSRFCookie(c)
		}

		return nil
	}

	currentToken, _ := tokenFromSession(sess)

	if state.startSessionID != "" && sess.ID() != state.startSessionID {
		if currentToken == "" || (state.startToken != "" && currentToken == state.startToken) {
			return m.rotateSessionToken(c, sess)
		}
	}

	if m.opts.XSRFCookie && currentToken != "" && currentToken != state.startToken {
		m.writeXSRFCookie(c, currentToken)
	}

	return nil
}

func (m *Middleware) rotateSessionToken(c *echo.Context, sess *session.Session) error {
	token, err := GenerateToken()
	if err != nil {
		return err
	}

	if err := sess.Set(SessionKey, token); err != nil {
		return err
	}

	m.writeXSRFCookie(c, token)

	return nil
}

func (m *Middleware) clearSessionToken(c *echo.Context, sess *session.Session) error {
	if sess != nil {
		sess.Delete(SessionKey)
	}

	m.expireXSRFCookie(c)

	return nil
}

func (m *Middleware) writeXSRFCookie(c *echo.Context, token string) {
	if !m.opts.XSRFCookie {
		return
	}

	sessionCookie, ok := sessionhttp.CookieConfigFromContext(c.Request().Context())
	if !ok {
		sessionCookie = session.DefaultCookieConfig()
	}

	writeCookie(c, &http.Cookie{ //nolint:gosec // G124: JS-readable XSRF cookie is intentionally HttpOnly=false, Secure, Path=/.
		Name:     m.opts.XSRFCookieName,
		Value:    token,
		Path:     "/",
		Secure:   true,
		HttpOnly: false,
		SameSite: sameSiteMode(sessionCookie.SameSite),
	})
}

func (m *Middleware) expireXSRFCookie(c *echo.Context) {
	if !m.opts.XSRFCookie {
		return
	}

	sessionCookie, ok := sessionhttp.CookieConfigFromContext(c.Request().Context())
	if !ok {
		sessionCookie = session.DefaultCookieConfig()
	}

	writeCookie(c, &http.Cookie{ //nolint:gosec // G124: expiring the JS-readable XSRF cookie mirrors its attributes.
		Name:     m.opts.XSRFCookieName,
		Value:    "",
		Path:     "/",
		Secure:   true,
		HttpOnly: false,
		SameSite: sameSiteMode(sessionCookie.SameSite),
		MaxAge:   -1,
		Expires:  time.Unix(1, 0).UTC(),
	})
}

func writeCookie(c *echo.Context, cookie *http.Cookie) {
	if c == nil || c.Response() == nil || cookie == nil {
		return
	}

	header := c.Response().Header()
	values := header.Values("Set-Cookie")
	header.Del("Set-Cookie")

	for _, value := range values {
		if !strings.HasPrefix(value, cookie.Name+"=") {
			header.Add("Set-Cookie", value)
		}
	}

	http.SetCookie(c.Response(), cookie)
}

func tokenFromSession(sess *session.Session) (string, bool) {
	if sess == nil {
		return "", false
	}

	value, ok := sess.Get(SessionKey)
	if !ok {
		return "", false
	}

	token, ok := value.(string)
	if !ok || token == "" {
		return "", false
	}

	return token, true
}

func tokenEqual(candidate, canonical string) bool {
	if candidate == "" || len(candidate) != len(canonical) {
		return false
	}

	return subtle.ConstantTimeCompare([]byte(candidate), []byte(canonical)) == 1
}

func sameSiteMode(raw string) http.SameSite {
	switch raw {
	case session.SameSiteStrict:
		return http.SameSiteStrictMode
	case session.SameSiteNone:
		return http.SameSiteNoneMode
	default:
		return http.SameSiteLaxMode
	}
}
