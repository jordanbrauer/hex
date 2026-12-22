package generated_test

import (
	"context"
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

	repo, err := postsqlite.NewPostRepository(db)
	if err != nil {
		t.Fatalf("new repository: %v", err)
	}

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

	if _, err := db.Exec(`INSERT INTO authors (id) VALUES ('a1')`); err != nil {
		t.Fatalf("seed author: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO tags (id) VALUES ('t1')`); err != nil {
		t.Fatalf("seed tag: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO post_tag (post_id, tag_id) VALUES ('p1', 't1')`); err != nil {
		t.Fatalf("seed pivot: %v", err)
	}

	included, err := repo.Query(ctx).WhereEq("id", "p1").With("author", "tags").First()
	if err != nil {
		t.Fatalf("get with includes: %v", err)
	}
	if included.Author == nil || included.Author.ID != "a1" {
		t.Fatalf("included author = %+v, want a1", included.Author)
	}
	if len(included.Tags) != 1 || included.Tags[0].ID != "t1" {
		t.Fatalf("included tags = %+v, want t1", included.Tags)
	}

	second := post.Post{
		ID: "p2", Title: "World", Raw: []byte("more"), AuthorID: "a1",
		CreatedAt: now, UpdatedAt: now,
	}
	if _, err := repo.Create(ctx, second); err != nil {
		t.Fatalf("create second: %v", err)
	}

	filtered, err := repo.Query(ctx).WhereEq("title", "World").First()
	if err != nil || filtered.ID != "p2" {
		t.Fatalf("filtered = %+v, %v; want p2", filtered, err)
	}

	if count, err := repo.Query(ctx).WhereEq("author_id", "a1").Count(); err != nil || count != 2 {
		t.Fatalf("count = %d, %v; want 2", count, err)
	}

	page, err := repo.Query(ctx).OrderByDesc("title").Paginate(1, 0)
	if err != nil || page.Total != 2 || page.Limit != 1 || page.Offset != 0 ||
		len(page.Items) != 1 || page.Items[0].ID != "p2" {
		t.Fatalf("first page = %+v, %v; want p2 with total 2", page, err)
	}

	next, err := repo.Query(ctx).OrderByDesc("title").Paginate(1, 1)
	if err != nil || next.Total != 2 || len(next.Items) != 1 || next.Items[0].ID != "p1" {
		t.Fatalf("second page = %+v, %v; want p1", next, err)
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

	sentinel := errors.New("roll back")
	err = model.RunInTransaction(ctx, repo, func(txCtx context.Context) error {
		rolled := post.Post{
			ID: "p3", Title: "Rolled Back", Raw: []byte("tx"), AuthorID: "a1",
			CreatedAt: now, UpdatedAt: now,
		}
		if _, err := repo.Create(txCtx, rolled); err != nil {
			return err
		}
		got, err := repo.Query(txCtx).WhereEq("id", "p3").First()
		if err != nil {
			return err
		}
		if got.ID != "p3" {
			return errors.New("transactional read returned " + got.ID)
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("transaction error = %v, want sentinel", err)
	}
	if _, err := repo.Query(ctx).WhereEq("id", "p3").First(); hexerrors.CodeOf(err) != hexerrors.CodeNotFound {
		t.Fatalf("rolled-back row error = %v, want not_found", err)
	}

	if err := repo.Delete(ctx, "p1"); err != nil {
		t.Fatalf("delete: %v", err)
	}

	if _, err := repo.Query(ctx).WhereEq("id", "p1").First(); hexerrors.CodeOf(err) != hexerrors.CodeNotFound {
		t.Fatalf("get after delete = %v, want not_found", err)
	}

	if err := hexsqlite.MigrateDown(db, migrations, "database/migrations"); err != nil {
		t.Fatalf("migrate down: %v", err)
	}
}
