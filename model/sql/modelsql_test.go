package modelsql_test

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/sql"
)

//go:embed testdata
var fixtureFS embed.FS

func fixture(t *testing.T, name string) string {
	t.Helper()

	data, err := fs.ReadFile(fixtureFS, "testdata/"+name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}

	return string(data)
}

type Owner struct {
	ID   string `model:"primary" db:"id"`
	Name string `db:"name"`
}

type Audit struct {
	CreatedAt time.Time `db:"created_at"`
}

type Record struct {
	Audit
	ID       string  `model:"primary" db:"id"`
	Name     string  `db:"display_name"`
	Score    int     `db:"score"`
	Status   string  `db:"status"`
	Note     *string `db:"note"`
	OwnerID  string  `db:"owner_id"`
	Hidden   string  `db:"-"`
	Computed string  `model:"transient" db:"computed"`
	Owner    *Owner  `model:"belongs_to=owner_id"`
}

type PointerRecord struct {
	*Audit
	ID      string  `model:"primary" db:"id"`
	Name    string  `db:"display_name"`
	Score   int     `db:"score"`
	Status  string  `db:"status"`
	Note    *string `db:"note"`
	OwnerID string  `db:"owner_id"`
}

type badModel struct {
	ID string
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func openSQLite(t *testing.T) *sql.DB {
	t.Helper()

	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}

	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })

	for _, name := range []string{"records.sql", "custom_records.sql", "relations.sql"} {
		if _, err := conn.Exec(fixture(t, name)); err != nil {
			t.Fatalf("apply fixture %s: %v", name, err)
		}
	}

	return conn
}

func stringPtr(value string) *string {
	return &value
}

func standardRecords() []Record {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	return []Record{
		{Audit: Audit{CreatedAt: base}, ID: "r1", Name: "Ada", Score: 10, Status: "draft", OwnerID: "o1"},
		{
			Audit:   Audit{CreatedAt: base.Add(time.Hour)},
			ID:      "r2",
			Name:    "Grace",
			Score:   20,
			Status:  "published",
			Note:    stringPtr("hi"),
			OwnerID: "o2",
		},
		{
			Audit:   Audit{CreatedAt: base.Add(2 * time.Hour)},
			ID:      "r3",
			Name:    "Linus",
			Score:   30,
			Status:  "draft",
			Note:    stringPtr("yo"),
			OwnerID: "o1",
		},
		{Audit: Audit{CreatedAt: base.Add(3 * time.Hour)}, ID: "r4", Name: "Ada", Score: 5, Status: "archived", OwnerID: "o2"},
		{
			Audit:   Audit{CreatedAt: base.Add(4 * time.Hour)},
			ID:      "r5",
			Name:    "Ken",
			Score:   40,
			Status:  "published",
			Note:    stringPtr("x"),
			OwnerID: "o1",
		},
	}
}

func seedRecords(t *testing.T, conn execer, table string, records []Record) {
	t.Helper()

	query := fmt.Sprintf(
		"INSERT INTO %s (id, display_name, score, status, note, owner_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		table,
	)

	for _, record := range records {
		var note any
		if record.Note != nil {
			note = *record.Note
		}

		if _, err := conn.ExecContext(context.Background(), query,
			record.ID, record.Name, record.Score, record.Status, note, record.OwnerID, record.CreatedAt); err != nil {
			t.Fatalf("seed %s record %s: %v", table, record.ID, err)
		}
	}
}

func mustBuilder(t *testing.T, conn *sql.DB, opts modelsql.Options) *modelsql.Builder[Record] {
	t.Helper()

	builder, err := modelsql.New[Record](conn, opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	return builder
}

func mustGet(t *testing.T, query model.Query[Record]) []Record {
	t.Helper()

	records, err := query.Get()
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	return records
}

func recordIDs(records []Record) []string {
	ids := make([]string, len(records))
	for i, record := range records {
		ids[i] = record.ID
	}

	return ids
}

func assertIDs(t *testing.T, records []Record, want []string) {
	t.Helper()

	got := recordIDs(records)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ids = %v, want %v", got, want)
	}
}

func assertCode(t *testing.T, err error, want errors.Code, contains string) {
	t.Helper()

	if err == nil {
		t.Fatalf("error = nil, want %s", want)
	}

	if got := errors.CodeOf(err); got != want {
		t.Errorf("error code = %q, want %q (err: %v)", got, want, err)
	}

	if !strings.Contains(err.Error(), contains) {
		t.Errorf("error = %v, want message containing %q", err, contains)
	}
}

func TestNew_validatesConfigurationAndMapsTable(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want modelsql.Dialect
	}{
		{raw: "", want: modelsql.SQLite},
		{raw: " SQLite ", want: modelsql.SQLite},
		{raw: "postgres", want: modelsql.Postgres},
		{raw: "POSTGRES", want: modelsql.Postgres},
	} {
		got, err := modelsql.ParseDialect(tc.raw)
		if err != nil {
			t.Errorf("ParseDialect(%q) error = %v", tc.raw, err)
		}
		if got != tc.want {
			t.Errorf("ParseDialect(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	if _, err := modelsql.ParseDialect("mysql"); err == nil {
		t.Error("ParseDialect(mysql) error = nil, want unsupported dialect error")
	} else {
		assertCode(t, err, errors.CodeInvalidArgument, "unsupported dialect")
	}

	if _, err := modelsql.New[Record](nil, modelsql.Options{}); err == nil {
		t.Error("New(nil db) error = nil, want error")
	} else {
		assertCode(t, err, errors.CodeInvalidArgument, "database is required")
	}

	conn := openSQLite(t)

	if _, err := modelsql.New[Record](conn, modelsql.Options{Dialect: "mysql"}); err == nil {
		t.Error("New(mysql) error = nil, want error")
	} else {
		assertCode(t, err, errors.CodeInvalidArgument, "unsupported dialect")
	}

	if _, err := modelsql.New[Record](conn, modelsql.Options{Table: "Bad-Table"}); err == nil {
		t.Error("New(bad table) error = nil, want error")
	} else {
		assertCode(t, err, errors.CodeInvalidArgument, "invalid table override")
	}

	if _, err := modelsql.New[badModel](conn, modelsql.Options{}); err == nil {
		t.Error("New(invalid model) error = nil, want schema error")
	} else {
		assertCode(t, err, errors.CodeInvalidArgument, "model schema")
	}

	seedRecords(t, conn, "custom_records", standardRecords()[:1])

	custom := mustBuilder(t, conn, modelsql.Options{Table: "custom_records"})

	count, err := custom.Query(context.Background()).Count()
	if err != nil {
		t.Fatalf("custom Count: %v", err)
	}
	if count != 1 {
		t.Errorf("custom Count = %d, want 1", count)
	}

	record, err := custom.Query(context.Background()).WhereEq("name", "Ada").First()
	if err != nil {
		t.Fatalf("custom First: %v", err)
	}
	if record.ID != "r1" {
		t.Errorf("custom First ID = %q, want r1", record.ID)
	}
}

func TestQuery_mapsSchemaToTaggedColumnsAndScansRows(t *testing.T) {
	conn := openSQLite(t)
	seedRecords(t, conn, "records", standardRecords())
	builder := mustBuilder(t, conn, modelsql.Options{Dialect: modelsql.SQLite})

	records := mustGet(t, builder.Query(context.Background()).
		WhereEq("name", "Ada").
		OrderBy("id"))
	assertIDs(t, records, []string{"r1", "r4"})

	first, err := builder.Query(context.Background()).WhereEq("id", "r2").First()
	if err != nil {
		t.Fatalf("First: %v", err)
	}
	if first.Name != "Grace" || first.Score != 20 || first.Status != "published" {
		t.Errorf("First = %+v, want Grace/20/published", first)
	}
	if first.Note == nil || *first.Note != "hi" {
		t.Errorf("First.Note = %v, want hi", first.Note)
	}
	if first.Hidden != "" || first.Computed != "" {
		t.Errorf("unmapped fields = Hidden %q Computed %q, want empty", first.Hidden, first.Computed)
	}
	if first.CreatedAt.IsZero() || first.CreatedAt.Year() != 2026 {
		t.Errorf("First.CreatedAt = %v, want 2026 timestamp", first.CreatedAt)
	}

	pointerBuilder, err := modelsql.New[PointerRecord](conn, modelsql.Options{Table: "records"})
	if err != nil {
		t.Fatalf("New[PointerRecord]: %v", err)
	}

	pointerRecords, err := pointerBuilder.Query(context.Background()).
		WhereEq("id", "r1").
		Get()
	if err != nil {
		t.Fatalf("PointerRecord Get: %v", err)
	}
	if len(pointerRecords) != 1 {
		t.Fatalf("PointerRecord len = %d, want 1", len(pointerRecords))
	}
	if pointerRecords[0].Audit == nil {
		t.Fatal("PointerRecord embedded pointer Audit was not allocated")
	}
	if pointerRecords[0].CreatedAt.IsZero() {
		t.Error("PointerRecord.CreatedAt is zero")
	}
}

func TestQuery_filtersAndSortingOnSupportedDialects(t *testing.T) {
	for _, dialect := range []modelsql.Dialect{modelsql.SQLite, modelsql.Postgres} {
		t.Run(string(dialect), func(t *testing.T) {
			conn := openSQLite(t)
			seedRecords(t, conn, "records", standardRecords())
			builder := mustBuilder(t, conn, modelsql.Options{Dialect: dialect})

			filterCases := []struct {
				name  string
				build func(model.Query[Record]) model.Query[Record]
				want  []string
			}{
				{"WhereEq", func(q model.Query[Record]) model.Query[Record] { return q.WhereEq("name", "Ada") }, []string{"r1", "r4"}},
				{"WhereNe", func(q model.Query[Record]) model.Query[Record] { return q.WhereNe("status", "draft") }, []string{"r2", "r4", "r5"}},
				{"WhereGt", func(q model.Query[Record]) model.Query[Record] { return q.WhereGt("score", 20) }, []string{"r3", "r5"}},
				{"WhereGe", func(q model.Query[Record]) model.Query[Record] { return q.WhereGe("score", 20) }, []string{"r2", "r3", "r5"}},
				{"WhereLt", func(q model.Query[Record]) model.Query[Record] { return q.WhereLt("score", 20) }, []string{"r1", "r4"}},
				{"WhereLe", func(q model.Query[Record]) model.Query[Record] { return q.WhereLe("score", 20) }, []string{"r1", "r2", "r4"}},
				{"WhereIn", func(q model.Query[Record]) model.Query[Record] {
					return q.WhereIn("status", "draft", "published")
				}, []string{"r1", "r2", "r3", "r5"}},
				{"WhereIn empty", func(q model.Query[Record]) model.Query[Record] { return q.WhereIn("status") }, []string{}},
				{"WhereNotNull", func(q model.Query[Record]) model.Query[Record] { return q.WhereNotNull("note") }, []string{"r2", "r3", "r5"}},
				{"WhereNull", func(q model.Query[Record]) model.Query[Record] { return q.WhereNull("note") }, []string{"r1", "r4"}},
				{"combined", func(q model.Query[Record]) model.Query[Record] {
					return q.WhereGt("score", 5).WhereLt("score", 30)
				}, []string{"r1", "r2"}},
			}

			for _, tc := range filterCases {
				t.Run(tc.name, func(t *testing.T) {
					query := tc.build(builder.Query(context.Background())).OrderBy("id")
					assertIDs(t, mustGet(t, query), tc.want)
				})
			}

			sortCases := []struct {
				name  string
				build func(model.Query[Record]) model.Query[Record]
				want  []string
			}{
				{"OrderBy", func(q model.Query[Record]) model.Query[Record] { return q.OrderBy("score") }, []string{"r4", "r1", "r2", "r3", "r5"}},
				{"OrderByDesc", func(q model.Query[Record]) model.Query[Record] { return q.OrderByDesc("score") }, []string{"r5", "r3", "r2", "r1", "r4"}},
				{"Latest default", func(q model.Query[Record]) model.Query[Record] { return q.Latest() }, []string{"r5", "r4", "r3", "r2", "r1"}},
				{"Latest column", func(q model.Query[Record]) model.Query[Record] { return q.Latest("score") }, []string{"r5", "r3", "r2", "r1", "r4"}},
				{"multiple orders", func(q model.Query[Record]) model.Query[Record] {
					return q.OrderBy("name").OrderByDesc("id")
				}, []string{"r4", "r1", "r2", "r5", "r3"}},
			}

			for _, tc := range sortCases {
				t.Run(tc.name, func(t *testing.T) {
					assertIDs(t, mustGet(t, tc.build(builder.Query(context.Background()))), tc.want)
				})
			}
		})
	}
}

func TestQuery_limitOffsetAndFirstOnSupportedDialects(t *testing.T) {
	for _, dialect := range []modelsql.Dialect{modelsql.SQLite, modelsql.Postgres} {
		t.Run(string(dialect), func(t *testing.T) {
			conn := openSQLite(t)
			seedRecords(t, conn, "records", standardRecords())
			builder := mustBuilder(t, conn, modelsql.Options{Dialect: dialect})

			assertIDs(t, mustGet(t, builder.Query(context.Background()).OrderBy("id").Limit(2)), []string{"r1", "r2"})
			assertIDs(t, mustGet(t, builder.Query(context.Background()).OrderBy("id").Offset(3).Limit(2)), []string{"r4", "r5"})
			assertIDs(t, mustGet(t, builder.Query(context.Background()).OrderBy("id").Offset(10)), []string{})
			assertIDs(t, mustGet(t, builder.Query(context.Background()).OrderBy("id").Limit(0)), []string{})

			first, err := builder.Query(context.Background()).OrderByDesc("score").First()
			if err != nil {
				t.Fatalf("First: %v", err)
			}
			if first.ID != "r5" {
				t.Errorf("First ID = %q, want r5", first.ID)
			}

			offsetFirst, err := builder.Query(context.Background()).OrderByDesc("score").Offset(1).First()
			if err != nil {
				t.Fatalf("offset First: %v", err)
			}
			if offsetFirst.ID != "r3" {
				t.Errorf("offset First ID = %q, want r3", offsetFirst.ID)
			}

			_, err = builder.Query(context.Background()).WhereEq("id", "missing").First()
			assertCode(t, err, errors.CodeNotFound, "no matching row")
		})
	}
}

type paginateCase struct {
	name       string
	query      func(*modelsql.Builder[Record]) model.Query[Record]
	limit      int
	offset     int
	wantIDs    []string
	wantTotal  int
	wantLimit  int
	wantOffset int
}

func TestQuery_paginateUsesSQLTotalAndNormalizesPage(t *testing.T) {
	for _, dialect := range []modelsql.Dialect{modelsql.SQLite, modelsql.Postgres} {
		t.Run(string(dialect), func(t *testing.T) {
			conn := openSQLite(t)
			seedRecords(t, conn, "records", standardRecords())
			builder := mustBuilder(t, conn, modelsql.Options{Dialect: dialect})

			assertPaginateCases(t, builder)
			assertCountCases(t, builder)
		})
	}
}

func assertPaginateCases(t *testing.T, builder *modelsql.Builder[Record]) {
	t.Helper()

	ordered := func(b *modelsql.Builder[Record]) model.Query[Record] {
		return b.Query(context.Background()).OrderBy("id")
	}

	cases := []paginateCase{
		{
			name:       "first page",
			query:      ordered,
			limit:      2,
			offset:     0,
			wantIDs:    []string{"r1", "r2"},
			wantTotal:  5,
			wantLimit:  2,
			wantOffset: 0,
		},
		{
			name:       "second page",
			query:      ordered,
			limit:      2,
			offset:     2,
			wantIDs:    []string{"r3", "r4"},
			wantTotal:  5,
			wantLimit:  2,
			wantOffset: 2,
		},
		{
			name: "filtered",
			query: func(b *modelsql.Builder[Record]) model.Query[Record] {
				return b.Query(context.Background()).WhereEq("status", "draft").OrderBy("id")
			},
			limit:      1,
			offset:     0,
			wantIDs:    []string{"r1"},
			wantTotal:  2,
			wantLimit:  1,
			wantOffset: 0,
		},
		{
			name:       "defaults",
			query:      ordered,
			limit:      0,
			offset:     0,
			wantIDs:    []string{"r1", "r2", "r3", "r4", "r5"},
			wantTotal:  5,
			wantLimit:  model.DefaultPageLimit,
			wantOffset: 0,
		},
		{
			name:       "clamped",
			query:      ordered,
			limit:      500,
			offset:     -3,
			wantIDs:    []string{"r1", "r2", "r3", "r4", "r5"},
			wantTotal:  5,
			wantLimit:  model.MaxPageLimit,
			wantOffset: 0,
		},
		{
			name:       "beyond last page",
			query:      ordered,
			limit:      2,
			offset:     10,
			wantIDs:    []string{},
			wantTotal:  5,
			wantLimit:  2,
			wantOffset: 10,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			page, err := tc.query(builder).Paginate(tc.limit, tc.offset)
			if err != nil {
				t.Fatalf("Paginate: %v", err)
			}

			assertIDs(t, page.Items, tc.wantIDs)
			if page.Items == nil {
				t.Error("Items = nil, want empty slice")
			}
			if page.Total != tc.wantTotal || page.Limit != tc.wantLimit || page.Offset != tc.wantOffset {
				t.Errorf("page metadata = total %d limit %d offset %d, want %d/%d/%d",
					page.Total, page.Limit, page.Offset, tc.wantTotal, tc.wantLimit, tc.wantOffset)
			}
		})
	}
}

func assertCountCases(t *testing.T, builder *modelsql.Builder[Record]) {
	t.Helper()

	cases := []struct {
		name  string
		build func(model.Query[Record]) model.Query[Record]
		want  int
	}{
		{"all", func(q model.Query[Record]) model.Query[Record] { return q }, 5},
		{"filtered", func(q model.Query[Record]) model.Query[Record] { return q.WhereEq("status", "draft") }, 2},
	}

	for _, tc := range cases {
		t.Run("Count "+tc.name, func(t *testing.T) {
			count, err := tc.build(builder.Query(context.Background())).Count()
			if err != nil {
				t.Fatalf("Count: %v", err)
			}
			if count != tc.want {
				t.Errorf("Count = %d, want %d", count, tc.want)
			}
		})
	}
}

func TestQuery_validationErrorsFailAtTerminals(t *testing.T) {
	conn := openSQLite(t)
	builder := mustBuilder(t, conn, modelsql.Options{Dialect: modelsql.SQLite})

	terminals := []struct {
		name string
		run  func(model.Query[Record]) error
	}{
		{"Get", func(q model.Query[Record]) error { _, err := q.Get(); return err }},
		{"First", func(q model.Query[Record]) error { _, err := q.First(); return err }},
		{"Paginate", func(q model.Query[Record]) error { _, err := q.Paginate(10, 0); return err }},
		{"Count", func(q model.Query[Record]) error { _, err := q.Count(); return err }},
	}

	cases := []struct {
		name  string
		build func(model.Query[Record]) model.Query[Record]
		code  errors.Code
		want  string
	}{
		{"unknown filter column", func(q model.Query[Record]) model.Query[Record] {
			return q.WhereEq("missing", 1)
		}, errors.CodeInvalidArgument, "unknown query column"},
		{"transient filter column", func(q model.Query[Record]) model.Query[Record] {
			return q.WhereEq("computed", "x")
		}, errors.CodeInvalidArgument, "is not persisted"},
		{"relation used as column", func(q model.Query[Record]) model.Query[Record] {
			return q.WhereEq("owner", "o1")
		}, errors.CodeInvalidArgument, "is not persisted"},
		{"unmapped db column", func(q model.Query[Record]) model.Query[Record] {
			return q.WhereEq("hidden", "x")
		}, errors.CodeInvalidArgument, "has no db mapping"},
		{"unknown order column", func(q model.Query[Record]) model.Query[Record] {
			return q.OrderBy("missing")
		}, errors.CodeInvalidArgument, "unknown query column"},
		{"unknown order desc column", func(q model.Query[Record]) model.Query[Record] {
			return q.OrderByDesc("missing")
		}, errors.CodeInvalidArgument, "unknown query column"},
		{"unknown latest column", func(q model.Query[Record]) model.Query[Record] {
			return q.Latest("missing")
		}, errors.CodeInvalidArgument, "unknown query column"},
		{"unknown include", func(q model.Query[Record]) model.Query[Record] {
			return q.With("missing")
		}, errors.CodeInvalidArgument, "is not declared"},
		{"malformed include", func(q model.Query[Record]) model.Query[Record] {
			return q.With("owner.")
		}, errors.CodeInvalidArgument, "malformed relation include path"},
		{"mixed include", func(q model.Query[Record]) model.Query[Record] {
			return q.With("owner", "missing")
		}, errors.CodeInvalidArgument, "is not declared"},
		{"non-relation include", func(q model.Query[Record]) model.Query[Record] {
			return q.With("owner.name")
		}, errors.CodeInvalidArgument, "is not a relation"},
		{"transient include", func(q model.Query[Record]) model.Query[Record] {
			return q.With("computed")
		}, errors.CodeInvalidArgument, "is not a relation"},
		{"negative limit", func(q model.Query[Record]) model.Query[Record] {
			return q.Limit(-1)
		}, errors.CodeInvalidArgument, "must not be negative"},
		{"negative offset", func(q model.Query[Record]) model.Query[Record] {
			return q.Offset(-1)
		}, errors.CodeInvalidArgument, "must not be negative"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			query := tc.build(builder.Query(context.Background()))

			for _, terminal := range terminals {
				t.Run(terminal.name, func(t *testing.T) {
					assertCode(t, terminal.run(query), tc.code, tc.want)
				})
			}
		})
	}
}

type txRepository struct {
	db *sql.DB
}

func (r *txRepository) Begin(ctx context.Context) (context.Context, model.Transaction, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}

	return ctx, modelsql.NewTx(tx), nil
}

func TestQuery_joinsActiveSQLTransaction(t *testing.T) {
	conn := openSQLite(t)
	seedRecords(t, conn, "records", standardRecords()[:1])
	builder := mustBuilder(t, conn, modelsql.Options{Dialect: modelsql.SQLite})
	repo := &txRepository{db: conn}

	sentinel := errors.New(errors.CodeConflict, "rollback the transaction")
	err := model.RunInTransaction(context.Background(), repo, func(txCtx context.Context) error {
		active, ok := model.TransactionFromContext(txCtx)
		if !ok {
			t.Fatal("transaction missing from context")
		}

		sqlTx, ok := active.(modelsql.Transaction)
		if !ok {
			t.Fatalf("active transaction type = %T, want modelsql.Transaction", active)
		}

		seedRecords(t, sqlTx.SQLTx(), "records", standardRecords()[1:2])

		count, err := builder.Query(txCtx).Count()
		if err != nil {
			return err
		}
		if count != 2 {
			t.Errorf("in-transaction Count = %d, want 2 (committed row plus uncommitted row)", count)
		}

		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("RunInTransaction error = %v, want sentinel", err)
	}

	count, err := builder.Query(context.Background()).Count()
	if err != nil {
		t.Fatalf("post-rollback Count: %v", err)
	}
	if count != 1 {
		t.Errorf("post-rollback Count = %d, want 1", count)
	}

	err = model.RunInTransaction(context.Background(), repo, func(txCtx context.Context) error {
		active, ok := model.TransactionFromContext(txCtx)
		if !ok {
			t.Fatal("transaction missing from context")
		}

		sqlTx, ok := active.(modelsql.Transaction)
		if !ok {
			t.Fatalf("active transaction type = %T, want modelsql.Transaction", active)
		}

		seedRecords(t, sqlTx.SQLTx(), "records", standardRecords()[1:2])

		count, err := builder.Query(txCtx).Count()
		if err != nil {
			return err
		}
		if count != 2 {
			t.Errorf("in-transaction Count = %d, want 2", count)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("committing RunInTransaction: %v", err)
	}

	count, err = builder.Query(context.Background()).Count()
	if err != nil {
		t.Fatalf("post-commit Count: %v", err)
	}
	if count != 2 {
		t.Errorf("post-commit Count = %d, want 2", count)
	}
}

type plainTransaction struct{}

func (plainTransaction) Commit(context.Context) error   { return nil }
func (plainTransaction) Rollback(context.Context) error { return nil }

type plainRepository struct{}

func (plainRepository) Begin(ctx context.Context) (context.Context, model.Transaction, error) {
	return ctx, plainTransaction{}, nil
}

func TestQuery_rejectsNonSQLTransactionInContext(t *testing.T) {
	rec := &recording{total: 1}
	conn := recordingDB(rec)
	t.Cleanup(func() { _ = conn.Close() })

	builder := mustBuilder(t, conn, modelsql.Options{Dialect: modelsql.SQLite})

	err := model.RunInTransaction(context.Background(), plainRepository{}, func(txCtx context.Context) error {
		_, err := builder.Query(txCtx).Count()
		return err
	})

	assertCode(t, err, errors.CodeInvalidArgument, "not SQL-backed")

	if queries := rec.take(); len(queries) != 0 {
		t.Errorf("executed %d queries despite non-SQL transaction, want 0", len(queries))
	}
}

func postgresRecordingBuilder(t *testing.T, total int64) (*modelsql.Builder[Record], *recording) {
	t.Helper()

	rec := &recording{total: total}
	conn := recordingDB(rec)
	t.Cleanup(func() { _ = conn.Close() })

	builder, err := modelsql.New[Record](conn, modelsql.Options{Dialect: modelsql.Postgres})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	return builder, rec
}

func TestQuery_postgresDialectParameterizesSelectSQL(t *testing.T) {
	builder, rec := postgresRecordingBuilder(t, 7)

	_, err := builder.Query(context.Background()).
		WhereEq("name", "Ada").
		WhereGt("score", 10).
		OrderByDesc("score").
		OrderBy("id").
		Limit(5).
		Offset(2).
		Get()
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	queries := rec.take()
	if len(queries) != 1 {
		t.Fatalf("Get queries = %d, want 1", len(queries))
	}

	query := queries[0]
	for _, want := range []string{`"records"`, `"display_name"`, `$1`, `$2`, "ORDER BY", `"score" DESC`, `"id" ASC`, "LIMIT $3", "OFFSET $4"} {
		if !strings.Contains(query.sql, want) {
			t.Errorf("SQL %q does not contain %q", query.sql, want)
		}
	}
	if strings.Contains(query.sql, "Ada") {
		t.Errorf("SQL %q interpolated filter value instead of parameterizing it", query.sql)
	}
	if want := []any{"Ada", int64(10), int64(5), int64(2)}; !reflect.DeepEqual(query.args, want) {
		t.Errorf("Get args = %#v, want %#v", query.args, want)
	}
}

func TestQuery_postgresDialectPaginateIssuesCountAndSelect(t *testing.T) {
	builder, rec := postgresRecordingBuilder(t, 7)

	page, err := builder.Query(context.Background()).
		WhereEq("status", "draft").
		OrderBy("id").
		Paginate(200, -5)
	if err != nil {
		t.Fatalf("Paginate: %v", err)
	}
	if page.Total != 7 || page.Limit != model.MaxPageLimit || page.Offset != 0 {
		t.Errorf("page metadata = total %d limit %d offset %d, want 7/%d/0",
			page.Total, page.Limit, page.Offset, model.MaxPageLimit)
	}

	queries := rec.take()
	if len(queries) != 2 {
		t.Fatalf("Paginate queries = %d, want count and select", len(queries))
	}

	countSQL, selectSQL := splitCountAndSelect(queries)
	if countSQL == "" || selectSQL == "" {
		t.Fatalf("Paginate SQL = %#v, want one COUNT and one SELECT", queries)
	}
	if !strings.Contains(countSQL, `COUNT(*)`) || !strings.Contains(countSQL, `"status" = $1`) {
		t.Errorf("count SQL = %q, want COUNT(*) with status filter", countSQL)
	}
	if strings.Contains(countSQL, "LIMIT") || strings.Contains(countSQL, "OFFSET") {
		t.Errorf("count SQL = %q, must not include paging", countSQL)
	}
	if !strings.Contains(selectSQL, "LIMIT $2") || strings.Contains(selectSQL, "OFFSET") {
		t.Errorf("select SQL = %q, want parameterized LIMIT and no OFFSET for normalized offset 0", selectSQL)
	}
	for _, query := range queries {
		want := []any{"draft"}
		if query.sql == selectSQL {
			want = []any{"draft", int64(model.MaxPageLimit)}
		}
		if !reflect.DeepEqual(query.args, want) {
			t.Errorf("Paginate query args = %#v, want %#v", query.args, want)
		}
	}
}

func splitCountAndSelect(queries []recordedQuery) (string, string) {
	var countSQL, selectSQL string

	for _, query := range queries {
		if strings.Contains(query.sql, "COUNT(") {
			countSQL = query.sql
			continue
		}

		selectSQL = query.sql
	}

	return countSQL, selectSQL
}

func TestQuery_postgresDialectCountSQL(t *testing.T) {
	builder, rec := postgresRecordingBuilder(t, 7)

	count, err := builder.Query(context.Background()).
		WhereIn("status", "draft", "published").
		Count()
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if count != 7 {
		t.Errorf("Count = %d, want fake total 7", count)
	}

	queries := rec.take()
	if len(queries) != 1 {
		t.Fatalf("Count queries = %d, want 1", len(queries))
	}
	if !strings.Contains(queries[0].sql, `COUNT(*)`) || !strings.Contains(queries[0].sql, `"status" IN ($1, $2)`) {
		t.Errorf("Count SQL = %q, want COUNT(*) with parameterized IN", queries[0].sql)
	}
	if want := []any{"draft", "published"}; !reflect.DeepEqual(queries[0].args, want) {
		t.Errorf("Count args = %#v, want %#v", queries[0].args, want)
	}
}

func TestQuery_postgresDialectRejectsInvalidColumnBeforeSQL(t *testing.T) {
	builder, rec := postgresRecordingBuilder(t, 7)

	_, err := builder.Query(context.Background()).WhereEq("missing", 1).Count()
	assertCode(t, err, errors.CodeInvalidArgument, "unknown query column")

	if queries := rec.take(); len(queries) != 0 {
		t.Errorf("invalid column executed %d queries, want 0", len(queries))
	}
}

var (
	_ model.Querier[Record] = (*modelsql.Builder[Record])(nil)
	_ modelsql.Transaction  = (*modelsql.Tx)(nil)
	_ model.Transaction     = (*modelsql.Tx)(nil)
)
