// Package authhttp provides the Echo v5 session authentication guard and
// middleware for hex/auth.
//
// A SessionGuard authenticates browser requests through the server-side
// session carried by hex/session/http: after Optional or Require middleware
// loads the session user ID, the guard resolves the application's typed user
// and Principal through auth.UserProvider and binds both into the request
// context. Optional leaves unauthenticated requests anonymous; Require returns
// the canonical unauthorized error (401) when authentication is absent.
// Authentication middleware only authenticates: authenticated callers that
// lack permission are denied with forbidden (403) later by the authorization
// layer, never by this package.
//
// Interaction helpers mirror the Laravel-style login flow without duplicating
// session or CSRF packages. Attempt verifies credentials through
// auth.PasswordProvider, applies a default hex/ratelimit login throttle keyed
// per IP + identifier, rotates/creates the session, stores the session user
// ID, and binds the authenticated Principal and user into the request context.
// Login does the same for an already-verified identity; Logout destroys the
// session and clears the cookie. Session rotation and destruction trigger the
// request-scoped hooks registered by hex/session/http and hex/web/csrf, so
// CSRF tokens rotate on login and are cleared (including the XSRF cookie) on
// logout when CSRF middleware is installed.
//
// Authorization middleware helpers complete the route guard side without
// importing model or web packages. Can[T] loads a resource through a caller
// loader before evaluating a resource ability with auth.Can (missing resource
// 404 before unauthenticated 401/denied 403), stores the loaded *T for the
// downstream handler via ResourceFrom[T], and never invokes a policy callback
// with a nil resource. CanNamed evaluates a named standalone ability with no
// resource, and Require wraps auth.Require as an Echo middleware. These
// helpers authenticate/authorize only; they do not fetch resources for the
// model dispatcher or duplicate collection checks.
//
// Invalid credentials always return the generic canonical auth
// ErrInvalidCredentials error so account existence is not revealed, and
// password values are never logged or included in errors. Authenticated
// principals also attach log principal correlation for the shared error
// boundary, so one report carries the actor ID without exposing it in public
// payloads. The guard imports only hex/auth, hex/session, hex/session/http,
// hex/ratelimit, hex/errors, and hex/log plus Echo v5; it does not reimplement
// sessions, CSRF, web errors, security headers, or CORS.
package authhttp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/log"
	"github.com/jordanbrauer/hex/session/http"
)

const (
	// SessionUserKey is the session value key holding the authenticated user's
	// stable Principal ID. It is stored in the server-side session, never in
	// the cookie.
	SessionUserKey = "auth.user_id"

	// DefaultSessionKey is the default session value key. It aliases
	// SessionUserKey so callers can configure an alternate key without magic
	// strings.
	DefaultSessionKey = SessionUserKey
)

// Canonical session HTTP guard errors. Messages never include passwords,
// session IDs, or stored hashes.
var (
	// ErrInvalidConfig means NewSessionGuard received invalid options.
	ErrInvalidConfig = errors.Invalid("auth.http.invalid_config", "invalid auth HTTP configuration")

	// ErrInvalidLogin means Login was called without a typed user or an
	// authenticated Principal ID.
	ErrInvalidLogin = errors.Invalid("auth.http.invalid_login", "invalid login identity")

	// ErrPasswordProviderMissing means Attempt ran without a PasswordProvider.
	ErrPasswordProviderMissing = errors.Unavailable("auth.http.password_provider_missing", "password provider is not configured")
)

// SessionOptions configures a SessionGuard.
type SessionOptions[T any] struct {
	// Provider loads the application user and Principal from a session user ID
	// and is required. If Passwords is nil and Provider also implements
	// auth.PasswordProvider[T], it is used for Attempt.
	Provider auth.UserProvider[T]

	// Passwords verifies login credentials for Attempt.
	Passwords auth.PasswordProvider[T]

	// Throttle overrides the default login throttle. Nil uses
	// NewThrottle(DefaultThrottleOptions()).
	Throttle *Throttle

	// DisableThrottle turns off login throttling for Attempt. Prefer passing a
	// configured Throttle with Disabled set when configuration drives policy.
	DisableThrottle bool

	// SessionKey overrides SessionUserKey for the stored user ID.
	SessionKey string

	// IPFunc extracts the client IP used in throttle keys. Nil uses the host
	// portion of Request.RemoteAddr and does not trust forwarding headers;
	// supply a function when running behind a trusted proxy.
	IPFunc func(*echo.Context) string
}

// SessionGuard authenticates requests from the hex/session cookie session and
// manages login/logout lifecycle. It is immutable after construction and safe
// for concurrent request use; the default throttle keeps bounded per-key
// state.
type SessionGuard[T any] struct {
	provider   auth.UserProvider[T]
	passwords  auth.PasswordProvider[T]
	throttle   *Throttle
	sessionKey string
	ipFunc     func(*echo.Context) string
}

// NewSessionGuard validates opts and builds a session guard.
func NewSessionGuard[T any](opts SessionOptions[T]) (*SessionGuard[T], error) {
	if opts.Provider == nil {
		return nil, ErrInvalidConfig.With("field", "provider")
	}

	passwords := opts.Passwords
	if passwords == nil {
		if provider, ok := any(opts.Provider).(auth.PasswordProvider[T]); ok {
			passwords = provider
		}
	}

	sessionKey := opts.SessionKey
	if sessionKey == "" {
		sessionKey = SessionUserKey
	}

	if len(sessionKey) == 0 || len(sessionKey) > 128 {
		return nil, ErrInvalidConfig.With("field", "session_key")
	}

	throttle := opts.Throttle
	if throttle == nil && !opts.DisableThrottle {
		built, err := NewThrottle(DefaultThrottleOptions())
		if err != nil {
			return nil, err
		}

		throttle = built
	}

	if opts.DisableThrottle {
		throttle = nil
	}

	return &SessionGuard[T]{
		provider:   opts.Provider,
		passwords:  passwords,
		throttle:   throttle,
		sessionKey: sessionKey,
		ipFunc:     opts.IPFunc,
	}, nil
}

// SessionKey returns the session value key holding the Principal ID.
func (g *SessionGuard[T]) SessionKey() string {
	if g == nil {
		return ""
	}

	return g.sessionKey
}

// Optional returns Echo middleware that loads the session's authenticated
// user when present and otherwise continues with the canonical anonymous
// principal. Stale sessions (user no longer resolves) are destroyed and clear
// their cookie; backend failures other than missing/unauthorized propagate.
func (g *SessionGuard[T]) Optional() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if err := g.load(c); err != nil {
				return err
			}

			return next(c)
		}
	}
}

// Require returns Echo middleware that loads the session's authenticated user
// and returns canonical unauthorized (401) when no authenticated Principal is
// present. It never returns forbidden (403): authorization stays with the
// authz layer.
func (g *SessionGuard[T]) Require() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if err := g.load(c); err != nil {
				return err
			}

			if err := auth.Require(c.Request().Context()); err != nil {
				return err
			}

			return next(c)
		}
	}
}

// Attempt verifies credentials through the PasswordProvider, applies the
// login throttle keyed per IP + identifier, rotates or creates the session,
// stores the Principal ID, and binds the Principal and typed user into the
// request context. Invalid credentials and missing accounts return the same
// canonical unauthorized error; exhausted throttle budgets return canonical
// rate_limited without revealing whether the account exists.
func (g *SessionGuard[T]) Attempt(c *echo.Context, credentials auth.Credentials) (*T, auth.Principal, error) {
	if c == nil || c.Request() == nil {
		return nil, auth.Principal{}, auth.ErrUnauthorized
	}

	if g.passwords == nil {
		return nil, auth.Principal{}, ErrPasswordProviderMissing
	}

	key := g.throttleKey(c, credentials.Identifier)

	if !g.throttle.allows(key) {
		return nil, auth.Principal{}, ErrRateLimited
	}

	identifier := strings.TrimSpace(credentials.Identifier)
	if identifier == "" || credentials.Password == "" {
		g.throttle.fail(key)

		return nil, auth.Principal{}, auth.ErrInvalidCredentials
	}

	user, principal, err := g.passwords.Authenticate(c.Request().Context(), identifier, credentials.Password)
	if err != nil {
		if isCredentialFailure(err) {
			g.throttle.fail(key)

			return nil, auth.Principal{}, auth.ErrInvalidCredentials
		}

		return nil, auth.Principal{}, err
	}

	if user == nil || !principal.IsAuthenticated() || principal.ID == "" {
		g.throttle.fail(key)

		return nil, auth.Principal{}, auth.ErrInvalidCredentials
	}

	if err := g.Login(c, user, principal); err != nil {
		return nil, auth.Principal{}, err
	}

	return user, principal, nil
}

// Login rotates or creates the server-side session for an already-verified
// identity, stores principal.ID in the session, and binds the Principal and
// typed user into the request context. Session rotation triggers the CSRF
// rotate hook when hex/web/csrf middleware is installed, so the token rotates
// with the session ID.
func (g *SessionGuard[T]) Login(c *echo.Context, user *T, principal auth.Principal) error {
	if c == nil || c.Request() == nil {
		return ErrInvalidLogin
	}

	if user == nil || !principal.IsAuthenticated() || principal.ID == "" {
		return ErrInvalidLogin
	}

	sess, err := sessionhttp.GetOrCreate(c)
	if err != nil {
		return err
	}

	if err := sess.Set(g.sessionKey, principal.ID); err != nil {
		return err
	}

	if _, err := sessionhttp.Regenerate(c); err != nil {
		sess.Delete(g.sessionKey)

		return err
	}

	req := c.Request()
	ctx := withAuthenticatedPrincipal(req.Context(), principal)
	ctx = auth.WithUser(ctx, user)
	c.SetRequest(req.WithContext(ctx))

	return nil
}

// Logout destroys the active session and expires the session cookie. When
// hex/web/csrf middleware is installed, the destroy hook clears the session
// CSRF token and expires the optional XSRF cookie. The request context switches
// to the anonymous principal and clears the typed user.
func (g *SessionGuard[T]) Logout(c *echo.Context) error {
	if c == nil || c.Request() == nil {
		return auth.ErrUnauthorized
	}

	if err := sessionhttp.Logout(c); err != nil {
		return err
	}

	req := c.Request()
	ctx := auth.WithPrincipal(req.Context(), auth.Anonymous())
	ctx = auth.WithUser[T](ctx, nil)
	c.SetRequest(req.WithContext(ctx))

	return nil
}

type stateKey struct {
	guard any
}

func (g *SessionGuard[T]) load(c *echo.Context) error {
	if c == nil || c.Request() == nil {
		return auth.ErrUnauthorized
	}

	req := c.Request()
	ctx := req.Context()
	key := stateKey{guard: g}

	if loaded, _ := ctx.Value(key).(bool); loaded {
		return nil
	}

	ctx = context.WithValue(ctx, key, true)

	resolved, err := g.resolve(ctx, c)
	if err != nil {
		return err
	}

	if _, ok := auth.PrincipalFrom(resolved); !ok {
		resolved = auth.WithPrincipal(resolved, auth.Anonymous())
	}

	c.SetRequest(req.WithContext(resolved))

	return nil
}

func (g *SessionGuard[T]) resolve(ctx context.Context, c *echo.Context) (context.Context, error) {
	sess, ok := sessionhttp.FromContext(ctx)
	if !ok {
		return ctx, nil
	}

	raw, ok := sess.Get(g.sessionKey)
	if !ok {
		return ctx, nil
	}

	id, _ := raw.(string)
	if strings.TrimSpace(id) == "" {
		return ctx, nil
	}

	user, principal, err := g.provider.FindByID(ctx, id)
	if err != nil {
		if !isCredentialFailure(err) {
			return ctx, err
		}

		return g.clearStale(ctx, c)
	}

	if user == nil || !principal.IsAuthenticated() || principal.ID == "" {
		return g.clearStale(ctx, c)
	}

	ctx = withAuthenticatedPrincipal(ctx, principal)
	ctx = auth.WithUser(ctx, user)

	return ctx, nil
}

func (g *SessionGuard[T]) clearStale(ctx context.Context, c *echo.Context) (context.Context, error) {
	if err := sessionhttp.Logout(c); err != nil {
		return ctx, err
	}

	return auth.WithPrincipal(ctx, auth.Anonymous()), nil
}

func withAuthenticatedPrincipal(ctx context.Context, principal auth.Principal) context.Context {
	ctx = auth.WithPrincipal(ctx, principal)
	if principal.IsAuthenticated() {
		ctx = log.WithPrincipal(ctx, principal.ID)
	}

	return ctx
}

func (g *SessionGuard[T]) throttleKey(c *echo.Context, identifier string) string {
	ip := "unknown"
	if g.ipFunc != nil {
		ip = g.ipFunc(c)
	} else if c != nil && c.Request() != nil {
		ip = remoteIP(c.Request().RemoteAddr)
	}

	normalized := strings.ToLower(strings.TrimSpace(identifier))
	sum := sha256.Sum256([]byte(strings.TrimSpace(ip) + "\x00" + normalized))

	return hex.EncodeToString(sum[:])
}

func remoteIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil && host != "" {
		return host
	}

	trimmed := strings.TrimSpace(remoteAddr)
	if trimmed == "" {
		return "unknown"
	}

	return trimmed
}

func isCredentialFailure(err error) bool {
	if err == nil {
		return false
	}

	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}

	if errors.Is(err, auth.ErrInvalidCredentials) {
		return true
	}

	switch errors.KindOf(err) {
	case errors.KindUnauthorized, errors.KindNotFound:
		return true
	default:
		return false
	}
}
