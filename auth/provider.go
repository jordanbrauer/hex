package auth

import (
	"context"
	"encoding/json"
	"fmt"
)

// UserProvider is the lookup port for an application's user records. The
// provider maps its persistence or identity-provider data into the typed user
// pointer plus a framework Principal. Session and basic guards use FindByID;
// JWT/API-key/OAuth providers may implement only this interface.
type UserProvider[T any] interface {
	// FindByID loads the user and its principal by stable identifier.
	FindByID(ctx context.Context, id string) (*T, Principal, error)
}

// PasswordProvider is the password verification port. Password-capable
// providers implement both UserProvider[T] and PasswordProvider[T]; providers
// that authenticate non-password credentials do not need dummy password
// methods. SetPasswordHash receives a hash produced by hex/hash and never a
// plaintext password.
type PasswordProvider[T any] interface {
	// Authenticate verifies an identifier and password and returns the user
	// and principal on success. Failures should return a generic canonical
	// unauthorized error without revealing whether the account exists.
	Authenticate(ctx context.Context, identifier, password string) (*T, Principal, error)
	// SetPasswordHash stores a password hash for the supplied user ID.
	SetPasswordHash(ctx context.Context, userID, hash string) error
}

// Credentials is the transport-neutral identifier/password pair accepted by
// login helpers and password providers. Formatting redacts the password so
// accidental logging does not leak plaintext credentials.
type Credentials struct {
	// Identifier is the login identifier (username, email, or equivalent).
	Identifier string
	// Password is the plaintext password supplied for verification only.
	Password string
}

// String returns a redacted representation of the credentials. It never
// includes the password.
func (c Credentials) String() string {
	switch {
	case c.Identifier == "" && c.Password == "":
		return "auth.Credentials(<empty>)"
	case c.Password == "":
		return "auth.Credentials(" + c.Identifier + ":<empty>)"
	default:
		return "auth.Credentials(" + c.Identifier + ":<redacted>)"
	}
}

// GoString returns a redacted representation for %#v formatting.
func (c Credentials) GoString() string {
	return c.String()
}

// Format implements fmt.Formatter so every formatting verb redacts the
// password.
func (c Credentials) Format(state fmt.State, _ rune) {
	_, _ = state.Write([]byte(c.String()))
}

// MarshalJSON returns a redacted JSON representation so structured logging and
// diagnostics never serialize the plaintext password.
func (c Credentials) MarshalJSON() ([]byte, error) {
	password := ""
	if c.Password != "" {
		password = "<redacted>"
	}

	return json.Marshal(struct {
		Identifier string `json:"identifier"`
		Password   string `json:"password,omitempty"`
	}{
		Identifier: c.Identifier,
		Password:   password,
	})
}
