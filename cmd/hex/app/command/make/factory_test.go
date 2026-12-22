package make_test

import (
	"errors"
	"go/format"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/factory"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

func TestMakeFactory_writesTypedFactory(t *testing.T) {
	dir := seedProject(t)
	seedWidgetModel(t, dir)
	before := tree(t, dir)

	if _, err := runCmd(t, factory.New(newApp(t)), "widget"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertAdded(t, dir, before, "database/factories/widget_factory.go")
	src := mustRead(t, dir, "database/factories/widget_factory.go")
	mustContain(t, "factory", src,
		"package factories",
		`"github.com/brianvoe/gofakeit/v7"`,
		`"example.com/demo/domain/widget"`,
		"DefaultWidgetSeed",
		"type WidgetFactory struct",
		"type WidgetOption func(*WidgetFactory)",
		"func WithWidgetSeed(seed uint64) WidgetOption",
		"func WithWidgetFaker(faker *gofakeit.Faker) WidgetOption",
		"func WithWidgetCreate(create WidgetCreateFunc) WidgetOption",
		"func NewWidgetFactory(repo widget.Repository, opts ...WidgetOption) *WidgetFactory",
		"func (f *WidgetFactory) Definition() widget.Widget",
		`f.faker.Name()`,
		`f.faker.RandomString([]string{"draft", "published"})`,
		"func (f *WidgetFactory) State(mutators ...func(*widget.Widget)) *WidgetFactory",
		"func (f *WidgetFactory) Count(n int) *WidgetFactory",
		"func (f *WidgetFactory) Make() []widget.Widget",
		"func (f *WidgetFactory) Create(ctx context.Context) ([]widget.Widget, error)",
		"f.seq.n++",
		`fmt.Sprintf("widget-%d-%04d", f.seed, f.seq.n)`,
		"value.ID = f.nextID()",
		"value.CreatedAt.IsZero()",
		"value.UpdatedAt.IsZero()",
	)
	assertGoFormatted(t, dir)
}

func TestMakeFactory_explicitModelOverridesInferredName(t *testing.T) {
	dir := seedProject(t)
	seedWidgetModel(t, dir)

	if _, err := runCmd(t, factory.New(newApp(t)), "draft-widget", "--model=widget"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	src := mustRead(t, dir, "database/factories/draft_widget_factory.go")
	mustContain(t, "factory", src,
		"package factories",
		"type DraftWidgetFactory struct",
		"func NewDraftWidgetFactory(repo widget.Repository",
		`"example.com/demo/domain/widget"`,
	)
	assertGoFormatted(t, dir)
}

func TestMakeFactory_nullableFieldsUsePointerHelper(t *testing.T) {
	dir := seedProject(t)
	modelSrc, err := format.Source([]byte("package widget\n\nimport \"time\"\n\ntype Widget struct {\n" +
		"\tID string `model:\"primary\" db:\"id\"`\n" +
		"\tName *string `db:\"name\"`\n" +
		"\tPrice *float64 `db:\"price\"`\n" +
		"\tCreatedAt time.Time `model:\"readonly\" db:\"created_at\"`\n" +
		"\tUpdatedAt time.Time `model:\"readonly\" db:\"updated_at\"`\n" +
		"}\n"))
	if err != nil {
		t.Fatalf("format model: %v", err)
	}
	writeFiles(t, dir, map[string]string{
		"domain/widget/widget.go":     string(modelSrc),
		"domain/widget/repository.go": "package widget\n\nimport \"context\"\n\ntype Repository interface {\n\tCreate(ctx context.Context, input Widget) (Widget, error)\n}\n",
	})

	if _, err := runCmd(t, factory.New(newApp(t)), "widget"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	src := mustRead(t, dir, "database/factories/widget_factory.go")
	mustContain(t, "factory", src,
		"func widgetFactoryPtr[T any](value T) *T",
		"widgetFactoryPtr(f.faker.Name())",
		"widgetFactoryPtr(f.faker.Price(1, 1000))",
		"Name:",
		"Price:",
	)
	assertGoFormatted(t, dir)
}

func TestMakeFactory_missingModelWritesNothing(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	_, err := runCmd(t, factory.New(newApp(t)), "widget")
	if err == nil || !strings.Contains(err.Error(), `model "widget" not found under domain/`) {
		t.Fatalf("execute = %v, want model-not-found error", err)
	}

	assertTreeUnchanged(t, dir, before)
}

func TestMakeFactory_refusesOverwriteUnlessForced(t *testing.T) {
	dir := seedProject(t)
	seedWidgetModel(t, dir)

	if _, err := runCmd(t, factory.New(newApp(t)), "widget"); err != nil {
		t.Fatalf("first execute: %v", err)
	}

	before := tree(t, dir)

	_, err := runCmd(t, factory.New(newApp(t)), "widget")
	if !errors.Is(err, generator.ErrTargetExists) {
		t.Fatalf("second execute = %v, want ErrTargetExists", err)
	}

	assertTreeUnchanged(t, dir, before)

	if _, err := runCmd(t, factory.New(newApp(t)), "widget", "--force"); err != nil {
		t.Fatalf("forced execute: %v", err)
	}
}

func TestMakeFactory_generatedFactoryCompilesAndRuns(t *testing.T) {
	dir := seedNewGeneratorCompileProject(t)
	seedWidgetModel(t, dir)

	if _, err := runCmd(t, factory.New(newApp(t)), "widget"); err != nil {
		t.Fatalf("make factory: %v", err)
	}

	writeFiles(t, dir, map[string]string{
		"database/factories/widget_factory_test.go": `package factories_test

import (
	"context"
	"testing"

	"example.com/demo/database/factories"
	"example.com/demo/domain/widget"
)

type stubRepo struct{}

func (stubRepo) Create(_ context.Context, input widget.Widget) (widget.Widget, error) {
	return input, nil
}

func TestWidgetFactory(t *testing.T) {
	first := factories.NewWidgetFactory(stubRepo{}, factories.WithWidgetSeed(42)).Definition()
	second := factories.NewWidgetFactory(stubRepo{}, factories.WithWidgetSeed(42)).Definition()
	if first.Name != second.Name || first.Status != second.Status {
		t.Fatalf("Definition is not deterministic: %+v vs %+v", first, second)
	}
	if first.ID != "" || !first.CreatedAt.IsZero() || !first.UpdatedAt.IsZero() {
		t.Fatalf("Definition should leave identity/timestamps zero: %+v", first)
	}

	f := factories.NewWidgetFactory(stubRepo{}, factories.WithWidgetSeed(42))

	made := f.Count(2).State(func(w *widget.Widget) {
		w.Name = "fixed"
	}).Make()
	if len(made) != 2 || made[0].ID == "" || made[1].ID == "" || made[0].ID == made[1].ID {
		t.Fatalf("Make = %+v, want two unique IDs", made)
	}
	if made[0].Name != "fixed" || made[1].Name != "fixed" {
		t.Fatalf("State not applied: %+v", made)
	}
	if made[0].CreatedAt.IsZero() || !made[0].UpdatedAt.Equal(made[0].CreatedAt) {
		t.Fatalf("timestamps not completed: %+v", made[0])
	}

	created, err := f.Count(1).Create(context.Background())
	if err != nil || len(created) != 1 || created[0].ID == "" {
		t.Fatalf("Create = %+v, %v", created, err)
	}
}
`,
	})

	runGoOnline(t, dir, "mod", "tidy")
	runGo(t, dir, "test", "./...")
}
