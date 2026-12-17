package main

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/container"
	hexerrors "github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"

	"github.com/jordanbrauer/hex/examples/widgets/domain/widget"
)

func TestModel_catalogActionsValidationAndRollback(t *testing.T) {
	kernel := bootApp(t)

	catalog, err := container.Make[*model.Catalog](kernel, "models")
	if err != nil {
		t.Fatalf("resolve model catalog: %v", err)
	}

	schema, ok := catalog.SchemaByName("Widget")
	if !ok {
		t.Fatal("Widget model missing from catalog")
	}

	if schema.Table() != "widgets" {
		t.Errorf("table = %q, want widgets", schema.Table())
	}

	wantActions := []string{"index", "show", "store", "update", "destroy", "publish"}
	if got := len(schema.Actions()); got != len(wantActions) {
		t.Fatalf("actions = %d, want %d", got, len(wantActions))
	}

	for _, name := range wantActions {
		if _, ok := schema.Action(name); !ok {
			t.Errorf("missing action %q", name)
		}
	}

	secret, ok := schema.Field("secret")
	if !ok {
		t.Fatal("schema missing secret field")
	}

	if secret.HTTPX.Visible || secret.Lua.Visible {
		t.Errorf("secret surface visibility = httpx:%v lua:%v, want hidden", secret.HTTPX.Visible, secret.Lua.Visible)
	}

	dispatcher := dispatcherOf(t, kernel)
	ctx := context.Background()

	stored, err := model.InvokeAs[widget.Widget](ctx, dispatcher, model.Invocation{
		Model:  "Widget",
		Action: model.ActionStore,
		Input: widget.Widget{
			ID:         "w1",
			Name:       "Sprocket",
			PriceCents: 1200,
			Status:     "draft",
		},
	})
	if err != nil {
		t.Fatalf("store w1: %v", err)
	}

	if stored.CreatedAt.IsZero() || stored.UpdatedAt.IsZero() {
		t.Errorf("hooks did not stamp timestamps: %+v", stored)
	}

	_, err = dispatcher.Invoke(ctx, model.Invocation{
		Model:  "Widget",
		Action: model.ActionStore,
		Input: widget.Widget{
			ID:         "bad",
			Name:       "",
			PriceCents: -1,
			Status:     "nope",
		},
	})
	if err == nil {
		t.Fatal("invalid store returned nil error")
	}

	var modelErr *model.Error
	if !errors.As(err, &modelErr) {
		t.Fatalf("validation error = %T, want *model.Error", err)
	}

	if hexerrors.CodeOf(err) != hexerrors.CodeInvalidArgument {
		t.Errorf("validation code = %q, want invalid argument", hexerrors.CodeOf(err))
	}

	if len(modelErr.Fields()) != 3 {
		t.Errorf("validation fields = %+v, want 3", modelErr.Fields())
	}

	_, err = model.InvokeAs[widget.Widget](ctx, dispatcher, model.Invocation{
		Model:  "Widget",
		Action: model.ActionStore,
		Input: widget.Widget{
			ID:         "w2",
			Name:       "Gear",
			PriceCents: 800,
			Status:     "draft",
		},
	})
	if err != nil {
		t.Fatalf("store w2: %v", err)
	}

	_, err = dispatcher.Invoke(ctx, model.Invocation{
		Model:  "Widget",
		Action: "publish",
		Input: widget.PublishInput{
			WidgetIds: []string{"w1", "missing"},
			Channel:   "email",
		},
	})
	if err == nil {
		t.Fatal("publish rollback returned nil error")
	}

	if hexerrors.CodeOf(err) != hexerrors.CodeNotFound {
		t.Errorf("publish rollback code = %q, want not found", hexerrors.CodeOf(err))
	}

	afterRollback, err := model.InvokeAs[widget.Widget](ctx, dispatcher, model.Invocation{
		Model:  "Widget",
		Action: model.ActionShow,
		Input:  "w1",
	})
	if err != nil {
		t.Fatalf("show w1 after rollback: %v", err)
	}

	if afterRollback.Status != "draft" {
		t.Errorf("w1 status after rollback = %q, want draft", afterRollback.Status)
	}

	published, err := model.InvokeAs[widget.PublishOutput](ctx, dispatcher, model.Invocation{
		Model:  "Widget",
		Action: "publish",
		Input: widget.PublishInput{
			WidgetIds: []string{"w1"},
			Channel:   "email",
		},
	})
	if err != nil {
		t.Fatalf("publish w1: %v", err)
	}

	if len(published.Published) != 1 || published.Published[0] != "w1" || published.Channel != "email" {
		t.Errorf("publish output = %+v", published)
	}

	updated, err := model.InvokeAs[widget.Widget](ctx, dispatcher, model.Invocation{
		Model:  "Widget",
		Action: model.ActionUpdate,
		Input: widget.Widget{
			ID:         "w1",
			Name:       "Gear",
			PriceCents: 1500,
			Status:     "published",
		},
	})
	if err != nil {
		t.Fatalf("update w1: %v", err)
	}

	if updated.Name != "Gear" || updated.PriceCents != 1500 || updated.Status != "published" {
		t.Errorf("updated widget = %+v", updated)
	}

	if _, err := model.InvokeAs[struct{}](ctx, dispatcher, model.Invocation{
		Model:  "Widget",
		Action: model.ActionDestroy,
		Input:  "w1",
	}); err != nil {
		t.Fatalf("destroy w1: %v", err)
	}

	if _, err := dispatcher.Invoke(ctx, model.Invocation{
		Model:  "Widget",
		Action: model.ActionShow,
		Input:  "w1",
	}); err == nil {
		t.Fatal("show destroyed widget returned nil error")
	}
}

func TestArchitecture_frameworkHasNoApplicationModelType(t *testing.T) {
	exampleDir := exampleDir(t)
	root := filepath.Clean(filepath.Join(exampleDir, "..", ".."))

	if _, err := os.Stat(filepath.Join(exampleDir, "go.mod")); err != nil {
		t.Fatalf("example must be its own Go module: %v", err)
	}

	forbiddenTypes := map[string]bool{
		"Widget":        true,
		"PublishInput":  true,
		"PublishOutput": true,
	}

	skipDirs := map[string]bool{
		".git":         true,
		".backlog":     true,
		"examples":     true,
		"node_modules": true,
		"testdata":     true,
		"vendor":       true,
		"dist":         true,
		"docs":         true,
	}

	fset := token.NewFileSet()
	checked := 0

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if entry.IsDir() {
			if skipDirs[entry.Name()] {
				return filepath.SkipDir
			}

			return nil
		}

		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}

		checked++

		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}

		for _, imp := range file.Imports {
			if strings.Contains(imp.Path.Value, "examples/widgets") {
				t.Errorf("framework file %s imports application code %s", path, imp.Path.Value)
			}
		}

		ast.Inspect(file, func(node ast.Node) bool {
			spec, ok := node.(*ast.TypeSpec)
			if ok && forbiddenTypes[spec.Name.Name] {
				t.Errorf("framework file %s declares application model type %s", path, spec.Name.Name)
			}

			return true
		})

		return nil
	})
	if err != nil {
		t.Fatalf("walk framework sources: %v", err)
	}

	if checked == 0 {
		t.Fatal("no framework Go sources were checked")
	}
}
