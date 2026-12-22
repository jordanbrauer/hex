package seeders_test

import (
	"context"
	"testing"

	"github.com/jordanbrauer/hex/hextest"

	"github.com/jordanbrauer/hex/examples/widgets/database"
	"github.com/jordanbrauer/hex/examples/widgets/database/seeders"
	"github.com/jordanbrauer/hex/examples/widgets/domain/widget"
	widgetsqlite "github.com/jordanbrauer/hex/examples/widgets/infrastructure/sqlite"
)

func newWidgetRepository(t *testing.T) widget.Repository {
	t.Helper()

	conn := hextest.NewSQLiteDB(t, hextest.SQLiteOptions{
		Migrations:    database.Migrations,
		MigrationsDir: database.MigrationsDir,
	})

	repo, err := widgetsqlite.NewWidgetRepository(conn)
	if err != nil {
		t.Fatalf("new widget repository: %v", err)
	}

	return repo
}

func TestDatabaseSeeder_composesChildSeeders(t *testing.T) {
	repo := newWidgetRepository(t)
	ctx := context.Background()

	if err := (seeders.DatabaseSeeder{}).Run(ctx, seeders.Deps{Widgets: repo}); err != nil {
		t.Fatalf("run database seeder: %v", err)
	}

	total, err := repo.Query(ctx).Count()
	if err != nil {
		t.Fatalf("count widgets: %v", err)
	}

	if total != 3 {
		t.Fatalf("seeded widgets = %d, want 3", total)
	}

	drafts, err := repo.Query(ctx).WhereEq("status", "draft").Count()
	if err != nil {
		t.Fatalf("count draft widgets: %v", err)
	}

	published, err := repo.Query(ctx).WhereEq("status", "published").Count()
	if err != nil {
		t.Fatalf("count published widgets: %v", err)
	}

	if drafts != 2 || published != 1 {
		t.Errorf("seeded statuses = %d draft / %d published, want 2/1", drafts, published)
	}
}

func TestDatabaseSeeder_failsWithoutWidgetRepository(t *testing.T) {
	if err := (seeders.DatabaseSeeder{}).Run(context.Background(), seeders.Deps{}); err == nil {
		t.Fatal("DatabaseSeeder without repository returned nil error")
	}
}
