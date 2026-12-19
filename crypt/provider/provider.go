// Package provider wires hex/crypt into a hex application.
//
// It loads and validates the application keyring during Boot from a KeySource
// (for example a secret manager), environment variables (HEX_APP_KEY and
// HEX_APP_KEY_PREVIOUS), or config values (crypt.key and crypt.previous). The
// resulting *crypt.Keyring is bound into the container under "crypt".
//
// Register only binds a lazy singleton: it performs no I/O and does not resolve
// configuration. Config redaction is enforced by the key and keyring types and
// by keeping key material out of logs and error diagnostics. Key rotation is
// configuration: set HEX_APP_KEY to the new key and list retired keys in
// HEX_APP_KEY_PREVIOUS (comma-separated) so existing ciphertexts keep
// decrypting.
//
// The package also exposes key-generation commands for generated applications
// (myapp key generate) through KeyCommand and KeyGenerateCommand. These are
// app-owned commands and are not mounted on the hex scaffolding CLI.
package provider

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"sync"

	"github.com/jordanbrauer/hex/config"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/crypt"
	"github.com/jordanbrauer/hex/errors"
	hexlog "github.com/jordanbrauer/hex/log"
	"github.com/jordanbrauer/hex/provider"
)

const (
	// EnvAppKey names the environment variable holding the current key.
	EnvAppKey = "HEX_APP_KEY"

	// EnvAppKeyPrevious names the environment variable holding retired keys.
	// Values are comma-separated.
	EnvAppKeyPrevious = "HEX_APP_KEY_PREVIOUS"

	// DefaultBinding is the container name for the *crypt.Keyring binding.
	DefaultBinding = "crypt"

	// DefaultNamespace is the config namespace read for key settings.
	DefaultNamespace = "crypt"
)

//go:embed config
var configFS embed.FS

// Configs returns the embedded default TOML + CUE files this provider
// contributes to hex/config. Add it to hex/config.Provider.Sources.
func Configs() fs.FS {
	sub, err := fs.Sub(configFS, "config")
	if err != nil {
		panic("crypt/provider: embedded config subdir missing: " + err.Error())
	}

	return sub
}

// KeySource supplies application key strings from an external secret manager.
// It runs during Boot, so implementations may perform I/O, but must not log or
// expose raw key material.
type KeySource interface {
	// LoadKeys returns the current key and any previous keys in configured
	// string form ("<key-id>:<base64url>").
	LoadKeys(ctx context.Context) (current string, previous []string, err error)
}

// KeySourceFunc adapts a function to KeySource.
type KeySourceFunc func(ctx context.Context) (current string, previous []string, err error)

// LoadKeys implements KeySource.
func (f KeySourceFunc) LoadKeys(ctx context.Context) (string, []string, error) {
	return f(ctx)
}

// Provider loads a crypt keyring and binds it into the container.
type Provider struct {
	provider.Base

	// Binding is the container name. Defaults to "crypt".
	Binding string

	// Namespace is the config namespace read for key settings. Defaults to
	// "crypt".
	Namespace string

	// Source, when non-nil, is the authoritative key source (for example a
	// secret manager). Environment and config keys are not consulted.
	Source KeySource

	// AllowMissingKey lets Boot succeed when no current key is configured.
	// Resolving the keyring binding then returns crypt.ErrMissingKey so an
	// app can still boot (for example to run `myapp key generate`) before
	// the first key is written. Leave false in apps that require encryption.
	AllowMissingKey bool

	state *runtimeState
}

type runtimeState struct {
	mu      sync.RWMutex
	ring    *crypt.Keyring
	missing bool
}

// Register binds the *crypt.Keyring lazily. It performs no I/O and does not
// resolve configuration; Boot parses and stores the keyring.
func (p *Provider) Register(app provider.Application) error {
	binding := p.Binding
	if binding == "" {
		binding = DefaultBinding
	}

	app.Singleton(binding, func(*container.Container) (any, error) {
		if p.state == nil {
			return nil, errors.Unavailable("crypt.not_initialized", "keyring is not initialized (Boot has not run)")
		}

		p.state.mu.RLock()
		defer p.state.mu.RUnlock()

		if p.state.missing {
			return nil, crypt.ErrMissingKey
		}

		if p.state.ring == nil {
			return nil, errors.Unavailable("crypt.not_initialized", "keyring is not initialized (Boot has not run)")
		}

		return p.state.ring, nil
	})

	return nil
}

// Boot resolves the current and previous keys, validates them into an
// immutable *crypt.Keyring, and makes it available through the container
// binding. A missing key returns crypt.ErrMissingKey; malformed keys or
// duplicate key IDs return crypt.ErrInvalidKey.
func (p *Provider) Boot(ctx context.Context, app provider.Application) error {
	var store *config.Store

	if p.Source == nil {
		resolved, err := container.Make[*config.Store](app, "config")
		if err != nil {
			return fmt.Errorf("crypt/provider: resolve config: %w", err)
		}

		store = resolved
	}

	current, previous, err := p.loadKeyStrings(ctx, store)
	if err != nil {
		return fmt.Errorf("crypt/provider: %w", err)
	}

	if strings.TrimSpace(current) == "" {
		if p.AllowMissingKey {
			p.state = &runtimeState{missing: true}
			hexlog.Info("crypt/provider: no key configured", "binding", p.binding())

			return nil
		}

		return fmt.Errorf("crypt/provider: %w", crypt.ErrMissingKey)
	}

	ring, err := crypt.ParseKeyring(current, previous...)
	if err != nil {
		return fmt.Errorf("crypt/provider: %w", err)
	}

	p.state = &runtimeState{ring: ring}
	hexlog.Info("crypt/provider: ready", "key_id", ring.CurrentKeyID(), "keys", len(ring.KeyIDs()))

	return nil
}

// Shutdown releases the provider's keyring reference. The immutable keyring
// owns no external resources.
func (p *Provider) Shutdown(context.Context, provider.Application) error {
	p.state = nil

	return nil
}

func (p *Provider) binding() string {
	if p.Binding != "" {
		return p.Binding
	}

	return DefaultBinding
}

// String returns a redacted provider summary suitable for diagnostics.
func (p Provider) String() string {
	binding := p.Binding
	if binding == "" {
		binding = DefaultBinding
	}

	namespace := p.Namespace
	if namespace == "" {
		namespace = DefaultNamespace
	}

	return fmt.Sprintf("crypt/provider.Provider{binding=%s, namespace=%s}", binding, namespace)
}

// GoString returns a redacted provider summary for %#v formatting.
func (p Provider) GoString() string { return p.String() }

// Format implements fmt.Formatter so every formatting verb redacts the
// provider's source configuration and key references.
func (p Provider) Format(state fmt.State, _ rune) {
	_, _ = state.Write([]byte(p.String()))
}

// MarshalJSON returns a redacted provider summary without Source or key
// material, so JSON diagnostics cannot leak secret-manager configuration.
func (p Provider) MarshalJSON() ([]byte, error) {
	binding := p.Binding
	if binding == "" {
		binding = DefaultBinding
	}

	namespace := p.Namespace
	if namespace == "" {
		namespace = DefaultNamespace
	}

	return json.Marshal(struct {
		Binding   string `json:"binding"`
		Namespace string `json:"namespace"`
	}{Binding: binding, Namespace: namespace})
}

// loadKeyStrings resolves key strings with documented precedence: an explicit
// KeySource wins, then environment variables, then config values.
func (p *Provider) loadKeyStrings(ctx context.Context, store *config.Store) (string, []string, error) {
	if p.Source != nil {
		current, previous, err := p.Source.LoadKeys(ctx)
		if err != nil {
			// Intentionally do not wrap the source error: it may contain secret
			// material from the backing system, and this package promises never
			// to propagate keys into diagnostics.
			return "", nil, errors.Unavailable("crypt.key_source", "load keys from key source")
		}

		return strings.TrimSpace(current), cleanKeyList(previous), nil
	}

	ns := p.Namespace
	if ns == "" {
		ns = DefaultNamespace
	}

	current := strings.TrimSpace(os.Getenv(EnvAppKey))
	if current == "" {
		current = strings.TrimSpace(store.String(ns + ".key"))
	}

	previous := configuredPreviousKeys(store, ns)

	return current, previous, nil
}

func configuredPreviousKeys(store *config.Store, namespace string) []string {
	if raw := strings.TrimSpace(os.Getenv(EnvAppKeyPrevious)); raw != "" {
		return parseKeyList(raw)
	}

	if store == nil {
		return nil
	}

	return cleanKeyList(store.StringSlice(namespace + ".previous"))
}

func parseKeyList(raw string) []string {
	return cleanKeyList(strings.Split(raw, ","))
}

func cleanKeyList(values []string) []string {
	out := make([]string, 0, len(values))

	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}

	return out
}

// Compile-time confirmation the provider participates in shutdown.
var _ provider.Shutdowner = (*Provider)(nil)
