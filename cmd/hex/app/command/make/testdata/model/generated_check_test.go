package generated_test

import (
	"database/sql"
	"embed"
	"errors"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"example.com/demo/app/provider"
	"example.com/demo/domain/post"
	postsqlite "example.com/demo/infrastructure/sqlite"
	hexsqlite "github.com/jordanbrauer/hex/db/sqlite"
	hexerrors "github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
)

//go:embed database/migrations/*.sql
var migrations embed.FS

func TestGeneratedModelDefines(t *testing.T) {
	if len(provider.Models().Models) < 5 {
		t.Fatalf("catalog models = %d, want at least 5", len(provider.Models().Models))
	}

	if got := hexerrors.CodeOf(post.ErrNotFound); got != hexerrors.CodeNotFound {
		t.Fatalf("ErrNotFound code = %q, want %q", got, hexerrors.CodeNotFound)
	}

	schema, err := model.Define[post.Post]().Schema()
	if err != nil {
		t.Fatal(err)
	}

	if schema.Table() != "posts" {
		t.Fatalf("table = %q, want posts", schema.Table())
	}

	if _, ok := schema.Field("author_id"); !ok {
		t.Error("schema missing author_id FK field")
	}
}

func TestGeneratedSQLiteAdapterCRUD(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	if err := hexsqlite.Migrate(db, migrations, "database/migrations"); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	repo := postsqlite.NewPostRepository(db)
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Second)
	score, views, active, at := 1.5, 7, true, now
	input := post.Post{
		ID: "p1", Title: "Hello", Score: &score, Views: &views,
		Active: &active, Raw: []byte("raw"), At: &at, AuthorID: "a1",
		CreatedAt: now, UpdatedAt: now,
	}

	if _, err := repo.Create(ctx, input); err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := repo.Query(ctx).WhereEq("id", "p1").First()
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Title != "Hello" || got.AuthorID != "a1" || string(got.Raw) != "raw" {
		t.Fatalf("get returned %+v", got)
	}
	if got.Score == nil || *got.Score != score || got.Views == nil || *got.Views != views ||
		got.Active == nil || *got.Active != active || got.At == nil || !got.At.Equal(at) {
		t.Fatalf("nullable round trip failed: %+v", got)
	}

	page, err := repo.Query(ctx).Paginate(0, 0)
	if err != nil || len(page.Items) != 1 || page.Total != 1 {
		t.Fatalf("page = %+v, %v; want one row", page, err)
	}

	got.Title = "Updated"
	got.UpdatedAt = now.Add(time.Second)
	if _, err := repo.Update(ctx, "p1", got); err != nil {
		t.Fatalf("update: %v", err)
	}

	updated, err := repo.Query(ctx).WhereEq("id", "p1").First()
	if err != nil || updated.Title != "Updated" {
		t.Fatalf("get updated = %+v, %v", updated, err)
	}

	if err := repo.Delete(ctx, "p1"); err != nil {
		t.Fatalf("delete: %v", err)
	}

	if _, err := repo.Query(ctx).WhereEq("id", "p1").First(); !errors.Is(err, post.ErrNotFound) {
		t.Fatalf("get after delete = %v, want ErrNotFound", err)
	}

	if err := hexsqlite.MigrateDown(db, migrations, "database/migrations"); err != nil {
		t.Fatalf("migrate down: %v", err)
	}
}
