// Package webratelimit provides generic Echo v5 route rate-limit middleware
// backed by hex/ratelimit.
//
// The middleware owns no buckets of its own: callers build a
// *ratelimit.KeyedLimiter (rate, burst, maxKeys) and pass it in Options. Each
// request derives a string key through Options.Key, which defaults to
// KeyByIP — the client address reported by Echo's RealIP. Exhausted buckets
// fail closed with Echo's standard 429 error, so hex/web renders canonical
// rate_limited application/problem+json and a bare Echo still responds 429.
// A Retry-After header is set from a cancelled reservation when the limiter
// can produce a delay.
//
// Mount one middleware per policy on a route, group, or globally:
//
//	limiter := ratelimit.NewKeyed(10, 20, 10_000)
//	mw, err := webratelimit.New(webratelimit.Options{Limiter: limiter})
//	if err != nil {
//	    return err
//	}
//	srv.Echo().Use(mw.Handler())
//
// The middleware holds no package-level state; its limiter is shared only by
// requests routed through that Middleware value. The limiter is process-local
// and in-memory, so N replicas admit up to N times the configured rate.
package webratelimit

import (
	"math"
	"strconv"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/ratelimit"
)

// ErrInvalidConfig means the rate-limit middleware options are invalid.
var ErrInvalidConfig = errors.Invalid("web.ratelimit.invalid_config", "invalid rate-limit middleware configuration")

// ErrRateLimited is the 429 rejection returned when a request exhausts its
// bucket. It is Echo's standard 429 error, mapped to canonical rate_limited by
// the hex/web error boundary and preserved as 429 by a bare Echo instance.
var ErrRateLimited = echo.ErrTooManyRequests

// KeyFunc derives the bucket key for a request. Returning the same string for
// two requests makes them share one bucket; different strings use independent
// buckets. An empty string is a valid literal key.
type KeyFunc func(c *echo.Context) string

// KeyByIP is the default key function. It returns c.RealIP(), which is the
// socket peer unless the Echo instance has an IPExtractor configured. Behind a
// trusted proxy, configure the extractor with explicit trust options; otherwise
// every client collapses into the proxy's bucket.
func KeyByIP(c *echo.Context) string {
	if c == nil || c.Request() == nil {
		return ""
	}

	return c.RealIP()
}

// Options configures the generic HTTP rate-limit middleware.
type Options struct {
	// Limiter is the per-key token bucket consulted for every request.
	// Required. Limiter is safe for concurrent use and may be shared across
	// middleware instances when keys are namespaced to avoid collisions.
	Limiter *ratelimit.KeyedLimiter

	// Key derives the bucket key for each request. Nil uses KeyByIP. Supply a
	// custom function for authenticated users or tenants, API credentials,
	// route/method-scoped budgets, or a composite of those.
	Key KeyFunc
}

// Middleware is an immutable Echo rate-limit middleware.
type Middleware struct {
	opts Options
}

// New validates opts and returns a rate-limit middleware. A nil Limiter
// returns ErrInvalidConfig; a nil Key selects KeyByIP.
func New(opts Options) (*Middleware, error) {
	if opts.Limiter == nil {
		return nil, ErrInvalidConfig.With("field", "limiter")
	}

	if opts.Key == nil {
		opts.Key = KeyByIP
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

// Handler returns the Echo middleware function. Allowed requests continue to
// the next handler; exhausted requests receive ErrRateLimited (429) and never
// reach the next handler. When the limiter can produce a reservation delay, a
// Retry-After header of whole seconds (rounded up, at least 1) is set before
// returning.
func (m *Middleware) Handler() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			key := m.opts.Key(c)

			if !m.opts.Limiter.Allow(key) {
				if seconds, ok := retryAfterSeconds(m.opts.Limiter, key); ok {
					c.Response().Header().Set(echo.HeaderRetryAfter, strconv.Itoa(seconds))
				}

				return ErrRateLimited
			}

			return next(c)
		}
	}
}

// retryAfterSeconds reserves and immediately cancels a token for key to read
// the limiter's delay hint without changing the bucket's state. It reports
// false when the limiter cannot admit a reservation at all (for example a
// finite rate with a zero burst).
func retryAfterSeconds(limiter *ratelimit.KeyedLimiter, key string) (int, bool) {
	reservation := limiter.Reserve(key)
	if !reservation.OK() {
		return 0, false
	}

	delay := reservation.Delay()
	reservation.Cancel()

	if delay <= 0 {
		return 0, false
	}

	seconds := int(math.Ceil(delay.Seconds()))
	if seconds < 1 {
		seconds = 1
	}

	return seconds, true
}
