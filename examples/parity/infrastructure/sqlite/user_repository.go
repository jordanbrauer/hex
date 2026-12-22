package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/jordanbrauer/hex/auth"
	hexerrors "github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/hash"
	"github.com/jordanbrauer/hex/id"

	"github.com/jordanbrauer/hex/examples/parity/domain/user"
)

// UserRepository implements domain/user.Repository over SQLite.
type UserRepository struct {
	db *sql.DB
}

// NewUserRepository wires a UserRepository to db.
func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

// FindByID loads the user and its role-bearing principal.
func (r *UserRepository) FindByID(ctx context.Context, userID string) (*user.User, auth.Principal, error) {
	row := r.db.QueryRowContext(ctx,
		"SELECT id, email, password_hash, role, created_at, updated_at FROM users WHERE id = ?", userID)

	u, err := scanUser(row)
	if err != nil {
		return nil, auth.Principal{}, err
	}

	return &u, principalFor(&u), nil
}

// Authenticate verifies credentials without revealing whether the account
// exists; unknown accounts and wrong passwords return ErrInvalidCredentials.
func (r *UserRepository) Authenticate(ctx context.Context, identifier, password string) (*user.User, auth.Principal, error) {
	email := strings.ToLower(strings.TrimSpace(identifier))

	row := r.db.QueryRowContext(ctx,
		"SELECT id, email, password_hash, role, created_at, updated_at FROM users WHERE email = ?", email)

	u, err := scanUser(row)
	if err != nil {
		verifyDummy(password)

		if errors.Is(err, sql.ErrNoRows) || hexerrors.KindOf(err) == hexerrors.KindNotFound {
			return nil, auth.Principal{}, auth.ErrInvalidCredentials
		}

		return nil, auth.Principal{}, err
	}

	if err := hash.VerifyPassword(password, u.PasswordHash); err != nil {
		return nil, auth.Principal{}, auth.ErrInvalidCredentials
	}

	return &u, principalFor(&u), nil
}

// SetPasswordHash stores an encoded password hash for userID.
func (r *UserRepository) SetPasswordHash(ctx context.Context, userID, encoded string) error {
	result, err := r.db.ExecContext(ctx,
		"UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?", encoded, time.Now().UTC(), userID)
	if err != nil {
		return err
	}

	if affected, err := result.RowsAffected(); err == nil && affected == 0 {
		return user.ErrNotFound
	}

	return nil
}

// Create inserts a user with a pre-hashed password.
func (r *UserRepository) Create(ctx context.Context, email, role, passwordHash string) (*user.User, error) {
	userID := id.UUIDv7()

	now := time.Now().UTC()
	email = strings.ToLower(strings.TrimSpace(email))

	_, err := r.db.ExecContext(ctx,
		"INSERT INTO users (id, email, password_hash, role, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
		userID, email, passwordHash, role, now, now)
	if err != nil {
		return nil, err
	}

	return &user.User{
		ID:           userID,
		Email:        email,
		PasswordHash: passwordHash,
		Role:         role,
		CreatedAt:    now,
		UpdatedAt:    now,
	}, nil
}

// FindByEmail loads a user by lowercased email.
func (r *UserRepository) FindByEmail(ctx context.Context, email string) (*user.User, error) {
	row := r.db.QueryRowContext(ctx,
		"SELECT id, email, password_hash, role, created_at, updated_at FROM users WHERE email = ?",
		strings.ToLower(strings.TrimSpace(email)))

	u, err := scanUser(row)
	if err != nil {
		return nil, err
	}

	return &u, nil
}

func scanUser(row *sql.Row) (user.User, error) {
	var u user.User
	if err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt, &u.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return user.User{}, user.ErrNotFound
		}

		return user.User{}, err
	}

	return u, nil
}

func principalFor(u *user.User) auth.Principal {
	var roles []string
	if u.Role != "" {
		roles = []string{u.Role}
	}

	return auth.NewUserPrincipal(u.ID, roles, map[string]any{"email": u.Email})
}

var dummyHash = func() string {
	value, err := hash.HashPassword("parity-dummy-password")
	if err != nil {
		return ""
	}

	return value
}()

func verifyDummy(password string) {
	if dummyHash != "" {
		_ = hash.VerifyPassword(password, dummyHash)
	}
}

var (
	_ user.Repository                  = (*UserRepository)(nil)
	_ auth.UserProvider[user.User]     = (*UserRepository)(nil)
	_ auth.PasswordProvider[user.User] = (*UserRepository)(nil)
)
