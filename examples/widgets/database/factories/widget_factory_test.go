package factories_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/brianvoe/gofakeit/v7"

	hexsqlite "github.com/jordanbrauer/hex/db/sqlite"

	"github.com/jordanbrauer/hex/examples/widgets/database"
	"github.com/jordanbrauer/hex/examples/widgets/database/factories"
	"github.com/jordanbrauer/hex/examples/widgets/domain/widget"
	widgetsqlite "github.com/jordanbrauer/hex/examples/widgets/infrastructure/sqlite"
)

func newWidgetRepository(t *testing.T) widget.Repository {
	t.Helper()

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}

	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	if err := hexsqlite.Migrate(db, database.Migrations, database.MigrationsDir); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	repo, err := widgetsqlite.NewWidgetRepository(db)
	if err != nil {
		t.Fatalf("new widget repository: %v", err)
	}

	return repo
}

func TestWidgetFactory_definitionIsDeterministicPerSeed(t *testing.T) {
	first := factories.NewWidgetFactory(nil, factories.WithWidgetSeed(42)).Definition()
	second := factories.NewWidgetFactory(nil, factories.WithWidgetSeed(42)).Definition()

	if first != second {
		t.Fatalf("definition with same seed differs: %+v != %+v", first, second)
	}

	if first.ID != "" || !first.CreatedAt.IsZero() || !first.UpdatedAt.IsZero() {
		t.Errorf("definition should leave identity and timestamps for Make: %+v", first)
	}

	if len(first.Name) < 2 {
		t.Errorf("name = %q, want at least two characters", first.Name)
	}

	if first.PriceCents < 0 {
		t.Errorf("price_cents = %d, want >= 0", first.PriceCents)
	}

	if first.Status != "draft" && first.Status != "published" {
		t.Errorf("status = %q, want draft or published", first.Status)
	}

	if first.Secret == "" {
		t.Error("secret default is empty")
	}

	seeded := factories.NewWidgetFactory(nil, factories.WithWidgetFaker(gofakeit.New(42)))
	if got := seeded.Definition(); got != first {
		t.Errorf("WithWidgetFaker(New(42)) definition = %+v, want %+v", got, first)
	}

	defaulted := factories.NewWidgetFactory(nil).Definition()
	explicitDefault := factories.NewWidgetFactory(nil, factories.WithWidgetSeed(factories.DefaultWidgetSeed)).Definition()
	if defaulted != explicitDefault {
		t.Errorf("default definition = %+v, want DefaultWidgetSeed %+v", defaulted, explicitDefault)
	}

	if got := factories.NewWidgetFactory(nil).Make()[0]; !strings.HasPrefix(got.ID, "widget-1-") {
		t.Errorf("default factory ID = %q, want DefaultWidgetSeed sequence prefix", got.ID)
	}

	different := factories.NewWidgetFactory(nil, factories.WithWidgetSeed(43)).Definition()
	if different == first {
		t.Errorf("definition with seed 43 equals seed 42: %+v", different)
	}
}

func TestWidgetFactory_stateAndExplicitValuesOverrideDefaults(t *testing.T) {
	base := factories.NewWidgetFactory(nil, factories.WithWidgetSeed(7))
	configured := base.
		State(func(w *widget.Widget) {
			w.ID = "explicit-id"
			w.Name = "Explicit Widget"
			w.PriceCents = 4200
		}).
		Published()

	made := configured.Make()
	if len(made) != 1 {
		t.Fatalf("Make() returned %d widgets, want 1", len(made))
	}

	got := made[0]
	if got.ID != "explicit-id" || got.Name != "Explicit Widget" || got.PriceCents != 4200 || got.Status != "published" {
		t.Errorf("state did not override defaults: %+v", got)
	}

	if got.CreatedAt.IsZero() || got.UpdatedAt.IsZero() {
		t.Errorf("timestamps not stamped: %+v", got)
	}

	plain := base.Make()[0]
	if plain.ID == "" || plain.ID == "explicit-id" || plain.Name == "Explicit Widget" || plain.PriceCents == 4200 {
		t.Errorf("base factory was mutated by state chain: %+v", plain)
	}
}

func TestWidgetFactory_countMakeGeneratesUniqueValues(t *testing.T) {
	factory := factories.NewWidgetFactory(nil, factories.WithWidgetSeed(11))

	items := factory.Count(3).Make()
	if len(items) != 3 {
		t.Fatalf("Count(3).Make() returned %d widgets, want 3", len(items))
	}

	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if item.ID == "" {
			t.Error("generated widget has empty ID")
			continue
		}

		if seen[item.ID] {
			t.Errorf("duplicate generated ID %q", item.ID)
		}

		seen[item.ID] = true

		if item.CreatedAt.IsZero() || item.UpdatedAt.IsZero() {
			t.Errorf("generated widget missing timestamps: %+v", item)
		}

		if !strings.HasPrefix(item.ID, "widget-11-") {
			t.Errorf("ID = %q, want seeded sequence prefix", item.ID)
		}
	}

	more := factory.Count(1).Make()
	if more[0].ID == items[0].ID || more[0].ID == items[2].ID {
		t.Errorf("clone sequence reused existing ID %q", more[0].ID)
	}

	if got := factory.Count(0).Make(); len(got) != 0 {
		t.Errorf("Count(0).Make() returned %d widgets, want 0", len(got))
	}

	if got := factory.Count(-2).Make(); len(got) != 0 {
		t.Errorf("Count(-2).Make() returned %d widgets, want 0", len(got))
	}
}

func TestWidgetFactory_createPersistsThroughRepository(t *testing.T) {
	repo := newWidgetRepository(t)
	ctx := context.Background()

	created, err := factories.NewWidgetFactory(repo, factories.WithWidgetSeed(19)).
		Count(2).
		Published().
		Create(ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if len(created) != 2 {
		t.Fatalf("Create returned %d widgets, want 2", len(created))
	}

	count, err := repo.Query(ctx).Count()
	if err != nil {
		t.Fatalf("count widgets: %v", err)
	}

	if count != 2 {
		t.Fatalf("persisted widgets = %d, want 2", count)
	}

	for _, want := range created {
		stored, err := repo.Query(ctx).WhereEq("id", want.ID).First()
		if err != nil {
			t.Fatalf("load widget %q: %v", want.ID, err)
		}

		if stored.Name != want.Name || stored.PriceCents != want.PriceCents || stored.Status != "published" {
			t.Errorf("stored widget = %+v, want %+v", stored, want)
		}

		if !stored.CreatedAt.Equal(want.CreatedAt) || !stored.UpdatedAt.Equal(want.UpdatedAt) {
			t.Errorf("stored timestamps = %v/%v, want %v/%v", stored.CreatedAt, stored.UpdatedAt, want.CreatedAt, want.UpdatedAt)
		}
	}
}

func TestWidgetFactory_createUsesInjectedCreateAndRequiresPersistence(t *testing.T) {
	if _, err := factories.NewWidgetFactory(nil).Create(context.Background()); err == nil {
		t.Fatal("Create without repository or create func returned nil error")
	}

	var (
		called int
		seen   widget.Widget
	)

	factory := factories.NewWidgetFactory(nil, factories.WithWidgetCreate(func(_ context.Context, input widget.Widget) (widget.Widget, error) {
		called++
		input.ID = "injected"
		seen = input

		return input, nil
	}))

	created, err := factory.Count(1).Draft().Create(context.Background())
	if err != nil {
		t.Fatalf("Create with injected func: %v", err)
	}

	if called != 1 || len(created) != 1 || created[0].ID != "injected" || seen.Status != "draft" {
		t.Errorf("injected create called=%d created=%+v", called, created)
	}
}

func TestWidgetFactory_zeroTimestampsAreStampedWithCurrentTime(t *testing.T) {
	before := time.Now().UTC().Add(-time.Second)
	items := factories.NewWidgetFactory(nil, factories.WithWidgetSeed(3)).
		State(func(w *widget.Widget) {
			w.CreatedAt = time.Time{}
			w.UpdatedAt = time.Time{}
		}).
		Make()

	after := time.Now().UTC().Add(time.Second)
	if items[0].CreatedAt.Before(before) || items[0].CreatedAt.After(after) {
		t.Errorf("created_at = %v, want between %v and %v", items[0].CreatedAt, before, after)
	}

	if !items[0].UpdatedAt.Equal(items[0].CreatedAt) {
		t.Errorf("updated_at = %v, want created_at %v", items[0].UpdatedAt, items[0].CreatedAt)
	}
}
