// Package provider wires managed RBAC into a hex application.
//
// It contributes embedded auth.toml/auth.cue defaults for the [rbac] table in
// the auth config namespace (auth.rbac.*), resolves enable/dialect settings
// with environment overrides, and
// during Boot constructs the neutral hex/policy/sql authz_rules adapter over
// the bound hex/db *sql.DB, builds the hex/auth/rbac Enforcer/Service/Enricher,
// and binds them into the container. Auth flows pick up the enricher through
// the default "rbac.enricher" binding used by hex/auth/provider, so session,
// basic, file, and custom providers receive RBAC-authoritative Principal.Roles
// and the RBAC Service is installed in authenticated request context.
//
// Provider order matters: config, database, and this RBAC provider must boot
// before hex/auth/provider resolves the enricher. A registered but disabled
// provider (auth.rbac.enabled = false or HEX_RBAC_ENABLED=false) resolves no
// database/enforcer and leaves provider/IdP role claims untouched; its
// component bindings return auth.rbac.disabled.
//
// Register only installs lazy singleton closures: it performs no I/O, starts
// no goroutines, and never resolves config, the database, or a factory. Boot
// resolves config and the database, loads authz_rules, and activates the
// bindings. Reload refreshes stored rules in place on the existing enforcer
// when the database/dialect are unchanged, preserving the Service/Enricher
// objects consumed by auth guards; otherwise it builds a replacement set
// transactionally and keeps previously active services on failure. Shutdown
// clears active state and cached bindings. The provider never owns or closes
// the database and never runs migrations; applications own the authz_rules
// migration generated from hex/policy/sql.
package provider

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/jordanbrauer/hex/auth/rbac"
	"github.com/jordanbrauer/hex/config"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/log"
	"github.com/jordanbrauer/hex/policy"
	policysql "github.com/jordanbrauer/hex/policy/sql"
	"github.com/jordanbrauer/hex/provider"
)

const (
	// DefaultBinding is the container key for the resolved *Services.
	DefaultBinding = "rbac"

	// DefaultConfigBinding is the container key for the resolved *Config.
	DefaultConfigBinding = "rbac.config"

	// DefaultServiceBinding is the container key for the *rbac.Service.
	DefaultServiceBinding = "rbac.service"

	// DefaultEnricherBinding is the container key for the *rbac.Enricher.
	// hex/auth/provider resolves it by default to enrich guards' Principals.
	DefaultEnricherBinding = "rbac.enricher"

	// DefaultEnforcerBinding is the container key for the underlying
	// *policy.Enforcer.
	DefaultEnforcerBinding = "rbac.enforcer"

	// DefaultNamespace is the config namespace read for RBAC settings.
	DefaultNamespace = "auth.rbac"

	// DefaultDBBinding is the container key resolved for the *sql.DB.
	DefaultDBBinding = "db"

	// DefaultDBNamespace is the config namespace read for database.driver when
	// auth.rbac.dialect is empty.
	DefaultDBNamespace = "database"

	// EnvEnabled overrides auth.rbac.enabled ("true"/"false").
	EnvEnabled = "HEX_RBAC_ENABLED"

	// EnvDialect overrides auth.rbac.dialect and the database.driver fallback.
	EnvDialect = "HEX_RBAC_DIALECT"
)

// Canonical RBAC provider errors. Messages are safe to surface and never
// include database DSNs, policy rows, roles, or subjects.
var (
	// ErrInvalidConfig means RBAC provider configuration, dialect selection,
	// or a required dependency is invalid.
	ErrInvalidConfig = errors.Invalid("auth.rbac.invalid_config", "invalid RBAC provider configuration")

	// ErrNotInitialized means an RBAC binding was resolved before Boot or
	// after Shutdown.
	ErrNotInitialized = errors.Unavailable("auth.rbac.not_initialized", "RBAC provider is not initialized (Boot has not run)")

	// ErrDisabled means managed RBAC is disabled by configuration while a
	// component binding requiring the service/enricher/enforcer was resolved.
	ErrDisabled = errors.Unavailable("auth.rbac.disabled", "RBAC provider is disabled")
)

//go:embed config
var configFS embed.FS

// Configs returns the embedded auth.toml + auth.cue defaults for the auth
// namespace ([rbac] table) this provider contributes to hex/config. Add it to
// hex/config.Provider.Sources.
func Configs() fs.FS {
	sub, err := fs.Sub(configFS, "config")
	if err != nil {
		panic("rbac/provider: embedded config subdir missing: " + err.Error())
	}

	return sub
}

// Config is the resolved RBAC provider configuration. It is bound into the
// container as *Config for diagnostics and application wiring.
type Config struct {
	// Enabled reports whether managed RBAC is active. When false the provider
	// resolves no database or enforcer and leaves custom role claims alone.
	Enabled bool

	// Dialect is the normalized SQL dialect used by hex/policy/sql.
	Dialect policysql.Dialect
}

// Services holds the resolved RBAC provider values bound into the container
// after Boot. It is immutable after activation; Reload swaps the whole value.
type Services struct {
	// Config is the resolved RBAC configuration.
	Config *Config

	// Enforcer is the underlying hex/policy enforcer over the neutral SQL
	// adapter. Nil when disabled.
	Enforcer *policy.Enforcer

	// Service is the RBAC service over Enforcer. Nil when disabled.
	Service *rbac.Service

	// Enricher populates Principal.Roles from Service. Nil when disabled.
	Enricher *rbac.Enricher
}

// Provider wires managed RBAC into a hex application.
type Provider struct {
	provider.Base

	// Binding is the container key for *Services. Defaults to "rbac"; derived
	// bindings are "<Binding>.config", ".service", ".enricher", and
	// ".enforcer".
	Binding string

	// Namespace is the config namespace read for RBAC settings. Defaults to
	// "auth.rbac".
	Namespace string

	// DBBinding is the container key resolved for the *sql.DB. Defaults to
	// "db".
	DBBinding string

	// DBNamespace is the config namespace read for database.driver when
	// auth.rbac.dialect is empty. Defaults to "database".
	DBNamespace string

	mu       sync.RWMutex
	services *Services
	activeDB *sql.DB
}

// Register installs lazy singleton bindings for Services, Config, Service,
// Enricher, and Enforcer. It performs no I/O, starts no goroutines, and never
// resolves config, the database, or a policy adapter; those resolve in Boot.
func (p *Provider) Register(app provider.Application) error {
	binding := p.binding()

	app.Singleton(binding, func(*container.Container) (any, error) {
		p.mu.RLock()
		defer p.mu.RUnlock()

		if p.services == nil {
			return nil, ErrNotInitialized
		}

		return p.services, nil
	})

	app.Singleton(binding+".config", func(*container.Container) (any, error) {
		p.mu.RLock()
		defer p.mu.RUnlock()

		if p.services == nil || p.services.Config == nil {
			return nil, ErrNotInitialized
		}

		return p.services.Config, nil
	})

	app.Singleton(binding+".service", func(*container.Container) (any, error) {
		p.mu.RLock()
		defer p.mu.RUnlock()

		return p.component(p.services == nil, p.services != nil && p.services.Config != nil && p.services.Config.Enabled, func() any {
			return p.services.Service
		}, p.services != nil && p.services.Service != nil)
	})

	app.Singleton(binding+".enricher", func(*container.Container) (any, error) {
		p.mu.RLock()
		defer p.mu.RUnlock()

		return p.component(p.services == nil, p.services != nil && p.services.Config != nil && p.services.Config.Enabled, func() any {
			return p.services.Enricher
		}, p.services != nil && p.services.Enricher != nil)
	})

	app.Singleton(binding+".enforcer", func(*container.Container) (any, error) {
		p.mu.RLock()
		defer p.mu.RUnlock()

		return p.component(p.services == nil, p.services != nil && p.services.Config != nil && p.services.Config.Enabled, func() any {
			return p.services.Enforcer
		}, p.services != nil && p.services.Enforcer != nil)
	})

	return nil
}

func (p *Provider) component(uninitialized, enabled bool, value func() any, ready bool) (any, error) {
	if uninitialized {
		return nil, ErrNotInitialized
	}

	if !enabled || !ready {
		return nil, ErrDisabled
	}

	return value(), nil
}

// Boot resolves configuration and the database, loads authz_rules, and wires
// the RBAC service/enricher bindings.
func (p *Provider) Boot(ctx context.Context, app provider.Application) error {
	return p.Reload(ctx, app)
}

// Reload resolves current config/environment and database settings. When
// enabled with the same database and dialect, it reloads stored rules into the
// existing enforcer so Service/Enricher identities and auth guard wiring stay
// intact; otherwise it builds a replacement set and swaps it only on success.
// A disabled configuration clears active components without touching the
// database. On error the previously active services remain effective.
func (p *Provider) Reload(_ context.Context, app provider.Application) error {
	store, err := container.Make[*config.Store](app, "config")
	if err != nil {
		return fmt.Errorf("rbac/provider: resolve config: %w", err)
	}

	cfg, err := p.resolveConfig(store)
	if err != nil {
		return err
	}

	if !cfg.Enabled {
		services := &Services{Config: &cfg}
		if err := p.activate(app, services, nil); err != nil {
			return err
		}

		log.Info("rbac/provider: disabled", "binding", p.binding())

		return nil
	}

	sqldb, err := container.Make[*sql.DB](app, p.dbBinding())
	if err != nil {
		return fmt.Errorf("rbac/provider: resolve database %q: %w", p.dbBinding(), err)
	}

	p.mu.RLock()
	active := p.services
	activeDB := p.activeDB
	p.mu.RUnlock()

	if active != nil &&
		active.Enforcer != nil &&
		active.Service != nil &&
		active.Enricher != nil &&
		active.Config != nil &&
		active.Config.Enabled &&
		activeDB == sqldb &&
		active.Config.Dialect == cfg.Dialect {
		if err := active.Enforcer.LoadPolicy(); err != nil {
			return fmt.Errorf("rbac/provider: reload policy: %w", err)
		}

		refreshed := *active
		refreshed.Config = &cfg

		if err := p.activate(app, &refreshed, sqldb); err != nil {
			return err
		}

		log.Info("rbac/provider: reloaded", "binding", p.binding(), "dialect", string(cfg.Dialect))

		return nil
	}

	storeAdapter, err := policysql.New(sqldb, policysql.Options{Dialect: cfg.Dialect})
	if err != nil {
		return fmt.Errorf("rbac/provider: sql store: %w", err)
	}

	enforcer, err := rbac.NewEnforcer(storeAdapter)
	if err != nil {
		return fmt.Errorf("rbac/provider: enforcer: %w", err)
	}

	service, err := rbac.New(enforcer)
	if err != nil {
		return fmt.Errorf("rbac/provider: service: %w", err)
	}

	enricher, err := rbac.NewEnricher(service)
	if err != nil {
		return fmt.Errorf("rbac/provider: enricher: %w", err)
	}

	services := &Services{
		Config:   &cfg,
		Enforcer: enforcer,
		Service:  service,
		Enricher: enricher,
	}

	if err := p.activate(app, services, sqldb); err != nil {
		return err
	}

	log.Info("rbac/provider: ready", "binding", p.binding(), "dialect", string(cfg.Dialect))

	return nil
}

func (p *Provider) activate(app provider.Application, services *Services, db *sql.DB) error {
	p.mu.Lock()
	p.services = services
	p.activeDB = db
	p.mu.Unlock()

	// Reinstall lazy bindings so previously resolved singleton values are
	// cleared and resolve the newly activated services.
	return p.Register(app)
}

// Shutdown clears active RBAC state and cached bindings without closing the
// shared database. Resolving bindings afterwards returns ErrNotInitialized.
func (p *Provider) Shutdown(_ context.Context, app provider.Application) error {
	p.mu.Lock()
	p.services = nil
	p.activeDB = nil
	p.mu.Unlock()

	if app != nil {
		return p.Register(app)
	}

	return nil
}

func (p *Provider) binding() string {
	if p.Binding != "" {
		return p.Binding
	}

	return DefaultBinding
}

func (p *Provider) namespace() string {
	if p.Namespace != "" {
		return p.Namespace
	}

	return DefaultNamespace
}

func (p *Provider) dbBinding() string {
	if p.DBBinding != "" {
		return p.DBBinding
	}

	return DefaultDBBinding
}

func (p *Provider) dbNamespace() string {
	if p.DBNamespace != "" {
		return p.DBNamespace
	}

	return DefaultDBNamespace
}

func (p *Provider) resolveConfig(store *config.Store) (Config, error) {
	if store == nil {
		return Config{}, ErrInvalidConfig
	}

	cfg := Config{Enabled: true}
	ns := p.namespace()

	if store.Has(ns + ".enabled") {
		cfg.Enabled = store.Bool(ns + ".enabled")
	}

	if raw := strings.TrimSpace(store.String(ns + ".dialect")); raw != "" {
		cfg.Dialect = policysql.Dialect(raw)
	}

	if err := applyEnvOverrides(&cfg); err != nil {
		return Config{}, err
	}

	if cfg.Dialect == "" {
		if raw := strings.TrimSpace(store.String(p.dbNamespace() + ".driver")); raw != "" {
			cfg.Dialect = policysql.Dialect(raw)
		}
	}

	dialect, err := policysql.ParseDialect(string(cfg.Dialect))
	if err != nil {
		return Config{}, ErrInvalidConfig.With("field", "dialect")
	}

	cfg.Dialect = dialect

	return cfg, nil
}

func applyEnvOverrides(cfg *Config) error {
	if value, ok := envString(EnvEnabled); ok {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return ErrInvalidConfig.With("field", "enabled")
		}

		cfg.Enabled = parsed
	}

	if value, ok := envString(EnvDialect); ok {
		cfg.Dialect = policysql.Dialect(value)
	}

	return nil
}

func envString(key string) (string, bool) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return "", false
	}

	value = strings.TrimSpace(value)
	if value == "" {
		return "", false
	}

	return value, true
}

// Compile-time confirmation the provider participates in shutdown.
var _ provider.Shutdowner = (*Provider)(nil)
