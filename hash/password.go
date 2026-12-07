// Package hash provides password hashing (argon2id) and HMAC signature
// helpers.
//
// Passwords: use HashPassword to produce a self-describing hash string
// (parameters + salt embedded), and VerifyPassword to check. The string
// format matches the standard PHC (argon2id) encoding used by every
// modern library, so it is portable across languages.
//
// HMAC: HMACSHA256 and HMACSHA512 return hex-encoded MACs. VerifyHMAC
// uses constant-time comparison.
package hash

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// -- password (argon2id PHC) ----------------------------------------------

// Argon2Params are the tuning knobs for argon2id hashing. The defaults
// returned by DefaultArgon2Params match the OWASP 2024 recommendation
// (memory=19MiB, time=2, parallelism=1).
type Argon2Params struct {
	Memory      uint32 // KiB
	Time        uint32 // iterations
	Parallelism uint8
	SaltLength  uint32 // bytes
	KeyLength   uint32 // bytes
}

// DefaultArgon2Params returns the OWASP-recommended parameters. Dial
// down for slow hardware or up for production hardening by copying the
// result and passing it to HashPasswordWith:
//
//	p := hash.DefaultArgon2Params()
//	p.Memory = 64 * 1024
//	h, err := hash.HashPasswordWith(pw, p)
func DefaultArgon2Params() Argon2Params {
	return Argon2Params{
		Memory:      19 * 1024,
		Time:        2,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	}
}

// validate rejects parameters that would produce a broken or trivially
// weak hash. Minimums follow RFC 9106 / OWASP guidance.
func (p Argon2Params) validate() error {
	switch {
	case p.Memory == 0:
		return errors.New("hash: Memory is zero")
	case p.Time == 0:
		return errors.New("hash: Time is zero")
	case p.Parallelism == 0:
		return errors.New("hash: Parallelism is zero")
	case p.SaltLength < 8:
		return fmt.Errorf("hash: SaltLength %d below minimum 8", p.SaltLength)
	case p.KeyLength < 16:
		return fmt.Errorf("hash: KeyLength %d below minimum 16", p.KeyLength)
	}

	return nil
}

// HashPassword returns the PHC-encoded argon2id hash of password using
// DefaultArgon2Params.
func HashPassword(password string) (string, error) {
	return HashPasswordWith(password, DefaultArgon2Params())
}

// HashPasswordWith is HashPassword with explicit params.
func HashPasswordWith(password string, p Argon2Params) (string, error) {
	if password == "" {
		return "", errors.New("hash: password is empty")
	}

	if err := p.validate(); err != nil {
		return "", err
	}

	salt := make([]byte, p.SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("hash: read salt: %w", err)
	}

	key := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Parallelism, p.KeyLength)

	// PHC format: $argon2id$v=<v>$m=<mem>,t=<time>,p=<parallel>$<salt>$<key>
	b64 := base64.RawStdEncoding.EncodeToString

	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.Memory, p.Time, p.Parallelism,
		b64(salt), b64(key),
	), nil
}

// VerifyPassword returns nil if password hashes to encoded (which must be
// a PHC-format string produced by HashPassword or any argon2id-compatible
// tool). Errors on malformed input; ErrMismatch on wrong password.
func VerifyPassword(password, encoded string) error {
	if password == "" {
		return errors.New("hash: password is empty")
	}

	if encoded == "" {
		return errors.New("hash: encoded hash is empty")
	}

	parts := strings.Split(encoded, "$")
	// PHC: ["", "argon2id", "v=19", "m=...,t=...,p=...", "<salt>", "<key>"]
	if len(parts) != 6 || parts[1] != "argon2id" {
		return errors.New("hash: not an argon2id PHC string")
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil {
		return fmt.Errorf("hash: parse version: %w", err)
	}

	var mem, t uint32
	var par uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &mem, &t, &par); err != nil {
		return fmt.Errorf("hash: parse params: %w", err)
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return fmt.Errorf("hash: decode salt: %w", err)
	}

	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return fmt.Errorf("hash: decode key: %w", err)
	}

	got := argon2.IDKey([]byte(password), salt, t, mem, par, uint32(len(want))) //nolint:gosec // G115: key length comes from the stored PHC hash; a >4GiB digest is not addressable

	if subtle.ConstantTimeCompare(got, want) != 1 {
		return ErrMismatch
	}

	return nil
}

// ErrMismatch is returned by VerifyPassword when the password does not
// match the encoded hash. Distinct from format-parsing errors so callers
// can react (e.g. increment failure counters) only for real mismatches.
var ErrMismatch = errors.New("hash: password mismatch")

// -- HMAC -----------------------------------------------------------------

// HMACSHA256 returns hex(HMAC-SHA256(key, msg)).
func HMACSHA256(key, msg []byte) string {
	h := hmac.New(sha256.New, key)
	h.Write(msg)

	return hex.EncodeToString(h.Sum(nil))
}

// HMACSHA512 returns hex(HMAC-SHA512(key, msg)).
func HMACSHA512(key, msg []byte) string {
	h := hmac.New(sha512.New, key)
	h.Write(msg)

	return hex.EncodeToString(h.Sum(nil))
}

// VerifyHMACSHA256 constant-time compares mac (hex string) against the
// HMAC of msg under key.
func VerifyHMACSHA256(key, msg []byte, mac string) bool {
	return verifyHex(HMACSHA256(key, msg), mac)
}

// VerifyHMACSHA512 constant-time compares mac (hex string) against the
// HMAC of msg under key.
func VerifyHMACSHA512(key, msg []byte, mac string) bool {
	return verifyHex(HMACSHA512(key, msg), mac)
}

func verifyHex(want, got string) bool {
	// Decode-then-compare so length differences do not leak via string
	// comparison; ConstantTimeCompare short-circuits on length mismatch
	// but the exit is safe (an attacker learns only that lengths differ).
	wb, err1 := hex.DecodeString(want)
	gb, err2 := hex.DecodeString(got)

	if err1 != nil || err2 != nil {
		return false
	}

	return subtle.ConstantTimeCompare(wb, gb) == 1
}
