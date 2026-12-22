package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/env"
	"github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/http"
	"github.com/jordanbrauer/hex/webtest"

	"github.com/jordanbrauer/hex/examples/widgets/app"
	"github.com/jordanbrauer/hex/examples/widgets/app/provider"
	"github.com/jordanbrauer/hex/examples/widgets/domain/widget"
)

//go:embed testdata
var fixtureFS embed.FS

func fixture(t testing.TB, name string) []byte {
	t.Helper()

	data, err := fs.ReadFile(fixtureFS, "testdata/"+name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}

	return data
}

func fixtureString(t testing.TB, name string) string {
	t.Helper()

	return string(fixture(t, name))
}

func exampleDir(t testing.TB) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}

	return filepath.Dir(file)
}

func bootApp(t *testing.T) *hex.App {
	t.Helper()

	kernel := hex.New(hex.WithEnvironment(env.Test))
	if err := app.Bootstrap(t.Context(), kernel); err != nil {
		t.Fatalf("bootstrap app: %v", err)
	}

	t.Cleanup(func() {
		if err := kernel.Shutdown(context.Background()); err != nil {
			t.Errorf("shutdown app: %v", err)
		}
	})

	return kernel
}

func luaEnvOf(t *testing.T, kernel *hex.App) *lua.Environment {
	t.Helper()

	luaEnv, err := container.Make[*lua.Environment](kernel, "lua")
	if err != nil {
		t.Fatalf("resolve lua environment: %v", err)
	}

	return luaEnv
}

func dispatcherOf(t *testing.T, kernel *hex.App) *model.Dispatcher {
	t.Helper()

	dispatcher, err := container.Make[*model.Dispatcher](kernel, provider.DispatcherBinding)
	if err != nil {
		t.Fatalf("resolve model dispatcher: %v", err)
	}

	return dispatcher
}

func widgetRepositoryOf(t *testing.T, kernel *hex.App) widget.Repository {
	t.Helper()

	repo, err := container.Make[widget.Repository](kernel, provider.WidgetRepositoryBinding)
	if err != nil {
		t.Fatalf("resolve widget repository: %v", err)
	}

	return repo
}

func decodeJSON(t testing.TB, data []byte, dest any) {
	t.Helper()

	if err := json.Unmarshal(data, dest); err != nil {
		t.Fatalf("decode JSON: %v\n%s", err, data)
	}
}

type responseResult struct {
	status      int
	contentType string
	body        []byte
}

func requestJSON(t testing.TB, client *webtest.Client, method, path string, body []byte) responseResult {
	t.Helper()

	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(context.Background(), method, client.URL()+path, reader)
	if err != nil {
		t.Fatalf("build %s %s: %v", method, path, err)
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}

	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s %s body: %v", method, path, err)
	}

	return responseResult{
		status:      resp.StatusCode,
		contentType: resp.Header.Get("Content-Type"),
		body:        data,
	}
}

func patchJSON(t testing.TB, client *webtest.Client, path string, body []byte) responseResult {
	t.Helper()

	return requestJSON(t, client, http.MethodPatch, path, body)
}

func decodeProblem(t testing.TB, data []byte) modelhttp.Problem {
	t.Helper()

	var problem modelhttp.Problem
	decodeJSON(t, data, &problem)

	return problem
}
