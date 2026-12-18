// Package crypt provides authenticated encryption (AES-256-GCM) with a
// versioned keyring, associated-data context, and string, bytes, and JSON
// helpers.
//
// Use crypt when application data must be encrypted at rest or passed through
// an untrusted channel: tokens, secrets, sensitive columns, signed payloads.
// Keys are 32-byte AES-256 keys identified by a versioned key ID (for example
// "v1") and encoded as "<key-id>:<base64url>" for configuration. A Keyring
// encrypts with its current key and decrypts with either the current or any
// previous key, so rotation is a configuration change rather than a data
// migration.
//
// Associated data binds a ciphertext to a caller-supplied context such as a
// user ID, tenant, or field name. Decrypting with different context fails with
// ErrContextMismatch; tampered ciphertext fails with ErrTampered.
//
// This package is transport-free: it imports only the standard library and
// hex/errors. Password hashing and salts live in hex/hash and are not part of
// this package. The service provider that loads keys from configuration lives
// in hex/crypt/provider.
package crypt

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jordanbrauer/hex/errors"
)

const (
	// DefaultKeyID is the key identifier assigned to newly generated keys.
	DefaultKeyID = "v1"

	// KeySize is the required key length in bytes (AES-256).
	KeySize = 32

	// EnvelopeVersion names the stable ciphertext envelope format.
	EnvelopeVersion = "hxc1"

	nonceSize      = 12
	contextTagSize = 16
	gcmOverhead    = 16
	maxKeyIDLength = 64

	contextDomain = "hex.crypt.context.v1\x00"
	envelopeSep   = ":"
)

// Canonical crypt errors. Every error message is safe to surface: none of them
// carries key material, plaintext, ciphertext, or associated data.
var (
	// ErrMissingKey means no application key was configured.
	ErrMissingKey = errors.Invalid("crypt.missing_key", "encryption key is not configured")

	// ErrInvalidKey means a key was malformed, had the wrong length, or used a
	// duplicate key ID in a keyring.
	ErrInvalidKey = errors.Invalid("crypt.invalid_key", "invalid encryption key")

	// ErrUnknownKey means a ciphertext referenced a key ID the keyring does
	// not hold.
	ErrUnknownKey = errors.Invalid("crypt.unknown_key", "unknown encryption key")

	// ErrInvalidPayload means a ciphertext envelope was malformed or used an
	// unsupported format version.
	ErrInvalidPayload = errors.Invalid("crypt.invalid_payload", "invalid ciphertext payload")

	// ErrContextMismatch means decryption used different associated-data
	// context (or a different key under the same key ID) than encryption.
	ErrContextMismatch = errors.Invalid("crypt.context_mismatch", "ciphertext context mismatch")

	// ErrTampered means ciphertext authentication failed.
	ErrTampered = errors.Invalid("crypt.tampered", "ciphertext failed authentication")

	// ErrEncode means a Go value could not be encoded as JSON for encryption.
	ErrEncode = errors.Internal("crypt.encode_failed", "encode plaintext")

	// ErrRandom means the system random source failed while generating a key
	// or nonce.
	ErrRandom = errors.Internal("crypt.random_failed", "read random bytes")
)

// Key is one AES-256 encryption key with its versioned identifier. Key values
// are opaque: the raw key material is never exposed through an accessor and
// every formatting verb prints a redacted representation. Construct keys with
// ParseKey, NewKey, or GenerateKey.
type Key struct {
	id       string
	material [KeySize]byte
	aead     cipher.AEAD
}

// ParseKey parses a configured key string in the format
// "<key-id>:<base64url>" where <base64url> decodes to exactly 32 bytes. The key
// ID is a version label such as "v1".
func ParseKey(raw string) (Key, error) {
	id, encoded, ok := strings.Cut(raw, envelopeSep)
	if !ok || !validKeyID(id) || encoded == "" {
		return Key{}, ErrInvalidKey
	}

	material, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(material) != KeySize {
		return Key{}, ErrInvalidKey
	}

	return NewKey(id, material)
}

// NewKey builds a Key from an ID and exactly 32 bytes of key material. The
// material is copied; the caller's slice is never retained.
func NewKey(id string, material []byte) (Key, error) {
	if !validKeyID(id) || len(material) != KeySize {
		return Key{}, ErrInvalidKey
	}

	block, err := aes.NewCipher(material)
	if err != nil {
		return Key{}, ErrInvalidKey
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		return Key{}, ErrInvalidKey
	}

	key := Key{id: id, aead: aead}
	copy(key.material[:], material)

	return key, nil
}

// GenerateKey creates a random AES-256 key and returns its configured string
// form "<key-id>:<base64url>". The returned string is sensitive secret
// material: hand it only to the environment or a secret store, never to logs.
func GenerateKey(id string) (string, error) {
	if !validKeyID(id) {
		return "", ErrInvalidKey
	}

	material := make([]byte, KeySize)
	if _, err := rand.Read(material); err != nil {
		return "", ErrRandom.Wrap(err)
	}

	return id + envelopeSep + base64.RawURLEncoding.EncodeToString(material), nil
}

// ID returns the key's versioned identifier. The zero Key returns "".
func (k Key) ID() string { return k.id }

// String returns a redacted representation of the key. It never includes key
// material.
func (k Key) String() string { return k.redacted() }

// GoString returns a redacted representation of the key for %#v formatting.
func (k Key) GoString() string { return k.redacted() }

// Format implements fmt.Formatter so every formatting verb redacts key
// material.
func (k Key) Format(state fmt.State, _ rune) {
	_, _ = state.Write([]byte(k.redacted()))
}

func (k Key) redacted() string {
	if k.id == "" {
		return "crypt.Key(<unset>)"
	}

	return "crypt.Key(" + k.id + ":<redacted>)"
}

func (k Key) valid() bool {
	return validKeyID(k.id) && k.aead != nil
}

// Keyring holds a current encryption key and optional previous keys for
// rotation. It is immutable and safe for concurrent use. Encrypt always uses
// the current key; Decrypt selects the key named by the ciphertext envelope,
// so data encrypted with a previous key keeps decrypting until that key is
// retired.
type Keyring struct {
	current Key
	keys    map[string]Key
}

// NewKeyring builds a keyring from a current key and zero or more previous
// keys. Previous keys are accepted for decryption only. Duplicate key IDs or
// invalid keys return ErrInvalidKey.
func NewKeyring(current Key, previous ...Key) (*Keyring, error) {
	if !current.valid() {
		return nil, ErrInvalidKey
	}

	keys := make(map[string]Key, len(previous)+1)
	keys[current.id] = current

	for _, key := range previous {
		if !key.valid() {
			return nil, ErrInvalidKey
		}

		if _, exists := keys[key.id]; exists {
			return nil, ErrInvalidKey
		}

		keys[key.id] = key
	}

	return &Keyring{current: current, keys: keys}, nil
}

// ParseKeyring parses a configured current key and optional previous keys and
// builds a Keyring. An empty current key returns ErrMissingKey; malformed keys
// or duplicate key IDs return ErrInvalidKey.
func ParseKeyring(current string, previous ...string) (*Keyring, error) {
	if strings.TrimSpace(current) == "" {
		return nil, ErrMissingKey
	}

	currentKey, err := ParseKey(current)
	if err != nil {
		return nil, err
	}

	previousKeys := make([]Key, 0, len(previous))

	for _, raw := range previous {
		key, err := ParseKey(raw)
		if err != nil {
			return nil, err
		}

		previousKeys = append(previousKeys, key)
	}

	return NewKeyring(currentKey, previousKeys...)
}

// CurrentKeyID returns the ID of the key used for new encryptions.
func (r *Keyring) CurrentKeyID() string {
	if r == nil {
		return ""
	}

	return r.current.id
}

// KeyIDs returns the key IDs the ring can resolve, sorted with the current key
// first and previous keys in lexical order.
func (r *Keyring) KeyIDs() []string {
	if r == nil {
		return nil
	}

	ids := make([]string, 0, len(r.keys))
	ids = append(ids, r.current.id)

	previous := make([]string, 0, len(r.keys)-1)
	for id := range r.keys {
		if id != r.current.id {
			previous = append(previous, id)
		}
	}

	for i := 1; i < len(previous); i++ {
		for j := i; j > 0 && previous[j-1] > previous[j]; j-- {
			previous[j-1], previous[j] = previous[j], previous[j-1]
		}
	}

	return append(ids, previous...)
}

// String returns a redacted summary of the keyring. It never includes key
// material.
func (r Keyring) String() string {
	return fmt.Sprintf("crypt.Keyring(current=%s, keys=%d)", r.current.id, len(r.keys))
}

// GoString returns a redacted summary of the keyring for %#v formatting.
func (r Keyring) GoString() string { return r.String() }

// Format implements fmt.Formatter so every formatting verb redacts key
// material, including when a Keyring is formatted as a value rather than a
// pointer.
func (r Keyring) Format(state fmt.State, _ rune) {
	_, _ = state.Write([]byte(r.String()))
}

// Option configures an encrypt or decrypt operation.
type Option func(*operationOptions)

type operationOptions struct {
	aad []byte
}

// WithContext sets the associated-data context as a string. It is shorthand
// for WithAAD([]byte(value)). Decryption must supply identical context.
func WithContext(value string) Option {
	return WithAAD([]byte(value))
}

// WithAAD sets the associated-data context as bytes. The slice is copied;
// later caller mutations do not affect the operation. When multiple context
// options are supplied, the last one wins.
func WithAAD(aad []byte) Option {
	copied := append([]byte(nil), aad...)

	return func(opts *operationOptions) {
		opts.aad = copied
	}
}

func resolveOptions(opts []Option) operationOptions {
	var resolved operationOptions

	for _, opt := range opts {
		if opt != nil {
			opt(&resolved)
		}
	}

	return resolved
}

// Encrypt encrypts plaintext with the ring's current key and a fresh random
// nonce. The returned bytes are the ASCII envelope
//
//	hxc1:<key-id>:<context-tag>:<base64url(nonce || ciphertext || tag)>
//
// where the context tag and GCM associated data both bind the operation to the
// supplied context.
func (r *Keyring) Encrypt(plaintext []byte, opts ...Option) ([]byte, error) {
	if r == nil || !r.current.valid() {
		return nil, ErrInvalidKey
	}

	options := resolveOptions(opts)
	nonce := make([]byte, nonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, ErrRandom.Wrap(err)
	}

	sealed := r.current.aead.Seal(nil, nonce, plaintext, options.aad)
	payload := make([]byte, 0, nonceSize+len(sealed))
	payload = append(payload, nonce...)
	payload = append(payload, sealed...)

	envelope := EnvelopeVersion + envelopeSep +
		r.current.id + envelopeSep +
		base64.RawURLEncoding.EncodeToString(contextTag(r.current, options.aad)) + envelopeSep +
		base64.RawURLEncoding.EncodeToString(payload)

	return []byte(envelope), nil
}

// Decrypt decrypts an envelope produced by Encrypt using the key named in the
// envelope. Unknown key IDs return ErrUnknownKey, malformed envelopes return
// ErrInvalidPayload, mismatched context returns ErrContextMismatch, and failed
// authentication returns ErrTampered.
func (r *Keyring) Decrypt(ciphertext []byte, opts ...Option) ([]byte, error) {
	if r == nil || !r.current.valid() {
		return nil, ErrInvalidKey
	}

	options := resolveOptions(opts)
	env, err := parseEnvelope(ciphertext)
	if err != nil {
		return nil, err
	}

	key, ok := r.keys[env.keyID]
	if !ok {
		return nil, ErrUnknownKey
	}

	plaintext, openErr := key.aead.Open(nil, env.nonce, env.sealed, options.aad)
	wantTag := contextTag(key, options.aad)
	tagMatches := subtle.ConstantTimeCompare(env.contextTag, wantTag) == 1

	if openErr != nil {
		if tagMatches {
			return nil, ErrTampered
		}

		return nil, ErrContextMismatch
	}

	if !tagMatches {
		return nil, ErrTampered
	}

	return plaintext, nil
}

// EncryptString encrypts plaintext as a UTF-8 string and returns the envelope
// string.
func (r *Keyring) EncryptString(plaintext string, opts ...Option) (string, error) {
	encrypted, err := r.Encrypt([]byte(plaintext), opts...)
	if err != nil {
		return "", err
	}

	return string(encrypted), nil
}

// DecryptString decrypts an envelope string and returns the UTF-8 plaintext.
func (r *Keyring) DecryptString(ciphertext string, opts ...Option) (string, error) {
	plaintext, err := r.Decrypt([]byte(ciphertext), opts...)
	if err != nil {
		return "", err
	}

	return string(plaintext), nil
}

// EncryptJSON JSON-encodes value, encrypts the encoded bytes, and returns the
// envelope string.
func (r *Keyring) EncryptJSON(value any, opts ...Option) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", ErrEncode.Wrap(err)
	}

	return r.EncryptString(string(encoded), opts...)
}

// DecryptJSON decrypts an envelope produced by EncryptJSON and decodes the
// JSON plaintext into target, which must be a non-nil pointer.
func (r *Keyring) DecryptJSON(ciphertext string, target any, opts ...Option) error {
	encoded, err := r.DecryptString(ciphertext, opts...)
	if err != nil {
		return err
	}

	if err := json.Unmarshal([]byte(encoded), target); err != nil {
		return ErrInvalidPayload.Wrap(err)
	}

	return nil
}

type envelope struct {
	keyID      string
	contextTag []byte
	nonce      []byte
	sealed     []byte
}

func parseEnvelope(data []byte) (envelope, error) {
	parts := strings.Split(string(data), envelopeSep)
	if len(parts) != 4 || parts[0] != EnvelopeVersion || !validKeyID(parts[1]) {
		return envelope{}, ErrInvalidPayload
	}

	tag, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(tag) != contextTagSize {
		return envelope{}, ErrInvalidPayload
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil || len(payload) < nonceSize+gcmOverhead {
		return envelope{}, ErrInvalidPayload
	}

	return envelope{
		keyID:      parts[1],
		contextTag: tag,
		nonce:      payload[:nonceSize],
		sealed:     payload[nonceSize:],
	}, nil
}

func contextTag(key Key, aad []byte) []byte {
	mac := hmac.New(sha256.New, key.material[:])
	_, _ = mac.Write([]byte(contextDomain))
	_, _ = mac.Write(aad)

	return mac.Sum(nil)[:contextTagSize]
}

func validKeyID(id string) bool {
	if id == "" || len(id) > maxKeyIDLength {
		return false
	}

	for i := 0; i < len(id); i++ {
		c := id[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if i == 0 && !isAlphaNum {
			return false
		}

		if !isAlphaNum && c != '.' && c != '_' && c != '-' {
			return false
		}
	}

	return true
}
