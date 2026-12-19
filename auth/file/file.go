// Package file provides an htpasswd-compatible auth.UserProvider and
// auth.PasswordProvider backed by a file of user:hash lines.
//
// Entries use the standard htpasswd shape: one "username:hash" per line.
// Blank lines and lines whose first non-space character is "#" are ignored.
// Both argon2id PHC hashes produced by hex/hash and bcrypt hashes produced by
// golang.org/x/crypto/bcrypt are accepted and verified; generated files should
// use argon2id. Malformed lines, duplicate users, unknown hash formats, and
// insecure filesystem permissions fail clearly at load time rather than
// silently falling back to plaintext or a partial user set.
//
// Credentials can be loaded from an fs.FS, an OS path, bytes, a string, or an
// io.Reader so tests and demos need no separate memory provider. A provider
// loaded from an OS path can update hashes through SetPasswordHash using an
// atomic 0600 rewrite; providers loaded from the other sources are read-only.
// On Unix an OS-path htpasswd file must be a regular file (never a symlink)
// and must not grant any group or world permissions.
//
// Failures use canonical hex/errors values with generic invalid-credential
// messages; password values and stored hashes are never logged or included in
// errors.
package file

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/hash"
)

// DefaultMaxBytes bounds the encoded htpasswd input by default: 1 MiB.
const DefaultMaxBytes int64 = 1 << 20

// Canonical htpasswd provider errors. Messages are safe to surface and never
// include passwords, hashes, or file contents.
var (
	// ErrInvalidConfig means a loader was given a nil source, an empty path,
	// or invalid options.
	ErrInvalidConfig = errors.Invalid("auth.file.invalid_config", "invalid htpasswd provider configuration")

	// ErrMalformedEntry means a non-comment line did not have the user:hash
	// shape or used an invalid username.
	ErrMalformedEntry = errors.Invalid("auth.file.malformed_entry", "malformed htpasswd entry")

	// ErrInvalidHash means an entry's hash is neither argon2id PHC nor bcrypt.
	ErrInvalidHash = errors.Invalid("auth.file.invalid_hash", "unrecognized or malformed password hash")

	// ErrDuplicateUser means more than one entry defines the same username.
	ErrDuplicateUser = errors.Invalid("auth.file.duplicate_user", "duplicate htpasswd user")

	// ErrTooLarge means the source exceeds the configured byte limit.
	ErrTooLarge = errors.Invalid("auth.file.too_large", "htpasswd file exceeds the configured limit")

	// ErrInsecurePermissions means an OS-path htpasswd file is a symlink, not
	// a regular file, or grants group/world permissions.
	ErrInsecurePermissions = errors.Invalid("auth.file.insecure_permissions", "htpasswd file permissions are too open")

	// ErrReadOnly means SetPasswordHash was called on a provider loaded from
	// bytes, a string, an io.Reader, or an fs.FS.
	ErrReadOnly = errors.Invalid("auth.file.read_only", "htpasswd provider is read-only")

	// ErrInvalidUser means a username supplied to SetPasswordHash is empty or
	// contains forbidden characters.
	ErrInvalidUser = errors.Invalid("auth.file.invalid_user", "invalid htpasswd username")

	// ErrWrite means an atomic rewrite of a path-backed htpasswd file failed.
	ErrWrite = errors.Unavailable("auth.file.write_failed", "write htpasswd file")
)

// User is the application user record returned by the htpasswd provider. The
// htpasswd format stores only usernames and hashes, so its identity is the
// username; applications needing richer user records map names with
// auth/provider's FileMapper.
type User struct {
	// Username is the htpasswd login name. It is also the Principal ID.
	Username string
}

// Option configures a file Provider at load time.
type Option func(*config)

type config struct {
	roles    map[string][]string
	maxBytes int64
}

// WithRoles attaches static role claims per username to the Principal the
// provider returns. Roles are copied and never stored in the htpasswd file.
func WithRoles(roles map[string][]string) Option {
	return func(c *config) {
		if roles == nil {
			return
		}

		c.roles = make(map[string][]string, len(roles))
		for username, claims := range roles {
			c.roles[username] = append([]string(nil), claims...)
		}
	}
}

// WithMaxBytes overrides the default 1 MiB input limit. Zero or negative
// values return ErrInvalidConfig.
func WithMaxBytes(maxBytes int64) Option {
	return func(c *config) {
		c.maxBytes = maxBytes
	}
}

type entry struct {
	hash string
	line int
}

// Provider is an htpasswd-backed auth.UserProvider[User] and
// auth.PasswordProvider[User]. It is immutable unless loaded from a writable
// OS path and mutated through SetPasswordHash, and is safe for concurrent use.
type Provider struct {
	mu      sync.RWMutex
	entries map[string]entry
	lines   []string
	path    string
	roles   map[string][]string
}

var (
	_ auth.UserProvider[User]     = (*Provider)(nil)
	_ auth.PasswordProvider[User] = (*Provider)(nil)
)

var dummyPassword struct {
	once  sync.Once
	value string
}

// FromFS loads an htpasswd file from fsys at path. The returned provider is
// read-only. A nil filesystem or empty/invalid path returns ErrInvalidConfig.
func FromFS(fsys fs.FS, path string, opts ...Option) (*Provider, error) {
	if fsys == nil || strings.TrimSpace(path) == "" {
		return nil, ErrInvalidConfig.With("field", "source")
	}

	cfg, err := resolveConfig(opts)
	if err != nil {
		return nil, err
	}

	info, err := fs.Stat(fsys, path)
	if err != nil {
		return nil, ErrInvalidConfig.With("field", "path").Wrap(err)
	}

	if !info.Mode().IsRegular() {
		return nil, ErrInsecurePermissions.With("field", "path")
	}

	if info.Size() > cfg.maxBytes {
		return nil, ErrTooLarge
	}

	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		return nil, ErrInvalidConfig.With("field", "path").Wrap(err)
	}

	if int64(len(data)) > cfg.maxBytes {
		return nil, ErrTooLarge
	}

	return parse(data, cfg, "")
}

// FromPath loads an htpasswd file from an OS path. On Unix the file must be a
// regular, non-symlink file without group or world permissions. The returned
// provider supports SetPasswordHash through an atomic 0600 rewrite.
func FromPath(path string, opts ...Option) (*Provider, error) {
	if strings.TrimSpace(path) == "" {
		return nil, ErrInvalidConfig.With("field", "path")
	}

	cfg, err := resolveConfig(opts)
	if err != nil {
		return nil, err
	}

	if lstat, err := os.Lstat(path); err == nil {
		if lstat.Mode()&os.ModeSymlink != 0 || !lstat.Mode().IsRegular() {
			return nil, ErrInsecurePermissions.With("field", "path")
		}
	}

	file, err := openNoFollow(path)
	if err != nil {
		if isSymlinkOpenError(err) {
			return nil, ErrInsecurePermissions.With("field", "path")
		}

		return nil, ErrInvalidConfig.With("field", "path").Wrap(err)
	}
	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil {
		return nil, ErrInvalidConfig.With("field", "path").Wrap(err)
	}

	if !info.Mode().IsRegular() {
		return nil, ErrInsecurePermissions.With("field", "path")
	}

	if !permissionsSecure(info.Mode()) {
		return nil, ErrInsecurePermissions.With("field", "path")
	}

	if info.Size() > cfg.maxBytes {
		return nil, ErrTooLarge
	}

	data, err := io.ReadAll(io.LimitReader(file, cfg.maxBytes+1))
	if err != nil {
		return nil, ErrInvalidConfig.With("field", "path").Wrap(err)
	}

	if int64(len(data)) > cfg.maxBytes {
		return nil, ErrTooLarge
	}

	return parse(data, cfg, path)
}

// FromBytes loads htpasswd data from a byte slice. The returned provider is
// read-only.
func FromBytes(data []byte, opts ...Option) (*Provider, error) {
	cfg, err := resolveConfig(opts)
	if err != nil {
		return nil, err
	}

	if int64(len(data)) > cfg.maxBytes {
		return nil, ErrTooLarge
	}

	return parse(data, cfg, "")
}

// FromString loads htpasswd data from a string. The returned provider is
// read-only.
func FromString(data string, opts ...Option) (*Provider, error) {
	cfg, err := resolveConfig(opts)
	if err != nil {
		return nil, err
	}

	if int64(len(data)) > cfg.maxBytes {
		return nil, ErrTooLarge
	}

	return parse([]byte(data), cfg, "")
}

// FromReader loads htpasswd data from an io.Reader, bounded by the configured
// byte limit. The returned provider is read-only.
func FromReader(reader io.Reader, opts ...Option) (*Provider, error) {
	if reader == nil {
		return nil, ErrInvalidConfig.With("field", "source")
	}

	cfg, err := resolveConfig(opts)
	if err != nil {
		return nil, err
	}

	data, err := io.ReadAll(io.LimitReader(reader, cfg.maxBytes+1))
	if err != nil {
		return nil, ErrInvalidConfig.With("field", "source").Wrap(err)
	}

	if int64(len(data)) > cfg.maxBytes {
		return nil, ErrTooLarge
	}

	return parse(data, cfg, "")
}

func resolveConfig(opts []Option) (config, error) {
	cfg := config{maxBytes: DefaultMaxBytes}

	for _, option := range opts {
		if option != nil {
			option(&cfg)
		}
	}

	if cfg.maxBytes <= 0 {
		return config{}, ErrInvalidConfig.With("field", "max_bytes")
	}

	return cfg, nil
}

func parse(data []byte, cfg config, path string) (*Provider, error) {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")

	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}

	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}

	entries := make(map[string]entry)

	for index, line := range lines {
		lineNo := index + 1
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		username, encoded, ok := strings.Cut(trimmed, ":")
		if !ok {
			return nil, ErrMalformedEntry.With("line", lineNo)
		}

		username = strings.TrimSpace(username)
		encoded = strings.TrimSpace(encoded)

		if !validUsername(username) || encoded == "" {
			return nil, ErrMalformedEntry.With("line", lineNo)
		}

		if !validHash(encoded) {
			return nil, ErrInvalidHash.With("line", lineNo)
		}

		if _, exists := entries[username]; exists {
			return nil, ErrDuplicateUser.With("line", lineNo, "user", username)
		}

		entries[username] = entry{hash: encoded, line: index}
	}

	return &Provider{
		entries: entries,
		lines:   lines,
		path:    path,
		roles:   cfg.roles,
	}, nil
}

func validUsername(username string) bool {
	if username == "" || len(username) > 255 || !utf8.ValidString(username) {
		return false
	}

	if strings.TrimSpace(username) != username || strings.HasPrefix(username, "#") {
		return false
	}

	for _, r := range username {
		if r == ':' || r == utf8.RuneError || unicode.IsControl(r) || unicode.IsSpace(r) {
			return false
		}
	}

	return true
}

func validHash(encoded string) bool {
	if strings.HasPrefix(encoded, "$argon2id$") {
		return hash.ValidatePasswordHash(encoded) == nil
	}

	for _, prefix := range []string{"$2a$", "$2b$", "$2y$"} {
		if strings.HasPrefix(encoded, prefix) {
			_, err := bcrypt.Cost([]byte(encoded))

			return err == nil
		}
	}

	return false
}

// FindByID loads the htpasswd user by username. Missing users return the
// canonical generic unauthorized error.
func (p *Provider) FindByID(ctx context.Context, id string) (*User, auth.Principal, error) {
	if err := ctx.Err(); err != nil {
		return nil, auth.Principal{}, err
	}

	p.mu.RLock()
	_, ok := p.entries[id]
	roles := cloneRoles(p.roles[id])
	p.mu.RUnlock()

	if !ok {
		return nil, auth.Principal{}, auth.ErrInvalidCredentials
	}

	return &User{Username: id}, auth.NewUserPrincipal(id, roles, nil), nil
}

// Authenticate verifies identifier and password against the stored argon2id or
// bcrypt hash. Unknown users and wrong passwords return the same canonical
// generic unauthorized error; when an account is missing the provider still
// runs a dummy argon2id verification so timing does not trivially reveal
// account existence.
func (p *Provider) Authenticate(ctx context.Context, identifier, password string) (*User, auth.Principal, error) {
	if err := ctx.Err(); err != nil {
		return nil, auth.Principal{}, err
	}

	p.mu.RLock()
	found, ok := p.entries[identifier]
	roles := cloneRoles(p.roles[identifier])
	p.mu.RUnlock()

	if !ok {
		verifyDummy(password)

		return nil, auth.Principal{}, auth.ErrInvalidCredentials
	}

	if password == "" || !verifyPassword(password, found.hash) {
		return nil, auth.Principal{}, auth.ErrInvalidCredentials
	}

	return &User{Username: identifier}, auth.NewUserPrincipal(identifier, roles, nil), nil
}

// SetPasswordHash stores an already-hashed password for userID. Only providers
// loaded from an OS path are writable; other sources return ErrReadOnly. The
// hash must be an argon2id PHC or bcrypt string and is written atomically with
// mode 0600 while preserving comments and blank lines.
func (p *Provider) SetPasswordHash(ctx context.Context, userID, encoded string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if !validUsername(userID) {
		return ErrInvalidUser
	}

	if !validHash(encoded) {
		return ErrInvalidHash
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.path == "" {
		return ErrReadOnly
	}

	lines := append([]string(nil), p.lines...)
	existing, exists := p.entries[userID]

	if exists && existing.line >= 0 && existing.line < len(lines) {
		lines[existing.line] = userID + ":" + encoded
	} else {
		existing = entry{hash: encoded, line: len(lines)}
		lines = append(lines, userID+":"+encoded)
	}

	if err := writeAtomic(p.path, lines); err != nil {
		return err
	}

	p.lines = lines
	existing.hash = encoded
	p.entries[userID] = existing

	return nil
}

func verifyPassword(password, encoded string) bool {
	if strings.HasPrefix(encoded, "$argon2id$") {
		return hash.VerifyPassword(password, encoded) == nil
	}

	return bcrypt.CompareHashAndPassword([]byte(encoded), []byte(password)) == nil
}

func verifyDummy(password string) {
	dummyPassword.once.Do(func() {
		encoded, err := hash.HashPassword("hex-dummy-password")
		if err == nil {
			dummyPassword.value = encoded
		}
	})

	if dummyPassword.value != "" {
		_ = hash.VerifyPassword(password, dummyPassword.value)
	}
}

func cloneRoles(roles []string) []string {
	if roles == nil {
		return nil
	}

	out := make([]string, len(roles))
	copy(out, roles)

	return out
}

func writeAtomic(path string, lines []string) error {
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return ErrInsecurePermissions.With("field", "path")
		}
	} else if !os.IsNotExist(err) {
		return ErrWrite.Wrap(err)
	}

	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, ".htpasswd-*")
	if err != nil {
		return ErrWrite.Wrap(err)
	}

	tempName := temp.Name()
	defer func() { _ = os.Remove(tempName) }()

	contents := strings.Join(lines, "\n")
	if contents != "" {
		contents += "\n"
	}

	if err := writeTemp(temp, []byte(contents)); err != nil {
		_ = temp.Close()

		return ErrWrite.Wrap(err)
	}

	if err := os.Rename(tempName, path); err != nil {
		return ErrWrite.Wrap(err)
	}

	return nil
}

func writeTemp(file *os.File, data []byte) error {
	if err := file.Chmod(0o600); err != nil {
		return err
	}

	if _, err := file.Write(data); err != nil {
		return err
	}

	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync temp file: %w", err)
	}

	return file.Close()
}
