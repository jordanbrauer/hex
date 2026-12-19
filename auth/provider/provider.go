// Package provider wires hex/auth guards and providers into a hex application.
//
// It contributes embedded defaults for the auth config namespace, resolves
// guard/provider selection and throttle settings from config and environment
// overrides, and binds the selected HTTP guard services during Boot. Supported
// guards are session (hex/auth/http over hex/session), basic (hex/auth/basic),
// and file (HTTP Basic backed by the htpasswd hex/auth/file provider). A custom
// application provider can be supplied directly or through a Boot-time factory;
// file-backed providers can map htpasswd usernames into the application's typed
// user with FileMapper.
//
// Register only installs lazy singleton bindings: it performs no I/O, starts no
// goroutines, and never calls container.Make or resolves configuration. Boot
// resolves config, the session manager/cookie config when the session guard is
// selected, the custom provider (or factory), and any htpasswd file; Shutdown
// releases the bindings. Reload rebuilds the services from current config,
// provider/factory, and file contents while keeping the previous services if
// the rebuild fails.
//
// Sessions, cookies, CSRF, web error handling, CORS, and security headers are
// owned by hex/session, hex/session/http, hex/web/csrf, and hex/web; this
// provider composes them and does not duplicate them. The key-generation
// command and generated-app auth scaffold belong to other providers/generators.
package provider

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/auth/basic"
	"github.com/jordanbrauer/hex/auth/file"
	"github.com/jordanbrauer/hex/auth/http"
	"github.com/jordanbrauer/hex/config"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/log"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/session"
	"github.com/jordanbrauer/hex/session/http"
	sessionprovider "github.com/jordanbrauer/hex/session/provider"
)

const (
	// DefaultBinding is the container key for the selected *Services[T].
	DefaultBinding = "auth"

	// DefaultConfigBinding is the container key for the resolved *Config.
	DefaultConfigBinding = "auth.config"

	// DefaultGuardBinding is the container key for the selected Guard[T].
	DefaultGuardBinding = "auth.guard"

	// DefaultNamespace is the config namespace read for auth settings.
	DefaultNamespace = "auth"

	// DefaultSessionBinding is the container key for the *session.Manager.
	DefaultSessionBinding = "session"

	// DefaultSessionConfigBinding is the container key for the resolved
	// *sessionprovider.Config carrying cookie defaults.
	DefaultSessionConfigBinding = "session.config"

	// DefaultEnricherBinding is the container key for the optional
	// PrincipalEnricher applied to provider results. hex/auth/rbac/provider
	// binds its *rbac.Enricher here when managed RBAC is enabled; without a
	// binding, provider/IdP role claims stay unchanged.
	DefaultEnricherBinding = "rbac.enricher"

	// DefaultFilePath is the default htpasswd path for file-backed providers.
	DefaultFilePath = "config/users.htpasswd"

	// GuardSession selects the session cookie guard.
	GuardSession = "session"

	// GuardBasic selects the stateless HTTP Basic guard.
	GuardBasic = "basic"

	// GuardFile selects HTTP Basic backed by the htpasswd file provider.
	GuardFile = "file"

	// ProviderCustom selects the application-supplied provider or factory.
	ProviderCustom = "custom"

	// ProviderFile selects the htpasswd file provider.
	ProviderFile = "file"

	// DefaultGuard is the guard selected when config omits it.
	DefaultGuard = GuardSession

	// DefaultProvider is the provider selected when config omits it.
	DefaultProvider = ProviderCustom

	// EnvGuard overrides auth.guard ("session", "basic", "file").
	EnvGuard = "HEX_AUTH_GUARD"

	// EnvProvider overrides auth.provider ("custom", "file").
	EnvProvider = "HEX_AUTH_PROVIDER"

	// EnvBasicRealm overrides auth.basic.realm.
	EnvBasicRealm = "HEX_AUTH_BASIC_REALM"

	// EnvBasicAllowPlainHTTP overrides auth.basic.allow_plain_http.
	EnvBasicAllowPlainHTTP = "HEX_AUTH_BASIC_ALLOW_PLAIN_HTTP"

	// EnvFilePath overrides auth.file.path.
	EnvFilePath = "HEX_AUTH_FILE_PATH"

	// EnvThrottleEnabled overrides auth.throttle.enabled.
	EnvThrottleEnabled = "HEX_AUTH_THROTTLE_ENABLED"

	// EnvThrottleLimit overrides auth.throttle.limit.
	EnvThrottleLimit = "HEX_AUTH_THROTTLE_LIMIT"

	// EnvThrottleWindow overrides auth.throttle.window.
	EnvThrottleWindow = "HEX_AUTH_THROTTLE_WINDOW"

	// EnvThrottleFailureOnly overrides auth.throttle.failure_only.
	EnvThrottleFailureOnly = "HEX_AUTH_THROTTLE_FAILURE_ONLY"

	// EnvThrottleMaxKeys overrides auth.throttle.max_keys.
	EnvThrottleMaxKeys = "HEX_AUTH_THROTTLE_MAX_KEYS"
)

// Canonical auth provider errors. Messages never include credentials, hashes,
// or session IDs.
var (
	// ErrInvalidConfig means auth configuration, guard/provider selection, or a
	// required provider dependency is invalid.
	ErrInvalidConfig = errors.Invalid("auth.invalid_config", "invalid auth configuration")

	// ErrNotInitialized means an auth binding was resolved before Boot or after
	// Shutdown.
	ErrNotInitialized = errors.Unavailable("auth.not_initialized", "auth provider is not initialized (Boot has not run)")

	// ErrSessionGuardRequired means Attempt/Login/Logout were called on a
	// service configured for a stateless guard.
	ErrSessionGuardRequired = errors.Invalid("auth.session_guard_required", "selected auth guard does not use sessions")

	// ErrFileIdentityMismatch means a FileMapper returned a Principal ID that
	// differs from the htpasswd username. File-backed session lookups use the
	// stored Principal ID as the htpasswd username, so mappers must keep them
	// equal.
	ErrFileIdentityMismatch = errors.Invalid("auth.provider.file_identity_mismatch", "file mapper must use the htpasswd username as the principal ID")
)

//go:embed config
var configFS embed.FS

// Configs returns the embedded default TOML + CUE files this provider
// contributes to hex/config. Add it to hex/config.Provider.Sources.
func Configs() fs.FS {
	sub, err := fs.Sub(configFS, "config")
	if err != nil {
		panic("auth/provider: embedded config subdir missing: " + err.Error())
	}

	return sub
}

// BasicConfig holds HTTP Basic guard settings.
type BasicConfig struct {
	// Realm is the WWW-Authenticate realm. Defaults to basic.DefaultRealm.
	Realm string

	// AllowPlainHTTP permits Basic credentials over non-TLS requests. Keep
	// false outside local development.
	AllowPlainHTTP bool
}

// FileConfig holds htpasswd file provider settings.
type FileConfig struct {
	// Path is the htpasswd path within FileFS or the OS filesystem. Defaults to
	// DefaultFilePath.
	Path string
}

// ThrottleConfig holds default login throttle settings for session Attempt.
type ThrottleConfig struct {
	// Enabled turns the default login throttle on or off.
	Enabled bool

	// Limit is the maximum failures/attempts per IP+identifier inside Window.
	Limit int

	// Window is the throttle refill horizon.
	Window time.Duration

	// FailureOnly charges only failed verifications when true; false charges
	// every attempt.
	FailureOnly bool

	// MaxKeys bounds tracked IP+identifier keys.
	MaxKeys int
}

// Config is the resolved auth provider configuration. It is bound into the
// container as *Config for diagnostics and application wiring.
type Config struct {
	// Guard is the normalized selected guard: "session", "basic", or "file".
	Guard string

	// Provider is the normalized credential source: "custom" or "file".
	Provider string

	// Basic holds HTTP Basic settings.
	Basic BasicConfig

	// File holds htpasswd file settings.
	File FileConfig

	// Throttle holds session login throttle settings.
	Throttle ThrottleConfig
}

// Guard is the common HTTP guard surface implemented by session and basic
// guards: route middleware in Require or Optional mode.
type Guard[T any] interface {
	Require() echo.MiddlewareFunc
	Optional() echo.MiddlewareFunc
}

// Factory builds a custom application provider during Boot or Reload. It may
// perform I/O; it is never called from Register.
type Factory[T any] func(ctx context.Context, cfg Config) (auth.UserProvider[T], auth.PasswordProvider[T], error)

// PrincipalEnricher augments or replaces claims on a Principal returned by a
// UserProvider or PasswordProvider before a guard binds it into request
// context. hex/auth/rbac.Enricher implements it to make RBAC the authoritative
// role source when managed RBAC is enabled.
type PrincipalEnricher interface {
	Enrich(ctx context.Context, principal auth.Principal) (auth.Principal, error)
}

// contextEnricher is optionally implemented by a PrincipalEnricher that also
// installs request-scoped services (for example the RBAC Service) after a
// guard authenticates the request.
type contextEnricher interface {
	Context(ctx context.Context) context.Context
}

// FileMapper maps an htpasswd username into the application's typed user and
// Principal when a file-backed provider is selected for a custom user type.
type FileMapper[T any] func(ctx context.Context, username string) (*T, auth.Principal, error)

// Services holds the resolved auth guard and related values bound into the
// container after Boot. It is immutable after Boot.
type Services[T any] struct {
	// Config is the resolved auth configuration.
	Config *Config

	// Guard is the selected HTTP guard (Require/Optional middleware).
	Guard Guard[T]

	// Session is the session guard when Guard is "session"; nil otherwise.
	Session *authhttp.SessionGuard[T]

	// Basic is the Basic guard when Guard is "basic" or "file"; nil otherwise.
	Basic *basic.Guard[T]

	// SessionMiddleware is the hex/session/http cookie middleware when the
	// session guard is selected; nil otherwise. Mount it before Guard middleware
	// and hex/web/csrf.
	SessionMiddleware *sessionhttp.Middleware

	// File is the loaded htpasswd provider when Provider is "file"; nil
	// otherwise.
	File *file.Provider

	// Users is the selected user provider.
	Users auth.UserProvider[T]

	// Passwords is the selected password provider.
	Passwords auth.PasswordProvider[T]

	// Throttle is the configured login throttle for session Attempt.
	Throttle *authhttp.Throttle

	requestContext func(context.Context) context.Context
}

// Require returns the selected guard's authentication middleware in Require
// mode (canonical 401 when unauthenticated). When a PrincipalEnricher that
// installs request context (such as RBAC) is active, the Service is installed
// after the guard authenticates and before the route handler runs.
func (s *Services[T]) Require() echo.MiddlewareFunc {
	if s == nil || s.Guard == nil {
		return errorMiddleware(ErrNotInitialized)
	}

	return s.withRequestContext(s.Guard.Require())
}

// Optional returns the selected guard's authentication middleware in Optional
// mode (anonymous when unauthenticated), installing enricher request context
// when present.
func (s *Services[T]) Optional() echo.MiddlewareFunc {
	if s == nil || s.Guard == nil {
		return errorMiddleware(ErrNotInitialized)
	}

	return s.withRequestContext(s.Guard.Optional())
}

func (s *Services[T]) withRequestContext(middleware echo.MiddlewareFunc) echo.MiddlewareFunc {
	if s.requestContext == nil {
		return middleware
	}

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		wrapped := func(c *echo.Context) error {
			s.installRequestContext(c)

			return next(c)
		}

		return middleware(wrapped)
	}
}

func (s *Services[T]) installRequestContext(c *echo.Context) {
	if s == nil || s.requestContext == nil || c == nil || c.Request() == nil {
		return
	}

	req := c.Request()
	c.SetRequest(req.WithContext(s.requestContext(req.Context())))
}

// Attempt verifies credentials, throttles login attempts, rotates the session,
// and binds Principal/user into the request context. It requires the session
// guard; stateless guards return ErrSessionGuardRequired.
func (s *Services[T]) Attempt(c *echo.Context, credentials auth.Credentials) (*T, auth.Principal, error) {
	if s == nil || s.Session == nil {
		return nil, auth.Principal{}, ErrSessionGuardRequired
	}

	user, principal, err := s.Session.Attempt(c, credentials)
	if err == nil {
		s.installRequestContext(c)
	}

	return user, principal, err
}

// Login rotates/creates the session for an already-verified identity. It
// requires the session guard.
func (s *Services[T]) Login(c *echo.Context, user *T, principal auth.Principal) error {
	if s == nil || s.Session == nil {
		return ErrSessionGuardRequired
	}

	if err := s.Session.Login(c, user, principal); err != nil {
		return err
	}

	s.installRequestContext(c)

	return nil
}

// Logout destroys the active session and clears derived CSRF state through the
// session lifecycle hooks. It requires the session guard.
func (s *Services[T]) Logout(c *echo.Context) error {
	if s == nil || s.Session == nil {
		return ErrSessionGuardRequired
	}

	return s.Session.Logout(c)
}

func errorMiddleware(err error) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			return err
		}
	}
}

// Provider wires the selected auth guard and provider services into a hex app.
type Provider[T any] struct {
	provider.Base

	// Binding is the container key for *Services[T]. Defaults to "auth";
	// config and guard bindings are "<Binding>.config" and "<Binding>.guard".
	Binding string

	// Namespace is the config namespace read for auth settings. Defaults to
	// "auth".
	Namespace string

	// SessionBinding is the container key for the *session.Manager used by the
	// session guard. Defaults to "session".
	SessionBinding string

	// SessionConfigBinding is the container key for *sessionprovider.Config
	// carrying cookie defaults. Defaults to "session.config".
	SessionConfigBinding string

	// UserProvider and PasswordProvider are the default custom provider ports
	// used when config provider is "custom" and Factory is nil.
	UserProvider     auth.UserProvider[T]
	PasswordProvider auth.PasswordProvider[T]

	// Factory builds the custom provider during Boot/Reload when non-nil and
	// config provider is "custom". It runs after config resolution, so it may
	// perform I/O and inspect the resolved Config.
	Factory Factory[T]

	// FileMapper maps htpasswd usernames into the application's typed user when
	// Provider is "file". When nil, T must be file.User.
	FileMapper FileMapper[T]

	// FileFS, when non-nil, loads the htpasswd file from this fs.FS instead of
	// the OS path (read-only). When nil the configured path is opened from the
	// OS filesystem with permission checks.
	FileFS fs.FS

	// IPFunc overrides client IP extraction for session login throttling.
	IPFunc func(*echo.Context) string

	// Enricher, when non-nil, augments provider results explicitly and takes
	// precedence over EnricherBinding. Usually hex/auth/rbac/provider supplies
	// the enricher through the default container binding instead.
	Enricher PrincipalEnricher

	// EnricherBinding is the container key searched for an optional
	// PrincipalEnricher during Boot and Reload. Defaults to
	// DefaultEnricherBinding. A disabled RBAC provider is treated as absent.
	EnricherBinding string

	mu       sync.RWMutex
	services *Services[T]
}

// Register installs lazy singleton bindings for Services, Config, and Guard.
// It performs no I/O, starts no goroutines, and never resolves config, the
// session manager, providers, or files; those resolve during Boot.
func (p *Provider[T]) Register(app provider.Application) error {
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

		if p.services == nil {
			return nil, ErrNotInitialized
		}

		return p.services.Config, nil
	})

	app.Singleton(binding+".guard", func(*container.Container) (any, error) {
		p.mu.RLock()
		defer p.mu.RUnlock()

		if p.services == nil {
			return nil, ErrNotInitialized
		}

		return p.services.Guard, nil
	})

	return nil
}

// Boot resolves configuration, provider, session/guard dependencies, and the
// selected guard, then binds the resulting services for container resolution.
func (p *Provider[T]) Boot(ctx context.Context, app provider.Application) error {
	return p.Reload(ctx, app)
}

// Reload rebuilds and activates the auth services from current config,
// environment overrides, provider/factory, and htpasswd file contents. On
// error the previous services remain active.
func (p *Provider[T]) Reload(ctx context.Context, app provider.Application) error {
	store, err := container.Make[*config.Store](app, "config")
	if err != nil {
		return fmt.Errorf("auth/provider: resolve config: %w", err)
	}

	cfg, err := p.resolveConfig(store)
	if err != nil {
		return err
	}

	services, err := p.buildServices(ctx, app, cfg)
	if err != nil {
		return err
	}

	p.mu.Lock()
	p.services = services
	p.mu.Unlock()

	// Reinstall the lazy bindings so a previously resolved singleton is
	// cleared and resolves the newly built services on the next Make.
	if err := p.Register(app); err != nil {
		return err
	}

	log.Info("auth/provider: ready", "guard", cfg.Guard, "provider", cfg.Provider, "throttle", cfg.Throttle.Enabled)

	return nil
}

// Shutdown releases the provider's services and clears cached binding values.
// Resolving an auth binding before Boot or after Shutdown returns
// ErrNotInitialized.
func (p *Provider[T]) Shutdown(_ context.Context, app provider.Application) error {
	p.mu.Lock()
	p.services = nil
	p.mu.Unlock()

	if app != nil {
		return p.Register(app)
	}

	return nil
}

func (p *Provider[T]) binding() string {
	if p.Binding != "" {
		return p.Binding
	}

	return DefaultBinding
}

func (p *Provider[T]) namespace() string {
	if p.Namespace != "" {
		return p.Namespace
	}

	return DefaultNamespace
}

func (p *Provider[T]) sessionBinding() string {
	if p.SessionBinding != "" {
		return p.SessionBinding
	}

	return DefaultSessionBinding
}

func (p *Provider[T]) sessionConfigBinding() string {
	if p.SessionConfigBinding != "" {
		return p.SessionConfigBinding
	}

	return DefaultSessionConfigBinding
}

func (p *Provider[T]) resolveConfig(store *config.Store) (Config, error) {
	if store == nil {
		return Config{}, ErrInvalidConfig
	}

	cfg := Config{
		Guard:    DefaultGuard,
		Provider: DefaultProvider,
		Basic: BasicConfig{
			Realm: basic.DefaultRealm,
		},
		File: FileConfig{
			Path: DefaultFilePath,
		},
		Throttle: ThrottleConfig{
			Enabled:     true,
			Limit:       authhttp.DefaultThrottleLimit,
			Window:      authhttp.DefaultThrottleWindow,
			FailureOnly: true,
			MaxKeys:     authhttp.DefaultThrottleMaxKeys,
		},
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
	if raw := strings.TrimSpace(store.String(ns + ".guard")); raw != "" {
		cfg.Guard = raw
	}

	if raw := strings.TrimSpace(store.String(ns + ".provider")); raw != "" {
		cfg.Provider = raw
	}

	if raw := strings.TrimSpace(store.String(ns + ".basic.realm")); raw != "" {
		cfg.Basic.Realm = raw
	}

	if store.Has(ns + ".basic.allow_plain_http") {
		cfg.Basic.AllowPlainHTTP = store.Bool(ns + ".basic.allow_plain_http")
	}

	if raw := strings.TrimSpace(store.String(ns + ".file.path")); raw != "" {
		cfg.File.Path = raw
	}

	if store.Has(ns + ".throttle.enabled") {
		cfg.Throttle.Enabled = store.Bool(ns + ".throttle.enabled")
	}

	if store.Has(ns + ".throttle.limit") {
		cfg.Throttle.Limit = store.Int(ns + ".throttle.limit")
	}

	if err := loadDuration(store, ns+".throttle.window", "throttle.window", &cfg.Throttle.Window); err != nil {
		return err
	}

	if store.Has(ns + ".throttle.failure_only") {
		cfg.Throttle.FailureOnly = store.Bool(ns + ".throttle.failure_only")
	}

	if store.Has(ns + ".throttle.max_keys") {
		cfg.Throttle.MaxKeys = store.Int(ns + ".throttle.max_keys")
	}

	return nil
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
		return ErrInvalidConfig.With("field", field)
	}

	*target = value

	return nil
}

func applyEnvOverrides(cfg *Config) error {
	if value, ok := envString(EnvGuard); ok {
		cfg.Guard = value
	}

	if value, ok := envString(EnvProvider); ok {
		cfg.Provider = value
	}

	if value, ok := envString(EnvBasicRealm); ok {
		cfg.Basic.Realm = value
	}

	if value, ok := envString(EnvBasicAllowPlainHTTP); ok {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return ErrInvalidConfig.With("field", "basic.allow_plain_http")
		}

		cfg.Basic.AllowPlainHTTP = parsed
	}

	if value, ok := envString(EnvFilePath); ok {
		cfg.File.Path = value
	}

	if value, ok := envString(EnvThrottleEnabled); ok {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return ErrInvalidConfig.With("field", "throttle.enabled")
		}

		cfg.Throttle.Enabled = parsed
	}

	if value, ok := envString(EnvThrottleLimit); ok {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return ErrInvalidConfig.With("field", "throttle.limit")
		}

		cfg.Throttle.Limit = parsed
	}

	if value, ok := envString(EnvThrottleWindow); ok {
		parsed, err := time.ParseDuration(value)
		if err != nil {
			return ErrInvalidConfig.With("field", "throttle.window")
		}

		cfg.Throttle.Window = parsed
	}

	if value, ok := envString(EnvThrottleFailureOnly); ok {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return ErrInvalidConfig.With("field", "throttle.failure_only")
		}

		cfg.Throttle.FailureOnly = parsed
	}

	if value, ok := envString(EnvThrottleMaxKeys); ok {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return ErrInvalidConfig.With("field", "throttle.max_keys")
		}

		cfg.Throttle.MaxKeys = parsed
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
	cfg.Guard = strings.ToLower(strings.TrimSpace(cfg.Guard))
	if cfg.Guard == "" {
		cfg.Guard = DefaultGuard
	}

	switch cfg.Guard {
	case GuardSession, GuardBasic, GuardFile:
	default:
		return ErrInvalidConfig.With("field", "guard")
	}

	cfg.Provider = strings.ToLower(strings.TrimSpace(cfg.Provider))
	if cfg.Provider == "" {
		if cfg.Guard == GuardFile {
			cfg.Provider = ProviderFile
		} else {
			cfg.Provider = DefaultProvider
		}
	}

	switch cfg.Provider {
	case ProviderCustom, ProviderFile:
	default:
		return ErrInvalidConfig.With("field", "provider")
	}

	if cfg.Guard == GuardFile {
		cfg.Provider = ProviderFile
	}

	if strings.TrimSpace(cfg.Basic.Realm) == "" {
		cfg.Basic.Realm = basic.DefaultRealm
	}

	cfg.File.Path = strings.TrimSpace(cfg.File.Path)
	if cfg.Provider == ProviderFile && cfg.File.Path == "" {
		return ErrInvalidConfig.With("field", "file.path")
	}

	if cfg.Throttle.Limit <= 0 {
		return ErrInvalidConfig.With("field", "throttle.limit")
	}

	if cfg.Throttle.Window <= 0 {
		return ErrInvalidConfig.With("field", "throttle.window")
	}

	if cfg.Throttle.MaxKeys <= 0 {
		return ErrInvalidConfig.With("field", "throttle.max_keys")
	}

	return nil
}

func (p *Provider[T]) buildServices(ctx context.Context, app provider.Application, cfg Config) (*Services[T], error) {
	users, passwords, htpasswd, err := p.resolveProvider(ctx, cfg)
	if err != nil {
		return nil, err
	}

	enricher, err := p.resolveEnricher(app)
	if err != nil {
		return nil, fmt.Errorf("auth/provider: resolve enricher: %w", err)
	}

	if enricher != nil {
		if users != nil {
			users = &enrichedUserProvider[T]{inner: users, enricher: enricher}
		}

		passwords = &enrichedPasswordProvider[T]{inner: passwords, enricher: enricher}
	}

	throttle, err := authhttp.NewThrottle(authhttp.ThrottleOptions{
		Disabled:      !cfg.Throttle.Enabled,
		Limit:         cfg.Throttle.Limit,
		Window:        cfg.Throttle.Window,
		CountAttempts: !cfg.Throttle.FailureOnly,
		MaxKeys:       cfg.Throttle.MaxKeys,
	})
	if err != nil {
		return nil, fmt.Errorf("auth/provider: throttle: %w", err)
	}

	services := &Services[T]{
		Config:    &cfg,
		File:      htpasswd,
		Users:     users,
		Passwords: passwords,
		Throttle:  throttle,
	}

	if enricher != nil {
		if contextAware, ok := enricher.(contextEnricher); ok {
			services.requestContext = contextAware.Context
		}
	}

	if cfg.Guard == GuardSession {
		manager, err := container.Make[*session.Manager](app, p.sessionBinding())
		if err != nil {
			return nil, fmt.Errorf("auth/provider: resolve session %q: %w", p.sessionBinding(), err)
		}

		sessionCfg, err := container.Make[*sessionprovider.Config](app, p.sessionConfigBinding())
		if err != nil {
			return nil, fmt.Errorf("auth/provider: resolve session config %q: %w", p.sessionConfigBinding(), err)
		}

		sessionMW, err := sessionhttp.New(sessionhttp.Options{
			Manager: manager,
			Cookie:  sessionCfg.Cookie,
		})
		if err != nil {
			return nil, fmt.Errorf("auth/provider: session middleware: %w", err)
		}

		guard, err := authhttp.NewSessionGuard(authhttp.SessionOptions[T]{
			Provider:  users,
			Passwords: passwords,
			Throttle:  throttle,
			IPFunc:    p.IPFunc,
		})
		if err != nil {
			return nil, fmt.Errorf("auth/provider: session guard: %w", err)
		}

		services.Guard = guard
		services.Session = guard
		services.SessionMiddleware = sessionMW

		return services, nil
	}

	guard, err := basic.New(basic.Options[T]{
		Provider:       passwords,
		Realm:          cfg.Basic.Realm,
		AllowPlainHTTP: cfg.Basic.AllowPlainHTTP,
	})
	if err != nil {
		return nil, fmt.Errorf("auth/provider: basic guard: %w", err)
	}

	services.Guard = guard
	services.Basic = guard

	return services, nil
}

func (p *Provider[T]) resolveEnricher(app provider.Application) (PrincipalEnricher, error) {
	if p.Enricher != nil {
		return p.Enricher, nil
	}

	binding := p.EnricherBinding
	if binding == "" {
		binding = DefaultEnricherBinding
	}

	aware, ok := app.(interface{ Container() *container.Container })
	if !ok || !aware.Container().Has(binding) {
		return nil, nil
	}

	raw, err := app.Make(binding)
	if err != nil {
		// A registered but disabled RBAC provider is the same as no RBAC:
		// provider/IdP role claims stay untouched.
		if errors.CodeOf(err) == "auth.rbac.disabled" {
			return nil, nil
		}

		return nil, err
	}

	if raw == nil {
		return nil, nil
	}

	enricher, ok := raw.(PrincipalEnricher)
	if !ok {
		return nil, ErrInvalidConfig.With("field", "enricher")
	}

	return enricher, nil
}

func (p *Provider[T]) resolveProvider(ctx context.Context, cfg Config) (auth.UserProvider[T], auth.PasswordProvider[T], *file.Provider, error) {
	if cfg.Provider == ProviderFile {
		provider, err := p.loadFile(cfg)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("auth/provider: htpasswd: %w", err)
		}

		if p.FileMapper == nil {
			users, usersOK := any(provider).(auth.UserProvider[T])
			passwords, passwordsOK := any(provider).(auth.PasswordProvider[T])
			if !usersOK || !passwordsOK {
				return nil, nil, nil, ErrInvalidConfig.With("field", "file.mapper")
			}

			return users, passwords, provider, nil
		}

		mapped := &mappedFileProvider[T]{source: provider, mapper: p.FileMapper}

		return mapped, mapped, provider, nil
	}

	var (
		users     auth.UserProvider[T]
		passwords auth.PasswordProvider[T]
	)

	if p.Factory != nil {
		builtUsers, builtPasswords, err := p.Factory(ctx, cfg)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("auth/provider: provider factory: %w", err)
		}

		users = builtUsers
		passwords = builtPasswords
	} else {
		users = p.UserProvider
		passwords = p.PasswordProvider
	}

	if passwords == nil {
		if provider, ok := any(users).(auth.PasswordProvider[T]); ok {
			passwords = provider
		}
	}

	if passwords == nil {
		return nil, nil, nil, ErrInvalidConfig.With("field", "provider")
	}

	if cfg.Guard == GuardSession && users == nil {
		return nil, nil, nil, ErrInvalidConfig.With("field", "provider")
	}

	return users, passwords, nil, nil
}

func (p *Provider[T]) loadFile(cfg Config) (*file.Provider, error) {
	if p.FileFS != nil {
		return file.FromFS(p.FileFS, cfg.File.Path)
	}

	return file.FromPath(cfg.File.Path)
}

type mappedFileProvider[T any] struct {
	source *file.Provider
	mapper FileMapper[T]
}

var _ auth.PasswordProvider[any] = (*mappedFileProvider[any])(nil)

func (p *mappedFileProvider[T]) FindByID(ctx context.Context, id string) (*T, auth.Principal, error) {
	user, _, err := p.source.FindByID(ctx, id)
	if err != nil {
		return nil, auth.Principal{}, err
	}

	return p.mapUser(ctx, user.Username)
}

func (p *mappedFileProvider[T]) Authenticate(ctx context.Context, identifier, password string) (*T, auth.Principal, error) {
	user, _, err := p.source.Authenticate(ctx, identifier, password)
	if err != nil {
		return nil, auth.Principal{}, err
	}

	return p.mapUser(ctx, user.Username)
}

func (p *mappedFileProvider[T]) SetPasswordHash(ctx context.Context, userID, encoded string) error {
	return p.source.SetPasswordHash(ctx, userID, encoded)
}

func (p *mappedFileProvider[T]) mapUser(ctx context.Context, username string) (*T, auth.Principal, error) {
	user, principal, err := p.mapper(ctx, username)
	if err != nil {
		return nil, auth.Principal{}, err
	}

	if user == nil || !principal.IsAuthenticated() || principal.ID == "" {
		return nil, auth.Principal{}, auth.ErrInvalidCredentials
	}

	if principal.ID != username {
		return nil, auth.Principal{}, ErrFileIdentityMismatch
	}

	return user, principal, nil
}

type enrichedUserProvider[T any] struct {
	inner    auth.UserProvider[T]
	enricher PrincipalEnricher
}

var _ auth.UserProvider[any] = (*enrichedUserProvider[any])(nil)

func (p *enrichedUserProvider[T]) FindByID(ctx context.Context, id string) (*T, auth.Principal, error) {
	user, principal, err := p.inner.FindByID(ctx, id)
	if err != nil {
		return nil, auth.Principal{}, err
	}

	enriched, err := p.enricher.Enrich(ctx, principal)
	if err != nil {
		return nil, auth.Principal{}, err
	}

	return user, enriched, nil
}

type enrichedPasswordProvider[T any] struct {
	inner    auth.PasswordProvider[T]
	enricher PrincipalEnricher
}

var _ auth.PasswordProvider[any] = (*enrichedPasswordProvider[any])(nil)

func (p *enrichedPasswordProvider[T]) Authenticate(ctx context.Context, identifier, password string) (*T, auth.Principal, error) {
	user, principal, err := p.inner.Authenticate(ctx, identifier, password)
	if err != nil {
		return nil, auth.Principal{}, err
	}

	enriched, err := p.enricher.Enrich(ctx, principal)
	if err != nil {
		return nil, auth.Principal{}, err
	}

	return user, enriched, nil
}

func (p *enrichedPasswordProvider[T]) SetPasswordHash(ctx context.Context, userID, hash string) error {
	return p.inner.SetPasswordHash(ctx, userID, hash)
}

// Compile-time confirmation the provider participates in shutdown.
var _ provider.Shutdowner = (*Provider[any])(nil)
