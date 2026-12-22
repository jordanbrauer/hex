package make_test

import (
	_ "embed"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/model"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

// generatedCheckTest is written into the temp compilable project as a test
// file that exercises runtime model.Define, migration, and adapter CRUD.
//
//go:embed testdata/model/generated_check_test.go
var generatedCheckTest string

// runModelCmd executes the model generator with stdout and stderr captured.
func runModelCmd(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()

	cmd := model.New(newApp(t))

	var out, errOut strings.Builder

	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs(args)

	err = cmd.ExecuteContext(t.Context())

	return out.String(), errOut.String(), err
}

// seedCompilableProject writes a minimal project that compiles once the model
// generator creates app/provider/models.go and its domain packages. The module
// replaces hex with this checkout so generated code builds hermetically.
func seedCompilableProject(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}

	repo := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", ".."))
	sum, err := os.ReadFile(filepath.Join(repo, "go.sum")) //nolint:gosec // G304: repo go.sum is a checked-in fixture for the temp module
	if err != nil {
		t.Fatalf("read repo go.sum: %v", err)
	}

	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod": "module " + modulePath + "\n\ngo 1.26\n\nrequire github.com/jordanbrauer/hex v0.0.0\n\nreplace github.com/jordanbrauer/hex => " + repo + "\n",
		"go.sum": string(sum),
		"app/boot.go": `package app

import (
	"github.com/jordanbrauer/hex"
	"example.com/demo/app/provider"
)

// Boot registers every provider with kernel.
func Boot(kernel *hex.App) error {
	return kernel.Register(
		// hex:providers
	)
}
`,
	})

	t.Chdir(dir)

	return dir
}

// TestMakeModel_writesModelPackageMigrationCatalogAndAdapter proves one
// invocation emits the domain model/port, raw migration pair, catalog entry,
// boot registration, and SQL adapter with the expected contracts.
func TestMakeModel_writesModelPackageMigrationCatalogAndAdapter(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	out, _, err := runModelCmd(t,
		"widget",
		"--field", "name:string:required,min=2",
		"--field", "price_cents:int",
		"--field", "bio:string?",
		"--adapter", "sqlite",
	)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	up := mustGlob(t, dir, "database/migrations/*_create_widgets.up.sql")
	down := mustGlob(t, dir, "database/migrations/*_create_widgets.down.sql")

	assertCreated(t, dir, before,
		"domain/widget/widget.go",
		"domain/widget/repository.go",
		"infrastructure/sqlite/widget_repository.go",
		"app/provider/models.go",
		filepath.Join("database/migrations", up[0]),
		filepath.Join("database/migrations", down[0]),
	)

	assertWidgetDomain(t, dir)
	assertWidgetAdapter(t, dir)
	assertWidgetCatalog(t, dir)

	upSrc := mustRead(t, dir, filepath.Join("database/migrations", up[0]))
	mustContain(t, "migration up", upSrc,
		"CREATE TABLE IF NOT EXISTS widgets (",
		"id TEXT PRIMARY KEY NOT NULL",
		"name TEXT NOT NULL",
		"price_cents INTEGER NOT NULL",
		"bio TEXT",
		"created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP",
		"updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP",
	)
	mustNotContain(t, "migration up", upSrc, "model.Define", "package ", "import ")

	downSrc := mustRead(t, dir, filepath.Join("database/migrations", down[0]))
	mustContain(t, "migration down", downSrc, "DROP TABLE IF EXISTS widgets;")

	assertGoFormatted(t, dir)

	if !strings.Contains(out, "domain/widget/widget.go") || !strings.Contains(out, "added provider.Models") {
		t.Errorf("report missing model/wiring actions:\n%s", out)
	}
}

// assertWidgetDomain checks the generated Widget model and repository port.
func assertWidgetDomain(t *testing.T, dir string) {
	t.Helper()

	modelSrc := mustRead(t, dir, "domain/widget/widget.go")
	mustContain(t, "domain/widget/widget.go", modelSrc,
		"package widget",
		"type Widget struct",
		"ID",
		`model:"primary" db:"id"`,
		"Name",
		`db:"name" validate:"required,min=2"`,
		"PriceCents",
		`db:"price_cents"`,
		"Bio",
		`db:"bio"`,
		"CreatedAt",
		`model:"readonly" db:"created_at"`,
		"UpdatedAt",
		`model:"readonly" db:"updated_at"`,
	)
	mustNotContain(t, "domain/widget/widget.go", modelSrc, "database/sql", "infrastructure/", "hex/model/http")

	repoSrc := mustRead(t, dir, "domain/widget/repository.go")
	mustContain(t, "domain/widget/repository.go", repoSrc,
		"package widget",
		"ErrNotFound = hexerrors.New(hexerrors.CodeNotFound",
		"type Repository interface",
		"Query(ctx context.Context) model.Query[Widget]",
		"Create(ctx context.Context, input Widget) (Widget, error)",
		"Update(ctx context.Context, id string, input Widget) (Widget, error)",
		"Delete(ctx context.Context, id string) error",
	)
}

// assertWidgetAdapter checks the generated SQLite Widget adapter.
func assertWidgetAdapter(t *testing.T, dir string) {
	t.Helper()

	adapterSrc := mustRead(t, dir, "infrastructure/sqlite/widget_repository.go")
	mustContain(t, "adapter", adapterSrc,
		"package sqlite",
		"type WidgetRepository struct",
		"func NewWidgetRepository(db *sql.DB) (*WidgetRepository, error)",
		`"example.com/demo/domain/widget"`,
		"modelsql.New[widget.Widget](db, modelsql.Options{Dialect: modelsql.SQLite, Table: \"widgets\"})",
		"type widgetExecer interface",
		`goqu.Dialect("sqlite3")`,
		`r.reads.Query(ctx)`,
		"func (r *WidgetRepository) Query(ctx context.Context) model.Query[widget.Widget]",
		"func (r *WidgetRepository) Begin(ctx context.Context) (context.Context, model.Transaction, error)",
		"modelsql.NewTx(tx)",
		"var (",
		"_ widget.Repository = (*WidgetRepository)(nil)",
		"_ model.Transactor  = (*WidgetRepository)(nil)",
		`r.qb.Insert("widgets")`,
		"Prepared(true)",
	)
	mustNotContain(t, "adapter", adapterSrc,
		"query shim",
		"unsupported filter",
		"r.qb.From(",
		"sql.NullString",
		"scanBio",
		`config.String("database.driver")`,
	)
}

// assertWidgetCatalog checks the generated provider catalog and boot wiring.
func assertWidgetCatalog(t *testing.T, dir string) {
	t.Helper()

	catalog := mustRead(t, dir, "app/provider/models.go")
	mustContain(t, "app/provider/models.go", catalog,
		"func Models() *modelprovider.Provider",
		`"example.com/demo/domain/widget"`,
		"model.Define[widget.Widget]()",
		"// hex:models",
	)
	if got := strings.Count(catalog, "// hex:models"); got != 1 {
		t.Errorf("models.go carries %d markers, want 1", got)
	}

	mustWireAbove(t, "app/boot.go", mustRead(t, dir, "app/boot.go"), "provider.Models(),", "// hex:providers")
}

// TestMakeModel_catalogWiringIsIdempotentAcrossModels proves later models add
// imports and definitions above // hex:models, and forced reruns do not
// duplicate catalog or boot registrations.
func TestMakeModel_catalogWiringIsIdempotentAcrossModels(t *testing.T) {
	dir := seedProject(t)

	if _, _, err := runModelCmd(t, "user"); err != nil {
		t.Fatalf("first model: %v", err)
	}

	if _, _, err := runModelCmd(t, "widget", "--field", "name:string"); err != nil {
		t.Fatalf("second model: %v", err)
	}

	catalog := mustRead(t, dir, "app/provider/models.go")
	mustContain(t, "models.go", catalog,
		`"example.com/demo/domain/user"`,
		`"example.com/demo/domain/widget"`,
		"model.Define[user.User]()",
		"model.Define[widget.Widget]()",
	)
	mustWireAbove(t, "models.go", catalog, "model.Define[widget.Widget](),", "// hex:models")

	if _, _, err := runModelCmd(t, "widget", "--field", "name:string", "--force"); err != nil {
		t.Fatalf("forced rerun: %v", err)
	}

	catalog = mustRead(t, dir, "app/provider/models.go")
	boot := mustRead(t, dir, "app/boot.go")

	for label, src := range map[string]string{"models.go": catalog, "app/boot.go": boot} {
		if got := strings.Count(src, "model.Define[widget.Widget]()"); label == "models.go" && got != 1 {
			t.Errorf("%s carries %d widget definitions, want 1:\n%s", label, got, src)
		}
	}

	if got := strings.Count(catalog, "// hex:models"); got != 1 {
		t.Errorf("models.go carries %d markers, want 1", got)
	}

	if got := strings.Count(boot, "provider.Models(),"); got != 1 {
		t.Errorf("app/boot.go carries %d provider.Models registrations, want 1", got)
	}

	assertGoFormatted(t, dir)
}

// TestMakeModel_namingInflectionAndTableOverride proves model/package/table
// naming uses hex/str inflection and --table updates both SQL and the catalog.
func TestMakeModel_namingInflectionAndTableOverride(t *testing.T) {
	t.Run("inflected default table", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			table string
		}{
			{"blog-post", "blog_posts"},
			{"category", "categories"},
			{"person", "people"},
		} {
			dir := seedProject(t)

			if _, _, err := runModelCmd(t, tc.name, "--field", "label:string"); err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}

			up := mustGlob(t, dir, "database/migrations/*_create_"+tc.table+".up.sql")
			mustContain(t, up[0], mustRead(t, dir, filepath.Join("database/migrations", up[0])),
				"CREATE TABLE IF NOT EXISTS "+tc.table+" (",
			)
			assertGoFormatted(t, dir)
		}
	})

	t.Run("table override and postgres adapter", func(t *testing.T) {
		dir := seedProject(t)
		before := tree(t, dir)

		if _, _, err := runModelCmd(t,
			"blog-post",
			"--field", "title:string",
			"--table", "articles",
			"--adapter", "postgres",
		); err != nil {
			t.Fatalf("execute: %v", err)
		}

		up := mustGlob(t, dir, "database/migrations/*_create_articles.up.sql")
		down := mustGlob(t, dir, "database/migrations/*_create_articles.down.sql")

		assertCreated(t, dir, before,
			"domain/blogpost/blogpost.go",
			"domain/blogpost/repository.go",
			"infrastructure/postgres/blogpost_repository.go",
			"app/provider/models.go",
			filepath.Join("database/migrations", up[0]),
			filepath.Join("database/migrations", down[0]),
		)

		mustContain(t, "models.go", mustRead(t, dir, "app/provider/models.go"),
			`model.Define[blogpost.BlogPost](model.WithTable("articles"))`,
		)

		upSrc := mustRead(t, dir, filepath.Join("database/migrations", up[0]))
		mustContain(t, "postgres migration", upSrc,
			"CREATE TABLE IF NOT EXISTS articles (",
			"title TEXT NOT NULL",
			"created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP",
		)

		adapterSrc := mustRead(t, dir, "infrastructure/postgres/blogpost_repository.go")
		mustContain(t, "postgres adapter", adapterSrc,
			"package postgres",
			"modelsql.New[blogpost.BlogPost](db, modelsql.Options{Dialect: modelsql.Postgres, Table: \"articles\"})",
			`goqu.Dialect("postgres")`,
			`"github.com/doug-martin/goqu/v9/dialect/postgres"`,
			`"github.com/doug-martin/goqu/v9/dialect/sqlite3"`,
			`r.qb.Insert("articles")`,
			`r.qb.Update("articles")`,
			`goqu.Ex{"id": id}`,
			"Prepared(true)",
		)
		mustNotContain(t, "postgres adapter", adapterSrc, "VALUES (", "WHERE id = ", "query shim", "unsupported filter")
	})
}

// TestMakeModel_relationsEmitForeignKeysAndPivots proves belongs_to,
// has_many, and many_to_many relations generate tags, FK columns, and pivot
// tables (with explicit override support).
func TestMakeModel_relationsEmitForeignKeysAndPivots(t *testing.T) {
	dir := seedProject(t)

	for _, name := range []string{"tag", "author", "comment"} {
		if _, _, err := runModelCmd(t, name); err != nil {
			t.Fatalf("generate %s: %v", name, err)
		}
	}

	if _, _, err := runModelCmd(t,
		"post",
		"--field", "title:string",
		"--relation", "author:belongs_to:Author",
		"--relation", "comments:has_many:Comment",
		"--relation", "tags:many_to_many:Tag",
	); err != nil {
		t.Fatalf("generate post: %v", err)
	}

	postSrc := mustRead(t, dir, "domain/post/post.go")
	mustContain(t, "post model", postSrc,
		"AuthorID",
		`db:"author_id"`,
		"*author.Author",
		`model:"belongs_to=author_id"`,
		"[]comment.Comment",
		`model:"has_many=post_id"`,
		"[]tag.Tag",
		`model:"many_to_many=post_tag"`,
		`"example.com/demo/domain/author"`,
		`"example.com/demo/domain/comment"`,
		`"example.com/demo/domain/tag"`,
	)

	up := mustGlob(t, dir, "database/migrations/*_create_posts.up.sql")
	upSrc := mustRead(t, dir, filepath.Join("database/migrations", up[0]))
	mustContain(t, "posts migration", upSrc,
		"CREATE TABLE IF NOT EXISTS posts (",
		"author_id TEXT NOT NULL REFERENCES authors (id)",
		"CREATE TABLE IF NOT EXISTS post_tag (",
		"post_id TEXT NOT NULL REFERENCES posts (id) ON DELETE CASCADE",
		"tag_id TEXT NOT NULL REFERENCES tags (id) ON DELETE CASCADE",
		"PRIMARY KEY (post_id, tag_id)",
	)
	mustNotContain(t, "posts migration", upSrc, "comment_id")

	down := mustGlob(t, dir, "database/migrations/*_create_posts.down.sql")
	downSrc := mustRead(t, dir, filepath.Join("database/migrations", down[0]))
	if strings.Index(downSrc, "DROP TABLE IF EXISTS post_tag;") > strings.Index(downSrc, "DROP TABLE IF EXISTS posts;") {
		t.Errorf("pivot table must drop before posts:\n%s", downSrc)
	}

	assertGoFormatted(t, dir)

	t.Run("explicit pivot override", func(t *testing.T) {
		dir := seedProject(t)

		if _, _, err := runModelCmd(t, "tag"); err != nil {
			t.Fatalf("generate tag: %v", err)
		}

		if _, _, err := runModelCmd(t, "post",
			"--relation", "tags:many_to_many:Tag:post_labels",
		); err != nil {
			t.Fatalf("generate post: %v", err)
		}

		mustContain(t, "post model", mustRead(t, dir, "domain/post/post.go"),
			"[]tag.Tag",
			`model:"many_to_many=post_labels"`,
		)
		up := mustGlob(t, dir, "database/migrations/*_create_posts.up.sql")
		mustContain(t, "pivot override migration", mustRead(t, dir, filepath.Join("database/migrations", up[0])),
			"CREATE TABLE IF NOT EXISTS post_labels (",
			"PRIMARY KEY (post_id, tag_id)",
		)
	})
}

// TestMakeModel_generatedProjectCompilesAndDefinesModel runs generated code
// through the real Go toolchain and proves model.Define[T]() works at runtime.
func TestMakeModel_generatedProjectCompilesAndDefinesModel(t *testing.T) {
	dir := seedCompilableProject(t)

	for _, args := range [][]string{
		{"tag"},
		{"author"},
		{"comment"},
		{"post", "--field", "title:string:required", "--field", "score:float64?", "--field", "views:int?", "--field", "active:bool?", "--field", "raw:bytes", "--field", "at:time?", "--relation", "author:belongs_to:Author", "--relation", "comments:has_many:Comment", "--relation", "tags:many_to_many:Tag", "--table", "custom_posts", "--adapter", "sqlite"},
		{"model", "--field", "value:string", "--adapter", "sqlite"},
	} {
		if _, stderr, err := runModelCmd(t, args...); err != nil {
			t.Fatalf("make model %v: %v\n%s", args, err, stderr)
		}
	}

	mustContain(t, "aliased model import", mustRead(t, dir, "app/provider/models.go"),
		`modeldomain "example.com/demo/domain/model"`,
		"model.Define[modeldomain.Model]()",
	)

	writeFiles(t, dir, map[string]string{
		"generated_check_test.go": generatedCheckTest,
	})

	runGo(t, dir, "test", "./...")
}

// TestMakeModel_dryRunForceConflictsAndRollback covers the shared generator
// semantics: dry-run writes nothing, conflicts leave the tree untouched unless
// forced, and invalid options fail before any write.
func TestMakeModel_dryRunForceConflictsAndRollback(t *testing.T) {
	t.Run("dry-run", func(t *testing.T) {
		dir := seedProject(t)
		before := tree(t, dir)

		out, _, err := runModelCmd(t, "widget", "--field", "name:string", "--adapter", "sqlite", "--dry-run")
		if err != nil {
			t.Fatalf("dry-run: %v", err)
		}

		assertTreeUnchanged(t, dir, before)
		mustContain(t, "dry-run output", out, "would create", "domain/widget/widget.go", "infrastructure/sqlite/widget_repository.go", "app/provider/models.go", "would wire")
		mustContain(t, "dry-run output", out, "app/boot.go")
	})

	t.Run("conflict rollback and force", func(t *testing.T) {
		dir := seedProject(t)

		if _, _, err := runModelCmd(t, "widget", "--field", "name:string", "--adapter", "sqlite"); err != nil {
			t.Fatalf("first run: %v", err)
		}

		appendFile(t, filepath.Join(dir, "domain/widget/widget.go"), "\n// edited by the developer\n")
		before := tree(t, dir)

		_, _, err := runModelCmd(t, "widget", "--field", "name:string", "--adapter", "sqlite")
		if !errors.Is(err, generator.ErrTargetExists) {
			t.Fatalf("unforced rerun = %v, want generator.ErrTargetExists", err)
		}

		assertTreeUnchanged(t, dir, before)

		// A new model whose adapter collides still writes no domain files.
		writeFiles(t, dir, map[string]string{
			"infrastructure/sqlite/order_repository.go": "package sqlite\n",
		})
		beforeOrder := tree(t, dir)

		_, _, err = runModelCmd(t, "order", "--adapter", "sqlite")
		if !errors.Is(err, generator.ErrTargetExists) {
			t.Fatalf("adapter conflict = %v, want generator.ErrTargetExists", err)
		}

		assertTreeUnchanged(t, dir, beforeOrder)

		if _, _, err := runModelCmd(t, "widget", "--field", "name:string", "--adapter", "sqlite", "--force"); err != nil {
			t.Fatalf("forced rerun: %v", err)
		}

		mustNotContain(t, "widget.go", mustRead(t, dir, "domain/widget/widget.go"), "edited by the developer")
	})

	t.Run("invalid options", func(t *testing.T) {
		cases := []struct {
			name string
			args []string
			want string
		}{
			{"unsupported adapter", []string{"widget", "--adapter", "mysql"}, `unsupported adapter dialect "mysql"`},
			{"unsupported dialect", []string{"widget", "--dialect", "mysql"}, `unsupported dialect "mysql"`},
			{"conflicting dialect", []string{"widget", "--adapter", "postgres", "--dialect", "sqlite"}, "conflicts with --dialect"},
			{"unknown field type", []string{"widget", "--field", "name:wat"}, `unsupported type "wat"`},
			{"reserved field", []string{"widget", "--field", "id:string"}, `duplicate or reserved field "id"`},
			{"bad field rule", []string{"widget", "--field", "name:string:notarule"}, `unknown validation rule`},
			{"bad relation kind", []string{"widget", "--relation", "owner:owns:Owner"}, `invalid relation kind "owns"`},
			{"bad table", []string{"widget", "--table", "Bad-Table"}, `invalid table "Bad-Table"`},
			{"incompatible numeric rule", []string{"widget", "--field", "age:int:email"}, `not supported on numeric fields`},
			{"incompatible bool rule", []string{"widget", "--field", "active:bool:min=1"}, `not supported on bool fields`},
			{"incompatible string rule", []string{"widget", "--field", "name:string:gte=2"}, `not supported on string fields`},
			{"bad string length", []string{"widget", "--field", "name:string:min=abc"}, `invalid min value "abc"`},
			{"bad numeric value", []string{"widget", "--field", "age:int:min=abc"}, `invalid min value "abc"`},
			{"bad numeric oneof", []string{"widget", "--field", "age:int:oneof=1 nope"}, `invalid oneof value`},
			{"reserved repository name", []string{"repository"}, "conflicts with generated repository symbols"},
			{"reserved error name", []string{"err-not-found"}, "conflicts with generated repository symbols"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				dir := seedProject(t)
				before := tree(t, dir)

				_, _, err := runModelCmd(t, tc.args...)
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("execute = %v, want error containing %q", err, tc.want)
				}

				assertTreeUnchanged(t, dir, before)
			})
		}
	})
}

// TestMakeModel_sequentialGenerationsGetUniqueMigrationVersions proves models
// generated in the same second receive distinct, sortable migration versions.
func TestMakeModel_sequentialGenerationsGetUniqueMigrationVersions(t *testing.T) {
	dir := seedProject(t)

	for _, name := range []string{"tag", "author", "post"} {
		if _, stderr, err := runModelCmd(t, name); err != nil {
			t.Fatalf("generate %s: %v\n%s", name, err, stderr)
		}
	}

	ups := mustGlob(t, dir, "database/migrations/*.up.sql")
	versions := map[string]bool{}

	for _, name := range ups {
		version := strings.SplitN(name, "_", 2)[0]
		if !isMigrationTimestamp(version) {
			t.Errorf("migration %s has invalid version %q", name, version)
		}

		if versions[version] {
			t.Errorf("duplicate migration version %q in %v", version, ups)
		}

		versions[version] = true
	}

	if len(versions) != 3 {
		t.Errorf("got %d distinct migration versions for 3 models, want 3 (%v)", len(versions), ups)
	}
}

// TestMakeModel_togglesSkipMigrationsAndAdapter proves --migration=false and
// --adapter none omit their artifacts while still writing the domain and
// catalog wiring.
func TestMakeModel_togglesSkipMigrationsAndAdapter(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	if _, _, err := runModelCmd(t, "widget", "--field", "name:string", "--migration=false", "--adapter", "none"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertCreated(t, dir, before,
		"domain/widget/widget.go",
		"domain/widget/repository.go",
		"app/provider/models.go",
	)
	mustWireAbove(t, "app/boot.go", mustRead(t, dir, "app/boot.go"), "provider.Models(),", "// hex:providers")
}

// TestMakeModel_preflightMarkersAndMissingMarkers covers unwireable marker
// files failing before writes and missing markers degrading to a printed
// snippet instead of arbitrary edits.
func TestMakeModel_preflightMarkersAndMissingMarkers(t *testing.T) {
	t.Run("file-scope boot marker fails before writes", func(t *testing.T) {
		dir := seedProject(t)

		writeFiles(t, dir, map[string]string{
			"app/boot.go": `package app

import "github.com/jordanbrauer/hex"

// hex:providers
func Boot(kernel *hex.App) error { return kernel.Register() }
`,
		})
		before := tree(t, dir)

		_, _, err := runModelCmd(t, "widget")
		if err == nil || !strings.Contains(err.Error(), "no files were written") {
			t.Fatalf("execute = %v, want a preflight error", err)
		}

		assertTreeUnchanged(t, dir, before)
	})

	t.Run("models.go without import block fails before writes", func(t *testing.T) {
		dir := seedProject(t)

		writeFiles(t, dir, map[string]string{
			"app/provider/models.go": `package provider

import "github.com/jordanbrauer/hex/model"

func Models() []model.Definition {
	return []model.Definition{
		// hex:models
	}
}
`,
		})
		before := tree(t, dir)

		_, _, err := runModelCmd(t, "widget")
		if err == nil || !strings.Contains(err.Error(), "no files were written") {
			t.Fatalf("execute = %v, want a preflight error", err)
		}

		assertTreeUnchanged(t, dir, before)
	})

	t.Run("missing markers print snippets", func(t *testing.T) {
		dir := seedProject(t)

		writeFiles(t, dir, map[string]string{
			"app/boot.go": `package app

import "github.com/jordanbrauer/hex"

func Boot(kernel *hex.App) error { return kernel.Register() }
`,
			"app/provider/models.go": "package provider\n",
		})
		before := tree(t, dir)

		out, stderr, err := runModelCmd(t, "widget")
		if err != nil {
			t.Fatalf("execute: %v", err)
		}

		created := tree(t, dir)
		for _, rel := range []string{"domain/widget/widget.go", "domain/widget/repository.go"} {
			if _, ok := created[rel]; !ok {
				t.Errorf("missing generated %s", rel)
			}
		}

		if created["app/boot.go"] != before["app/boot.go"] {
			t.Error("app/boot.go was edited without a marker")
		}

		if created["app/provider/models.go"] != before["app/provider/models.go"] {
			t.Error("app/provider/models.go was edited without a marker")
		}

		mustContain(t, "stderr", stderr, "// hex:providers marker", "provider.Models()", "// hex:models marker")
		mustContain(t, "stdout", out, "no // hex:providers marker", "no // hex:models marker")
	})
}

// TestMakeModel_commandHelpAndFlags pins the command help text and flag set.
func TestMakeModel_commandHelpAndFlags(t *testing.T) {
	cmd := model.New(newApp(t))

	if cmd.Use != "model <name>" {
		t.Errorf("Use = %q, want model <name>", cmd.Use)
	}

	mustContain(t, "Short", cmd.Short, "model")
	mustContain(t, "Long", cmd.Long, "domain/<name>/<name>.go", "--field", "--relation", "--table", "--adapter", "// hex:models")
	mustContain(t, "Example", cmd.Example, "hex make model")

	for _, name := range []string{"field", "relation", "table", "adapter", "dialect", "migration", "dry-run", "force", "format"} {
		if cmd.Flags().Lookup(name) == nil {
			t.Errorf("missing --%s flag", name)
		}
	}

	if flag := cmd.Flags().Lookup("migration"); flag == nil || flag.DefValue != "true" {
		t.Errorf("--migration default = %v, want true", flag)
	}
}

// runGo runs the go tool in dir with the module proxy disabled so generated
// project compilation stays hermetic. Use it for build and test steps after
// module resolution is complete.
func runGo(t *testing.T, dir string, args ...string) string {
	t.Helper()

	return runGoWithEnv(t, dir, []string{"GOPROXY=off", "GOFLAGS=-mod=mod"}, args...)
}

// runGoOnline runs the go tool in dir with normal module resolution while
// keeping workspace mode off, so commands like go mod tidy can reach the
// configured proxy when the local module cache lacks transitive go.mod files.
// It preserves the caller's GOPROXY.
func runGoOnline(t *testing.T, dir string, args ...string) string {
	t.Helper()

	return runGoWithEnv(t, dir, []string{"GOWORK=off", "GOFLAGS=-mod=mod"}, args...)
}

// runGoWithEnv runs the go tool in dir with extraEnv appended to the current
// process environment and returns its combined output.
func runGoWithEnv(t *testing.T, dir string, extraEnv []string, args ...string) string {
	t.Helper()

	cmd := exec.Command("go", args...) //nolint:gosec // G204: test invokes the pinned go tool with fixed args
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), extraEnv...)

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go %v: %v\n%s", args, err, out)
	}

	return string(out)
}
