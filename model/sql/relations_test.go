package modelsql_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"sort"
	"testing"

	"modernc.org/sqlite"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/sql"
)

type Author struct {
	ID   string `model:"primary" db:"id"`
	Name string `db:"name"`
}

type Tag struct {
	ID    string `model:"primary" db:"id"`
	Label string `db:"label"`
}

type Comment struct {
	ID       string  `model:"primary" db:"id"`
	PostID   string  `db:"post_id"`
	AuthorID string  `db:"author_id"`
	Body     string  `db:"body"`
	Author   *Author `model:"belongs_to=author_id"`
}

type Post struct {
	ID       string    `model:"primary" db:"id"`
	AuthorID string    `db:"author_id"`
	Title    string    `db:"title"`
	Author   *Author   `model:"belongs_to=author_id"`
	Comments []Comment `model:"has_many=post_id"`
	Tags     []Tag     `model:"many_to_many=post_tag"`
}

type PostRelations struct {
	Author   Author     `model:"belongs_to=author_id"`
	Comments []*Comment `model:"has_many=post_id"`
}

type LinkedPost struct {
	ID       string `model:"primary" db:"id"`
	AuthorID string `db:"author_id"`
	Title    string `db:"title"`
	PostRelations
}

type countingDriver struct {
	base sqlite.Driver
	rec  *recording
}

func (d *countingDriver) Open(name string) (driver.Conn, error) {
	conn, err := d.base.Open(name)
	if err != nil {
		return nil, err
	}

	return &countingConn{Conn: conn, rec: d.rec}, nil
}

type countingConn struct {
	driver.Conn
	rec *recording
}

func (c *countingConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.rec.add(query, args)

	queryer, ok := c.Conn.(driver.QueryerContext)
	if !ok {
		return nil, fmt.Errorf("countingConn: underlying connection has no QueryContext")
	}

	return queryer.QueryContext(ctx, query, args)
}

func (c *countingConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	execer, ok := c.Conn.(driver.ExecerContext)
	if !ok {
		return nil, fmt.Errorf("countingConn: underlying connection has no ExecContext")
	}

	return execer.ExecContext(ctx, query, args)
}

type countingConnector struct {
	drv *countingDriver
}

func (c *countingConnector) Connect(context.Context) (driver.Conn, error) {
	return c.drv.Open(":memory:")
}

func (c *countingConnector) Driver() driver.Driver { return c.drv }

func openCountingSQLite(t *testing.T) (*sql.DB, *recording) {
	t.Helper()

	rec := &recording{}
	conn := sql.OpenDB(&countingConnector{drv: &countingDriver{rec: rec}})
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })

	if _, err := conn.Exec(fixture(t, "relations.sql")); err != nil {
		t.Fatalf("apply relations fixture: %v", err)
	}

	return conn, rec
}

func openRelationFixture(t *testing.T) (*sql.DB, *recording, *modelsql.Builder[Post]) {
	t.Helper()

	conn, rec := openCountingSQLite(t)
	if _, err := conn.Exec(fixture(t, "relations_seed.sql")); err != nil {
		t.Fatalf("seed relations fixture: %v", err)
	}

	builder, err := modelsql.New[Post](conn, modelsql.Options{Dialect: modelsql.SQLite})
	if err != nil {
		t.Fatalf("New[Post]: %v", err)
	}

	return conn, rec, builder
}

func TestQuery_eagerLoadsBelongsToInBatch(t *testing.T) {
	_, rec, builder := openRelationFixture(t)
	rec.take()

	posts, err := builder.Query(context.Background()).OrderBy("id").With("author").Get()
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	assertRelationQueryCount(t, rec, 2)
	assertPostAuthors(t, posts, map[string]string{"p1": "Alice", "p2": "Bob", "p3": "Alice"})
}

func TestQuery_eagerLoadsHasManyInBatch(t *testing.T) {
	_, rec, builder := openRelationFixture(t)
	rec.take()

	posts, err := builder.Query(context.Background()).OrderBy("id").With("comments").Get()
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	assertRelationQueryCount(t, rec, 2)
	assertPostComments(t, posts)
}

func assertPostComments(t *testing.T, posts []Post) {
	t.Helper()

	want := map[string][]string{
		"p1": {"c1", "c2"},
		"p2": {"c3"},
		"p3": {"c4"},
	}
	for _, post := range posts {
		if got := commentIDs(post.Comments); !equalStrings(got, want[post.ID]) {
			t.Errorf("post %s comments = %v, want %v", post.ID, got, want[post.ID])
		}
		for _, comment := range post.Comments {
			if comment.Author != nil {
				t.Errorf("post %s comment %s author = %+v, want nil without nested include", post.ID, comment.ID, comment.Author)
			}
		}
	}
}

func TestQuery_eagerLoadsManyToManyInBatch(t *testing.T) {
	_, rec, builder := openRelationFixture(t)
	rec.take()

	posts, err := builder.Query(context.Background()).OrderBy("id").With("tags").Get()
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	assertRelationQueryCount(t, rec, 3)
	want := map[string][]string{
		"p1": {"t1", "t2"},
		"p2": {"t2"},
		"p3": {},
	}
	for _, post := range posts {
		if post.Tags == nil {
			t.Errorf("post %s tags = nil, want eagerly-loaded slice", post.ID)
		}
		if got := tagIDs(post.Tags); !equalStrings(got, want[post.ID]) {
			t.Errorf("post %s tags = %v, want %v", post.ID, got, want[post.ID])
		}
	}
}

func TestQuery_eagerLoadsNestedDottedPath(t *testing.T) {
	_, rec, builder := openRelationFixture(t)
	rec.take()

	posts, err := builder.Query(context.Background()).OrderBy("id").With("comments.author").Get()
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	assertRelationQueryCount(t, rec, 3)
	assertNestedCommentAuthors(t, posts)
}

func TestQuery_eagerLoadsCombinedIncludes(t *testing.T) {
	_, rec, builder := openRelationFixture(t)
	rec.take()

	posts, err := builder.Query(context.Background()).OrderBy("id").With("author", "comments", "tags").Get()
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	assertRelationQueryCount(t, rec, 5)
	assertPostAuthors(t, posts, map[string]string{"p1": "Alice", "p2": "Bob", "p3": "Alice"})
	if got := commentIDs(posts[0].Comments); !equalStrings(got, []string{"c1", "c2"}) {
		t.Errorf("p1 comments = %v, want [c1 c2]", got)
	}
	if got := tagIDs(posts[0].Tags); !equalStrings(got, []string{"t1", "t2"}) {
		t.Errorf("p1 tags = %v, want [t1 t2]", got)
	}
}

func TestQuery_eagerLoadsFirstAndPaginate(t *testing.T) {
	_, rec, builder := openRelationFixture(t)
	ctx := context.Background()

	rec.take()
	post, err := builder.Query(ctx).WhereEq("id", "p1").With("author", "tags").First()
	if err != nil {
		t.Fatalf("First: %v", err)
	}
	assertRelationQueryCount(t, rec, 4)
	if post.Author == nil || post.Author.Name != "Alice" {
		t.Errorf("First author = %+v, want Alice", post.Author)
	}
	if got := tagIDs(post.Tags); !equalStrings(got, []string{"t1", "t2"}) {
		t.Errorf("First tags = %v, want [t1 t2]", got)
	}

	rec.take()
	page, err := builder.Query(ctx).OrderBy("id").With("comments.author").Paginate(2, 0)
	if err != nil {
		t.Fatalf("Paginate: %v", err)
	}
	assertRelationQueryCount(t, rec, 4)
	if len(page.Items) != 2 {
		t.Fatalf("Paginate items = %d, want 2", len(page.Items))
	}
	assertNestedCommentAuthors(t, page.Items)
}

func TestQuery_eagerLoadsEmbeddedAndPointerRelationFields(t *testing.T) {
	conn, rec := openCountingSQLite(t)
	if _, err := conn.Exec(fixture(t, "relations_seed.sql")); err != nil {
		t.Fatalf("seed relations fixture: %v", err)
	}

	builder, err := modelsql.New[LinkedPost](conn, modelsql.Options{Table: "posts", Dialect: modelsql.SQLite})
	if err != nil {
		t.Fatalf("New[LinkedPost]: %v", err)
	}

	rec.take()
	posts, err := builder.Query(context.Background()).
		OrderBy("id").
		With("author", "comments").
		Get()
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	assertRelationQueryCount(t, rec, 3)
	if len(posts) != 3 {
		t.Fatalf("posts = %d, want 3", len(posts))
	}

	if posts[0].Author.Name != "Alice" || posts[1].Author.Name != "Bob" {
		t.Errorf("embedded belongs_to authors = %q/%q, want Alice/Bob", posts[0].Author.Name, posts[1].Author.Name)
	}
	if len(posts[0].Comments) != 2 || posts[0].Comments[0] == nil || posts[0].Comments[1] == nil {
		t.Errorf("embedded pointer has_many comments = %+v, want 2 non-nil comments", posts[0].Comments)
	}
}

func TestQuery_eagerLoadingUsesActiveTransaction(t *testing.T) {
	conn, _ := openCountingSQLite(t)
	builder, err := modelsql.New[Post](conn, modelsql.Options{Dialect: modelsql.SQLite})
	if err != nil {
		t.Fatalf("New[Post]: %v", err)
	}
	repo := &txRepository{db: conn}

	seedTxRows(t, conn, "INSERT INTO authors (id, name) VALUES ('a1', 'Alice')")
	seedTxRows(t, conn, "INSERT INTO posts (id, author_id, title) VALUES ('p1', 'a1', 'First')")

	sentinel := errors.New(errors.CodeConflict, "rollback the transaction")
	err = model.RunInTransaction(context.Background(), repo, func(txCtx context.Context) error {
		seedTxRows(t, transactionSQLTx(txCtx, t),
			"INSERT INTO authors (id, name) VALUES ('a2', 'Bob')",
			"INSERT INTO comments (id, post_id, author_id, body) VALUES ('c1', 'p1', 'a2', 'Uncommitted')",
			"INSERT INTO tags (id, label) VALUES ('t1', 'Go')",
			"INSERT INTO post_tag (post_id, tag_id) VALUES ('p1', 't1')",
		)

		post, err := builder.Query(txCtx).
			WhereEq("id", "p1").
			With("author", "comments.author", "tags").
			First()
		if err != nil {
			return err
		}

		assertInTransactionRelations(t, post)

		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("RunInTransaction error = %v, want sentinel", err)
	}

	post, err := builder.Query(context.Background()).
		WhereEq("id", "p1").
		With("author", "comments.author", "tags").
		First()
	if err != nil {
		t.Fatalf("post-rollback First: %v", err)
	}

	assertRolledBackRelations(t, post)
}

func transactionSQLTx(ctx context.Context, t *testing.T) *sql.Tx {
	t.Helper()

	active, ok := model.TransactionFromContext(ctx)
	if !ok {
		t.Fatal("transaction missing from context")
	}

	tx, ok := active.(modelsql.Transaction)
	if !ok {
		t.Fatalf("active transaction type = %T, want modelsql.Transaction", active)
	}

	return tx.SQLTx()
}

func assertInTransactionRelations(t *testing.T, post Post) {
	t.Helper()

	if post.Author == nil || post.Author.Name != "Alice" {
		t.Errorf("in-transaction author = %+v, want committed Alice", post.Author)
	}
	if len(post.Comments) != 1 || post.Comments[0].ID != "c1" {
		t.Errorf("in-transaction comments = %+v, want uncommitted c1", post.Comments)
	}
	if post.Comments[0].Author == nil || post.Comments[0].Author.Name != "Bob" {
		t.Errorf("in-transaction nested comment author = %+v, want uncommitted Bob", post.Comments[0].Author)
	}
	if len(post.Tags) != 1 || post.Tags[0].ID != "t1" {
		t.Errorf("in-transaction tags = %+v, want uncommitted t1", post.Tags)
	}
}

func assertRolledBackRelations(t *testing.T, post Post) {
	t.Helper()

	if post.Author == nil || post.Author.Name != "Alice" {
		t.Errorf("post-rollback author = %+v, want Alice", post.Author)
	}
	if len(post.Comments) != 0 {
		t.Errorf("post-rollback comments = %+v, want empty after rollback", post.Comments)
	}
	if len(post.Tags) != 0 {
		t.Errorf("post-rollback tags = %+v, want empty after rollback", post.Tags)
	}
}

func seedTxRows(t *testing.T, conn execer, statements ...string) {
	t.Helper()

	for _, statement := range statements {
		if _, err := conn.ExecContext(context.Background(), statement); err != nil {
			t.Fatalf("seed transaction rows: %v", err)
		}
	}
}

func assertRelationQueryCount(t *testing.T, rec *recording, want int) {
	t.Helper()

	if got := len(rec.take()); got != want {
		t.Errorf("query count = %d, want %d", got, want)
	}
}

func assertPostAuthors(t *testing.T, posts []Post, want map[string]string) {
	t.Helper()

	for _, post := range posts {
		if post.Author == nil {
			t.Errorf("post %s author = nil, want %s", post.ID, want[post.ID])
			continue
		}
		if post.Author.Name != want[post.ID] {
			t.Errorf("post %s author = %q, want %q", post.ID, post.Author.Name, want[post.ID])
		}
	}
}

func assertNestedCommentAuthors(t *testing.T, posts []Post) {
	t.Helper()

	want := map[string]string{
		"c1": "Bob",
		"c2": "Alice",
		"c3": "Alice",
		"c4": "Bob",
	}

	seen := 0
	for _, post := range posts {
		for _, comment := range post.Comments {
			seen++
			if comment.Author == nil {
				t.Errorf("post %s comment %s author = nil, want %s", post.ID, comment.ID, want[comment.ID])
				continue
			}
			if comment.Author.Name != want[comment.ID] {
				t.Errorf("post %s comment %s author = %q, want %q",
					post.ID, comment.ID, comment.Author.Name, want[comment.ID])
			}
		}
	}

	if seen == 0 {
		t.Error("nested loading produced no comments")
	}
}

func commentIDs(comments []Comment) []string {
	ids := make([]string, len(comments))
	for i, comment := range comments {
		ids[i] = comment.ID
	}
	sort.Strings(ids)

	return ids
}

func tagIDs(tags []Tag) []string {
	ids := make([]string, len(tags))
	for i, tag := range tags {
		ids[i] = tag.ID
	}
	sort.Strings(ids)

	return ids
}

func equalStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}

	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}

	return true
}

var (
	_ model.Querier[Post] = (*modelsql.Builder[Post])(nil)
	_ driver.Conn         = (*countingConn)(nil)
)
