// Package basic provides an Echo v5 HTTP Basic authentication guard over
// hex/auth's PasswordProvider port.
//
// The guard parses the Authorization header, verifies the username/password
// pair through the application's PasswordProvider, and binds the framework
// Principal and typed application user into the request context. It is
// stateless: it creates no session, writes no cookies, and does not use CSRF.
// Missing, malformed, or invalid credentials return the canonical unauthorized
// error (401) with a WWW-Authenticate: Basic realm="..." challenge.
// Authenticated principals attach log principal correlation for the shared
// error boundary, so one report carries the actor ID without exposing it in
// public payloads.
//
// HTTP Basic sends credentials with every request, so TLS is required by
// default: requests without TLS are rejected with the same generic 401 and
// challenge, and a warning is logged once. Set Options.AllowPlainHTTP only for
// local development or an isolated internal network, and supply Options.IsTLS
// when a trusted reverse proxy terminates TLS for the application. Credentials
// and passwords are never logged or included in errors.
//
// Example:
//
//	guard, err := basic.New(basic.Options[domain.User]{
//	    Provider: userProvider,
//	})
//	if err != nil {
//	    return err
//	}
//	srv.Echo().Use(guard.Require())
package basic

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"
	"sync"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/log"
)

const (
	// DefaultRealm is the WWW-Authenticate realm used when Options.Realm is
	// empty.
	DefaultRealm = "Restricted"

	// HeaderName is the HTTP response header carrying the Basic challenge.
	HeaderName = "WWW-Authenticate"

	maxAuthorizationBytes = 4096
)

// ErrInvalidConfig means the guard was constructed with a nil PasswordProvider
// or an unsafe realm value.
var ErrInvalidConfig = errors.Invalid("auth.basic.invalid_config", "invalid basic auth configuration")

// Options configures a Basic auth Guard.
type Options[T any] struct {
	// Provider verifies HTTP Basic credentials. Required.
	Provider auth.PasswordProvider[T]

	// Realm is the WWW-Authenticate realm. Empty uses DefaultRealm. Quotes,
	// backslashes, control characters, and values longer than 255 bytes are
	// rejected with ErrInvalidConfig.
	Realm string

	// AllowPlainHTTP permits Basic credentials over non-TLS requests. Leave
	// false in production; enable only for local development.
	AllowPlainHTTP bool

	// IsTLS reports whether the request arrived over TLS, for example when a
	// trusted reverse proxy terminates TLS. Nil uses req.TLS != nil.
	IsTLS func(*http.Request) bool
}

// Guard is a stateless HTTP Basic authentication guard. It is safe for
// concurrent request use.
type Guard[T any] struct {
	provider       auth.PasswordProvider[T]
	realm          string
	allowPlainHTTP bool
	isTLS          func(*http.Request) bool
	plainOnce      sync.Once
}

// New validates opts and builds a Basic auth Guard.
func New[T any](opts Options[T]) (*Guard[T], error) {
	if opts.Provider == nil {
		return nil, ErrInvalidConfig.With("field", "provider")
	}

	realm := opts.Realm
	if realm == "" {
		realm = DefaultRealm
	}

	if !validRealm(realm) {
		return nil, ErrInvalidConfig.With("field", "realm")
	}

	if opts.AllowPlainHTTP {
		log.Warn("auth/basic: plain HTTP is allowed; basic credentials may travel in cleartext")
	}

	return &Guard[T]{
		provider:       opts.Provider,
		realm:          realm,
		allowPlainHTTP: opts.AllowPlainHTTP,
		isTLS:          opts.IsTLS,
	}, nil
}

// Realm returns the configured WWW-Authenticate realm.
func (g *Guard[T]) Realm() string {
	if g == nil {
		return ""
	}

	return g.realm
}

// Require returns Echo middleware that authenticates every request and
// returns canonical unauthorized (with WWW-Authenticate) when credentials are
// missing, malformed, invalid, or sent without TLS when TLS is required.
func (g *Guard[T]) Require() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if err := g.authenticate(c); err != nil {
				return err
			}

			return next(c)
		}
	}
}

// Optional returns Echo middleware that authenticates requests carrying a
// Basic Authorization header and lets requests without one continue as an
// anonymous principal. A present but invalid header still returns canonical
// unauthorized so explicit bad credentials are never silently ignored.
func (g *Guard[T]) Optional() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			header := ""
			if req := c.Request(); req != nil {
				header = strings.TrimSpace(req.Header.Get("Authorization"))
			}

			if header == "" {
				req := c.Request()
				ctx := auth.WithPrincipal(req.Context(), auth.Anonymous())
				c.SetRequest(req.WithContext(ctx))

				return next(c)
			}

			if err := g.authenticate(c); err != nil {
				return err
			}

			return next(c)
		}
	}
}

func (g *Guard[T]) authenticate(c *echo.Context) error {
	if c == nil || c.Request() == nil {
		return auth.ErrUnauthorized
	}

	req := c.Request()

	if !g.allowPlainHTTP && !g.requestIsTLS(req) {
		g.plainOnce.Do(func() {
			log.Warn("auth/basic: rejected plain HTTP request; HTTPS is required")
		})
		g.challenge(c)

		return auth.ErrUnauthorized
	}

	identifier, password, ok := parseAuthorization(req.Header.Get("Authorization"))
	if !ok {
		g.challenge(c)

		return auth.ErrUnauthorized
	}

	user, principal, err := g.provider.Authenticate(req.Context(), identifier, password)
	if err != nil {
		if isCredentialFailure(err) {
			g.challenge(c)

			return auth.ErrInvalidCredentials
		}

		return err
	}

	if user == nil || !principal.IsAuthenticated() || principal.ID == "" {
		g.challenge(c)

		return auth.ErrInvalidCredentials
	}

	ctx := auth.WithPrincipal(req.Context(), principal)
	ctx = log.WithPrincipal(ctx, principal.ID)
	ctx = auth.WithUser(ctx, user)
	c.SetRequest(req.WithContext(ctx))

	return nil
}

func (g *Guard[T]) requestIsTLS(req *http.Request) bool {
	if g.isTLS != nil {
		return g.isTLS(req)
	}

	return req.TLS != nil
}

func (g *Guard[T]) challenge(c *echo.Context) {
	if c == nil || c.Response() == nil {
		return
	}

	c.Response().Header().Set(HeaderName, `Basic realm="`+g.realm+`"`)
}

func parseAuthorization(header string) (identifier, password string, ok bool) {
	if header == "" || len(header) > maxAuthorizationBytes {
		return "", "", false
	}

	fields := strings.Fields(header)
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Basic") {
		return "", "", false
	}

	decoded, err := base64.StdEncoding.DecodeString(fields[1])
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(fields[1])
		if err != nil {
			return "", "", false
		}
	}

	identifier, password, ok = strings.Cut(string(decoded), ":")
	if !ok || identifier == "" || hasControl(identifier) || hasControl(password) {
		return "", "", false
	}

	return identifier, password, true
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

func validRealm(realm string) bool {
	if realm == "" || len(realm) > 255 || !strings.EqualFold(realm, strings.TrimSpace(realm)) {
		return false
	}

	for _, r := range realm {
		if r == '"' || r == '\\' || r < 0x20 || r == 0x7f {
			return false
		}
	}

	return true
}

func hasControl(value string) bool {
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}

	return false
}
