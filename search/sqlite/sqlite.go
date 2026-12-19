// Package sqlite is the hex/search driver backed by SQLite FTS5 via
// modernc.org/sqlite (already a hex dependency — no new module dep). It
// provides real BM25 ranking with per-field weights, snippet extraction,
// optional porter stemming, and persistence to a file (or ":memory:"
// for ephemeral indexes).
package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"

	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver

	"github.com/doug-martin/goqu/v9"
	// Register the goqu SQLite query dialect.
	_ "github.com/doug-martin/goqu/v9/dialect/sqlite3"
	"github.com/jordanbrauer/hex/search"
)

func init() {
	search.Register("sqlite", func(cfg search.Config) (search.Opener, error) {
		path := cfg.Path
		if path == "" {
			path = ":memory:"
		}

		return &opener{path: path}, nil
	})
}

// fieldName restricts schema field names to safe FTS5 column names.
var fieldName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

type opener struct {
	path string
}

// Open creates (or reopens) the FTS5 table for the schema. Reopening a
// persistent index with a different schema is an error — the contract
// fixes a schema at Open, so changing fields means a new index.
func (o *opener) Open(ctx context.Context, schema search.Schema) (search.Index, error) {
	if len(schema.Fields) == 0 {
		return nil, fmt.Errorf("search/sqlite: schema needs at least one field")
	}

	weights := make([]float64, 0, len(schema.Fields))
	cols := make([]string, 0, len(schema.Fields))

	for _, f := range schema.Fields {
		if !fieldName.MatchString(f.Name) {
			return nil, fmt.Errorf("search/sqlite: field name %q must be letters, digits, and underscore", f.Name)
		}

		w := f.Weight
		if w == 0 {
			w = 1
		}

		weights = append(weights, w)
		cols = append(cols, f.Name)
	}

	db, err := sql.Open("sqlite", o.path)
	if err != nil {
		return nil, fmt.Errorf("search/sqlite: open %s: %w", o.path, err)
	}

	if o.path == ":memory:" {
		// Every pooled connection is a separate in-memory database;
		// pin the pool to one so the index survives between calls.
		db.SetMaxOpenConns(1)
	}

	ix := &index{
		db:      db,
		qb:      goqu.Dialect("sqlite3"),
		cols:    cols,
		weights: weights,
		strict:  schema.Strict,
	}

	if err := ix.ensureTable(ctx, schema.Stem); err != nil {
		_ = db.Close()

		return nil, err
	}

	return ix, nil
}

type index struct {
	db      *sql.DB
	qb      goqu.DialectWrapper
	cols    []string // schema field names, in order
	weights []float64
	strict  bool
}

// ensureTable creates the FTS5 virtual table, or verifies an existing
// one matches the schema.
func (ix *index) ensureTable(ctx context.Context, stem bool) error {
	tokenizer := ""
	if stem {
		tokenizer = ", tokenize='porter'" //nolint:gosec // G101: an FTS5 tokenizer name, not a credential
	}

	defs := append([]string{"id UNINDEXED"}, ix.cols...)
	stmt := fmt.Sprintf("CREATE VIRTUAL TABLE IF NOT EXISTS docs USING fts5(%s%s)", strings.Join(defs, ", "), tokenizer)

	if _, err := ix.db.ExecContext(ctx, stmt); err != nil {
		return fmt.Errorf("search/sqlite: create index table: %w", err)
	}

	// IF NOT EXISTS hides a schema mismatch on reopen; check columns.
	inspectSQL, inspectArgs, err := ix.qb.From(goqu.L("pragma_table_info('docs')")).
		Select("name").
		Prepared(true).
		ToSQL()
	if err != nil {
		return fmt.Errorf("search/sqlite: inspect index table: %w", err)
	}

	rows, err := ix.db.QueryContext(ctx, inspectSQL, inspectArgs...)
	if err != nil {
		return fmt.Errorf("search/sqlite: inspect index table: %w", err)
	}

	defer func() { _ = rows.Close() }()

	var have []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return fmt.Errorf("search/sqlite: inspect index table: %w", err)
		}

		have = append(have, name)
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("search/sqlite: inspect index table: %w", err)
	}

	want := append([]string{"id"}, ix.cols...)
	if strings.Join(have, ",") != strings.Join(want, ",") {
		return fmt.Errorf("search/sqlite: existing index has fields %v, schema wants %v — a schema change needs a new index", have[1:], want[1:])
	}

	return nil
}

func (ix *index) Add(ctx context.Context, docs ...search.Document) error {
	return ix.write(ctx, docs, false)
}

func (ix *index) Update(ctx context.Context, docs ...search.Document) error {
	return ix.write(ctx, docs, true)
}

// write inserts (or, for replace, delete-then-inserts) documents in one
// transaction.
//
//nolint:gocognit // transactional write handles validation, replace checks, and index inserts together.
func (ix *index) write(ctx context.Context, docs []search.Document, replace bool) error {
	tx, err := ix.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("search/sqlite: begin: %w", err)
	}

	defer tx.Rollback() //nolint:errcheck // no-op after Commit

	insertCols := make([]any, 0, len(ix.cols)+1)
	insertCols = append(insertCols, "id")
	for _, col := range ix.cols {
		insertCols = append(insertCols, col)
	}

	for _, d := range docs {
		if err := ix.validate(d); err != nil {
			return err
		}

		checkSQL, checkArgs, err := ix.qb.From("docs").
			Select(goqu.L("count(*)")).
			Where(goqu.Ex{"id": d.ID}).
			Prepared(true).
			ToSQL()
		if err != nil {
			return fmt.Errorf("search/sqlite: build check %q: %w", d.ID, err)
		}

		var exists int
		if err := tx.QueryRowContext(ctx, checkSQL, checkArgs...).Scan(&exists); err != nil {
			return fmt.Errorf("search/sqlite: check %q: %w", d.ID, err)
		}

		if exists > 0 && !replace {
			return fmt.Errorf("search/sqlite: duplicate document ID %q (use Update)", d.ID)
		}

		if exists > 0 {
			deleteSQL, deleteArgs, err := ix.qb.Delete("docs").
				Where(goqu.Ex{"id": d.ID}).
				Prepared(true).
				ToSQL()
			if err != nil {
				return fmt.Errorf("search/sqlite: build replace %q: %w", d.ID, err)
			}

			if _, err := tx.ExecContext(ctx, deleteSQL, deleteArgs...); err != nil {
				return fmt.Errorf("search/sqlite: replace %q: %w", d.ID, err)
			}
		}

		vals := make([]any, 0, len(ix.cols)+1)
		vals = append(vals, d.ID)
		for _, col := range ix.cols {
			vals = append(vals, d.Fields[col]) // absent fields index as empty
		}

		insertSQL, insertArgs, err := ix.qb.Insert("docs").
			Cols(insertCols...).
			Vals(vals).
			Prepared(true).
			ToSQL()
		if err != nil {
			return fmt.Errorf("search/sqlite: build index %q: %w", d.ID, err)
		}

		if _, err := tx.ExecContext(ctx, insertSQL, insertArgs...); err != nil {
			return fmt.Errorf("search/sqlite: index %q: %w", d.ID, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("search/sqlite: commit: %w", err)
	}

	return nil
}

func (ix *index) Delete(ctx context.Context, ids ...string) error {
	if len(ids) == 0 {
		return nil
	}

	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}

	deleteSQL, deleteArgs, err := ix.qb.Delete("docs").
		Where(goqu.C("id").In(args...)).
		Prepared(true).
		ToSQL()
	if err != nil {
		return fmt.Errorf("search/sqlite: build delete: %w", err)
	}

	if _, err := ix.db.ExecContext(ctx, deleteSQL, deleteArgs...); err != nil {
		return fmt.Errorf("search/sqlite: delete: %w", err)
	}

	return nil
}

func (ix *index) Search(ctx context.Context, q search.Query) (*search.Results, error) {
	match, err := ix.matchExpr(q)
	if err != nil {
		return nil, err
	}

	if match == "" {
		return &search.Results{}, nil
	}

	limit := q.Limit
	if limit <= 0 {
		limit = 10
	}

	// bm25() wants one weight per column, in column order; the id
	// column is UNINDEXED and gets 0. Lower bm25 = better, so the
	// exposed Score is negated (higher = better, per the contract).
	bm := append([]string{"0"}, floatStrings(ix.weights)...)

	bmExpr := strings.Join(bm, ", ")
	searchSQL, searchArgs, err := ix.qb.From("docs").
		Select(
			"id",
			goqu.L("bm25(docs, "+bmExpr+")").As("rank"),
			goqu.L("snippet(docs, -1, '<mark>', '</mark>', '…', 24)").As("snip"),
		).
		Where(goqu.L("docs MATCH ?", match)).
		Order(goqu.L("rank").Asc()).
		Limit(uint(limit)).
		Offset(uint(q.Offset)).
		Prepared(true).
		ToSQL()
	if err != nil {
		return nil, fmt.Errorf("search/sqlite: build query: %w", err)
	}

	rows, err := ix.db.QueryContext(ctx, searchSQL, searchArgs...)
	if err != nil {
		return nil, fmt.Errorf("search/sqlite: query: %w", err)
	}

	defer func() { _ = rows.Close() }()

	hits := []search.Hit{}

	for rows.Next() {
		var h search.Hit
		var rank float64

		if err := rows.Scan(&h.ID, &rank, &h.Snippet); err != nil {
			return nil, fmt.Errorf("search/sqlite: scan: %w", err)
		}

		h.Score = -rank
		hits = append(hits, h)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("search/sqlite: rows: %w", err)
	}

	countSQL, countArgs, err := ix.qb.From("docs").
		Select(goqu.L("count(*)")).
		Where(goqu.L("docs MATCH ?", match)).
		Prepared(true).
		ToSQL()
	if err != nil {
		return nil, fmt.Errorf("search/sqlite: build count: %w", err)
	}

	var total int
	if err := ix.db.QueryRowContext(ctx, countSQL, countArgs...).Scan(&total); err != nil {
		return nil, fmt.Errorf("search/sqlite: count: %w", err)
	}

	return &search.Results{Total: total, Hits: hits}, nil
}

func (ix *index) Close() error { return ix.db.Close() }

// validate enforces Strict schemas and non-empty IDs.
func (ix *index) validate(d search.Document) error {
	if d.ID == "" {
		return fmt.Errorf("search/sqlite: document ID is required")
	}

	if ix.strict {
		known := make(map[string]bool, len(ix.cols))
		for _, col := range ix.cols {
			known[col] = true
		}

		for name := range d.Fields {
			if !known[name] {
				return fmt.Errorf("search/sqlite: document %q has field %q outside the strict schema", d.ID, name)
			}
		}
	}

	return nil
}

// matchExpr builds the FTS5 MATCH expression for a query. Every term is
// quoted so user input can never inject FTS5 syntax.
func (ix *index) matchExpr(q search.Query) (string, error) {
	if q.Raw != "" {
		return q.Raw, nil
	}

	terms := strings.Fields(q.Text)
	if len(terms) == 0 {
		return "", nil
	}

	quoted := make([]string, len(terms))
	for i, t := range terms {
		quoted[i] = `"` + strings.ReplaceAll(t, `"`, `""`) + `"`
	}

	var expr string

	switch q.Mode {
	case search.ModePhrase:
		expr = `"` + strings.ReplaceAll(strings.Join(terms, " "), `"`, `""`) + `"`
	case search.ModeAny:
		expr = strings.Join(quoted, " OR ")
	default: // ModeAll
		expr = strings.Join(quoted, " AND ")
	}

	if len(q.Fields) > 0 {
		for _, f := range q.Fields {
			if !fieldName.MatchString(f) {
				return "", fmt.Errorf("search/sqlite: invalid field name %q in query", f)
			}
		}

		expr = fmt.Sprintf("{%s} : (%s)", strings.Join(q.Fields, " "), expr)
	}

	return expr, nil
}

func floatStrings(ws []float64) []string {
	out := make([]string, len(ws))
	for i, w := range ws {
		out[i] = fmt.Sprintf("%g", w)
	}

	return out
}
