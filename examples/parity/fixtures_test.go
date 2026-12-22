package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/cache"
	"github.com/jordanbrauer/hex/config"
	"github.com/jordanbrauer/hex/container"
	hextestapp "github.com/jordanbrauer/hex/hextest"
	"github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/model"
	modelhttp "github.com/jordanbrauer/hex/model/http"
	"github.com/jordanbrauer/hex/web"
	"github.com/jordanbrauer/hex/webtest"

	"github.com/jordanbrauer/hex/examples/parity/app"
	"github.com/jordanbrauer/hex/examples/parity/app/command"
	"github.com/jordanbrauer/hex/examples/parity/app/provider"
	"github.com/jordanbrauer/hex/examples/parity/domain/work"
	"github.com/jordanbrauer/hex/examples/parity/infrastructure/sqlite"
)

//go:embed testdata
var fixtureFS embed.FS

func fixtureString(t testing.TB, name string) string {
	t.Helper()

	data, err := fs.ReadFile(fixtureFS, "testdata/"+name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}

	return string(data)
}

func bootApp(t *testing.T) *hex.App {
	t.Helper()

	return bootAppEnv(t, nil)
}

func bootAppEnv(t *testing.T, extra map[string]string) *hex.App {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("PARITY_DATABASE_DSN", filepath.Join(dir, "parity.db"))
	t.Setenv("PARITY_STORAGE_ROOT", filepath.Join(dir, "storage"))
	t.Setenv("PARITY_UPLOAD_ROOT", filepath.Join(dir, "uploads"))
	t.Setenv("PARITY_USER_CONFIG_DIR", filepath.Join(dir, "user-config"))
	t.Setenv("PARITY_GREETING", "")
	t.Setenv("PARITY_SERVER_ADDRESS", "127.0.0.1:0")

	for key, value := range extra {
		t.Setenv(key, value)
	}

	return hextestapp.NewApp(t, app.Providers()...)
}

func seedApp(t *testing.T, kernel *hex.App) {
	t.Helper()

	root := command.Root(kernel)
	root.SetArgs([]string{"seed"})
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)

	if err := root.ExecuteContext(t.Context()); err != nil {
		t.Fatalf("execute seed command: %v", err)
	}
}

func appTestSystemContext() context.Context {
	return provider.SystemContext()
}

func configOf(t *testing.T, kernel *hex.App) *config.Store {
	t.Helper()

	store, err := container.Make[*config.Store](kernel, "config")
	if err != nil {
		t.Fatalf("resolve config: %v", err)
	}

	return store
}

func dispatcherOf(t *testing.T, kernel *hex.App) *model.Dispatcher {
	t.Helper()

	dispatcher, err := container.Make[*model.Dispatcher](kernel, provider.DispatcherBinding)
	if err != nil {
		t.Fatalf("resolve dispatcher: %v", err)
	}

	return dispatcher
}

func luaEnvOf(t *testing.T, kernel *hex.App) *lua.Environment {
	t.Helper()

	env, err := container.Make[*lua.Environment](kernel, "lua")
	if err != nil {
		t.Fatalf("resolve lua env: %v", err)
	}

	return env
}

func cacheOf(t *testing.T, kernel *hex.App) cache.Cache {
	t.Helper()

	store, err := container.Make[cache.Cache](kernel, provider.CacheBinding)
	if err != nil {
		t.Fatalf("resolve cache: %v", err)
	}

	return store
}

func projectRepoOf(t *testing.T, kernel *hex.App) work.ProjectRepository {
	t.Helper()

	repo, err := container.Make[work.ProjectRepository](kernel, provider.ProjectRepositoryBinding)
	if err != nil {
		t.Fatalf("resolve project repo: %v", err)
	}

	return repo
}

func taskRepoOf(t *testing.T, kernel *hex.App) work.TaskRepository {
	t.Helper()

	repo, err := container.Make[work.TaskRepository](kernel, provider.TaskRepositoryBinding)
	if err != nil {
		t.Fatalf("resolve task repo: %v", err)
	}

	return repo
}

func userRepoOf(t *testing.T, kernel *hex.App) *sqlite.UserRepository {
	t.Helper()

	repo, err := container.Make[*sqlite.UserRepository](kernel, provider.UserRepositoryBinding)
	if err != nil {
		t.Fatalf("resolve user repo: %v", err)
	}

	return repo
}

func serverOf(t *testing.T, kernel *hex.App) *web.Server {
	t.Helper()

	srv, err := container.Make[*web.Server](kernel, "http")
	if err != nil {
		t.Fatalf("resolve web server: %v", err)
	}

	return srv
}

var csrfPattern = regexp.MustCompile(`name="_csrf" value="([^"]+)"`)

func csrfToken(t *testing.T, client *webtest.Client, path string) string {
	t.Helper()

	client.Get(path).StatusIs(http.StatusOK)

	matches := csrfPattern.FindStringSubmatch(client.Body())
	if len(matches) != 2 {
		t.Fatalf("no csrf token in %s body: %s", path, client.Body())
	}

	return matches[1]
}

func loginClient(t *testing.T, kernel *hex.App, email, password string) (*webtest.Client, string) {
	t.Helper()

	client := webtest.New(t, kernel)
	token := csrfToken(t, client, "/login")
	client.PostForm("/login", url.Values{
		"_csrf":      {token},
		"identifier": {email},
		"password":   {password},
	}).StatusIs(http.StatusOK)

	// Login regenerates the session and rotates the CSRF token; webtest's
	// Header appends, so set the fresh token exactly once.
	token = csrfToken(t, client, "/login")
	client.Header("X-CSRF-Token", token)

	return client, token
}

type responseResult struct {
	status int
	body   []byte
}

func requestJSON(t testing.TB, client *webtest.Client, method, path string, body any) responseResult {
	t.Helper()

	var raw []byte
	var err error
	if body != nil {
		raw, err = json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
	}

	reader := bytes.NewReader(raw)
	switch method {
	case http.MethodPost:
		client.Post(path, reader, "application/json")
	case http.MethodPut:
		client.Put(path, reader, "application/json")
	case http.MethodPatch:
		client.Patch(path, reader, "application/json")
	case http.MethodDelete:
		client.Delete(path)
	case http.MethodGet:
		client.Get(path)
	default:
		t.Fatalf("unsupported method %s", method)
	}

	return responseResult{status: client.Status(), body: []byte(client.Body())}
}

func decodeJSON(t testing.TB, data []byte, dest any) {
	t.Helper()

	if err := json.Unmarshal(data, dest); err != nil {
		t.Fatalf("decode JSON: %v\n%s", err, data)
	}
}

func decodeProblem(t testing.TB, data []byte) modelhttp.Problem {
	t.Helper()

	var problem modelhttp.Problem
	decodeJSON(t, data, &problem)

	return problem
}

func exampleDir(t testing.TB) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}

	return filepath.Dir(file)
}

func fixturePath(t testing.TB, name string) string {
	t.Helper()

	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}

	return filepath.Join(wd, "testdata", name)
}
