package authhttp

import (
	"time"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/ratelimit"
)

const (
	// DefaultThrottleLimit is the default maximum number of failed (or counted)
	// login attempts per key inside DefaultThrottleWindow.
	DefaultThrottleLimit = 5

	// DefaultThrottleWindow is the default login throttle window.
	DefaultThrottleWindow = 15 * time.Minute

	// DefaultThrottleMaxKeys bounds the number of tracked IP+identifier keys.
	DefaultThrottleMaxKeys = 4096
)

// ErrRateLimited is the canonical throttling failure returned by
// SessionGuard.Attempt when a key has exhausted its login budget. It never
// reveals whether the supplied account exists.
var ErrRateLimited = errors.RateLimited(errors.CodeRateLimited, "too many login attempts")

// ThrottleOptions configures the login throttle used by SessionGuard.Attempt.
// The zero value selects the enabled default policy: 5 failures per 15 minutes
// per IP+identifier, with failures only consuming tokens. Set CountAttempts to
// true to charge every attempt, successful or not, or Disabled to turn the
// throttle off.
type ThrottleOptions struct {
	// Disabled turns the throttle off.
	Disabled bool

	// Limit is the token-bucket burst size. Zero uses DefaultThrottleLimit.
	Limit int

	// Window is the refill horizon. Zero uses DefaultThrottleWindow. The
	// underlying ratelimit.KeyedLimiter refills at Limit/Window tokens per
	// second with a burst of Limit.
	Window time.Duration

	// CountAttempts charges every login attempt instead of only failures.
	// When false (the default), successful logins do not consume tokens.
	CountAttempts bool

	// MaxKeys bounds the number of tracked keys. Zero uses
	// DefaultThrottleMaxKeys.
	MaxKeys int
}

// Throttle wraps hex/ratelimit's KeyedLimiter with login-attempt semantics:
// per-key token buckets, an optional failure-only mode, and canonical
// rate_limited errors. It is safe for concurrent use.
type Throttle struct {
	opts    ThrottleOptions
	limiter *ratelimit.KeyedLimiter
}

// DefaultThrottleOptions returns the default enabled login throttle policy.
func DefaultThrottleOptions() ThrottleOptions {
	return ThrottleOptions{
		Limit:    DefaultThrottleLimit,
		Window:   DefaultThrottleWindow,
		MaxKeys:  DefaultThrottleMaxKeys,
		Disabled: false,
	}
}

// NewThrottle validates options and builds a login Throttle.
func NewThrottle(opts ThrottleOptions) (*Throttle, error) {
	normalized, err := opts.normalize()
	if err != nil {
		return nil, err
	}

	throttle := &Throttle{opts: normalized}
	if normalized.Disabled {
		return throttle, nil
	}

	rate := float64(normalized.Limit) / normalized.Window.Seconds()
	throttle.limiter = ratelimit.NewKeyed(rate, normalized.Limit, normalized.MaxKeys)

	return throttle, nil
}

// Options returns a copy of the normalized throttle options.
func (t *Throttle) Options() ThrottleOptions {
	if t == nil {
		return ThrottleOptions{}
	}

	return t.opts
}

func (o ThrottleOptions) normalize() (ThrottleOptions, error) {
	if o.Limit == 0 {
		o.Limit = DefaultThrottleLimit
	}

	if o.Limit < 0 {
		return ThrottleOptions{}, ErrInvalidConfig.With("field", "throttle.limit")
	}

	if o.Window == 0 {
		o.Window = DefaultThrottleWindow
	}

	if o.Window < 0 {
		return ThrottleOptions{}, ErrInvalidConfig.With("field", "throttle.window")
	}

	if o.MaxKeys == 0 {
		o.MaxKeys = DefaultThrottleMaxKeys
	}

	if o.MaxKeys < 0 {
		return ThrottleOptions{}, ErrInvalidConfig.With("field", "throttle.max_keys")
	}

	return o, nil
}

func (t *Throttle) allows(key string) bool {
	if t == nil || t.opts.Disabled || t.limiter == nil {
		return true
	}

	if t.opts.CountAttempts {
		return t.limiter.Allow(key)
	}

	// Failure-only mode: inspect available tokens without consuming one; only a
	// failed verification charges the bucket through fail.
	return t.limiter.Tokens(key) >= 1
}

func (t *Throttle) fail(key string) {
	if t == nil || t.opts.Disabled || t.limiter == nil || t.opts.CountAttempts {
		return
	}

	_ = t.limiter.Allow(key)
}
