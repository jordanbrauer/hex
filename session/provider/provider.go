// Package provider wires hex/session into a hex application.
//
// It contributes embedded defaults for the session config namespace, resolves
// session options and cookie settings, selects a store during Boot, and binds
// the *session.Manager, session.Store, and resolved *Config into the
// container. Auto selection uses the SQL store when a database is configured
// and bound in the container, and the local file store otherwise.
//
// Register only installs lazy singleton bindings: it performs no I/O, starts
// no goroutines, and never resolves configuration or the database. Boot
// resolves configuration, constructs the selected store, and starts an optional
// background GC loop. Shutdown stops the GC loop and releases the bindings.
//
// Configuration precedence is explicit Provider.Store (for store selection),
// then HEX_SESSION_* environment variables, then the session config namespace
// loaded by hex/config. Register the database provider before this provider
// when a SQL store is expected.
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
	"time"

	"github.com/jordanbrauer/hex/config"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/log"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/session"
	"github.com/jordanbrauer/hex/session/file"
	sessionsql "github.com/jordanbrauer/hex/session/sql"
)

const (
	// DefaultBinding is the container key for the *session.Manager.
	DefaultBinding = "session"

	// DefaultStoreBinding is the container key for the selected session.Store.
	DefaultStoreBinding = "session.store"

	// DefaultConfigBinding is the container key for the resolved *Config.
	DefaultConfigBinding = "session.config"

	// DefaultNamespace is the config namespace read for session settings.
	DefaultNamespace = "session"

	// DefaultDBBinding is the container key for the *sql.DB used by the SQL
	// store.
	DefaultDBBinding = "db"

	// DefaultDBNamespace is the config namespace carrying database.driver.
	DefaultDBNamespace = "database"

	// DefaultFileDir is the default directory for the file store.
	DefaultFileDir = "data/sessions"

	// DefaultGCInterval is the default background cleanup interval.
	DefaultGCInterval = 10 * time.Minute

	// DriverAuto selects SQL when a database is configured, file otherwise.
	DriverAuto = "auto"

	// DriverFile forces the file store.
	DriverFile = "file"

	// DriverSQL forces the SQL store.
	DriverSQL = "sql"

	// EnvDriver overrides the session store driver ("auto", "file", "sql").
	EnvDriver = "HEX_SESSION_DRIVER"

	// EnvFileDir overrides the file store directory.
	EnvFileDir = "HEX_SESSION_FILE_DIR"

	// EnvLifetime overrides the absolute session lifetime duration.
	EnvLifetime = "HEX_SESSION_LIFETIME"

	// EnvIdleTimeout overrides the idle timeout duration.
	EnvIdleTimeout = "HEX_SESSION_IDLE_TIMEOUT"

	// EnvGCInterval overrides the GC interval duration ("0s" disables the
	// background loop).
	EnvGCInterval = "HEX_SESSION_GC_INTERVAL"

	// EnvMaxBytes overrides the encoded session data byte limit.
	EnvMaxBytes = "HEX_SESSION_MAX_BYTES"

	// EnvMaxValues overrides the maximum session value count.
	EnvMaxValues = "HEX_SESSION_MAX_VALUES"

	// EnvCookieName overrides the session cookie name.
	EnvCookieName = "HEX_SESSION_COOKIE_NAME"

	// EnvCookiePath overrides the session cookie path.
	EnvCookiePath = "HEX_SESSION_COOKIE_PATH"

	// EnvCookieDomain overrides the session cookie domain.
	EnvCookieDomain = "HEX_SESSION_COOKIE_DOMAIN"

	// EnvCookieSecure overrides the session cookie Secure flag.
	EnvCookieSecure = "HEX_SESSION_COOKIE_SECURE"

	// EnvCookieHTTPOnly overrides the session cookie HttpOnly flag.
	EnvCookieHTTPOnly = "HEX_SESSION_COOKIE_HTTP_ONLY"

	// EnvCookieSameSite overrides the session cookie SameSite value.
	EnvCookieSameSite = "HEX_SESSION_COOKIE_SAME_SITE"
)

// ErrNotInitialized means a session binding was resolved before Boot or after
// Shutdown.
var ErrNotInitialized = errors.Unavailable("session.not_initialized", "session provider is not initialized (Boot has not run)")

//go:embed config
var configFS embed.FS

// Configs returns the embedded default TOML + CUE files this provider
// contributes to hex/config. Add it to hex/config.Provider.Sources.
func Configs() fs.FS {
	sub, err := fs.Sub(configFS, "config")
	if err != nil {
		panic("session/provider: embedded config subdir missing: " + err.Error())
	}

	return sub
}

// FileConfig holds file store settings.
type FileConfig struct {
	// Dir is the session directory for the file store. Defaults to
	// DefaultFileDir.
	Dir string
}

// Config is the resolved session provider configuration. It is bound into the
// container as *Config for the HTTP session middleware and diagnostics.
type Config struct {
	// Driver is the configured store selection: "auto", "file", or "sql".
	Driver string

	// Lifetime is the absolute session lifetime.
	Lifetime time.Duration

	// IdleTimeout is the session inactivity timeout.
	IdleTimeout time.Duration

	// GCInterval is how often background GC runs. Zero disables the
	// background loop.
	GCInterval time.Duration

	// MaxBytes bounds encoded session values.
	MaxBytes int

	// MaxValues bounds the number of session value keys.
	MaxValues int

	// File holds file store settings.
	File FileConfig

	// Cookie holds transport-neutral cookie defaults for hex/session/http.
	Cookie session.CookieConfig
}

// Provider wires a session Manager and store into the container.
type Provider struct {
	provider.Base

	// Binding is the container name for the *session.Manager. Defaults to
	// "session"; store and config bindings are "<Binding>.store" and
	// "<Binding>.config".
	Binding string

	// Namespace is the config namespace read for session settings. Defaults
	// to "session".
	Namespace string

	// DBBinding is the container key resolved for the SQL store. Defaults to
	// "db".
	DBBinding string

	// DBNamespace is the config namespace read for database.driver. Defaults
	// to "database".
	DBNamespace string

	// Store overrides store construction and selection when non-nil. The
	// driver setting is ignored for store selection but configuration is
	// still resolved and validated.
	Store session.Store

	// Clock supplies the current time for the Manager. Nil uses time.Now.
	Clock func() time.Time

	mu       sync.RWMutex
	manager  *session.Manager
	store    session.Store
	cfg      *Config
	gcCancel context.CancelFunc
	gcWG     sync.WaitGroup
}

// Register installs lazy singleton bindings for the Manager, Store, and
// Config. It performs no I/O, starts no goroutines, and does not resolve
// configuration or the database binding.
func (p *Provider) Register(app provider.Application) error {
	binding := p.binding()

	app.Singleton(binding, func(*container.Container) (any, error) {
		p.mu.RLock()
		defer p.mu.RUnlock()

		if p.manager == nil {
			return nil, ErrNotInitialized
		}

		return p.manager, nil
	})

	app.Singleton(binding+".store", func(*container.Container) (any, error) {
		p.mu.RLock()
		defer p.mu.RUnlock()

		if p.store == nil {
			return nil, ErrNotInitialized
		}

		return p.store, nil
	})

	app.Singleton(binding+".config", func(*container.Container) (any, error) {
		p.mu.RLock()
		defer p.mu.RUnlock()

		if p.cfg == nil {
			return nil, ErrNotInitialized
		}

		return p.cfg, nil
	})

	return nil
}

// Boot resolves configuration, builds or selects the store, constructs the
// Manager, and starts background GC when configured.
func (p *Provider) Boot(ctx context.Context, app provider.Application) error {
	store, err := container.Make[*config.Store](app, "config")
	if err != nil {
		return fmt.Errorf("session/provider: resolve config: %w", err)
	}

	cfg, err := p.resolveConfig(store)
	if err != nil {
		return err
	}

	sessionStore, label, err := p.resolveStore(ctx, app, store, cfg)
	if err != nil {
		return err
	}

	manager, err := session.New(sessionStore, session.Options{
		Lifetime:    cfg.Lifetime,
		IdleTimeout: cfg.IdleTimeout,
		MaxBytes:    cfg.MaxBytes,
		MaxValues:   cfg.MaxValues,
		Clock:       p.Clock,
	})
	if err != nil {
		return fmt.Errorf("session/provider: manager: %w", err)
	}

	p.mu.Lock()
	p.manager = manager
	p.store = sessionStore
	p.cfg = &cfg
	p.mu.Unlock()

	if cfg.GCInterval > 0 {
		p.startGC(manager, cfg.GCInterval)
	}

	log.Info("session/provider: ready", "binding", p.binding(), "store", label)

	return nil
}

// Shutdown stops background GC and releases the provider's bindings.
func (p *Provider) Shutdown(context.Context, provider.Application) error {
	p.stopGC()

	p.mu.Lock()
	p.manager = nil
	p.store = nil
	p.cfg = nil
	p.mu.Unlock()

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
		return Config{}, session.ErrInvalidConfig
	}

	cfg := Config{
		Driver:      DriverAuto,
		Lifetime:    session.DefaultLifetime,
		IdleTimeout: session.DefaultIdleTimeout,
		GCInterval:  DefaultGCInterval,
		MaxBytes:    session.DefaultMaxBytes,
		MaxValues:   session.DefaultMaxValues,
		File:        FileConfig{Dir: DefaultFileDir},
		Cookie:      session.DefaultCookieConfig(),
	}

	if err := applyConfigStore(store, p.namespace(), &cfg); err != nil {
		return Config{}, err
	}

	if err := applyEnvOverrides(&cfg); err != nil {
		return Config{}, err
	}

	if err := normalizeConfig(&cfg); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func applyConfigStore(store *config.Store, ns string, cfg *Config) error {
	if raw := strings.TrimSpace(store.String(ns + ".driver")); raw != "" {
		cfg.Driver = raw
	}

	if err := loadDuration(store, ns+".lifetime", "lifetime", &cfg.Lifetime); err != nil {
		return err
	}

	if err := loadDuration(store, ns+".idle_timeout", "idle_timeout", &cfg.IdleTimeout); err != nil {
		return err
	}

	if err := loadDuration(store, ns+".gc_interval", "gc_interval", &cfg.GCInterval); err != nil {
		return err
	}

	if err := loadPositiveInt(store, ns+".max_bytes", "max_bytes", &cfg.MaxBytes); err != nil {
		return err
	}

	if err := loadPositiveInt(store, ns+".max_values", "max_values", &cfg.MaxValues); err != nil {
		return err
	}

	if raw := strings.TrimSpace(store.String(ns + ".file.dir")); raw != "" {
		cfg.File.Dir = raw
	}

	applyCookieStore(store, ns, cfg)

	return nil
}

func applyCookieStore(store *config.Store, ns string, cfg *Config) {
	if raw := strings.TrimSpace(store.String(ns + ".cookie.name")); raw != "" {
		cfg.Cookie.Name = raw
	}

	if raw := strings.TrimSpace(store.String(ns + ".cookie.path")); raw != "" {
		cfg.Cookie.Path = raw
	}

	if raw := strings.TrimSpace(store.String(ns + ".cookie.domain")); raw != "" {
		cfg.Cookie.Domain = raw
	}

	if store.Has(ns + ".cookie.secure") {
		cfg.Cookie.Secure = store.Bool(ns + ".cookie.secure")
	}

	if store.Has(ns + ".cookie.http_only") {
		cfg.Cookie.HTTPOnly = store.Bool(ns + ".cookie.http_only")
	}

	if raw := strings.TrimSpace(store.String(ns + ".cookie.same_site")); raw != "" {
		cfg.Cookie.SameSite = raw
	}
}

func loadDuration(store *config.Store, path, field string, target *time.Duration) error {
	if !store.Has(path) {
		return nil
	}

	raw := strings.TrimSpace(store.String(path))
	if raw == "" {
		return nil
	}

	value, err := time.ParseDuration(raw)
	if err != nil {
		return session.ErrInvalidConfig.With("field", field)
	}

	*target = value

	return nil
}

func loadPositiveInt(store *config.Store, path, field string, target *int) error {
	if !store.Has(path) {
		return nil
	}

	value := store.Int(path)
	if value <= 0 {
		return session.ErrInvalidConfig.With("field", field)
	}

	*target = value

	return nil
}

func applyEnvOverrides(cfg *Config) error {
	if value, ok := envString(EnvDriver); ok {
		cfg.Driver = value
	}

	if value, ok := envString(EnvFileDir); ok {
		cfg.File.Dir = value
	}

	if err := applyEnvCookie(cfg); err != nil {
		return err
	}

	applyEnvStrings(cfg)

	if err := applyEnvDurations(cfg); err != nil {
		return err
	}

	return applyEnvInts(cfg)
}

func applyEnvStrings(cfg *Config) {
	if value, ok := envString(EnvCookieName); ok {
		cfg.Cookie.Name = value
	}

	if value, ok := envString(EnvCookiePath); ok {
		cfg.Cookie.Path = value
	}

	if value, ok := envString(EnvCookieDomain); ok {
		cfg.Cookie.Domain = value
	}

	if value, ok := envString(EnvCookieSameSite); ok {
		cfg.Cookie.SameSite = value
	}
}

func applyEnvCookie(cfg *Config) error {
	secure, ok := envString(EnvCookieSecure)
	if ok {
		parsed, err := strconv.ParseBool(secure)
		if err != nil {
			return session.ErrInvalidConfig.With("field", "cookie.secure")
		}

		cfg.Cookie.Secure = parsed
	}

	httpOnly, ok := envString(EnvCookieHTTPOnly)
	if ok {
		parsed, err := strconv.ParseBool(httpOnly)
		if err != nil {
			return session.ErrInvalidConfig.With("field", "cookie.http_only")
		}

		cfg.Cookie.HTTPOnly = parsed
	}

	return nil
}

func applyEnvDurations(cfg *Config) error {
	targets := []struct {
		key    string
		field  string
		target *time.Duration
	}{
		{EnvLifetime, "lifetime", &cfg.Lifetime},
		{EnvIdleTimeout, "idle_timeout", &cfg.IdleTimeout},
		{EnvGCInterval, "gc_interval", &cfg.GCInterval},
	}

	for _, target := range targets {
		value, ok := envString(target.key)
		if !ok {
			continue
		}

		parsed, err := time.ParseDuration(value)
		if err != nil {
			return session.ErrInvalidConfig.With("field", target.field)
		}

		*target.target = parsed
	}

	return nil
}

func applyEnvInts(cfg *Config) error {
	targets := []struct {
		key    string
		field  string
		target *int
	}{
		{EnvMaxBytes, "max_bytes", &cfg.MaxBytes},
		{EnvMaxValues, "max_values", &cfg.MaxValues},
	}

	for _, target := range targets {
		value, ok := envString(target.key)
		if !ok {
			continue
		}

		parsed, err := strconv.Atoi(value)
		if err != nil {
			return session.ErrInvalidConfig.With("field", target.field)
		}

		*target.target = parsed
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

func normalizeConfig(cfg *Config) error {
	cfg.Driver = strings.ToLower(strings.TrimSpace(cfg.Driver))
	if cfg.Driver == "" {
		cfg.Driver = DriverAuto
	}

	switch cfg.Driver {
	case DriverAuto, DriverFile, DriverSQL:
	default:
		return session.ErrInvalidConfig.With("field", "driver")
	}

	cfg.File.Dir = strings.TrimSpace(cfg.File.Dir)
	if cfg.File.Dir == "" {
		cfg.File.Dir = DefaultFileDir
	}

	if cfg.Lifetime <= 0 {
		return session.ErrInvalidConfig.With("field", "lifetime")
	}

	if cfg.IdleTimeout <= 0 {
		return session.ErrInvalidConfig.With("field", "idle_timeout")
	}

	if cfg.GCInterval < 0 {
		return session.ErrInvalidConfig.With("field", "gc_interval")
	}

	if cfg.MaxBytes <= 0 {
		return session.ErrInvalidConfig.With("field", "max_bytes")
	}

	if cfg.MaxValues <= 0 {
		return session.ErrInvalidConfig.With("field", "max_values")
	}

	cfg.Cookie.SameSite = strings.ToLower(strings.TrimSpace(cfg.Cookie.SameSite))
	if cfg.Cookie.SameSite == "" {
		cfg.Cookie.SameSite = session.SameSiteLax
	}

	if err := cfg.Cookie.Validate(); err != nil {
		return err
	}

	return nil
}

func (p *Provider) resolveStore(ctx context.Context, app provider.Application, store *config.Store, cfg Config) (session.Store, string, error) {
	if p.Store != nil {
		return p.Store, "custom", nil
	}

	switch cfg.Driver {
	case DriverFile:
		return p.newFileStore(cfg)
	case DriverSQL:
		return p.newSQLStore(app, store)
	case DriverAuto:
		if !databaseConfigured(store, p.dbNamespace()) {
			return p.newFileStore(cfg)
		}

		return p.newSQLStore(app, store)
	default:
		return nil, "", session.ErrInvalidConfig.With("field", "driver")
	}
}

func (p *Provider) newFileStore(cfg Config) (session.Store, string, error) {
	store, err := file.New(file.Options{
		Dir:      cfg.File.Dir,
		MaxBytes: fileRecordBudget(cfg.MaxBytes),
	})
	if err != nil {
		return nil, "", fmt.Errorf("session/provider: file store: %w", err)
	}

	return store, "file", nil
}

// fileRecordBudget scales the file store's record-file cap so it always fits
// a Manager payload up to maxPayloadBytes after base64 JSON encoding.
func fileRecordBudget(maxPayloadBytes int) int64 {
	budget := int64(maxPayloadBytes)*2 + 1024
	if budget < file.DefaultMaxBytes {
		return file.DefaultMaxBytes
	}

	return budget
}

func (p *Provider) newSQLStore(app provider.Application, store *config.Store) (session.Store, string, error) {
	db, err := container.Make[*sql.DB](app, p.dbBinding())
	if err != nil {
		return nil, "", fmt.Errorf("session/provider: resolve database %q: %w", p.dbBinding(), err)
	}

	driver := strings.TrimSpace(store.String(p.dbNamespace() + ".driver"))

	dialect, err := sessionsql.ParseDialect(driver)
	if err != nil {
		return nil, "", fmt.Errorf("session/provider: database dialect: %w", err)
	}

	sqlStore, err := sessionsql.New(db, sessionsql.Options{Dialect: dialect})
	if err != nil {
		return nil, "", fmt.Errorf("session/provider: sql store: %w", err)
	}

	return sqlStore, "sql", nil
}

func databaseConfigured(store *config.Store, ns string) bool {
	return strings.TrimSpace(store.String(ns+".driver")) != "" ||
		strings.TrimSpace(store.String(ns+".dsn")) != ""
}

func (p *Provider) startGC(manager *session.Manager, interval time.Duration) {
	p.stopGC()

	ctx, cancel := context.WithCancel(context.Background())

	p.mu.Lock()
	p.gcCancel = cancel
	p.mu.Unlock()

	p.gcWG.Add(1)

	go func() {
		defer p.gcWG.Done()

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if _, err := manager.GC(ctx); err != nil && !errors.Is(err, context.Canceled) {
					log.Warn("session/provider: gc failed", "error", err)
				}
			}
		}
	}()
}

func (p *Provider) stopGC() {
	p.mu.Lock()
	cancel := p.gcCancel
	p.gcCancel = nil
	p.mu.Unlock()

	if cancel == nil {
		return
	}

	cancel()
	p.gcWG.Wait()
}

var _ provider.Shutdowner = (*Provider)(nil)
