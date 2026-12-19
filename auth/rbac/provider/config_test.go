package provider_test

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex"
	rbacprovider "github.com/jordanbrauer/hex/auth/rbac/provider"
	hexerrors "github.com/jordanbrauer/hex/errors"
	policysql "github.com/jordanbrauer/hex/policy/sql"
)

func TestConfigs_exposeEmbeddedRBACDefaults(t *testing.T) {
	configs := rbacprovider.Configs()

	for _, name := range []string{"auth.toml", "auth.cue"} {
		data, err := fs.ReadFile(configs, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}

		if len(data) == 0 {
			t.Errorf("%s is empty", name)
		}
	}

	toml, err := fs.ReadFile(configs, "auth.toml")
	if err != nil {
		t.Fatalf("read auth.toml: %v", err)
	}

	for _, want := range []string{"[rbac]", "enabled = true", "dialect = \"\""} {
		if !strings.Contains(string(toml), want) {
			t.Errorf("auth.toml missing %q", want)
		}
	}
}

func TestProvider_registerBindsLazyWithoutConfigOrIO(t *testing.T) {
	clearEnv(t)

	kernel := hex.New()
	p := &rbacprovider.Provider{}

	if err := p.Register(kernel); err != nil {
		t.Fatalf("Register without config or DB: %v", err)
	}

	names := []string{
		rbacprovider.DefaultBinding,
		rbacprovider.DefaultConfigBinding,
		rbacprovider.DefaultServiceBinding,
		rbacprovider.DefaultEnricherBinding,
		rbacprovider.DefaultEnforcerBinding,
	}

	for _, name := range names {
		if !kernel.Container().Has(name) {
			t.Errorf("Register did not bind %q", name)
		}

		_, err := kernel.Make(name)
		if !errors.Is(err, rbacprovider.ErrNotInitialized) {
			t.Errorf("Make(%s) before Boot = %v, want ErrNotInitialized", name, err)
		}

		if code := hexerrors.CodeOf(err); code != "auth.rbac.not_initialized" {
			t.Errorf("Make(%s) before Boot code = %q, want auth.rbac.not_initialized", name, code)
		}
	}
}

func TestProvider_bootDefaultsToEnabledSQLiteAndBindsAllComponents(t *testing.T) {
	clearEnv(t)

	conn := openSQLite(t)
	kernel := hex.New()
	p := &rbacprovider.Provider{}

	if err := kernel.Register(
		configProvider(rbacprovider.Configs()),
		&dbProvider{db: conn},
		p,
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	bootstrap(t, kernel)

	cfg := makeConfig(t, kernel)
	if !cfg.Enabled || cfg.Dialect != policysql.SQLite {
		t.Fatalf("config = %+v, want enabled sqlite", cfg)
	}

	services := makeServices(t, kernel)
	if services.Config != cfg || services.Enforcer == nil || services.Service == nil || services.Enricher == nil {
		t.Fatalf("services not fully wired: %+v", services)
	}

	if got := makeEnforcer(t, kernel); got != services.Enforcer {
		t.Error("rbac.enforcer binding does not match Services.Enforcer")
	}
}

//nolint:gocognit,funlen // subtests cover config/env precedence, disable, and dialect fallback together.
func TestProvider_configPrecedenceDisableAndEnvDialect(t *testing.T) {
	t.Run("config file overrides default enabled and skips database resolution", func(t *testing.T) {
		clearEnv(t)

		kernel := hex.New()
		p := &rbacprovider.Provider{}

		if err := kernel.Register(
			configProvider(rbacprovider.Configs(), testdataSub(t, "testdata/config")),
			p,
		); err != nil {
			t.Fatalf("Register: %v", err)
		}

		bootstrap(t, kernel)

		cfg := makeConfig(t, kernel)
		if cfg.Enabled || cfg.Dialect != policysql.SQLite {
			t.Fatalf("config = %+v, want disabled sqlite", cfg)
		}

		services := makeServices(t, kernel)
		if services.Config != cfg || services.Service != nil || services.Enricher != nil || services.Enforcer != nil {
			t.Fatalf("disabled services = %+v, want config only", services)
		}

		for _, name := range []string{
			rbacprovider.DefaultServiceBinding,
			rbacprovider.DefaultEnricherBinding,
			rbacprovider.DefaultEnforcerBinding,
		} {
			if _, err := kernel.Make(name); !errors.Is(err, rbacprovider.ErrDisabled) {
				t.Errorf("Make(%s) when disabled = %v, want ErrDisabled", name, err)
			}

			if code := hexerrors.CodeOf(mustMakeErr(kernel, name)); code != "auth.rbac.disabled" {
				t.Errorf("Make(%s) disabled code = %q, want auth.rbac.disabled", name, code)
			}
		}
	})

	t.Run("env disables default enabled without database", func(t *testing.T) {
		clearEnv(t)
		t.Setenv(rbacprovider.EnvEnabled, "false")

		kernel := hex.New()
		p := &rbacprovider.Provider{}

		if err := kernel.Register(configProvider(rbacprovider.Configs()), p); err != nil {
			t.Fatalf("Register: %v", err)
		}

		bootstrap(t, kernel)

		if cfg := makeConfig(t, kernel); cfg.Enabled {
			t.Fatalf("config = %+v, want disabled", cfg)
		}
	})

	t.Run("env enables over disabled config file", func(t *testing.T) {
		clearEnv(t)
		t.Setenv(rbacprovider.EnvEnabled, "true")

		conn := openSQLite(t)
		kernel := hex.New()
		p := &rbacprovider.Provider{}

		if err := kernel.Register(
			configProvider(rbacprovider.Configs(), testdataSub(t, "testdata/config")),
			&dbProvider{db: conn},
			p,
		); err != nil {
			t.Fatalf("Register: %v", err)
		}

		bootstrap(t, kernel)

		if cfg := makeConfig(t, kernel); !cfg.Enabled {
			t.Fatalf("config = %+v, want enabled by env", cfg)
		}
	})

	t.Run("dialect derives from database driver and env overrides it", func(t *testing.T) {
		clearEnv(t)

		conn := openSQLite(t)
		kernel := hex.New()
		p := &rbacprovider.Provider{}

		if err := kernel.Register(
			configProvider(rbacprovider.Configs(), testdataSub(t, "testdata/dbdriver")),
			&dbProvider{db: conn},
			p,
		); err != nil {
			t.Fatalf("Register: %v", err)
		}

		if err := kernel.Bootstrap(context.Background()); err != nil {
			t.Fatalf("Bootstrap: %v", err)
		}

		t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

		if cfg := makeConfig(t, kernel); cfg.Dialect != policysql.Postgres {
			t.Fatalf("dialect = %q, want postgres from database.driver", cfg.Dialect)
		}

		t.Setenv(rbacprovider.EnvDialect, "sqlite3")
		if err := p.Reload(context.Background(), kernel); err != nil {
			t.Fatalf("Reload with sqlite env: %v", err)
		}

		if cfg := makeConfig(t, kernel); cfg.Dialect != policysql.SQLite {
			t.Fatalf("dialect after env override = %q, want sqlite", cfg.Dialect)
		}
	})
}

//nolint:gocognit // subtests cover invalid config and missing dependency error paths together.
func TestProvider_invalidConfigAndMissingDependenciesUseCanonicalErrors(t *testing.T) {
	t.Run("invalid env enabled", func(t *testing.T) {
		clearEnv(t)
		t.Setenv(rbacprovider.EnvEnabled, "sometimes")

		kernel := hex.New()
		if err := kernel.Register(configProvider(rbacprovider.Configs()), &rbacprovider.Provider{}); err != nil {
			t.Fatalf("Register: %v", err)
		}

		err := kernel.Bootstrap(context.Background())
		if !errors.Is(err, rbacprovider.ErrInvalidConfig) {
			t.Fatalf("Bootstrap = %v, want ErrInvalidConfig", err)
		}

		if code := hexerrors.CodeOf(err); code != "auth.rbac.invalid_config" {
			t.Errorf("code = %q, want auth.rbac.invalid_config", code)
		}
	})

	t.Run("invalid env dialect", func(t *testing.T) {
		clearEnv(t)
		t.Setenv(rbacprovider.EnvDialect, "mysql")

		kernel := hex.New()
		if err := kernel.Register(
			configProvider(rbacprovider.Configs()),
			&dbProvider{db: openSQLite(t)},
			&rbacprovider.Provider{},
		); err != nil {
			t.Fatalf("Register: %v", err)
		}

		err := kernel.Bootstrap(context.Background())
		if !errors.Is(err, rbacprovider.ErrInvalidConfig) {
			t.Fatalf("Bootstrap = %v, want ErrInvalidConfig", err)
		}

		if code := hexerrors.CodeOf(err); code != "auth.rbac.invalid_config" {
			t.Errorf("code = %q, want auth.rbac.invalid_config", code)
		}
	})

	t.Run("invalid CUE fixture fails config load", func(t *testing.T) {
		clearEnv(t)

		kernel := hex.New()
		if err := kernel.Register(
			configProvider(rbacprovider.Configs(), testdataSub(t, "testdata/invalid")),
			&rbacprovider.Provider{},
		); err != nil {
			t.Fatalf("Register: %v", err)
		}

		if err := kernel.Bootstrap(context.Background()); err == nil {
			t.Fatal("Bootstrap succeeded with invalid auth.toml fixture")
		}
	})

	t.Run("missing config provider", func(t *testing.T) {
		clearEnv(t)

		kernel := hex.New()
		if err := kernel.Register(&rbacprovider.Provider{}); err != nil {
			t.Fatalf("Register: %v", err)
		}

		err := kernel.Bootstrap(context.Background())
		if err == nil || !strings.Contains(err.Error(), "resolve config") {
			t.Fatalf("Bootstrap = %v, want resolve config error", err)
		}
	})

	t.Run("missing database binding when enabled", func(t *testing.T) {
		clearEnv(t)

		kernel := hex.New()
		if err := kernel.Register(
			configProvider(rbacprovider.Configs()),
			&rbacprovider.Provider{},
		); err != nil {
			t.Fatalf("Register: %v", err)
		}

		err := kernel.Bootstrap(context.Background())
		if err == nil || !strings.Contains(err.Error(), "resolve database") {
			t.Fatalf("Bootstrap = %v, want resolve database error", err)
		}
	})
}

func mustMakeErr(kernel *hex.App, name string) error {
	_, err := kernel.Make(name)

	return err
}
