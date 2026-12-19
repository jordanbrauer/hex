---
title: Encrypt data and manage app keys
summary: "Generate an application key, wire HEX_APP_KEY into a hex app, encrypt and decrypt with context, and rotate keys without re-encrypting everything at once."
aliases: [manage app keys, crypt and app keys, secrets, key generate, encrypt data, rotate encryption keys]
tags: [guides, security, configuration]
owner: "@jordanbrauer"
verified_until: 2027-06-18
---

# Encrypt data and manage app keys

`hex/crypt` gives an application authenticated AES-256-GCM encryption with a
small rotation story, and `hex/crypt/provider` loads the keyring from the
environment, config, or a secret manager. This guide generates a key, wires
the provider, encrypts with associated-data context, and rotates the key.

The exact API lives in [[Crypt]]; config precedence is in [[Configuration]].
Password hashing is a different job — use `hex/hash` and let it own its salts.

## Generate a key

Generate a fresh 32-byte key with the app-owned command factory:

```go
package command

import (
	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/cli"
	cryptprovider "github.com/jordanbrauer/hex/crypt/provider"
)

func Root(app *hex.App) *cobra.Command {
	root := cli.Root(cli.RootOptions{Name: "myapp", App: app})
	root.AddCommand(cryptprovider.KeyCommand())

	return root
}
```

`myapp key generate` prints a `v1:<base64url>` key to stdout. To write it
straight into an env-format file, pass a path explicitly:

```bash
myapp key generate                      # print the key once
myapp key generate --write .env         # write HEX_APP_KEY=<key> with mode 0600
myapp key generate --write .env --force # replace an existing file
```

The `--write` path is written atomically, the file is mode `0600`, and the
command never logs the key or creates a backup. Without `--force` it refuses
to replace an existing path. It rejects positional arguments without echoing
them, so a pasted secret cannot end up in an error message.

The command is provided by `hex/crypt/provider` and mounted by the
application; it is not a global `hex` command.

## Configure the keyring

Register the crypt provider after the config provider and add its defaults to
the config sources:

```go
func Config() *provider.Provider {
	return &provider.Provider{
		Sources: []fs.FS{
			cryptprovider.Configs(),
			config.Files,
		},
		EnvMap:     config.Files,
		EnvMapFile: config.EnvMapFile,
	}
}
```

```go
func Boot(kernel *hex.App) error {
	return kernel.Register(
		provider.Config(),
		provider.Log(),
		&cryptprovider.Provider{},
	)
}
```

Set the key in the environment (or an env file loaded by the config provider):

```bash
HEX_APP_KEY=v1:<base64url>
```

Key resolution runs during Boot with this precedence:

1. `cryptprovider.Provider.Source` when set (a `KeySource` backed by a secret
   manager);
2. `HEX_APP_KEY` and `HEX_APP_KEY_PREVIOUS` from the environment;
3. `crypt.key` and `crypt.previous` from the config store.

`Register` only binds a lazy singleton; it does no I/O and does not read
config. Missing or malformed keys fail Boot with a canonical crypt error. The
keyring is bound in the [[Container]] under `"crypt"`:

```go
ring, err := container.Make[*crypt.Keyring](app, "crypt")
if err != nil {
	return err
}
```

## Encrypt and decrypt

Use associated-data context to bind ciphertext to its owner or field:

```go
sealed, err := ring.EncryptString(token, crypt.WithContext("user:42"))
if err != nil {
	return err
}

plaintext, err := ring.DecryptString(sealed, crypt.WithContext("user:42"))
if err != nil {
	return err
}
```

The bytes, string, and JSON helpers share the same context rules:

```go
type secret struct {
	APIKey string `json:"api_key"`
}

sealed, err := ring.EncryptJSON(secret{APIKey: "sk-example"}, crypt.WithContext("integration:stripe"))
if err != nil {
	return err
}

var decoded secret
if err := ring.DecryptJSON(sealed, &decoded, crypt.WithContext("integration:stripe")); err != nil {
	return err
}
```

Decrypting with a different context fails with `crypt.context_mismatch`;
tampering with the envelope fails with `crypt.tampered`; a key ID the ring
does not know fails with `crypt.unknown_key`. None of those errors includes
key material or plaintext.

## Rotate the key

Rotation keeps old ciphertexts decryptable while new writes use a fresh key.

1. Generate fresh key material with a new version ID. The command prints
   `v1:<base64url>` by default; for rotation assign the new key its own ID so
   it cannot collide with the retired `v1` entry, for example with
   `crypt.GenerateKey("v2")` from a one-off secret-manager program or tool:

   ```go
   raw, err := crypt.GenerateKey("v2")
   ```

   Keep the result out of logs and shell history.

2. Put the new key in `HEX_APP_KEY` and move the old key into
   `HEX_APP_KEY_PREVIOUS` (comma-separate multiple retired keys):

   ```bash
   HEX_APP_KEY=v2:<new-base64url>
   HEX_APP_KEY_PREVIOUS=v1:<old-base64url>
   ```

3. Restart the app. `Encrypt` uses `v2`; `Decrypt` reads the key ID from each
   envelope, so existing `v1` ciphertexts still open.
4. Re-encrypt stored ciphertexts at your own pace. When none remain under
   `v1`, remove it from `HEX_APP_KEY_PREVIOUS`.

The config fallback uses `crypt.key` and `crypt.previous`:

```toml
key = "v2:<new-base64url>"
previous = ["v1:<old-base64url>"]
```

Prefer environment variables or a secret manager for production keys; TOML
files are easy to commit by accident. If your secret manager already holds
the keys, implement `cryptprovider.KeySource` (or wrap a function with
`KeySourceFunc`) and set `Provider.Source`. A source error is reported as the
canonical `crypt.key_source` error without echoing backing-system details.

## Keep secrets out of diagnostics

- `crypt.Key`, `crypt.Keyring` (value and pointer), and `cryptprovider.Provider`
  (value and pointer) redact key material and source configuration under every
  `fmt` verb and in JSON diagnostics.
- Provider logs include `key_id` and key count only.
- Validation errors never include the configured key string or plaintext.
- The generated command prints the key once to stdout when no `--write` is
  given, or writes it to a `0600` file and prints only the path.

See [[Threat model and security checklist]] for the broader key, session, CSRF,
and authorization threat model.
