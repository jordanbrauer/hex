// Package session provides transport-free server-side session management.
//
// A session is application state addressed by an opaque, crypto-random
// identifier. The core owns identifier generation, value bounds, absolute and
// idle expiry, rotation, and the Store contract; drivers in subpackages
// (hex/session/file and hex/session/sql) persist opaque session records. The
// HTTP cookie adapter lives in hex/session/http and the config/lifecycle glue
// lives in hex/session/provider.
//
// Use session when an application needs server-side state between requests
// without tying the core to Echo, HTTP cookies, or a particular persistence
// backend. Session values are JSON-encoded on save, so only JSON-serializable
// values persist; loaded values use Go's generic JSON types (map[string]any,
// []any, string, bool, float64, nil).
//
// This package imports only the standard library and hex/errors. It does not
// know about HTTP, cookies beyond transport-neutral defaults, providers,
// configuration, or authentication.
package session

import (
	"time"

	"github.com/jordanbrauer/hex/errors"
)

const (
	// DefaultLifetime is the default absolute lifetime of a session.
	DefaultLifetime = 2 * time.Hour

	// DefaultIdleTimeout is the default inactivity timeout of a session.
	DefaultIdleTimeout = 30 * time.Minute

	// DefaultMaxBytes is the default maximum size of encoded session values.
	DefaultMaxBytes = 4096

	// DefaultMaxValues is the default maximum number of keys in a session.
	DefaultMaxValues = 64

	// IDBytes is the number of random bytes in a session identifier (256 bits
	// encoded as 43 unpadded base64url characters).
	IDBytes = 32
)

// Canonical session errors. Messages are safe to surface: none carries a
// session ID, stored value, or backend detail.
var (
	// ErrNotFound means no session exists for the supplied identifier.
	ErrNotFound = errors.NotFound("session.not_found", "session not found")

	// ErrExpired means the session exceeded its absolute lifetime or idle
	// timeout.
	ErrExpired = errors.Unauthorized("session.expired", "session has expired")

	// ErrInvalidID means a session identifier is not a well-formed opaque
	// identifier produced by NewID.
	ErrInvalidID = errors.Invalid("session.invalid_id", "invalid session ID")

	// ErrInvalid means the caller supplied a nil or otherwise invalid session.
	ErrInvalid = errors.Invalid("session.invalid", "invalid session")

	// ErrInvalidConfig means session options or provider configuration are
	// invalid.
	ErrInvalidConfig = errors.Invalid("session.invalid_config", "invalid session configuration")

	// ErrInvalidKey means a session value key is empty, too long, or otherwise
	// invalid.
	ErrInvalidKey = errors.Invalid("session.invalid_key", "invalid session value key")

	// ErrInvalidValue means a session value is not JSON-serializable.
	ErrInvalidValue = errors.Invalid("session.invalid_value", "invalid session value")

	// ErrTooLarge means encoded session values exceed the configured byte
	// limit.
	ErrTooLarge = errors.Invalid("session.too_large", "session data exceeds the configured limit")

	// ErrTooManyValues means a session has more keys than configured.
	ErrTooManyValues = errors.Invalid("session.too_many_values", "session has too many values")

	// ErrCorrupt means stored session data could not be decoded or failed
	// validation.
	ErrCorrupt = errors.Internal("session.corrupt", "session data is corrupt")

	// ErrExists means a record with the same identifier already exists.
	ErrExists = errors.Conflict("session.exists", "session already exists")

	// ErrStore means a session store operation failed for a backend reason.
	ErrStore = errors.Unavailable("session.store_failed", "session store operation failed")

	// ErrRandom means the system random source failed while generating a
	// session identifier.
	ErrRandom = errors.Internal("session.random_failed", "generate session ID")
)

// Options configures a Manager. Zero values select the package defaults;
// negative durations or limits are invalid.
type Options struct {
	// Lifetime is the absolute maximum age of a session. It is fixed at
	// creation and never extended by activity. Zero uses DefaultLifetime.
	Lifetime time.Duration

	// IdleTimeout expires a session after this much inactivity. A successful
	// Load refreshes the idle deadline. Zero uses DefaultIdleTimeout.
	IdleTimeout time.Duration

	// MaxBytes bounds the encoded JSON payload (version envelope plus values)
	// written to a store. Zero uses DefaultMaxBytes.
	MaxBytes int

	// MaxValues bounds the number of keys in a session. Zero uses
	// DefaultMaxValues.
	MaxValues int

	// Clock supplies the current time. Nil uses time.Now. Injecting a clock
	// makes expiry and cleanup deterministic in tests and embeds cleanly in
	// applications with a custom time source.
	Clock func() time.Time
}

func (o Options) normalize() (Options, error) {
	if o.Lifetime == 0 {
		o.Lifetime = DefaultLifetime
	}

	if o.IdleTimeout == 0 {
		o.IdleTimeout = DefaultIdleTimeout
	}

	if o.MaxBytes == 0 {
		o.MaxBytes = DefaultMaxBytes
	}

	if o.MaxValues == 0 {
		o.MaxValues = DefaultMaxValues
	}

	if o.Lifetime < 0 || o.IdleTimeout < 0 || o.MaxBytes < 0 || o.MaxValues < 0 {
		return Options{}, ErrInvalidConfig
	}

	if o.Clock == nil {
		o.Clock = time.Now
	}

	return o, nil
}
