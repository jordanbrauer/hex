package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/auth"
	hextestapp "github.com/jordanbrauer/hex/hextest"
	"github.com/jordanbrauer/hex/model"

	"github.com/jordanbrauer/hex/examples/parity/domain/user"
	"github.com/jordanbrauer/hex/examples/parity/domain/work"
)

func TestApp_configLayeringUsesSourcePrefixesUserDirAndEnvBindings(t *testing.T) {
	userDir := t.TempDir()
	appConfig := "greeting = \"hello from user config\"\n"
	if err := os.WriteFile(filepath.Join(userDir, "app.toml"), []byte(appConfig), 0o600); err != nil {
		t.Fatalf("write user config: %v", err)
	}

	kernel := bootAppEnv(t, map[string]string{
		"PARITY_USER_CONFIG_DIR": userDir,
	})

	store := configOf(t, kernel)
	if got := store.String("app.greeting"); got != "hello from user config" {
		t.Errorf("app.greeting = %q, want user-config override", got)
	}

	if got := store.String("app:app.greeting"); got != "hello from project config" {
		t.Errorf("app:app.greeting = %q, want project-config app source value", got)
	}

	if got := store.String("hex:database.driver"); got != "sqlite" {
		t.Errorf("hex:database.driver = %q, want sqlite from framework source", got)
	}

	if got := store.String("app:database.driver"); got != "sqlite" {
		t.Errorf("app:database.driver = %q, want sqlite from app source", got)
	}

	if got := store.String("app:server.address"); got != "127.0.0.1:8080" {
		t.Errorf("app:server.address = %q, want app override of framework default", got)
	}

	if got := store.String("server.address"); got != "127.0.0.1:0" {
		t.Errorf("server.address = %q, want environment-bound server address", got)
	}

	if got := store.String("hex:server.address"); got != ":8080" {
		t.Errorf("hex:server.address = %q, want framework default :8080", got)
	}

	envKernel := bootAppEnv(t, map[string]string{
		"PARITY_USER_CONFIG_DIR": userDir,
		"PARITY_GREETING":        "hello from env",
	})

	if got := configOf(t, envKernel).String("app.greeting"); got != "hello from env" {
		t.Errorf("env-bound app.greeting = %q, want environment override", got)
	}
}

func TestApp_seedCommandPopulatesUsersProjectsAndTasks(t *testing.T) {
	kernel := bootApp(t)
	seedApp(t, kernel)

	users := userRepoOf(t, kernel)
	ctx := t.Context()

	admin, err := users.FindByEmail(ctx, "admin@parity.test")
	if err != nil {
		t.Fatalf("find admin: %v", err)
	}

	if admin.Role != "admin" {
		t.Errorf("admin role = %q, want admin", admin.Role)
	}

	editor, err := users.FindByEmail(ctx, "editor@parity.test")
	if err != nil {
		t.Fatalf("find editor: %v", err)
	}

	if editor.Role != "editor" {
		t.Errorf("editor role = %q, want editor", editor.Role)
	}

	if _, err := users.FindByEmail(ctx, "missing@parity.test"); !errors.Is(err, user.ErrNotFound) {
		t.Errorf("missing user error = %v, want ErrNotFound", err)
	}

	if _, _, err := users.Authenticate(ctx, "admin@parity.test", "wrong"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Errorf("bad credentials error = %v, want ErrInvalidCredentials", err)
	}

	if _, principal, err := users.Authenticate(ctx, "admin@parity.test", "parity-secret"); err != nil {
		t.Errorf("authenticate admin: %v", err)
	} else if !principal.HasRole("admin") {
		t.Errorf("principal roles = %v, want admin", principal.Roles)
	}

	projects := projectRepoOf(t, kernel)
	tasks := taskRepoOf(t, kernel)

	projectCount, err := projects.Query(ctx).Count()
	if err != nil {
		t.Fatalf("count projects: %v", err)
	}

	if projectCount != 2 {
		t.Errorf("seeded projects = %d, want 2", projectCount)
	}

	taskCount, err := tasks.Query(ctx).Count()
	if err != nil {
		t.Fatalf("count tasks: %v", err)
	}

	if taskCount != 4 {
		t.Errorf("seeded tasks = %d, want 4", taskCount)
	}
}

func TestApp_modelActionsPolicyValidationHooksQueriesAndRelations(t *testing.T) {
	kernel := bootApp(t)
	events := hextestapp.NewEventRecorder(t, kernel.Events(),
		work.EventProjectCommitted, work.EventProjectRolledBack,
		work.EventTaskCommitted, work.EventTaskRolledBack,
	)

	dispatcher := dispatcherOf(t, kernel)

	// Anonymous callers are denied by the collection policy.
	anon := context.Background()
	if _, err := model.InvokeAs[model.Page[work.Project]](anon, dispatcher, model.Invocation{
		Model:  "Project",
		Action: model.ActionIndex,
	}); err == nil {
		t.Fatal("anonymous project index succeeded, want unauthorized")
	}

	// The system admin context passes policy and runs hooks.
	sys := appTestSystemContext()
	stored, err := model.InvokeAs[work.Project](sys, dispatcher, model.Invocation{
		Model:  "Project",
		Action: model.ActionStore,
		Input: work.Project{
			ID:          "p1",
			Name:        "Alpha",
			Status:      "active",
			Description: "first project",
		},
	})
	if err != nil {
		t.Fatalf("store project: %v", err)
	}

	if stored.CreatedAt.IsZero() || stored.UpdatedAt.IsZero() {
		t.Errorf("hooks did not stamp timestamps: %+v", stored)
	}

	if stored.CreatedAt.Location() != time.UTC {
		t.Errorf("created_at location = %v, want UTC", stored.CreatedAt.Location())
	}

	events.AssertEmitted(work.EventProjectCommitted)

	// Validation errors surface as *model.Error with fields.
	_, err = dispatcher.Invoke(sys, model.Invocation{
		Model:  "Project",
		Action: model.ActionStore,
		Input: work.Project{
			ID:     "bad",
			Name:   "x",
			Status: "nope",
		},
	})
	var modelErr *model.Error
	if !errors.As(err, &modelErr) {
		t.Fatalf("validation error = %T, want *model.Error", err)
	}

	fields := map[string]bool{}
	for _, field := range modelErr.Fields() {
		fields[field.Field] = true
	}

	if !fields["name"] || !fields["status"] {
		t.Errorf("validation fields = %+v, want name and status", modelErr.Fields())
	}

	if _, err := model.InvokeAs[work.Project](sys, dispatcher, model.Invocation{
		Model:  "Project",
		Action: model.ActionStore,
		Input:  work.Project{ID: "p2", Name: "Beta", Status: "archived"},
	}); err != nil {
		t.Fatalf("store p2: %v", err)
	}

	// Tasks relate to projects.
	task, err := model.InvokeAs[work.Task](sys, dispatcher, model.Invocation{
		Model:  "Task",
		Action: model.ActionStore,
		Input: work.Task{
			ID:        "t1",
			ProjectID: "p1",
			Title:     "Write fixtures",
			Status:    "open",
			Priority:  3,
		},
	})
	if err != nil {
		t.Fatalf("store task: %v", err)
	}

	if task.CreatedAt.IsZero() || task.ProjectID != "p1" {
		t.Errorf("stored task = %+v", task)
	}

	events.AssertEmitted(work.EventTaskCommitted)

	if _, err := model.InvokeAs[work.Task](sys, dispatcher, model.Invocation{
		Model:  "Task",
		Action: model.ActionStore,
		Input: work.Task{
			ID:        "t2",
			ProjectID: "p1",
			Title:     "Write docs",
			Status:    "done",
			Priority:  1,
		},
	}); err != nil {
		t.Fatalf("store t2: %v", err)
	}

	// Update preserves created_at while stamping updated_at.
	updated, err := model.InvokeAs[work.Project](sys, dispatcher, model.Invocation{
		Model:  "Project",
		Action: model.ActionUpdate,
		Input: work.Project{
			ID:          "p1",
			Name:        "Alpha Renamed",
			Status:      "active",
			Description: "updated",
		},
	})
	if err != nil {
		t.Fatalf("update project: %v", err)
	}

	if updated.Name != "Alpha Renamed" {
		t.Errorf("updated name = %q", updated.Name)
	}

	if !updated.CreatedAt.Equal(stored.CreatedAt) {
		t.Errorf("updated created_at = %v, want preserved %v", updated.CreatedAt, stored.CreatedAt)
	}

	// A missing update fails after hooks and emits a rollback event.
	if _, err := model.InvokeAs[work.Project](sys, dispatcher, model.Invocation{
		Model:  "Project",
		Action: model.ActionUpdate,
		Input: work.Project{
			ID:     "missing",
			Name:   "Ghost",
			Status: "active",
		},
	}); err == nil {
		t.Fatal("update missing returned nil error")
	}

	events.AssertEmitted(work.EventProjectRolledBack)

	// Repository queries: filter, sort, paging, count, relation include.
	repo := projectRepoOf(t, kernel)
	active, err := repo.Query(sys).WhereEq("status", "active").OrderByDesc("name").Get()
	if err != nil {
		t.Fatalf("query active projects: %v", err)
	}

	if len(active) != 1 || active[0].ID != "p1" {
		t.Fatalf("active projects = %+v, want p1", active)
	}

	page, err := repo.Query(sys).OrderBy("name").Paginate(1, 1)
	if err != nil {
		t.Fatalf("paginate projects: %v", err)
	}

	if page.Total != 2 || page.Limit != 1 || page.Offset != 1 || len(page.Items) != 1 {
		t.Fatalf("page = %+v, want 1 item at offset 1 of 2", page)
	}

	withTasks, err := repo.Query(sys).With("tasks").WhereEq("id", "p1").First()
	if err != nil {
		t.Fatalf("first with tasks: %v", err)
	}

	if len(withTasks.Tasks) != 2 {
		t.Errorf("p1 tasks = %d, want 2", len(withTasks.Tasks))
	}

	if _, err := repo.Query(sys).WhereEq("name", "Missing").First(); !errors.Is(err, work.ErrNotFound) {
		t.Errorf("missing project error = %v, want ErrNotFound", err)
	}

	// Default destroy action removes the row.
	if _, err := model.InvokeAs[struct{}](sys, dispatcher, model.Invocation{
		Model:  "Project",
		Action: model.ActionDestroy,
		Input:  "p2",
	}); err != nil {
		t.Fatalf("destroy p2: %v", err)
	}

	if count, err := repo.Query(sys).Count(); err != nil || count != 1 {
		t.Errorf("count after destroy = %d, %v; want 1", count, err)
	}
}
