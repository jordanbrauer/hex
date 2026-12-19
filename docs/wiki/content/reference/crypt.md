---
title: Crypt
summary: "AES-256-GCM authenticated encryption with a versioned keyring, associated-data context, rotation, canonical errors, and an app-owned key generate command."
aliases: [crypt, hex/crypt, encryption, aead, aes-gcm, keyring, app key, HEX_APP_KEY, key rotation]
tags: [reference, security]
verified_until: 2027-06-18
infobox:
  package: "`hex/crypt`"
  provider: "`hex/crypt/provider`"
  config: "`crypt.key`, `crypt.previous`, `HEX_APP_KEY`, `HEX_APP_KEY_PREVIOUS` ([[Configuration]])"
  related: "[[Encrypt data and manage app keys]], [[Configuration]], [[Providers]], [[Errors]]"
---

# Crypt

`hex/crypt` provides authenticated encryption (AEAD) over Go's standard
library AES-256-GCM. It wraps the primitives with the pieces an application
actually needs: a versioned keyring for rotation, associated-data context,
bytes/string/JSON helpers, and canonical errors. The service provider in
`hex/crypt/provider` loads keys from the environment, config, or a secret
manager and binds the keyring into the [[Container]] under `"crypt"`.

The core package is transport-free and imports only the standard library and
`hex/errors`. It never implements hashing, password salts, or key derivation:
passwords and their salts belong to `hex/hash`. JWT/OAuth signing keys are
separate material and are not managed here. There is no hand-rolled cipher
code: encryption and authentication are `crypto/aes` and `crypto/cipher` GCM
with `crypto/rand` nonces.

## When to use it

- Encrypt sensitive values at rest (tokens, secret columns, small payloads)
  or pass them through an untrusted channel.
- Bind a ciphertext to an owner or field with associated-data context, then
  reject decryption when that context changes.
- Rotate keys without re-encrypting existing rows: encrypt with the current
  key, keep retired keys in the ring for decryption.
- In a hex app, mount `cryptprovider.KeyCommand()` so operators can run
  `myapp key generate --write .env`.

Do not use `hex/crypt` for password storage (use `hex/hash`), for random
identifiers (use `hex/id`), or for long-lived streaming encryption — `Encrypt`
works on an in-memory byte slice.

## The mental model

```text
Key string       v1:<base64url(32 bytes)>
Keyring          current key + zero or more previous keys
Ciphertext       hxc1:<key-id>:<context-tag>:<base64url(nonce || ciphertext || tag)>

Encrypt: nonce = crypto/rand(12); AES-256-GCM Seal with AAD = context
Decrypt: resolve key-id, Open with AAD = context, verify context tag
```

- **AES-256-GCM** requires a 32-byte key. Shorter or longer material is
  rejected when the key is parsed or constructed.
- **Nonces are random per encryption.** The same plaintext encrypted twice
  produces different ciphertexts. Never supply or reuse a nonce manually.
- **The envelope is versioned.** The leading `hxc1` segment names the format;
  the next segment names the key ID. Unknown versions and malformed envelopes
  fail with `ErrInvalidPayload`, and unknown key IDs fail with `ErrUnknownKey`.
- **Rotation is additive.** A keyring encrypts only with its current key and
  decrypts with the key named in each ciphertext. Remove a previous key only
  after every ciphertext under that key has been re-encrypted.

The context tag is a keyed HMAC fingerprint used to distinguish a context
mismatch from ciphertext tampering; the same context is also passed to GCM as
associated data. Both must match for decryption to succeed.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Key` | `type Key struct` | Opaque AES-256 key with a versioned ID. Formatting redacts material. |
| `ParseKey` | `func ParseKey(raw string) (Key, error)` | Parses `"<key-id>:<base64url>"`; rejects bad IDs, padding, or non-32-byte keys. |
| `NewKey` | `func NewKey(id string, material []byte) (Key, error)` | Builds a key from exactly 32 bytes; copies the slice. |
| `GenerateKey` | `func GenerateKey(id string) (string, error)` | Returns a fresh random configured key string. The result is secret material. |
| `Key.ID` | `func (k Key) ID() string` | Versioned key identifier, for example `v1`. |
| `Keyring` | `type Keyring struct` | Immutable, concurrency-safe current/previous key set. |
| `NewKeyring` | `func NewKeyring(current Key, previous ...Key) (*Keyring, error)` | Rejects invalid or duplicate key IDs. |
| `ParseKeyring` | `func ParseKeyring(current string, previous ...string) (*Keyring, error)` | Parses configured strings into a ring. Empty current returns `ErrMissingKey`. |
| `Keyring.CurrentKeyID` | `func (r *Keyring) CurrentKeyID() string` | Key ID used for new encryptions. |
| `Keyring.KeyIDs` | `func (r *Keyring) KeyIDs() []string` | Current key first, then previous IDs sorted. |
| `Keyring.Encrypt` | `func (r *Keyring) Encrypt(plaintext []byte, opts ...Option) ([]byte, error)` | Returns the ASCII envelope bytes. |
| `Keyring.Decrypt` | `func (r *Keyring) Decrypt(ciphertext []byte, opts ...Option) ([]byte, error)` | Selects the key by envelope key ID. |
| `Keyring.EncryptString` / `DecryptString` | `func (r *Keyring) EncryptString(string, ...Option) (string, error)` and `func (r *Keyring) DecryptString(string, ...Option) (string, error)` | UTF-8 string helpers. |
| `Keyring.EncryptJSON` | `func (r *Keyring) EncryptJSON(value any, opts ...Option) (string, error)` | JSON-encodes then encrypts. |
| `Keyring.DecryptJSON` | `func (r *Keyring) DecryptJSON(ciphertext string, target any, opts ...Option) error` | Decrypts then decodes into `target`. |
| `WithContext` | `func WithContext(value string) Option` | String associated-data context. |
| `WithAAD` | `func WithAAD(aad []byte) Option` | Byte associated-data context; copied at option creation. |
| `DefaultKeyID` | `const DefaultKeyID = "v1"` | ID assigned to newly generated keys. |
| `KeySize` | `const KeySize = 32` | Required key size in bytes. |
| `EnvelopeVersion` | `const EnvelopeVersion = "hxc1"` | Stable ciphertext envelope version. |

Keys and keyrings implement `fmt.Stringer`, `fmt.GoStringer`, and
`fmt.Formatter`; `%v`, `%#v`, `%q`, `%x`, and friends print a redacted form and
never expose key material.

## Associated-data context

Context is how you tie a ciphertext to a record, user, tenant, or field:

```go
ring, err := crypt.ParseKeyring(os.Getenv("HEX_APP_KEY"))
if err != nil {
	return err
}

sealed, err := ring.EncryptString(token, crypt.WithContext("user:42"))
if err != nil {
	return err
}

plaintext, err := ring.DecryptString(sealed, crypt.WithContext("user:42"))
```

Decrypting with a different context (or no context) returns
`crypt.context_mismatch`. Supply the same context as a string with
`WithContext` or as bytes with `WithAAD`; both are equivalent for matching.
`WithAAD` copies its slice, so mutating the caller's buffer afterward does not
change the bound context. When multiple context options are passed, the last
one wins.

## Errors

All failures use `hex/errors` with stable codes and never carry key material,
plaintext, ciphertext, or context. The core errors are `invalid_argument` kind;
the encode/random failures are `internal` visibility, and the provider adds
`unavailable` errors for source/lifecycle failures:

| Error | Code | Kind | When |
|---|---|---|---|
| `crypt.ErrMissingKey` | `crypt.missing_key` | `invalid_argument` | No current key was configured. |
| `crypt.ErrInvalidKey` | `crypt.invalid_key` | `invalid_argument` | Malformed key, wrong length, bad key ID, or duplicate ID in a ring. |
| `crypt.ErrUnknownKey` | `crypt.unknown_key` | `invalid_argument` | Ciphertext names a key ID the ring does not hold. |
| `crypt.ErrInvalidPayload` | `crypt.invalid_payload` | `invalid_argument` | Malformed envelope, unsupported version, bad base64, or JSON decode failure. |
| `crypt.ErrContextMismatch` | `crypt.context_mismatch` | `invalid_argument` | Decryption context differs (or a different key is configured under the same ID). |
| `crypt.ErrTampered` | `crypt.tampered` | `invalid_argument` | GCM authentication or the context tag failed. |
| `crypt.ErrEncode` | `crypt.encode_failed` | `internal` | A Go value could not be JSON-encoded for encryption (internal visibility). |
| `crypt.ErrRandom` | `crypt.random_failed` | `internal` | `crypto/rand` failed while generating a nonce or key (internal visibility). |
| provider source error | `crypt.key_source` | `unavailable` | A `KeySource` failed to load keys; the backing cause is intentionally omitted. |
| provider not ready | `crypt.not_initialized` | `unavailable` | The keyring binding was resolved before Boot or after Shutdown. |

Use `errors.Is` for sentinels and `errors.CodeOf` for the stable code.

## Provider

`hex/crypt/provider` loads the keyring during **Boot** and binds
`*crypt.Keyring` under `"crypt"` (configurable with `Binding`). **Register**
only installs a lazy singleton: it performs no I/O and does not resolve
configuration, so the config provider may be registered before or after it.
`Shutdown` releases the provider's keyring reference.

| Field | Default | Meaning |
|---|---|---|
| `Binding` | `"crypt"` | Container name for the `*crypt.Keyring`. |
| `Namespace` | `"crypt"` | Config namespace read for `key` and `previous`. |
| `Source` | `nil` | Optional `KeySource` used during Boot (for example a secret manager). |
| `AllowMissingKey` | `false` | Let Boot succeed without a current key; resolving `"crypt"` returns `crypt.ErrMissingKey` until one is set (used by generated auth apps so `key generate` works first). |

### Key resolution precedence

Keys resolve in this order:

1. **`Source`** — when set, its `LoadKeys(ctx)` result is authoritative and
   environment/config keys are ignored. Errors from the source are reduced to
   the canonical `crypt.key_source` error so material cannot leak into logs.
2. **Environment** — `HEX_APP_KEY` for the current key and
   `HEX_APP_KEY_PREVIOUS` for retired keys. The previous value is
   comma-separated; whitespace around entries is trimmed.
3. **Config** — `crypt.key` and `crypt.previous` from the `hex/config` store.
   Because the store layers `.env.<environment> > .env > config/*.toml`, a
   config-bound environment variable still follows the framework's normal
   precedence.

A missing current key fails Boot with `crypt.missing_key`; malformed keys or
duplicate key IDs fail with `crypt.invalid_key`. Logs and diagnostics include
the key ID and key count, never key material. The provider ships
`Configs()` with `crypt.toml` and `crypt.cue` defaults; add it to the config
provider's `Sources`:

```go
Sources: []fs.FS{
	cryptprovider.Configs(),
	config.Files,
},
```

```toml
# crypt.toml defaults contributed by hex/crypt/provider
key = ""
previous = []
```

```cue
// crypt.cue schema contributed by hex/crypt/provider
key?:      string
previous?: [...string]
```

A secret manager plugs in through `KeySource` (or the `KeySourceFunc`
adapter):

```go
p := &cryptprovider.Provider{
	Source: cryptprovider.KeySourceFunc(func(ctx context.Context) (string, []string, error) {
		return vault.CurrentAppKey(ctx)
	}),
}
```

### Key generation command

`KeyCommand()` returns an app-owned `key` command group with a `generate`
subcommand; `KeyGenerateCommand()` returns the `generate` command alone. Mount
the group on the generated application's root command:

```go
root.AddCommand(cryptprovider.KeyCommand())
```

That produces:

```bash
myapp key generate                  # print a fresh v1:<base64url> key to stdout
myapp key generate --write .env     # write HEX_APP_KEY=<key> to .env (mode 0600)
myapp key generate --write .env --force
```

The key is 32 random bytes encoded as unpadded base64url with the `v1` ID.
Without `--write` it prints only the key to stdout. With `--write PATH` it
writes an env-format file containing `HEX_APP_KEY=<key>` atomically with mode
`0600`, prints only a path confirmation, never logs the key, never creates a
backup, and refuses to replace an existing file unless `--force` is passed.
The command accepts no secret-bearing arguments or flags: rejected positional
arguments are not echoed. It is deliberately not part of the global `hex`
scaffolding CLI.

## Rotating keys

Rotation is a configuration change, not a data migration:

1. Generate a new key with a new ID, for example `v2:<base64url>`.
2. Set `HEX_APP_KEY` to the new key and put the retired key in
   `HEX_APP_KEY_PREVIOUS` (or update `crypt.key`/`crypt.previous`).
3. Restart or re-bootstrap. New encryptions use `v2`; existing `v1`
   ciphertexts keep decrypting.
4. Re-encrypt stored ciphertexts at your own pace, then remove `v1` from the
   previous list.

`Keyring.KeyIDs()` reports the active ring, current key first; `Encrypt`
always writes the current key ID into the envelope.

## Security notes

- Never log, print, or commit raw key strings. `Key` and `Keyring` redact
  themselves, and provider diagnostics log only IDs and counts.
- Prefer `HEX_APP_KEY` from the process environment or a secret manager over
  TOML files, which are easy to commit by accident.
- The same key must not be reused as a password hash, JWT signing key, or
  other protocol primitive; keep key material purpose-specific.
- A context mismatch and a wrong key under the same key ID both fail closed;
  key IDs are intended to be unique per key.
- Ciphertexts are authenticated, not hidden from size analysis; encrypt only
  what you need and avoid treating ciphertext as opaque for untrusted size
  limits.

See [[Encrypt data and manage app keys]] for an end-to-end setup and rotation
walkthrough, [[Threat model and security checklist]] for key/secrets threats
and residual risks, [[Configuration]] for config layering, and
[ADR-0037](../../../../docs/adr/0037-auth-sessions-guards-and-typed-authorization.md)
for the auth/security direction.
