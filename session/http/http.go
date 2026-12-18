// Package sessionhttp is the Echo v5 HTTP cookie adapter for hex/session.
//
// The middleware loads the server-side session named by the session cookie,
// exposes it through the request context and helper functions, and saves
// mutations after the handler returns. Helpers create sessions lazily, rotate
// the opaque session ID, destroy/logout sessions, and write the Secure,
// HttpOnly, SameSite cookie configured by session.CookieConfig.
//
// hex/session core stays transport-free: it owns opaque IDs, hashing IDs at
// rest in the shipped drivers, expiry, rotation, and persistence. This adapter
// owns only the HTTP cookie boundary, request-scoped hooks, and canonical
// session.http errors.
//
// Example:
//
//	mw, err := sessionhttp.New(sessionhttp.Options{Manager: manager})
//	if err != nil {
//	    return err
//	}
//	srv.Echo().Use(mw.Handler())
//
// Handlers read the current session with sessionhttp.FromContext, create one
// with GetOrCreate, rotate it with Regenerate, and clear it with Logout.
package sessionhttp

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/session"
)

const (
	// DefaultMaxCookieHeaderBytes bounds the raw Cookie request header before
	// parsing. Larger headers fail closed with ErrCookieTooLarge.
	DefaultMaxCookieHeaderBytes = 8192

	// DefaultMaxCookieValueBytes bounds the session cookie value length.
	// Valid session IDs are 43 base64url characters; larger values fail closed
	// with ErrCookieTooLarge.
	DefaultMaxCookieValueBytes = 256

	// DefaultMaxCookies bounds the number of cookies parsed from one request.
	// More cookies fail closed with ErrTooManyCookies.
	DefaultMaxCookies = 64
)

// Canonical session HTTP adapter errors. Messages never include a session ID,
// cookie value, or store detail.
var (
	// ErrCookieTooLarge means the Cookie header or session cookie value
	// exceeded the configured limit.
	ErrCookieTooLarge = errors.Invalid("session.http.cookie_too_large", "session cookie exceeds the configured limit")

	// ErrTooManyCookies means the request carried more cookies than configured.
	ErrTooManyCookies = errors.Invalid("session.http.too_many_cookies", "request contains too many cookies")

	// ErrInvalidCookie means the session cookie was malformed or duplicated.
	ErrInvalidCookie = errors.Invalid("session.http.invalid_cookie", "invalid session cookie")

	// ErrNoSession means a helper that needs an active session found none.
	ErrNoSession = errors.Invalid("session.http.no_session", "no active session")

	// ErrMiddlewareMissing means a helper ran outside the session middleware
	// or the middleware's request state was unavailable.
	ErrMiddlewareMissing = errors.Unavailable("session.http.middleware_missing", "session middleware is not installed")
)

// Options configures the session cookie middleware. Zero Cookie selects
// session.DefaultCookieConfig and zero limits select the package defaults.
type Options struct {
	// Manager is the session.Manager used to create, load, save, rotate, and
	// destroy sessions. Required.
	Manager *session.Manager

	// Cookie is the transport cookie configuration. Zero selects the secure
	// defaults: name "hex_session", path "/", Secure, HttpOnly, SameSite=Lax.
	Cookie session.CookieConfig

	// MaxCookieHeaderBytes bounds the raw Cookie header. Zero uses
	// DefaultMaxCookieHeaderBytes.
	MaxCookieHeaderBytes int

	// MaxCookieValueBytes bounds the session cookie value. Zero uses
	// DefaultMaxCookieValueBytes.
	MaxCookieValueBytes int

	// MaxCookies bounds the number of cookies parsed from a request. Zero uses
	// DefaultMaxCookies.
	MaxCookies int

	// Hooks are optional lifecycle callbacks invoked by helpers.
	Hooks Hooks
}

// Hooks are application callbacks invoked by session helpers. They receive the
// session (never log its ID) and may return an error; errors propagate after
// the session operation has completed.
type Hooks struct {
	// OnCreate runs after GetOrCreate creates and persists a new session.
	OnCreate func(ctx context.Context, sess *session.Session) error

	// OnRegenerate runs after Regenerate rotates a session ID.
	OnRegenerate func(ctx context.Context, sess *session.Session) error

	// OnDestroy runs after Destroy or Logout removes a session.
	OnDestroy func(ctx context.Context, sess *session.Session) error
}

// Middleware is the immutable Echo session cookie middleware. Use New to build
// one and Handler to install it.
type Middleware struct {
	manager *session.Manager
	opts    Options
}

// New validates opts and builds the session middleware. A nil Manager or
// invalid cookie/limit configuration returns session.ErrInvalidConfig.
func New(opts Options) (*Middleware, error) {
	if opts.Manager == nil {
		return nil, session.ErrInvalidConfig.With("field", "manager")
	}

	if opts.Cookie == (session.CookieConfig{}) {
		opts.Cookie = session.DefaultCookieConfig()
	}

	if err := opts.Cookie.Validate(); err != nil {
		return nil, err
	}

	if opts.MaxCookieHeaderBytes == 0 {
		opts.MaxCookieHeaderBytes = DefaultMaxCookieHeaderBytes
	}

	if opts.MaxCookieValueBytes == 0 {
		opts.MaxCookieValueBytes = DefaultMaxCookieValueBytes
	}

	if opts.MaxCookies == 0 {
		opts.MaxCookies = DefaultMaxCookies
	}

	if opts.MaxCookieHeaderBytes < 0 {
		return nil, session.ErrInvalidConfig.With("field", "max_cookie_header_bytes")
	}

	if opts.MaxCookieValueBytes < 0 {
		return nil, session.ErrInvalidConfig.With("field", "max_cookie_value_bytes")
	}

	if opts.MaxCookies < 0 {
		return nil, session.ErrInvalidConfig.With("field", "max_cookies")
	}

	return &Middleware{manager: opts.Manager, opts: opts}, nil
}

// Manager returns the underlying session manager.
func (m *Middleware) Manager() *session.Manager {
	if m == nil {
		return nil
	}

	return m.manager
}

// Options returns a copy of the normalized middleware options.
func (m *Middleware) Options() Options {
	if m == nil {
		return Options{}
	}

	return m.opts
}

// Handler returns the Echo middleware function that loads, exposes, and saves
// the request session. Load problems that indicate a stale, malformed, or
// expired cookie clear the cookie and continue as an anonymous request; limit
// violations and backend failures return canonical errors.
func (m *Middleware) Handler() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			req := c.Request()
			state := &requestState{middleware: m}
			c.SetRequest(req.WithContext(context.WithValue(req.Context(), contextKey{}, state)))

			if err := m.load(c, state); err != nil {
				return err
			}

			err := next(c)
			persistErr := state.persist(c, m)
			if err != nil {
				return err
			}

			return persistErr
		}
	}
}

type contextKey struct{}

type requestState struct {
	mu              sync.Mutex
	middleware      *Middleware
	session         *session.Session
	destroyed       bool
	regenerateHooks []func(context.Context, *session.Session) error
	destroyHooks    []func(context.Context, *session.Session) error
}

func stateFromContext(ctx context.Context) *requestState {
	if ctx == nil {
		return nil
	}

	state, _ := ctx.Value(contextKey{}).(*requestState)

	return state
}

func stateFromEcho(c *echo.Context) *requestState {
	if c == nil || c.Request() == nil {
		return nil
	}

	return stateFromContext(c.Request().Context())
}

// FromContext returns the request's loaded or created session. It reports
// false when no session is active (no cookie, stale cookie, or after logout).
func FromContext(ctx context.Context) (*session.Session, bool) {
	state := stateFromContext(ctx)
	if state == nil {
		return nil, false
	}

	state.mu.Lock()
	defer state.mu.Unlock()

	if state.destroyed || state.session == nil {
		return nil, false
	}

	return state.session, true
}

// CookieConfigFromContext returns the normalized cookie configuration for the
// session middleware handling the request. It lets adjacent adapters such as
// CSRF mirror SameSite/Secure settings without importing provider config.
func CookieConfigFromContext(ctx context.Context) (session.CookieConfig, bool) {
	state := stateFromContext(ctx)
	if state == nil || state.middleware == nil {
		return session.CookieConfig{}, false
	}

	return state.middleware.opts.Cookie, true
}

// GetOrCreate returns the active session or creates and persists a new one,
// writing the session cookie immediately. It requires the session middleware
// to be installed.
func GetOrCreate(c *echo.Context) (*session.Session, error) {
	state := stateFromEcho(c)
	if state == nil || state.middleware == nil {
		return nil, ErrMiddlewareMissing
	}

	state.mu.Lock()
	if state.session != nil && !state.destroyed {
		sess := state.session
		state.mu.Unlock()

		return sess, nil
	}
	state.mu.Unlock()

	m := state.middleware

	sess, err := m.manager.Create(c.Request().Context())
	if err != nil {
		return nil, err
	}

	state.mu.Lock()
	state.session = sess
	state.destroyed = false
	state.mu.Unlock()

	m.setCookie(c, sess)

	if hook := m.opts.Hooks.OnCreate; hook != nil {
		if err := hook(c.Request().Context(), sess); err != nil {
			return sess, err
		}
	}

	return sess, nil
}

// Regenerate rotates the active session ID through session.Manager.Regenerate
// (or creates a session when none is active), writes the new cookie
// immediately, and runs lifecycle hooks. The old ID is invalidated by the
// manager so a fixed or leaked ID cannot be reused.
func Regenerate(c *echo.Context) (*session.Session, error) {
	state := stateFromEcho(c)
	if state == nil || state.middleware == nil {
		return nil, ErrMiddlewareMissing
	}

	state.mu.Lock()
	sess := state.session
	destroyed := state.destroyed
	state.mu.Unlock()

	if sess == nil || destroyed {
		return GetOrCreate(c)
	}

	m := state.middleware
	ctx := c.Request().Context()

	if err := m.manager.Regenerate(ctx, sess); err != nil {
		return nil, err
	}

	m.setCookie(c, sess)

	if err := state.runRegenerateHooks(ctx, sess); err != nil {
		return sess, err
	}

	if hook := m.opts.Hooks.OnRegenerate; hook != nil {
		if err := hook(ctx, sess); err != nil {
			return sess, err
		}
	}

	return sess, nil
}

// Save persists the active session immediately. It returns ErrNoSession when
// no session is active. The middleware also saves active sessions after the
// handler returns; call Save explicitly before writing a response when a save
// failure must change the response.
func Save(c *echo.Context) error {
	state := stateFromEcho(c)
	if state == nil || state.middleware == nil {
		return ErrMiddlewareMissing
	}

	state.mu.Lock()
	sess := state.session
	destroyed := state.destroyed
	state.mu.Unlock()

	if sess == nil || destroyed {
		return ErrNoSession
	}

	m := state.middleware
	if err := m.manager.Save(c.Request().Context(), sess); err != nil {
		if errors.Is(err, session.ErrExpired) {
			m.clearCookie(c)
			state.mu.Lock()
			state.session = nil
			state.destroyed = true
			state.mu.Unlock()
		}

		return err
	}

	return nil
}

// Destroy destroys the active session, clears the session cookie immediately,
// and runs lifecycle hooks. Destroying a missing session is not an error.
func Destroy(c *echo.Context) error {
	return destroy(c)
}

// Logout is the session logout helper: it invalidates and destroys the active
// session and expires the session cookie. It is equivalent to Destroy.
func Logout(c *echo.Context) error {
	return destroy(c)
}

func destroy(c *echo.Context) error {
	state := stateFromEcho(c)
	if state == nil || state.middleware == nil {
		return ErrMiddlewareMissing
	}

	m := state.middleware

	state.mu.Lock()
	sess := state.session
	state.session = nil
	state.destroyed = true
	state.mu.Unlock()

	ctx := c.Request().Context()
	var firstErr error

	if sess != nil {
		if err := m.manager.Destroy(ctx, sess.ID()); err != nil {
			firstErr = err
		}
	}

	m.clearCookie(c)

	if sess != nil {
		if err := state.runDestroyHooks(ctx, sess); err != nil && firstErr == nil {
			firstErr = err
		}

		if hook := m.opts.Hooks.OnDestroy; hook != nil {
			if err := hook(ctx, sess); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}

	return firstErr
}

// AddRegenerateHook registers a request-scoped callback that runs immediately
// after Regenerate rotates the session ID. Adjacent adapters (for example CSRF
// token rotation) use it so token and cookie updates happen before a handler
// commits its response.
func AddRegenerateHook(c *echo.Context, fn func(context.Context, *session.Session) error) error {
	state := stateFromEcho(c)
	if state == nil || state.middleware == nil {
		return ErrMiddlewareMissing
	}

	if fn == nil {
		return nil
	}

	state.mu.Lock()
	state.regenerateHooks = append(state.regenerateHooks, fn)
	state.mu.Unlock()

	return nil
}

// AddDestroyHook registers a request-scoped callback that runs immediately
// after Destroy or Logout removes the session.
func AddDestroyHook(c *echo.Context, fn func(context.Context, *session.Session) error) error {
	state := stateFromEcho(c)
	if state == nil || state.middleware == nil {
		return ErrMiddlewareMissing
	}

	if fn == nil {
		return nil
	}

	state.mu.Lock()
	state.destroyHooks = append(state.destroyHooks, fn)
	state.mu.Unlock()

	return nil
}

func (s *requestState) runRegenerateHooks(ctx context.Context, sess *session.Session) error {
	s.mu.Lock()
	hooks := append([]func(context.Context, *session.Session) error(nil), s.regenerateHooks...)
	s.mu.Unlock()

	for _, hook := range hooks {
		if err := hook(ctx, sess); err != nil {
			return err
		}
	}

	return nil
}

func (s *requestState) runDestroyHooks(ctx context.Context, sess *session.Session) error {
	s.mu.Lock()
	hooks := append([]func(context.Context, *session.Session) error(nil), s.destroyHooks...)
	s.mu.Unlock()

	for _, hook := range hooks {
		if err := hook(ctx, sess); err != nil {
			return err
		}
	}

	return nil
}

func (m *Middleware) load(c *echo.Context, state *requestState) error {
	req := c.Request()
	headerValues := req.Header.Values("Cookie")
	totalHeaderBytes := 0

	for i, value := range headerValues {
		totalHeaderBytes += len(value)
		if i > 0 {
			totalHeaderBytes += 2
		}
	}

	if totalHeaderBytes > m.opts.MaxCookieHeaderBytes {
		m.clearCookie(c)

		return ErrCookieTooLarge.With("field", "cookie_header")
	}

	if totalHeaderBytes == 0 {
		return nil
	}

	cookies := req.Cookies()
	if len(cookies) > m.opts.MaxCookies {
		m.clearCookie(c)

		return ErrTooManyCookies
	}

	var found []*http.Cookie

	for _, cookie := range cookies {
		if cookie.Name == m.opts.Cookie.Name {
			found = append(found, cookie)
		}
	}

	if len(found) == 0 {
		return nil
	}

	if len(found) > 1 {
		m.clearCookie(c)

		return ErrInvalidCookie.With("reason", "duplicate")
	}

	cookie := found[0]
	if len(cookie.Value) > m.opts.MaxCookieValueBytes {
		m.clearCookie(c)

		return ErrCookieTooLarge.With("field", "cookie_value")
	}

	if err := session.ValidateID(cookie.Value); err != nil {
		m.clearCookie(c)

		return nil
	}

	sess, err := m.manager.Load(req.Context(), cookie.Value)
	if err != nil {
		if isStaleSessionError(err) {
			m.clearCookie(c)

			return nil
		}

		return err
	}

	state.mu.Lock()
	state.session = sess
	state.mu.Unlock()

	return nil
}

func isStaleSessionError(err error) bool {
	return errors.Is(err, session.ErrNotFound) ||
		errors.Is(err, session.ErrExpired) ||
		errors.Is(err, session.ErrInvalidID) ||
		errors.Is(err, session.ErrCorrupt) ||
		errors.Is(err, session.ErrTooLarge)
}

func (s *requestState) persist(c *echo.Context, m *Middleware) error {
	s.mu.Lock()
	sess := s.session
	destroyed := s.destroyed
	s.mu.Unlock()

	if destroyed || sess == nil {
		return nil
	}

	if err := m.manager.Save(c.Request().Context(), sess); err != nil {
		if errors.Is(err, session.ErrExpired) {
			m.clearCookie(c)
			s.mu.Lock()
			s.session = nil
			s.destroyed = true
			s.mu.Unlock()
		}

		return err
	}

	return nil
}

func (m *Middleware) setCookie(c *echo.Context, sess *session.Session) {
	cookie := &http.Cookie{ //nolint:gosec // G124: cookie flags come from validated session.CookieConfig.
		Name:     m.opts.Cookie.Name,
		Value:    sess.ID(),
		Path:     m.opts.Cookie.Path,
		Domain:   m.opts.Cookie.Domain,
		Secure:   m.opts.Cookie.Secure,
		HttpOnly: m.opts.Cookie.HTTPOnly,
		SameSite: sameSiteMode(m.opts.Cookie.SameSite),
	}

	if expires := sess.ExpiresAt(); !expires.IsZero() {
		cookie.Expires = expires

		if maxAge := int(expires.Sub(m.manager.Options().Clock()).Seconds()); maxAge > 0 {
			cookie.MaxAge = maxAge
		}
	}

	writeCookie(c, cookie)
}

func (m *Middleware) clearCookie(c *echo.Context) {
	if c == nil || c.Response() == nil {
		return
	}

	writeCookie(c, &http.Cookie{ //nolint:gosec // G124: deletion mirrors the validated session cookie config.
		Name:     m.opts.Cookie.Name,
		Value:    "",
		Path:     m.opts.Cookie.Path,
		Domain:   m.opts.Cookie.Domain,
		Secure:   m.opts.Cookie.Secure,
		HttpOnly: m.opts.Cookie.HTTPOnly,
		SameSite: sameSiteMode(m.opts.Cookie.SameSite),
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
