package provider_test

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/auth/basic"
	"github.com/jordanbrauer/hex/auth/file"
	"github.com/jordanbrauer/hex/auth/http"
	authprovider "github.com/jordanbrauer/hex/auth/provider"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/hash"
	sessionprovider "github.com/jordanbrauer/hex/session/provider"
	"github.com/jordanbrauer/hex/web"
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

func fixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := testdataFS.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}

	return data
}

var envKeys = []string{
	"TEST_AUTH_SESSION_DRIVER",
	"TEST_AUTH_SESSION_GC_INTERVAL",
	"TEST_AUTH_SESSION_FILE_DIR",
	"TEST_AUTH_SESSION_COOKIE_SECURE",
	"TEST_AUTH_GUARD",
	"TEST_AUTH_PROVIDER",
	"TEST_AUTH_BASIC_REALM",
	"TEST_AUTH_BASIC_ALLOW_PLAIN_HTTP",
	"TEST_AUTH_FILE_PATH",
	"TEST_AUTH_THROTTLE_ENABLED",
	"TEST_AUTH_THROTTLE_LIMIT",
	"TEST_AUTH_THROTTLE_WINDOW",
	"TEST_AUTH_THROTTLE_FAILURE_ONLY",
	"TEST_AUTH_THROTTLE_MAX_KEYS",
	authprovider.EnvGuard,
	authprovider.EnvProvider,
	authprovider.EnvBasicRealm,
	authprovider.EnvBasicAllowPlainHTTP,
	authprovider.EnvFilePath,
	authprovider.EnvThrottleEnabled,
	authprovider.EnvThrottleLimit,
	authprovider.EnvThrottleWindow,
	authprovider.EnvThrottleFailureOnly,
	authprovider.EnvThrottleMaxKeys,
}

func clearEnv(t *testing.T) {
	t.Helper()

	for _, key := range envKeys {
		t.Setenv(key, "")
	}

	t.Setenv("TEST_AUTH_SESSION_FILE_DIR", filepath.Join(t.TempDir(), "sessions"))
	t.Setenv("TEST_AUTH_SESSION_GC_INTERVAL", "0s")
}

func configProvider(t *testing.T, extra ...fs.FS) *configprovider.Provider {
	t.Helper()

	sources := append([]fs.FS{authprovider.Configs(), sessionprovider.Configs()}, extra...)

	return &configprovider.Provider{
		Sources:    sources,
		EnvMap:     testdataSub(t, "testdata"),
		EnvMapFile: "env.yaml",
	}
}

func bootstrap(t *testing.T, kernel *hex.App, p *authprovider.Provider[testUser], withSession bool, extra ...fs.FS) {
	t.Helper()

	if withSession {
		if err := kernel.Register(configProvider(t, extra...), &sessionprovider.Provider{}, p); err != nil {
			t.Fatalf("Register: %v", err)
		}
	} else {
		if err := kernel.Register(configProvider(t, extra...), p); err != nil {
			t.Fatalf("Register: %v", err)
		}
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })
}

func newKernel() *hex.App { return hex.New() }

func makeServices(t *testing.T, kernel *hex.App) *authprovider.Services[testUser] {
	t.Helper()

	services, err := container.Make[*authprovider.Services[testUser]](kernel, authprovider.DefaultBinding)
	if err != nil {
		t.Fatalf("Make(auth): %v", err)
	}

	return services
}

func makeConfig(t *testing.T, kernel *hex.App) *authprovider.Config {
	t.Helper()

	cfg, err := container.Make[*authprovider.Config](kernel, authprovider.DefaultConfigBinding)
	if err != nil {
		t.Fatalf("Make(auth.config): %v", err)
	}

	return cfg
}

func makeGuard(t *testing.T, kernel *hex.App) authprovider.Guard[testUser] {
	t.Helper()

	guard, err := container.Make[authprovider.Guard[testUser]](kernel, authprovider.DefaultGuardBinding)
	if err != nil {
		t.Fatalf("Make(auth.guard): %v", err)
	}

	return guard
}

type testUser struct {
	ID    string
	Email string
}

type fakeProvider struct {
	mu        sync.Mutex
	users     map[string]*testUser
	passwords map[string]string
}

func newFakeProvider() *fakeProvider {
	return &fakeProvider{
		users: map[string]*testUser{
			"u-1": {ID: "u-1", Email: "alice@example.com"},
		},
		passwords: map[string]string{
			"alice@example.com": "secret",
		},
	}
}

func (p *fakeProvider) FindByID(_ context.Context, id string) (*testUser, auth.Principal, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	user, ok := p.users[id]
	if !ok {
		return nil, auth.Principal{}, auth.ErrInvalidCredentials
	}

	return user, auth.NewUserPrincipal(user.ID, []string{"member"}, nil), nil
}

func (p *fakeProvider) Authenticate(_ context.Context, identifier, password string) (*testUser, auth.Principal, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if want, ok := p.passwords[identifier]; !ok || want != password {
		return nil, auth.Principal{}, auth.ErrInvalidCredentials
	}

	for _, user := range p.users {
		if user.Email == identifier {
			return user, auth.NewUserPrincipal(user.ID, []string{"member"}, nil), nil
		}
	}

	return nil, auth.Principal{}, auth.ErrInvalidCredentials
}

func (p *fakeProvider) SetPasswordHash(context.Context, string, string) error { return nil }

var (
	_ auth.UserProvider[testUser]     = (*fakeProvider)(nil)
	_ auth.PasswordProvider[testUser] = (*fakeProvider)(nil)
)

func basicHeader(username, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(username+":"+password))
}

func request(srv *web.Server, method, path string, headers map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}

	rec := httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, req)

	return rec
}

func cookieNamed(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}

	return nil
}

func decodeProblem(t *testing.T, rec *httptest.ResponseRecorder) web.Problem {
	t.Helper()

	var p web.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("decode problem: %v\n%s", err, rec.Body.String())
	}

	return p
}

func TestConfigs_exposeEmbeddedAuthDefaults(t *testing.T) {
	configs := authprovider.Configs()

	for _, name := range []string{"auth.toml", "auth.cue"} {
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

	kernel := newKernel()
	p := &authprovider.Provider[testUser]{}

	if err := p.Register(kernel); err != nil {
		t.Fatalf("Register without config provider: %v", err)
	}

	for _, name := range []string{
		authprovider.DefaultBinding,
		authprovider.DefaultConfigBinding,
		authprovider.DefaultGuardBinding,
	} {
		if !kernel.Container().Has(name) {
			t.Errorf("Register did not bind %q", name)
		}

		_, err := kernel.Make(name)
		if !errors.Is(err, authprovider.ErrNotInitialized) {
			t.Errorf("Make(%s) before Boot = %v, want ErrNotInitialized", name, err)
		}

		if code := errors.CodeOf(err); code != "auth.not_initialized" {
			t.Errorf("Make(%s) before Boot code = %q, want auth.not_initialized", name, code)
		}
	}
}

//nolint:gocognit // provider wiring smoke test crosses config, session middleware, guard, and HTTP flow.
func TestProvider_bootDefaultsToSessionGuardAndWiresAttemptMiddleware(t *testing.T) {
	clearEnv(t)

	t.Setenv("TEST_AUTH_SESSION_FILE_DIR", filepath.Join(t.TempDir(), "sessions"))
	t.Setenv("TEST_AUTH_SESSION_GC_INTERVAL", "0s")

	fake := newFakeProvider()
	p := &authprovider.Provider[testUser]{UserProvider: fake, PasswordProvider: fake}
	kernel := newKernel()
	bootstrap(t, kernel, p, true)

	services := makeServices(t, kernel)
	cfg := makeConfig(t, kernel)

	if cfg.Guard != authprovider.GuardSession || cfg.Provider != authprovider.ProviderCustom {
		t.Errorf("config guard/provider = %q/%q, want session/custom", cfg.Guard, cfg.Provider)
	}

	if cfg.Throttle.Limit != authhttp.DefaultThrottleLimit || cfg.Throttle.Window != authhttp.DefaultThrottleWindow || !cfg.Throttle.Enabled || !cfg.Throttle.FailureOnly {
		t.Errorf("default throttle = %+v", cfg.Throttle)
	}

	if services.Guard == nil || services.Session == nil || services.Guard != services.Session {
		t.Fatalf("session guard not selected: %+v", services)
	}

	if services.SessionMiddleware == nil || services.Basic != nil || services.File != nil {
		t.Errorf("unexpected services fields: middleware=%v basic=%v file=%v", services.SessionMiddleware, services.Basic, services.File)
	}

	if services.Throttle == nil {
		t.Fatal("default throttle not wired")
	}

	if got := makeGuard(t, kernel); got != services.Session {
		t.Errorf("auth.guard binding = %T, want session guard", got)
	}

	srv := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		HealthPath:       "-",
		ReadyPath:        "-",
	})
	srv.Echo().Use(services.SessionMiddleware.Handler())
	srv.Echo().POST("/login", func(c *echo.Context) error {
		user, principal, err := services.Attempt(c, auth.Credentials{
			Identifier: c.QueryParam("identifier"),
			Password:   c.QueryParam("password"),
		})
		if err != nil {
			return err
		}

		return c.JSON(http.StatusOK, map[string]string{"user": user.ID, "principal": principal.ID})
	})
	srv.Echo().GET("/private", func(c *echo.Context) error {
		principal, _ := auth.PrincipalFrom(c.Request().Context())

		return c.String(http.StatusOK, principal.ID)
	}, services.Require())

	login := request(srv, http.MethodPost, "/login?identifier=alice@example.com&password=secret", nil)
	if login.Code != http.StatusOK {
		t.Fatalf("POST /login = %d %s", login.Code, login.Body.String())
	}

	sessionCookie := cookieNamed(login, "hex_session")
	if sessionCookie == nil {
		t.Fatal("login did not set session cookie")
	}

	private := request(srv, http.MethodGet, "/private", nil, sessionCookie)
	if private.Code != http.StatusOK || private.Body.String() != "u-1" {
		t.Fatalf("GET /private = %d %q", private.Code, private.Body.String())
	}

	anonymous := request(srv, http.MethodGet, "/private", nil)
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous GET /private = %d, want 401", anonymous.Code)
	}
}

func TestProvider_bootSelectsBasicGuardWithCustomProvider(t *testing.T) {
	clearEnv(t)
	t.Setenv(authprovider.EnvGuard, authprovider.GuardBasic)
	t.Setenv(authprovider.EnvBasicAllowPlainHTTP, "true")

	fake := newFakeProvider()
	p := &authprovider.Provider[testUser]{UserProvider: fake, PasswordProvider: fake}
	kernel := newKernel()
	bootstrap(t, kernel, p, false)

	services := makeServices(t, kernel)
	cfg := makeConfig(t, kernel)

	if cfg.Guard != authprovider.GuardBasic || cfg.Provider != authprovider.ProviderCustom {
		t.Errorf("config guard/provider = %q/%q, want basic/custom", cfg.Guard, cfg.Provider)
	}

	if services.Basic == nil || services.Guard != services.Basic || services.Session != nil || services.SessionMiddleware != nil {
		t.Errorf("basic services wiring = %+v", services)
	}

	srv := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		HealthPath:       "-",
		ReadyPath:        "-",
	})
	srv.Echo().GET("/me", func(c *echo.Context) error {
		user, ok := auth.User[testUser](c.Request().Context())
		if !ok {
			return errors.Internal("test.no_user", "no user")
		}

		return c.String(http.StatusOK, user.Email)
	}, services.Require())
	srv.Echo().GET("/attempt", func(c *echo.Context) error {
		_, _, err := services.Attempt(c, auth.Credentials{Identifier: "alice@example.com", Password: "secret"})

		return err
	})

	ok := request(srv, http.MethodGet, "/me", map[string]string{"Authorization": basicHeader("alice@example.com", "secret")})
	if ok.Code != http.StatusOK || ok.Body.String() != "alice@example.com" {
		t.Fatalf("GET /me basic = %d %q", ok.Code, ok.Body.String())
	}

	missing := request(srv, http.MethodGet, "/me", nil)
	if missing.Code != http.StatusUnauthorized || missing.Header().Get("WWW-Authenticate") != `Basic realm="Restricted"` {
		t.Fatalf("missing basic = %d challenge=%q", missing.Code, missing.Header().Get("WWW-Authenticate"))
	}

	attempt := request(srv, http.MethodGet, "/attempt", nil)
	if attempt.Code != http.StatusBadRequest {
		t.Fatalf("GET /attempt on basic = %d, want 400 (%s)", attempt.Code, attempt.Body.String())
	}

	if p := decodeProblem(t, attempt); p.Code != "auth.session_guard_required" {
		t.Errorf("attempt problem code = %q, want auth.session_guard_required", p.Code)
	}
}

//nolint:gocognit,funlen // file provider/mapping matrix shares one fixture and route assertions.
func TestProvider_bootLoadsFileProviderFromFSAndMapsUsers(t *testing.T) {
	users := fixture(t, "users.htpasswd")

	t.Run("file user type", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("TEST_AUTH_GUARD", authprovider.GuardFile)
		t.Setenv(authprovider.EnvBasicAllowPlainHTTP, "true")
		t.Setenv("TEST_AUTH_FILE_PATH", "users.htpasswd")

		p := &authprovider.Provider[file.User]{
			FileFS: fstest.MapFS{"users.htpasswd": {Data: users}},
		}
		kernel := newKernel()

		if err := kernel.Register(configProvider(t), p); err != nil {
			t.Fatalf("Register: %v", err)
		}

		if err := kernel.Bootstrap(context.Background()); err != nil {
			t.Fatalf("Bootstrap: %v", err)
		}

		t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

		services, err := container.Make[*authprovider.Services[file.User]](kernel, authprovider.DefaultBinding)
		if err != nil {
			t.Fatalf("Make(auth): %v", err)
		}

		if services.File == nil || services.Basic == nil || services.Session != nil {
			t.Fatalf("file services wiring = %+v", services)
		}

		if services.Config.Guard != authprovider.GuardFile || services.Config.Provider != authprovider.ProviderFile {
			t.Errorf("config guard/provider = %q/%q, want file/file", services.Config.Guard, services.Config.Provider)
		}

		srv := web.New(web.Options{
			DisableLogger:    true,
			DisableRequestID: true,
			HealthPath:       "-",
			ReadyPath:        "-",
		})
		srv.Echo().GET("/me", func(c *echo.Context) error {
			user, ok := auth.User[file.User](c.Request().Context())
			if !ok {
				return errors.Internal("test.no_user", "no user")
			}

			return c.String(http.StatusOK, user.Username)
		}, services.Require())

		rec := request(srv, http.MethodGet, "/me", map[string]string{"Authorization": basicHeader("alice", "argon-secret")})
		if rec.Code != http.StatusOK || rec.Body.String() != "alice" {
			t.Fatalf("GET /me file auth = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("mapped app user type", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("TEST_AUTH_GUARD", authprovider.GuardBasic)
		t.Setenv("TEST_AUTH_PROVIDER", authprovider.ProviderFile)
		t.Setenv(authprovider.EnvBasicAllowPlainHTTP, "true")
		t.Setenv("TEST_AUTH_FILE_PATH", "users.htpasswd")

		p := &authprovider.Provider[testUser]{
			FileFS: fstest.MapFS{"users.htpasswd": {Data: users}},
			FileMapper: func(_ context.Context, username string) (*testUser, auth.Principal, error) {
				if username != "alice" {
					return nil, auth.Principal{}, auth.ErrInvalidCredentials
				}

				return &testUser{ID: "u-1", Email: "alice@example.com"}, auth.NewUserPrincipal(username, []string{"file"}, nil), nil
			},
		}
		kernel := newKernel()
		bootstrap(t, kernel, p, false)

		services := makeServices(t, kernel)
		srv := web.New(web.Options{
			DisableLogger:    true,
			DisableRequestID: true,
			HealthPath:       "-",
			ReadyPath:        "-",
		})
		srv.Echo().GET("/me", func(c *echo.Context) error {
			user, ok := auth.User[testUser](c.Request().Context())
			if !ok {
				return errors.Internal("test.no_user", "no user")
			}

			principal, _ := auth.PrincipalFrom(c.Request().Context())

			return c.String(http.StatusOK, user.Email+":"+principal.ID+":"+strings.Join(principal.Roles, ","))
		}, services.Require())

		rec := request(srv, http.MethodGet, "/me", map[string]string{"Authorization": basicHeader("alice", "argon-secret")})
		if rec.Code != http.StatusOK || rec.Body.String() != "alice@example.com:alice:file" {
			t.Fatalf("GET /me mapped file auth = %d %q", rec.Code, rec.Body.String())
		}

		if _, ok := auth.User[file.User](context.Background()); ok {
			t.Fatal("unexpected file user in background context")
		}
	})
}

func TestProvider_sessionGuardWithFileProviderAndMapper(t *testing.T) {
	clearEnv(t)
	t.Setenv("TEST_AUTH_GUARD", authprovider.GuardSession)
	t.Setenv("TEST_AUTH_PROVIDER", authprovider.ProviderFile)
	t.Setenv("TEST_AUTH_FILE_PATH", "users.htpasswd")

	p := &authprovider.Provider[testUser]{
		FileFS: fstest.MapFS{"users.htpasswd": {Data: fixture(t, "users.htpasswd")}},
		FileMapper: func(_ context.Context, username string) (*testUser, auth.Principal, error) {
			if username != "alice" {
				return nil, auth.Principal{}, auth.ErrInvalidCredentials
			}

			return &testUser{ID: "u-1", Email: "alice@example.com"}, auth.NewUserPrincipal(username, []string{"file"}, nil), nil
		},
	}
	kernel := newKernel()
	bootstrap(t, kernel, p, true)

	services := makeServices(t, kernel)
	srv := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		HealthPath:       "-",
		ReadyPath:        "-",
	})
	srv.Echo().Use(services.SessionMiddleware.Handler())
	srv.Echo().POST("/login", func(c *echo.Context) error {
		_, _, err := services.Attempt(c, auth.Credentials{Identifier: "alice", Password: "argon-secret"})

		return err
	}, services.Optional())
	srv.Echo().GET("/private", func(c *echo.Context) error {
		user, ok := auth.User[testUser](c.Request().Context())
		if !ok {
			return errors.Internal("test.no_user", "no user")
		}

		principal, _ := auth.PrincipalFrom(c.Request().Context())

		return c.String(http.StatusOK, principal.ID+"="+user.Email)
	}, services.Require())

	login := request(srv, http.MethodPost, "/login", nil)
	if login.Code != http.StatusOK {
		t.Fatalf("POST /login = %d %s", login.Code, login.Body.String())
	}

	cookie := cookieNamed(login, "hex_session")
	if cookie == nil {
		t.Fatal("session+file login did not set session cookie")
	}

	private := request(srv, http.MethodGet, "/private", nil, cookie)
	if private.Code != http.StatusOK || private.Body.String() != "alice=alice@example.com" {
		t.Fatalf("GET /private = %d %q", private.Code, private.Body.String())
	}
}

func TestProvider_fileMapperMustUseUsernameAsPrincipalID(t *testing.T) {
	clearEnv(t)
	t.Setenv("TEST_AUTH_GUARD", authprovider.GuardBasic)
	t.Setenv("TEST_AUTH_PROVIDER", authprovider.ProviderFile)
	t.Setenv(authprovider.EnvBasicAllowPlainHTTP, "true")
	t.Setenv("TEST_AUTH_FILE_PATH", "users.htpasswd")

	p := &authprovider.Provider[testUser]{
		FileFS: fstest.MapFS{"users.htpasswd": {Data: fixture(t, "users.htpasswd")}},
		FileMapper: func(_ context.Context, username string) (*testUser, auth.Principal, error) {
			return &testUser{ID: "u-1", Email: username + "@example.com"}, auth.NewUserPrincipal("u-1", nil, nil), nil
		},
	}
	kernel := newKernel()
	bootstrap(t, kernel, p, false)

	services := makeServices(t, kernel)
	if _, _, err := services.Passwords.Authenticate(context.Background(), "alice", "argon-secret"); !errors.Is(err, authprovider.ErrFileIdentityMismatch) {
		t.Fatalf("Authenticate(mismatched mapper) = %v, want ErrFileIdentityMismatch", err)
	}
}

func TestProvider_configPrecedenceAndCustomFixture(t *testing.T) {
	clearEnv(t)
	t.Setenv(authprovider.EnvBasicRealm, "Direct Realm")
	t.Setenv(authprovider.EnvThrottleLimit, "11")
	t.Setenv("TEST_AUTH_GUARD", authprovider.GuardBasic)
	t.Setenv("TEST_AUTH_PROVIDER", authprovider.ProviderFile)
	t.Setenv("TEST_AUTH_FILE_PATH", "users.htpasswd")

	p := &authprovider.Provider[file.User]{
		FileFS: fstest.MapFS{"users.htpasswd": {Data: fixture(t, "users.htpasswd")}},
	}
	kernel := newKernel()

	if err := kernel.Register(configProvider(t, testdataSub(t, "testdata/custom")), p); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	cfg, err := container.Make[*authprovider.Config](kernel, authprovider.DefaultConfigBinding)
	if err != nil {
		t.Fatalf("Make(auth.config): %v", err)
	}

	if cfg.Guard != authprovider.GuardBasic || cfg.Provider != authprovider.ProviderFile {
		t.Errorf("guard/provider = %q/%q, want basic/file", cfg.Guard, cfg.Provider)
	}

	if cfg.Basic.Realm != "Direct Realm" {
		t.Errorf("realm = %q, want direct env override", cfg.Basic.Realm)
	}

	if !cfg.Basic.AllowPlainHTTP {
		t.Error("allow_plain_http = false, want fixture true")
	}

	if cfg.File.Path != "users.htpasswd" {
		t.Errorf("file path = %q, want env override users.htpasswd", cfg.File.Path)
	}

	if cfg.Throttle.Enabled {
		t.Error("throttle enabled = true, want fixture false")
	}

	if cfg.Throttle.Limit != 11 {
		t.Errorf("throttle limit = %d, want direct env override 11", cfg.Throttle.Limit)
	}

	if cfg.Throttle.Window != time.Minute || cfg.Throttle.FailureOnly || cfg.Throttle.MaxKeys != 64 {
		t.Errorf("throttle = %+v, want fixture window=1m failure_only=false max_keys=64", cfg.Throttle)
	}
}

//nolint:gocognit,funlen // table of independent invalid-config and dependency cases.
func TestProvider_invalidConfigFailsClearly(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want error
	}{
		{"bad guard", map[string]string{authprovider.EnvGuard: "telepathy"}, authprovider.ErrInvalidConfig},
		{"bad provider", map[string]string{authprovider.EnvProvider: "carrier-pigeon"}, authprovider.ErrInvalidConfig},
		{"bad provider with file guard", map[string]string{authprovider.EnvGuard: authprovider.GuardFile, authprovider.EnvProvider: "carrier-pigeon"}, authprovider.ErrInvalidConfig},
		{"bad throttle enabled", map[string]string{authprovider.EnvThrottleEnabled: "maybe"}, authprovider.ErrInvalidConfig},
		{"bad throttle limit", map[string]string{authprovider.EnvThrottleLimit: "many"}, authprovider.ErrInvalidConfig},
		{"zero throttle limit", map[string]string{authprovider.EnvThrottleLimit: "0"}, authprovider.ErrInvalidConfig},
		{"bad throttle window", map[string]string{authprovider.EnvThrottleWindow: "soon"}, authprovider.ErrInvalidConfig},
		{"negative throttle window", map[string]string{authprovider.EnvThrottleWindow: "-1m"}, authprovider.ErrInvalidConfig},
		{"bad failure only", map[string]string{authprovider.EnvThrottleFailureOnly: "yes-ish"}, authprovider.ErrInvalidConfig},
		{"bad max keys", map[string]string{authprovider.EnvThrottleMaxKeys: "lots"}, authprovider.ErrInvalidConfig},
		{"zero max keys", map[string]string{authprovider.EnvThrottleMaxKeys: "0"}, authprovider.ErrInvalidConfig},
		{"bad allow plain http", map[string]string{authprovider.EnvBasicAllowPlainHTTP: "sometimes"}, authprovider.ErrInvalidConfig},
		{"missing custom provider", nil, authprovider.ErrInvalidConfig},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)

			for key, value := range tc.env {
				t.Setenv(key, value)
			}

			p := &authprovider.Provider[testUser]{}
			if tc.name != "missing custom provider" {
				fake := newFakeProvider()
				p.UserProvider = fake
				p.PasswordProvider = fake
			}

			kernel := newKernel()

			if err := kernel.Register(configProvider(t), &sessionprovider.Provider{}, p); err != nil {
				t.Fatalf("Register: %v", err)
			}

			err := kernel.Bootstrap(context.Background())
			if !errors.Is(err, tc.want) {
				t.Fatalf("Bootstrap = %v, want %v", err, tc.want)
			}
		})
	}

	t.Run("invalid CUE fixture", func(t *testing.T) {
		clearEnv(t)
		fake := newFakeProvider()
		p := &authprovider.Provider[testUser]{UserProvider: fake, PasswordProvider: fake}
		kernel := newKernel()

		if err := kernel.Register(configProvider(t, testdataSub(t, "testdata/invalid")), &sessionprovider.Provider{}, p); err != nil {
			t.Fatalf("Register: %v", err)
		}

		if err := kernel.Bootstrap(context.Background()); err == nil {
			t.Fatal("Bootstrap succeeded with invalid CUE fixture")
		}
	})

	t.Run("semantic fixture window fails", func(t *testing.T) {
		clearEnv(t)
		fake := newFakeProvider()
		p := &authprovider.Provider[testUser]{UserProvider: fake, PasswordProvider: fake}
		kernel := newKernel()

		if err := kernel.Register(configProvider(t, testdataSub(t, "testdata/semantic")), &sessionprovider.Provider{}, p); err != nil {
			t.Fatalf("Register: %v", err)
		}

		if err := kernel.Bootstrap(context.Background()); !errors.Is(err, authprovider.ErrInvalidConfig) {
			t.Fatalf("Bootstrap = %v, want ErrInvalidConfig", err)
		}
	})

	t.Run("missing session provider for session guard", func(t *testing.T) {
		clearEnv(t)
		fake := newFakeProvider()
		p := &authprovider.Provider[testUser]{UserProvider: fake, PasswordProvider: fake}
		kernel := newKernel()

		if err := kernel.Register(configProvider(t), p); err != nil {
			t.Fatalf("Register: %v", err)
		}

		err := kernel.Bootstrap(context.Background())
		if err == nil || !strings.Contains(err.Error(), "resolve session") {
			t.Fatalf("Bootstrap = %v, want resolve session error", err)
		}
	})

	t.Run("file provider without mapper for custom user type", func(t *testing.T) {
		clearEnv(t)
		t.Setenv(authprovider.EnvGuard, authprovider.GuardFile)
		t.Setenv(authprovider.EnvFilePath, "users.htpasswd")

		p := &authprovider.Provider[testUser]{
			FileFS: fstest.MapFS{"users.htpasswd": {Data: fixture(t, "users.htpasswd")}},
		}
		kernel := newKernel()

		if err := kernel.Register(configProvider(t), p); err != nil {
			t.Fatalf("Register: %v", err)
		}

		if err := kernel.Bootstrap(context.Background()); !errors.Is(err, authprovider.ErrInvalidConfig) {
			t.Fatalf("Bootstrap = %v, want ErrInvalidConfig", err)
		}
	})

	t.Run("invalid basic realm", func(t *testing.T) {
		clearEnv(t)
		t.Setenv(authprovider.EnvGuard, authprovider.GuardBasic)
		t.Setenv(authprovider.EnvBasicRealm, `bad"realm`)

		fake := newFakeProvider()
		p := &authprovider.Provider[testUser]{UserProvider: fake, PasswordProvider: fake}
		kernel := newKernel()

		if err := kernel.Register(configProvider(t), p); err != nil {
			t.Fatalf("Register: %v", err)
		}

		if err := kernel.Bootstrap(context.Background()); !errors.Is(err, basic.ErrInvalidConfig) {
			t.Fatalf("Bootstrap = %v, want basic.ErrInvalidConfig", err)
		}
	})

	t.Run("boot fails without config provider", func(t *testing.T) {
		clearEnv(t)
		kernel := newKernel()
		p := &authprovider.Provider[testUser]{}

		if err := kernel.Register(p); err != nil {
			t.Fatalf("Register: %v", err)
		}

		err := kernel.Bootstrap(context.Background())
		if err == nil || !strings.Contains(err.Error(), "resolve config") {
			t.Fatalf("Bootstrap = %v, want resolve config error", err)
		}
	})
}

//nolint:gocognit,funlen // lifecycle test checks Register/Boot/Reload/Shutdown and factory invocation timing.
func TestProvider_factoryRunsAtBootAndReloadAndShutdownClearsBindings(t *testing.T) {
	clearEnv(t)
	t.Setenv("TEST_AUTH_SESSION_FILE_DIR", filepath.Join(t.TempDir(), "sessions"))
	t.Setenv("TEST_AUTH_SESSION_GC_INTERVAL", "0s")

	var (
		mu    sync.Mutex
		calls int
	)

	factory := func(_ context.Context, _ authprovider.Config) (auth.UserProvider[testUser], auth.PasswordProvider[testUser], error) {
		mu.Lock()
		calls++
		mu.Unlock()

		fake := newFakeProvider()

		return fake, fake, nil
	}

	p := &authprovider.Provider[testUser]{Factory: factory}
	lazyKernel := newKernel()

	if err := p.Register(lazyKernel); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if calls != 0 {
		t.Fatalf("factory called during Register: %d", calls)
	}

	if _, err := lazyKernel.Make(authprovider.DefaultBinding); !errors.Is(err, authprovider.ErrNotInitialized) {
		t.Fatalf("Make before Boot = %v, want ErrNotInitialized", err)
	}

	kernel := newKernel()

	if err := kernel.Register(configProvider(t), &sessionprovider.Provider{}, p); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	if calls != 1 {
		t.Fatalf("factory calls after Boot = %d, want 1", calls)
	}

	first := makeServices(t, kernel)

	if first.Session == nil || first.Basic != nil {
		t.Fatalf("first services = %+v, want session guard", first)
	}

	t.Setenv(authprovider.EnvGuard, authprovider.GuardBasic)
	t.Setenv(authprovider.EnvBasicAllowPlainHTTP, "true")

	if err := p.Reload(context.Background(), kernel); err != nil {
		t.Fatalf("Reload: %v", err)
	}

	if calls != 2 {
		t.Fatalf("factory calls after Reload = %d, want 2", calls)
	}

	second := makeServices(t, kernel)
	if second == first {
		t.Fatal("Reload did not replace services binding value")
	}

	if second.Basic == nil || second.Session != nil {
		t.Fatalf("second services = %+v, want basic guard", second)
	}

	if cfg := makeConfig(t, kernel); cfg.Guard != authprovider.GuardBasic {
		t.Errorf("reloaded guard = %q, want basic", cfg.Guard)
	}

	t.Setenv(authprovider.EnvGuard, "bogus")

	if err := p.Reload(context.Background(), kernel); !errors.Is(err, authprovider.ErrInvalidConfig) {
		t.Fatalf("Reload(invalid) = %v, want ErrInvalidConfig", err)
	}

	if still := makeServices(t, kernel); still != second {
		t.Error("failed Reload replaced previously active services")
	}

	t.Setenv(authprovider.EnvGuard, authprovider.GuardSession)

	if err := kernel.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	for _, name := range []string{
		authprovider.DefaultBinding,
		authprovider.DefaultConfigBinding,
		authprovider.DefaultGuardBinding,
	} {
		if _, err := kernel.Make(name); !errors.Is(err, authprovider.ErrNotInitialized) {
			t.Errorf("Make(%s) after Shutdown = %v, want ErrNotInitialized", name, err)
		}
	}

	fresh := newKernel()
	bootstrap(t, fresh, p, true)

	if calls != 3 {
		t.Errorf("factory calls after reboot = %d, want 3", calls)
	}
}

func TestProvider_fileReloadPicksUpUpdatedCredentials(t *testing.T) {
	clearEnv(t)

	dir := t.TempDir()
	path := filepath.Join(dir, "users.htpasswd")
	if err := os.WriteFile(path, fixture(t, "users.htpasswd"), 0o600); err != nil {
		t.Fatalf("write htpasswd: %v", err)
	}

	t.Setenv("TEST_AUTH_GUARD", authprovider.GuardFile)
	t.Setenv(authprovider.EnvBasicAllowPlainHTTP, "true")
	t.Setenv(authprovider.EnvFilePath, path)

	p := &authprovider.Provider[file.User]{}
	kernel := newKernel()

	if err := kernel.Register(configProvider(t), p); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	first, err := container.Make[*authprovider.Services[file.User]](kernel, authprovider.DefaultBinding)
	if err != nil {
		t.Fatalf("Make(auth): %v", err)
	}

	ctx := context.Background()
	if _, _, err := first.Passwords.Authenticate(ctx, "alice", "argon-secret"); err != nil {
		t.Fatalf("Authenticate(initial): %v", err)
	}

	encoded, err := hash.HashPassword("rotated-secret")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	if err := first.File.SetPasswordHash(ctx, "alice", encoded); err != nil {
		t.Fatalf("SetPasswordHash: %v", err)
	}

	if err := p.Reload(ctx, kernel); err != nil {
		t.Fatalf("Reload: %v", err)
	}

	second, err := container.Make[*authprovider.Services[file.User]](kernel, authprovider.DefaultBinding)
	if err != nil {
		t.Fatalf("Make(auth) after reload: %v", err)
	}

	if second == first {
		t.Fatal("file reload did not replace services")
	}

	if _, _, err := second.Passwords.Authenticate(ctx, "alice", "rotated-secret"); err != nil {
		t.Fatalf("Authenticate(rotated): %v", err)
	}

	if _, _, err := second.Passwords.Authenticate(ctx, "alice", "argon-secret"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("Authenticate(old secret) = %v, want ErrInvalidCredentials", err)
	}
}

func TestProvider_customBindingNamesExposeDerivedBindings(t *testing.T) {
	clearEnv(t)
	t.Setenv("TEST_AUTH_SESSION_FILE_DIR", filepath.Join(t.TempDir(), "sessions"))
	t.Setenv("TEST_AUTH_SESSION_GC_INTERVAL", "0s")

	fake := newFakeProvider()
	p := &authprovider.Provider[testUser]{Binding: "admin_auth", UserProvider: fake, PasswordProvider: fake}
	kernel := newKernel()
	bootstrap(t, kernel, p, true)

	for _, name := range []string{"admin_auth", "admin_auth.config", "admin_auth.guard"} {
		if _, err := kernel.Make(name); err != nil {
			t.Errorf("Make(%q): %v", name, err)
		}
	}
}
