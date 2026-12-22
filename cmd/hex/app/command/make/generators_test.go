package make_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/event"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/job"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/listener"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/middleware"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/policy"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/request"
	maketest "github.com/jordanbrauer/hex/cmd/hex/app/command/make/test"
)

func TestMakeMiddleware_writesAndWiresIntoRoutes(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	out, err := runCmd(t, middleware.New(newApp(t)), "request-context")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertCreated(t, dir, before, "app/middleware/request_context.go")
	src := mustRead(t, dir, "app/middleware/request_context.go")
	mustContain(t, "middleware", src,
		"package middleware",
		"func RequestContext() echo.MiddlewareFunc",
		"return next(c)",
	)
	routes := mustRead(t, dir, "app/provider/routes.go")
	mustContain(t, "routes", routes,
		`"example.com/demo/app/middleware"`,
		`middleware.RequestContext()`,
	)
	mustWireAbove(t, "routes", routes, "e.Use(middleware.RequestContext())", "// hex:routes")
	if !strings.Contains(out, "added middleware.RequestContext") {
		t.Errorf("report missing middleware wiring:\n%s", out)
	}
	assertGoFormatted(t, dir)
}

func TestMakeEvent_writesPayloadAndTopic(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	if _, err := runCmd(t, event.New(newApp(t)), "order-placed"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertAdded(t, dir, before, "app/event/order_placed.go")
	src := mustRead(t, dir, "app/event/order_placed.go")
	mustContain(t, "event", src,
		"package event",
		`const OrderPlacedName = "order.placed"`,
		"type OrderPlaced struct",
	)
	assertGoFormatted(t, dir)
}

func TestMakeListener_writesWiresProviderAndAccumulates(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	if _, err := runCmd(t, listener.New(newApp(t)), "order-placed"); err != nil {
		t.Fatalf("first listener: %v", err)
	}

	assertCreated(t, dir, before,
		"app/listener/order_placed.go",
		"app/provider/events.go",
	)
	listenerSrc := mustRead(t, dir, "app/listener/order_placed.go")
	mustContain(t, "listener", listenerSrc,
		"package listener",
		`app.On("order.placed", func(data ...any) error`,
	)
	eventsSrc := mustRead(t, dir, "app/provider/events.go")
	mustContain(t, "events provider", eventsSrc,
		"type Events struct",
		"func (p *Events) Register(app provider.Application) error",
		`"example.com/demo/app/listener"`,
		"listener.OrderPlaced(app)",
		"// hex:events",
	)
	bootSrc := mustRead(t, dir, "app/boot.go")
	mustContain(t, "boot", bootSrc, "&provider.Events{},")
	mustWireAbove(t, "boot", bootSrc, "&provider.Events{},", "// hex:providers")

	if _, err := runCmd(t, listener.New(newApp(t)), "user-created"); err != nil {
		t.Fatalf("second listener: %v", err)
	}

	eventsSrc = mustRead(t, dir, "app/provider/events.go")
	mustContain(t, "events provider", eventsSrc,
		"listener.OrderPlaced(app)",
		"listener.UserCreated(app)",
	)
	mustWireAbove(t, "events", eventsSrc, "listener.UserCreated(app)", "// hex:events")
	assertGoFormatted(t, dir)
}

func TestMakeJob_writesTypedHandler(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	if _, err := runCmd(t, job.New(newApp(t)), "send-email"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertAdded(t, dir, before, "app/job/send_email.go")
	src := mustRead(t, dir, "app/job/send_email.go")
	mustContain(t, "job", src,
		"package job",
		`const SendEmailName = "send.email"`,
		"type SendEmailPayload struct",
		"func RegisterSendEmail(runner *jobs.Runner)",
		"runner.Register(SendEmailName",
		"json.Unmarshal(payload, &in)",
	)
	assertGoFormatted(t, dir)
}

func TestMakePolicy_writesAuthorizerOption(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	if _, err := runCmd(t, policy.New(newApp(t)), "project"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertAdded(t, dir, before, "app/policy/project.go")
	src := mustRead(t, dir, "app/policy/project.go")
	mustContain(t, "policy", src,
		"package policy",
		"func ProjectPolicy() auth.Option",
		`auth.Define("project.manage", auth.Authenticated())`,
	)
	assertGoFormatted(t, dir)
}

func TestMakeRequest_writesValidatedPayload(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	if _, err := runCmd(t, request.New(newApp(t)), "create-user"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertAdded(t, dir, before, "app/request/create_user.go")
	src := mustRead(t, dir, "app/request/create_user.go")
	mustContain(t, "request", src,
		"package request",
		"type CreateUser struct",
		"var createUserSchema = validate.Struct(validate.Shape{",
		"func (in *CreateUser) Validate() error",
		"validate.ToError(createUserSchema.Validate(in))",
		"func BindCreateUser(c *echo.Context) (*CreateUser, error)",
	)
	assertGoFormatted(t, dir)
}

func TestMakeTest_writesBlackBoxKernelTest(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	if _, err := runCmd(t, maketest.New(newApp(t)), "smoke"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertAdded(t, dir, before, "app/smoke_test.go")
	src := mustRead(t, dir, "app/smoke_test.go")
	mustContain(t, "test", src,
		"package app_test",
		"func TestSmoke(t *testing.T)",
		"app.Bootstrap(context.Background(), kernel)",
		"kernel.Shutdown(context.Background())",
	)
	assertGoFormatted(t, dir)
}

// seedNewGeneratorCompileProject writes a compilable project that replaces hex
// with this checkout and chdirs into it.
func seedNewGeneratorCompileProject(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}

	repo := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", ".."))
	sum, err := os.ReadFile(filepath.Join(repo, "go.sum"))
	if err != nil {
		t.Fatalf("read repo go.sum: %v", err)
	}

	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod": "module " + modulePath + "\n\ngo 1.26\n\nrequire github.com/jordanbrauer/hex v0.0.0\n\nreplace github.com/jordanbrauer/hex => " + repo + "\n",
		"go.sum": string(sum),
		"app/boot.go": `package app

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex"

	"example.com/demo/app/provider"
)

func Boot(kernel *hex.App) error {
	return kernel.Register(
		&provider.Noop{},
		// hex:providers
	)
}

func Bootstrap(ctx context.Context, kernel *hex.App) error {
	if err := Boot(kernel); err != nil {
		return fmt.Errorf("register providers: %w", err)
	}

	if err := kernel.Bootstrap(ctx); err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	return nil
}
`,
		"app/provider/noop.go": `package provider

import "github.com/jordanbrauer/hex/provider"

type Noop struct {
	provider.Base
}
`,
		"app/provider/routes.go": `package provider

import (
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/web"
)

type Routes struct {
	provider.Base
}

func (p *Routes) Register(app provider.Application) error {
	server, err := container.Make[*web.Server](app, "http")
	if err != nil {
		return err
	}

	e := server.Echo()
	_ = e

	// hex:routes

	return nil
}
`,
	})

	t.Chdir(dir)

	return dir
}

// TestMakeGenerators_generatedProjectCompiles builds and tests a project after
// every new generator has scaffolded and wired into it.
func TestMakeGenerators_generatedProjectCompiles(t *testing.T) {
	dir := seedNewGeneratorCompileProject(t)

	invocations := []struct {
		name string
		run  func(*testing.T) error
	}{
		{"middleware", func(t *testing.T) error {
			_, err := runCmd(t, middleware.New(newApp(t)), "request-context")
			return err
		}},
		{"event", func(t *testing.T) error {
			_, err := runCmd(t, event.New(newApp(t)), "order-placed")
			return err
		}},
		{"listener", func(t *testing.T) error {
			_, err := runCmd(t, listener.New(newApp(t)), "order-placed")
			return err
		}},
		{"job", func(t *testing.T) error {
			_, err := runCmd(t, job.New(newApp(t)), "send-email")
			return err
		}},
		{"policy", func(t *testing.T) error {
			_, err := runCmd(t, policy.New(newApp(t)), "project")
			return err
		}},
		{"request", func(t *testing.T) error {
			_, err := runCmd(t, request.New(newApp(t)), "create-user")
			return err
		}},
		{"test", func(t *testing.T) error {
			_, err := runCmd(t, maketest.New(newApp(t)), "smoke")
			return err
		}},
	}

	for _, inv := range invocations {
		if err := inv.run(t); err != nil {
			t.Fatalf("make %s: %v", inv.name, err)
		}
	}

	runGo(t, dir, "test", "./...")
}
