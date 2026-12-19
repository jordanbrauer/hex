package provider_test

import (
	"context"
	"database/sql"
	"embed"
	"encoding/base64"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/auth"
	authprovider "github.com/jordanbrauer/hex/auth/provider"
	rbacprovider "github.com/jordanbrauer/hex/auth/rbac/provider"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	hexdb "github.com/jordanbrauer/hex/db"
	"github.com/jordanbrauer/hex/policy"
	policysql "github.com/jordanbrauer/hex/policy/sql"
	hexprovider "github.com/jordanbrauer/hex/provider"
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
	rbacprovider.EnvEnabled,
	rbacprovider.EnvDialect,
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
	"HEX_SESSION_DRIVER",
	"HEX_SESSION_FILE_DIR",
	"HEX_SESSION_GC_INTERVAL",
	"HEX_SESSION_COOKIE_SECURE",
}

func clearEnv(t *testing.T) {
	t.Helper()

	for _, key := range envKeys {
		t.Setenv(key, "")
	}

	t.Setenv("HEX_SESSION_FILE_DIR", filepath.Join(t.TempDir(), "sessions"))
	t.Setenv("HEX_SESSION_GC_INTERVAL", "0s")
}

func configProvider(sources ...fs.FS) *configprovider.Provider {
	return &configprovider.Provider{Sources: sources}
}

type dbProvider struct {
	hexprovider.Base

	binding string
	db      *sql.DB
}

func (p *dbProvider) Register(app hexprovider.Application) error {
	binding := p.binding
	if binding == "" {
		binding = "db"
	}

	app.Singleton(binding, func(*container.Container) (any, error) {
		return p.db, nil
	})

	return nil
}

func openSQLite(t *testing.T) *sql.DB {
	t.Helper()

	path := filepath.Join(t.TempDir(), "rbac.db")
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"

	conn, err := hexdb.Open(context.Background(), hexdb.Config{
		Driver:       "sqlite",
		DSN:          dsn,
		MaxOpenConns: 4,
	})
	if err != nil {
		t.Fatalf("db.Open(sqlite): %v", err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	if err := policysql.Migrate(context.Background(), conn, policysql.SQLite); err != nil {
		t.Fatalf("policy/sql.Migrate: %v", err)
	}

	return conn
}

func bootstrap(t *testing.T, kernel *hex.App) {
	t.Helper()

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })
}

func makeServices(t *testing.T, kernel *hex.App) *rbacprovider.Services {
	t.Helper()

	services, err := container.Make[*rbacprovider.Services](kernel, rbacprovider.DefaultBinding)
	if err != nil {
		t.Fatalf("Make(rbac): %v", err)
	}

	return services
}

func makeConfig(t *testing.T, kernel *hex.App) *rbacprovider.Config {
	t.Helper()

	cfg, err := container.Make[*rbacprovider.Config](kernel, rbacprovider.DefaultConfigBinding)
	if err != nil {
		t.Fatalf("Make(rbac.config): %v", err)
	}

	return cfg
}

func makeEnforcer(t *testing.T, kernel *hex.App) *policy.Enforcer {
	t.Helper()

	enforcer, err := container.Make[*policy.Enforcer](kernel, rbacprovider.DefaultEnforcerBinding)
	if err != nil {
		t.Fatalf("Make(rbac.enforcer): %v", err)
	}

	return enforcer
}

type testUser struct {
	ID    string
	Email string
}

type fakeProvider struct {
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
	user, ok := p.users[id]
	if !ok {
		return nil, auth.Principal{}, auth.ErrInvalidCredentials
	}

	return user, auth.NewUserPrincipal(user.ID, []string{"legacy-claim"}, map[string]any{"email": user.Email}), nil
}

func (p *fakeProvider) Authenticate(_ context.Context, identifier, password string) (*testUser, auth.Principal, error) {
	if want, ok := p.passwords[identifier]; !ok || want != password {
		return nil, auth.Principal{}, auth.ErrInvalidCredentials
	}

	for _, user := range p.users {
		if user.Email == identifier {
			return user, auth.NewUserPrincipal(user.ID, []string{"legacy-claim"}, map[string]any{"email": user.Email}), nil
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

func decodeBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()

	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode body: %v\n%s", err, rec.Body.String())
	}

	return out
}
