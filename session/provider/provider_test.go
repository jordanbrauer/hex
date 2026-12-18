package provider_test

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/jordanbrauer/hex"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	dbprovider "github.com/jordanbrauer/hex/db/provider"
	hexerrors "github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/session"
	"github.com/jordanbrauer/hex/session/file"
	sessionprovider "github.com/jordanbrauer/hex/session/provider"
	sessionsql "github.com/jordanbrauer/hex/session/sql"
)

//go:embed testdata
var testdataFS embed.FS

func testdataSub(t *testing.T, dir string) fs.FS {
	t.Helper()

	sub, err := fs.Sub(testdataFS, dir)
	if err != nil {
		t.Fatalf("fs.Sub(%s): %v", dir, err)
	}

	return sub
}

var sessionEnvKeys = []string{
	sessionprovider.EnvDriver,
	sessionprovider.EnvFileDir,
	sessionprovider.EnvLifetime,
	sessionprovider.EnvIdleTimeout,
	sessionprovider.EnvGCInterval,
	sessionprovider.EnvMaxBytes,
	sessionprovider.EnvMaxValues,
	sessionprovider.EnvCookieName,
	sessionprovider.EnvCookiePath,
	sessionprovider.EnvCookieDomain,
	sessionprovider.EnvCookieSecure,
	sessionprovider.EnvCookieHTTPOnly,
	sessionprovider.EnvCookieSameSite,
	"TEST_SESSION_DATABASE_DRIVER",
	"TEST_SESSION_DATABASE_DSN",
	"TEST_SESSION_DRIVER",
	"TEST_SESSION_LIFETIME",
	"TEST_SESSION_IDLE_TIMEOUT",
	"TEST_SESSION_GC_INTERVAL",
	"TEST_SESSION_MAX_BYTES",
	"TEST_SESSION_MAX_VALUES",
	"TEST_SESSION_FILE_DIR",
	"TEST_SESSION_COOKIE_NAME",
	"TEST_SESSION_COOKIE_PATH",
	"TEST_SESSION_COOKIE_DOMAIN",
	"TEST_SESSION_COOKIE_SECURE",
	"TEST_SESSION_COOKIE_HTTP_ONLY",
	"TEST_SESSION_COOKIE_SAME_SITE",
}

func clearEnv(t *testing.T) {
	t.Helper()

	for _, key := range sessionEnvKeys {
		t.Setenv(key, "")
	}
}

func configProvider(t *testing.T, extra ...fs.FS) *configprovider.Provider {
	t.Helper()

	sources := append([]fs.FS{sessionprovider.Configs()}, extra...)

	return &configprovider.Provider{
		Sources:    sources,
		EnvMap:     testdataSub(t, "testdata"),
		EnvMapFile: "env.yaml",
	}
}

func bootstrap(t *testing.T, p *sessionprovider.Provider, extraSources ...fs.FS) *hex.App {
	t.Helper()

	kernel := hex.New()

	if err := kernel.Register(configProvider(t, extraSources...), p); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	return kernel
}

func makeSession(t *testing.T, kernel *hex.App) *session.Manager {
	t.Helper()

	manager, err := container.Make[*session.Manager](kernel, sessionprovider.DefaultBinding)
	if err != nil {
		t.Fatalf("Make(session): %v", err)
	}

	return manager
}

func makeStore(t *testing.T, kernel *hex.App) session.Store {
	t.Helper()

	store, err := container.Make[session.Store](kernel, sessionprovider.DefaultStoreBinding)
	if err != nil {
		t.Fatalf("Make(session.store): %v", err)
	}

	return store
}

func makeConfig(t *testing.T, kernel *hex.App) *sessionprovider.Config {
	t.Helper()

	cfg, err := container.Make[*sessionprovider.Config](kernel, sessionprovider.DefaultConfigBinding)
	if err != nil {
		t.Fatalf("Make(session.config): %v", err)
	}

	return cfg
}

func TestConfigs_exposeEmbeddedSessionDefaults(t *testing.T) {
	configs := sessionprovider.Configs()

	for _, name := range []string{"session.toml", "session.cue"} {
		data, err := fs.ReadFile(configs, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}

		if len(data) == 0 {
			t.Errorf("%s is empty", name)
		}
	}
}

func TestProvider_registerBindsLazyWithoutConfigOrIO(t *testing.T) {
	clearEnv(t)

	kernel := hex.New()
	p := &sessionprovider.Provider{}

	if err := p.Register(kernel); err != nil {
		t.Fatalf("Register without config provider: %v", err)
	}

	for _, name := range []string{
		sessionprovider.DefaultBinding,
		sessionprovider.DefaultStoreBinding,
		sessionprovider.DefaultConfigBinding,
	} {
		if !kernel.Container().Has(name) {
			t.Errorf("Register did not bind %q", name)
		}

		_, err := kernel.Make(name)
		if !errors.Is(err, sessionprovider.ErrNotInitialized) {
			t.Errorf("Make(%s) before Boot = %v, want ErrNotInitialized", name, err)
		}

		if code := hexerrors.CodeOf(err); code != "session.not_initialized" {
			t.Errorf("Make(%s) before Boot code = %q, want session.not_initialized", name, code)
		}
	}
}

func TestProvider_bootDefaultsSelectFileStoreAndSecureCookieDefaults(t *testing.T) {
	clearEnv(t)

	dir := filepath.Join(t.TempDir(), "sessions")
	t.Setenv("TEST_SESSION_FILE_DIR", dir)
	t.Setenv("TEST_SESSION_GC_INTERVAL", "0s")

	kernel := bootstrap(t, &sessionprovider.Provider{})

	if _, ok := makeStore(t, kernel).(*file.Store); !ok {
		t.Errorf("selected store = %T, want *file.Store", makeStore(t, kernel))
	}

	cfg := makeConfig(t, kernel)
	if cfg.Driver != sessionprovider.DriverAuto {
		t.Errorf("cfg.Driver = %q, want auto", cfg.Driver)
	}

	if cfg.Lifetime != session.DefaultLifetime || cfg.IdleTimeout != session.DefaultIdleTimeout {
		t.Errorf("durations = %v/%v, want defaults %v/%v", cfg.Lifetime, cfg.IdleTimeout, session.DefaultLifetime, session.DefaultIdleTimeout)
	}

	if cfg.MaxBytes != session.DefaultMaxBytes || cfg.MaxValues != session.DefaultMaxValues {
		t.Errorf("limits = %d/%d, want defaults %d/%d", cfg.MaxBytes, cfg.MaxValues, session.DefaultMaxBytes, session.DefaultMaxValues)
	}

	if cfg.File.Dir != dir {
		t.Errorf("cfg.File.Dir = %q, want %q", cfg.File.Dir, dir)
	}

	if cfg.Cookie != session.DefaultCookieConfig() {
		t.Errorf("cfg.Cookie = %+v, want secure defaults %+v", cfg.Cookie, session.DefaultCookieConfig())
	}

	if cfg.GCInterval != 0 {
		t.Errorf("cfg.GCInterval = %v, want disabled 0s", cfg.GCInterval)
	}

	ctx := context.Background()
	manager := makeSession(t, kernel)

	sess, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := sess.Set("user_id", "3"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if err := manager.Save(ctx, sess); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, err := manager.Load(ctx, sess.ID())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got, ok := loaded.Get("user_id"); !ok || got != "3" {
		t.Errorf("Get(user_id) = %v, %v; want 3, true", got, ok)
	}

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) == 0 {
		t.Errorf("file store directory %s not populated: entries=%d err=%v", dir, len(entries), err)
	}
}

func TestProvider_bootSelectsSQLStoreWhenDatabaseConfigured(t *testing.T) {
	clearEnv(t)

	dbPath := filepath.Join(t.TempDir(), "app.db")
	fileDir := filepath.Join(t.TempDir(), "sessions")

	t.Setenv("TEST_SESSION_DATABASE_DRIVER", "sqlite")
	t.Setenv("TEST_SESSION_DATABASE_DSN", "file:"+dbPath+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	t.Setenv("TEST_SESSION_FILE_DIR", fileDir)
	t.Setenv("TEST_SESSION_GC_INTERVAL", "0s")

	kernel := hex.New()
	p := &sessionprovider.Provider{}

	dbProv := &dbprovider.Provider{
		Migrator: func(conn *sql.DB) error {
			return sessionsql.Migrate(context.Background(), conn, sessionsql.SQLite)
		},
	}

	if err := kernel.Register(
		configProvider(t, dbprovider.Configs()),
		dbProv,
		p,
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	if _, ok := makeStore(t, kernel).(*sessionsql.Store); !ok {
		t.Errorf("selected store = %T, want *sql.Store", makeStore(t, kernel))
	}

	if _, err := os.Stat(fileDir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("file store dir was created despite SQL selection: stat err=%v", err)
	}

	ctx := context.Background()
	manager := makeSession(t, kernel)

	sess, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := sess.Set("user_id", "4"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if err := manager.Save(ctx, sess); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, err := manager.Load(ctx, sess.ID())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got, ok := loaded.Get("user_id"); !ok || got != "4" {
		t.Errorf("Get(user_id) = %v, %v; want 4, true", got, ok)
	}
}

func TestProvider_storeSelectionOverridesAndFailClosedSQL(t *testing.T) {
	t.Run("explicit file wins over configured database", func(t *testing.T) {
		clearEnv(t)

		dir := filepath.Join(t.TempDir(), "sessions")
		t.Setenv("TEST_SESSION_DRIVER", "file")
		t.Setenv("TEST_SESSION_FILE_DIR", dir)
		t.Setenv("TEST_SESSION_GC_INTERVAL", "0s")
		t.Setenv("TEST_SESSION_DATABASE_DRIVER", "sqlite")
		t.Setenv("TEST_SESSION_DATABASE_DSN", filepath.Join(t.TempDir(), "unused.db"))

		kernel := bootstrap(t, &sessionprovider.Provider{}, dbprovider.Configs())

		if _, ok := makeStore(t, kernel).(*file.Store); !ok {
			t.Errorf("selected store = %T, want *file.Store", makeStore(t, kernel))
		}
	})

	t.Run("auto fails closed when database is configured but binding missing", func(t *testing.T) {
		clearEnv(t)

		t.Setenv("TEST_SESSION_DATABASE_DRIVER", "sqlite")
		t.Setenv("TEST_SESSION_DATABASE_DSN", filepath.Join(t.TempDir(), "missing.db"))

		kernel := hex.New()

		if err := kernel.Register(
			configProvider(t, dbprovider.Configs()),
			&sessionprovider.Provider{},
		); err != nil {
			t.Fatalf("Register: %v", err)
		}

		err := kernel.Bootstrap(context.Background())
		if err == nil {
			t.Fatal("Bootstrap succeeded; want missing database binding error")
		}

		if !strings.Contains(err.Error(), "resolve database") {
			t.Errorf("error = %v, want resolve database context", err)
		}
	})

	t.Run("explicit sql fails without database binding", func(t *testing.T) {
		clearEnv(t)

		t.Setenv("TEST_SESSION_DRIVER", "sql")
		t.Setenv("TEST_SESSION_GC_INTERVAL", "0s")

		kernel := hex.New()

		if err := kernel.Register(
			configProvider(t, dbprovider.Configs()),
			&sessionprovider.Provider{},
		); err != nil {
			t.Fatalf("Register: %v", err)
		}

		err := kernel.Bootstrap(context.Background())
		if err == nil {
			t.Fatal("Bootstrap succeeded; want missing database binding error")
		}

		if !strings.Contains(err.Error(), "resolve database") {
			t.Errorf("error = %v, want resolve database context", err)
		}
	})

	t.Run("explicit Store override wins without file or database", func(t *testing.T) {
		clearEnv(t)

		dir := filepath.Join(t.TempDir(), "sessions")
		t.Setenv("TEST_SESSION_FILE_DIR", dir)
		t.Setenv("TEST_SESSION_GC_INTERVAL", "0s")
		t.Setenv("TEST_SESSION_DRIVER", "sql")

		local := newLocalStore()
		p := &sessionprovider.Provider{Store: local}
		kernel := bootstrap(t, p)

		if got := makeStore(t, kernel); got != local {
			t.Errorf("selected store = %T, want explicit local store", got)
		}

		if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("file store dir was created despite Store override: %v", err)
		}

		ctx := context.Background()
		manager := makeSession(t, kernel)

		sess, err := manager.Create(ctx)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}

		if _, err := local.Load(ctx, sess.ID()); err != nil {
			t.Errorf("explicit store did not receive session: %v", err)
		}
	})
}

func TestProvider_configPrecedenceAndCustomFixture(t *testing.T) {
	clearEnv(t)

	dir := filepath.Join(t.TempDir(), "sessions")
	t.Setenv("TEST_SESSION_FILE_DIR", dir)
	t.Setenv("TEST_SESSION_LIFETIME", "20m")
	t.Setenv("TEST_SESSION_COOKIE_DOMAIN", "env.example.com")
	t.Setenv("TEST_SESSION_COOKIE_NAME", "config_env_name")
	t.Setenv(sessionprovider.EnvLifetime, "45m")
	t.Setenv(sessionprovider.EnvCookieName, "direct_env_name")

	kernel := bootstrap(t, &sessionprovider.Provider{}, testdataSub(t, "testdata/custom"))

	cfg := makeConfig(t, kernel)

	if cfg.Lifetime != 45*time.Minute {
		t.Errorf("cfg.Lifetime = %v, want direct env override 45m", cfg.Lifetime)
	}

	if cfg.IdleTimeout != 5*time.Minute {
		t.Errorf("cfg.IdleTimeout = %v, want fixture 5m", cfg.IdleTimeout)
	}

	if cfg.GCInterval != 0 || cfg.MaxBytes != 2048 || cfg.MaxValues != 8 {
		t.Errorf("cfg = %+v, want fixture gc=0 max_bytes=2048 max_values=8", cfg)
	}

	if cfg.File.Dir != dir {
		t.Errorf("cfg.File.Dir = %q, want env override %q", cfg.File.Dir, dir)
	}

	if cfg.Cookie.Name != "direct_env_name" {
		t.Errorf("cfg.Cookie.Name = %q, want direct env override", cfg.Cookie.Name)
	}

	if cfg.Cookie.Domain != "env.example.com" {
		t.Errorf("cfg.Cookie.Domain = %q, want config-env override", cfg.Cookie.Domain)
	}

	if cfg.Cookie.Path != "/app" || !cfg.Cookie.Secure || !cfg.Cookie.HTTPOnly || cfg.Cookie.SameSite != "strict" {
		t.Errorf("cfg.Cookie = %+v, want fixture values except overridden fields", cfg.Cookie)
	}

	if _, ok := makeStore(t, kernel).(*file.Store); !ok {
		t.Errorf("selected store = %T, want *file.Store", makeStore(t, kernel))
	}
}

func TestProvider_invalidConfigFailsClearly(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
	}{
		{"unknown driver", map[string]string{sessionprovider.EnvDriver: "bogus"}},
		{"bad lifetime", map[string]string{sessionprovider.EnvLifetime: "not-a-duration"}},
		{"zero lifetime", map[string]string{sessionprovider.EnvLifetime: "0s"}},
		{"negative idle", map[string]string{sessionprovider.EnvIdleTimeout: "-1m"}},
		{"negative gc", map[string]string{sessionprovider.EnvGCInterval: "-1s"}},
		{"bad max bytes", map[string]string{sessionprovider.EnvMaxBytes: "not-int"}},
		{"zero max values", map[string]string{sessionprovider.EnvMaxValues: "0"}},
		{"bad cookie secure", map[string]string{sessionprovider.EnvCookieSecure: "maybe"}},
		{"bad cookie samesite", map[string]string{sessionprovider.EnvCookieSameSite: "always"}},
		{"bad cookie name", map[string]string{sessionprovider.EnvCookieName: "bad;name"}},
		{"insecure none samesite", map[string]string{
			sessionprovider.EnvCookieSameSite: "none",
			sessionprovider.EnvCookieSecure:   "false",
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)

			for key, value := range tc.env {
				t.Setenv(key, value)
			}

			kernel := hex.New()

			if err := kernel.Register(
				configProvider(t),
				&sessionprovider.Provider{},
			); err != nil {
				t.Fatalf("Register: %v", err)
			}

			err := kernel.Bootstrap(context.Background())
			if err == nil {
				t.Fatalf("Bootstrap succeeded for %s; want ErrInvalidConfig", tc.name)
			}

			if !errors.Is(err, session.ErrInvalidConfig) {
				t.Errorf("error = %v, want ErrInvalidConfig", err)
			}
		})
	}
}

func TestProvider_invalidCueFixtureFailsConfigLoad(t *testing.T) {
	clearEnv(t)

	kernel := hex.New()

	if err := kernel.Register(
		configProvider(t, testdataSub(t, "testdata/invalid")),
		&sessionprovider.Provider{},
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err == nil {
		t.Fatal("Bootstrap succeeded with invalid CUE fixture; want schema error")
	}
}

func TestProvider_bootFailsWithoutConfigProvider(t *testing.T) {
	clearEnv(t)

	kernel := hex.New()

	if err := kernel.Register(&sessionprovider.Provider{}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	err := kernel.Bootstrap(context.Background())
	if err == nil {
		t.Fatal("Bootstrap succeeded without config provider")
	}

	if !strings.Contains(err.Error(), "resolve config") {
		t.Errorf("error = %v, want resolve config context", err)
	}
}

func TestProvider_backgroundGCStopsOnShutdownAndBindingsClear(t *testing.T) {
	clearEnv(t)

	dir := filepath.Join(t.TempDir(), "sessions")
	t.Setenv("TEST_SESSION_FILE_DIR", dir)
	t.Setenv("TEST_SESSION_GC_INTERVAL", "10ms")
	t.Setenv("TEST_SESSION_LIFETIME", "1h")
	t.Setenv("TEST_SESSION_IDLE_TIMEOUT", "1h")

	clock := &testClock{now: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}
	p := &sessionprovider.Provider{Clock: clock.Now}
	kernel := bootstrap(t, p)
	store := makeStore(t, kernel)
	manager := makeSession(t, kernel)
	ctx := context.Background()

	first, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create(first): %v", err)
	}

	clock.Advance(2 * time.Hour)
	waitForRemoval(t, store, first.ID())

	clock.Advance(1 * time.Hour)

	second, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create(second): %v", err)
	}

	if err := kernel.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	if err := p.Shutdown(ctx, kernel); err != nil {
		t.Errorf("second Shutdown = %v, want nil", err)
	}

	// If the GC goroutine leaked past Shutdown, advancing the clock and
	// waiting several intervals would remove this still-expired record.
	clock.Advance(2 * time.Hour)
	time.Sleep(80 * time.Millisecond)

	if _, err := store.Load(ctx, second.ID()); err != nil {
		t.Errorf("store.Load(second) after Shutdown = %v, GC loop appears to still run", err)
	}
}

func TestProvider_shutdownReleasesUnresolvedBindings(t *testing.T) {
	clearEnv(t)

	t.Setenv("TEST_SESSION_FILE_DIR", filepath.Join(t.TempDir(), "sessions"))
	t.Setenv("TEST_SESSION_GC_INTERVAL", "0s")

	kernel := hex.New()
	p := &sessionprovider.Provider{}

	if err := kernel.Register(configProvider(t), p); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	if err := kernel.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	for _, name := range []string{
		sessionprovider.DefaultBinding,
		sessionprovider.DefaultStoreBinding,
		sessionprovider.DefaultConfigBinding,
	} {
		if _, err := kernel.Make(name); !errors.Is(err, sessionprovider.ErrNotInitialized) {
			t.Errorf("Make(%s) after Shutdown = %v, want ErrNotInitialized", name, err)
		} else if code := hexerrors.CodeOf(err); code != "session.not_initialized" {
			t.Errorf("Make(%s) after Shutdown code = %q, want session.not_initialized", name, code)
		}
	}
}

func TestProvider_rebootsWithFreshConfigAfterShutdown(t *testing.T) {
	clearEnv(t)

	dirOne := filepath.Join(t.TempDir(), "one")
	dirTwo := filepath.Join(t.TempDir(), "two")
	t.Setenv("TEST_SESSION_FILE_DIR", dirOne)
	t.Setenv("TEST_SESSION_GC_INTERVAL", "0s")

	kernel := hex.New()
	p := &sessionprovider.Provider{}

	if err := kernel.Register(configProvider(t), p); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap one: %v", err)
	}

	if got := makeConfig(t, kernel).File.Dir; got != dirOne {
		t.Errorf("first dir = %q, want %q", got, dirOne)
	}

	if err := kernel.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown one: %v", err)
	}

	t.Setenv("TEST_SESSION_FILE_DIR", dirTwo)

	kernel = hex.New()

	if err := kernel.Register(configProvider(t), p); err != nil {
		t.Fatalf("Register two: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap two: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	if got := makeConfig(t, kernel).File.Dir; got != dirTwo {
		t.Errorf("second dir = %q, want %q", got, dirTwo)
	}
}

func waitForRemoval(t *testing.T, store session.Store, id string) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)

	for {
		_, err := store.Load(context.Background(), id)
		if errors.Is(err, session.ErrNotFound) {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("session %s was not removed by background GC (last err=%v)", id, err)
		}

		time.Sleep(5 * time.Millisecond)
	}
}

type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = c.now.Add(d)
}

type localStore struct {
	mu      sync.Mutex
	records map[string]session.Record
}

func newLocalStore() *localStore {
	return &localStore{records: make(map[string]session.Record)}
}

func (s *localStore) Create(_ context.Context, record session.Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.records[record.ID]; exists {
		return session.ErrExists
	}

	s.records[record.ID] = cloneRecord(record)

	return nil
}

func (s *localStore) Load(_ context.Context, id string) (session.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	record, ok := s.records[id]
	if !ok {
		return session.Record{}, session.ErrNotFound
	}

	return cloneRecord(record), nil
}

func (s *localStore) Save(_ context.Context, record session.Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.records[record.ID]; !exists {
		return session.ErrNotFound
	}

	s.records[record.ID] = cloneRecord(record)

	return nil
}

func (s *localStore) Destroy(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.records, id)

	return nil
}

func (s *localStore) GC(_ context.Context, now time.Time, idleTimeout time.Duration) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	removed := 0

	for id, record := range s.records {
		if record.Expired(now, idleTimeout) {
			delete(s.records, id)
			removed++
		}
	}

	return removed, nil
}

func cloneRecord(record session.Record) session.Record {
	record.Data = append([]byte(nil), record.Data...)

	return record
}

func TestProvider_customBindingExposesDerivedStoreAndConfigBindings(t *testing.T) {
	clearEnv(t)

	t.Setenv("TEST_SESSION_FILE_DIR", filepath.Join(t.TempDir(), "sessions"))
	t.Setenv("TEST_SESSION_GC_INTERVAL", "0s")

	kernel := hex.New()
	p := &sessionprovider.Provider{Binding: "admin_session"}

	if err := kernel.Register(configProvider(t), p); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	for _, name := range []string{"admin_session", "admin_session.store", "admin_session.config"} {
		if _, err := kernel.Make(name); err != nil {
			t.Errorf("Make(%q): %v", name, err)
		}
	}
}

func TestArchitecture_sessionProviderAvoidsTransportAndAuthDependencies(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", ".")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json .: %v", err)
	}

	var pkg struct {
		ImportPath string
		Imports    []string
	}

	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	forbidden := []string{
		"github.com/jordanbrauer/hex/web",
		"github.com/jordanbrauer/hex/model",
		"github.com/jordanbrauer/hex/auth",
		"github.com/jordanbrauer/hex/session/http",
		"github.com/jordanbrauer/hex/lua",
		"github.com/jordanbrauer/hex/mcp",
		"github.com/jordanbrauer/hex/tui",
		"github.com/jordanbrauer/hex/cmd",
	}

	for _, imp := range pkg.Imports {
		for _, prefix := range forbidden {
			if imp == prefix || strings.HasPrefix(imp, prefix+"/") {
				t.Errorf("session/provider imports forbidden package %q", imp)
			}
		}
	}
}
