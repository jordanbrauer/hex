package session

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"time"
)

const idLength = 43 // base64.RawURLEncoding.EncodedLen(IDBytes)

// Record is the persistence-neutral payload exchanged with a Store. Data is an
// opaque, bounded encoding owned by Manager; drivers persist it without
// interpreting its contents.
type Record struct {
	// ID is the opaque session identifier. Drivers hash it before writing at
	// rest.
	ID string

	// Data is the encoded session payload produced by Manager.
	Data []byte

	// CreatedAt is when the session was created. It does not change for the
	// life of the session.
	CreatedAt time.Time

	// LastSeenAt is the most recent successful load or save time.
	LastSeenAt time.Time

	// ExpiresAt is the absolute expiry time fixed at creation. A zero value
	// means no absolute expiry is recorded.
	ExpiresAt time.Time
}

// Expired reports whether the record is past its absolute expiry or idle
// timeout at now. A non-positive idleTimeout disables the idle check. Boundary
// times count as expired (now >= expiry).
func (r Record) Expired(now time.Time, idleTimeout time.Duration) bool {
	if !r.ExpiresAt.IsZero() && !now.Before(r.ExpiresAt) {
		return true
	}

	if idleTimeout > 0 && !r.LastSeenAt.IsZero() && !now.Before(r.LastSeenAt.Add(idleTimeout)) {
		return true
	}

	return false
}

// Store is the persistence contract shared by session drivers.
//
// Implementations must be safe for concurrent use and must validate IDs with
// ValidateID before touching storage. Raw session IDs are bearer secrets and
// must not be persisted in clear form; the shipped file and SQL drivers store
// a SHA-256 hash of the ID.
//
// Create persists a new record and returns ErrExists if the ID is already
// present. Save updates an existing record and returns ErrNotFound if the
// record is absent; it must never create a record. Load returns ErrNotFound
// for a missing record and ErrCorrupt for malformed stored data; it returns
// expired records unchanged so Manager can centralize expiry policy. Destroy
// removes a record and treats a missing record as success. GC removes records
// whose absolute expiry has passed or whose idle timeout has elapsed (when
// idleTimeout > 0), returning the number removed; drivers may also remove
// corrupt entries.
type Store interface {
	Create(ctx context.Context, record Record) error
	Load(ctx context.Context, id string) (Record, error)
	Save(ctx context.Context, record Record) error
	Destroy(ctx context.Context, id string) error
	GC(ctx context.Context, now time.Time, idleTimeout time.Duration) (int, error)
}

// NewID returns a cryptographically random session identifier: 32 bytes from
// crypto/rand encoded as 43 unpadded base64url characters.
func NewID() (string, error) {
	buf := make([]byte, IDBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", ErrRandom.Wrap(err)
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// ValidateID reports whether id is a well-formed opaque session identifier by
// checking its length, alphabet, and decoded size. Invalid IDs return
// ErrInvalidID.
func ValidateID(id string) error {
	if len(id) != idLength {
		return ErrInvalidID
	}

	decoded, err := base64.RawURLEncoding.DecodeString(id)
	if err != nil || len(decoded) != IDBytes {
		return ErrInvalidID
	}

	return nil
}
