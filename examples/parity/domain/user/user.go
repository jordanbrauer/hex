// Package user holds the fixture application's authenticated user record and
// persistence port.
package user

import (
	"context"
	"time"

	"github.com/jordanbrauer/hex/auth"
	hexerrors "github.com/jordanbrauer/hex/errors"
)

// ErrNotFound is returned when a user row does not exist.
var ErrNotFound = hexerrors.New(hexerrors.CodeNotFound, "user not found")

// User is the stored application user. Role is the single role granted to the
// user's Principal (admin or editor).
type User struct {
	ID           string
	Email        string
	PasswordHash string
	Role         string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Repository persists users and implements the hex/auth user and password
// provider seams.
type Repository interface {
	auth.UserProvider[User]
	auth.PasswordProvider[User]
	Create(ctx context.Context, email, role, passwordHash string) (*User, error)
	SetPasswordHash(ctx context.Context, userID, encoded string) error
}
