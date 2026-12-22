package make_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/controller"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

// TestMakeController_writesControllerAndWiresRoutes proves the default
// invocation scaffolds one Index action, promotes the blank app/controller
// import in routes.go, and registers the route above // hex:routes.
func TestMakeController_writesControllerAndWiresRoutes(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	out, err := runCmd(t, controller.New(newApp(t)), "users")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertCreated(t, dir, before, "app/controller/users.go")

	src := mustRead(t, dir, "app/controller/users.go")
	mustContain(t, "app/controller/users.go", src,
		"package controller",
		"type Users struct{}",
		"func NewUsers() *Users",
		"func (c *Users) Index(ctx *echo.Context) error",
	)

	routes := mustRead(t, dir, "app/provider/routes.go")
	mustNotContain(t, "app/provider/routes.go", routes, `_ "example.com/demo/app/controller"`)
	mustContain(t, "app/provider/routes.go", routes, `"example.com/demo/app/controller"`)
	mustWireAbove(t, "app/provider/routes.go", routes, "users := controller.NewUsers()", "// hex:routes")
	mustWireAbove(t, "app/provider/routes.go", routes, `e.GET("/users", users.Index)`, "// hex:routes")

	if !strings.Contains(out, "app/controller/users.go") || !strings.Contains(out, "added Users") {
		t.Errorf("report missing created/wired actions:\n%s", out)
	}
}

// TestMakeController_allScaffoldsEveryAction proves --all emits the full
// RESTful set and wires every route in canonical order.
func TestMakeController_allScaffoldsEveryAction(t *testing.T) {
	dir := seedProject(t)

	if _, err := runCmd(t, controller.New(newApp(t)), "users", "--all"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	mustContain(t, "app/controller/users.go", mustRead(t, dir, "app/controller/users.go"),
		"func (c *Users) Index(ctx *echo.Context) error",
		"func (c *Users) Show(ctx *echo.Context) error",
		"func (c *Users) Store(ctx *echo.Context) error",
		"func (c *Users) Update(ctx *echo.Context) error",
		"func (c *Users) Destroy(ctx *echo.Context) error",
	)

	routes := mustRead(t, dir, "app/provider/routes.go")

	want := []string{
		`e.GET("/users", users.Index)`,
		`e.GET("/users/:id", users.Show)`,
		`e.POST("/users", users.Store)`,
		`e.PUT("/users/:id", users.Update)`,
		`e.DELETE("/users/:id", users.Destroy)`,
	}

	for _, w := range want {
		mustWireAbove(t, "app/provider/routes.go", routes, w, "// hex:routes")
	}

	for i := 1; i < len(want); i++ {
		if strings.Index(routes, want[i-1]) > strings.Index(routes, want[i]) {
			t.Errorf("routes out of canonical order: %q after %q", want[i], want[i-1])
		}
	}
}

// TestMakeController_actionsSelectsASubset proves --actions picks only the
// requested actions, emitted in canonical order regardless of flag order.
func TestMakeController_actionsSelectsASubset(t *testing.T) {
	dir := seedProject(t)

	if _, err := runCmd(t, controller.New(newApp(t)), "posts", "--actions", "show,index"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	src := mustRead(t, dir, "app/controller/posts.go")
	mustContain(t, "app/controller/posts.go", src, "func (c *Posts) Index", "func (c *Posts) Show")
	mustNotContain(t, "app/controller/posts.go", src, "func (c *Posts) Store", "func (c *Posts) Update", "func (c *Posts) Destroy")

	routes := mustRead(t, dir, "app/provider/routes.go")
	mustWireAbove(t, "app/provider/routes.go", routes, `e.GET("/posts", posts.Index)`, "// hex:routes")
	mustWireAbove(t, "app/provider/routes.go", routes, `e.GET("/posts/:id", posts.Show)`, "// hex:routes")

	if strings.Index(routes, "posts.Index") > strings.Index(routes, "posts.Show") {
		t.Errorf("actions not emitted in canonical order:\n%s", routes)
	}

	mustNotContain(t, "app/provider/routes.go", routes, "posts.Store", "posts.Update", "posts.Destroy")
}

// TestMakeController_allOverridesActions proves --all wins over --actions, so
// an otherwise-invalid action list is never validated.
func TestMakeController_allOverridesActions(t *testing.T) {
	dir := seedProject(t)

	if _, err := runCmd(t, controller.New(newApp(t)), "users", "--all", "--actions", "bogus"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	mustContain(t, "app/controller/users.go", mustRead(t, dir, "app/controller/users.go"),
		"func (c *Users) Index",
		"func (c *Users) Destroy",
	)
}

// TestMakeController_rejectsInvalidActions proves an empty or unknown
// --actions value fails before any file is written.
func TestMakeController_rejectsInvalidActions(t *testing.T) {
	for _, tt := range []struct {
		name    string
		actions string
		want    string
	}{
		{name: "unknown action", actions: "bogus", want: `unknown action "bogus"`},
		{name: "empty list", actions: ",", want: "--actions is empty"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := seedProject(t)
			before := tree(t, dir)

			_, err := runCmd(t, controller.New(newApp(t)), "users", "--actions", tt.actions)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("execute = %v, want %q", err, tt.want)
			}

			assertTreeUnchanged(t, dir, before)
		})
	}
}

// TestMakeController_requiresTheRoutesProvider proves the documented
// prerequisite is enforced transactionally: without app/provider/routes.go (a
// project scaffolded without --web) the run fails before rendering the
// controller, leaving no file behind.
func TestMakeController_requiresTheRoutesProvider(t *testing.T) {
	dir := seedProject(t)

	if err := os.Remove(filepath.Join(dir, "app", "provider", "routes.go")); err != nil {
		t.Fatalf("remove routes.go: %v", err)
	}

	before := tree(t, dir)

	_, err := runCmd(t, controller.New(newApp(t)), "users")
	if err == nil || !strings.Contains(err.Error(), "routes.go") {
		t.Fatalf("execute = %v, want a routes.go read error", err)
	}

	assertTreeUnchanged(t, dir, before)
}

// TestMakeController_requiresTheRoutesMarker proves a routes.go without the
// // hex:routes marker fails before rendering the controller, leaving no file
// behind.
func TestMakeController_requiresTheRoutesMarker(t *testing.T) {
	dir := seedProject(t)
	routesPath := filepath.Join(dir, "app", "provider", "routes.go")
	src, err := os.ReadFile(routesPath) //nolint:gosec // G304: path is built by the test itself (scratch dir)
	if err != nil {
		t.Fatalf("read routes.go: %v", err)
	}

	body := strings.Replace(string(src), "// hex:routes", "// routes marker removed", 1)
	if err := os.WriteFile(routesPath, []byte(body), 0o600); err != nil { //nolint:gosec // G306: test scratch file
		t.Fatalf("rewrite routes.go: %v", err)
	}

	before := tree(t, dir)

	_, err = runCmd(t, controller.New(newApp(t)), "users")
	if err == nil || !strings.Contains(err.Error(), "hex:routes") {
		t.Fatalf("execute = %v, want a hex:routes marker error", err)
	}

	assertTreeUnchanged(t, dir, before)
}

// TestMakeController_refusesToOverwriteWithoutForce proves an existing
// controller blocks the rerun (routes.go stays untouched) unless --force is
// passed.
func TestMakeController_refusesToOverwriteWithoutForce(t *testing.T) {
	dir := seedProject(t)

	if _, err := runCmd(t, controller.New(newApp(t)), "users"); err != nil {
		t.Fatalf("first run: %v", err)
	}

	const edit = "// edited by the developer\n"
	appendFile(t, filepath.Join(dir, "app/controller/users.go"), edit)

	before := tree(t, dir)

	_, err := runCmd(t, controller.New(newApp(t)), "users")
	if !errors.Is(err, generator.ErrTargetExists) {
		t.Fatalf("unforced rerun = %v, want generator.ErrTargetExists", err)
	}

	assertTreeUnchanged(t, dir, before)

	if _, err := runCmd(t, controller.New(newApp(t)), "users", "--force"); err != nil {
		t.Fatalf("forced rerun: %v", err)
	}

	mustNotContain(t, "app/controller/users.go", mustRead(t, dir, "app/controller/users.go"), edit)
}
