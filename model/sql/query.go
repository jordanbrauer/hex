package modelsql

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/doug-martin/goqu/v9"
	"github.com/doug-martin/goqu/v9/exp"
	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
)

type filterKind int

const (
	filterEq filterKind = iota
	filterNe
	filterGt
	filterGe
	filterLt
	filterLe
	filterIn
	filterNotNull
	filterNull
)

type filter struct {
	kind   filterKind
	column string
	value  any
	values []any
}

type orderSpec struct {
	column     string
	descending bool
}

type query[T any] struct {
	builder   *Builder[T]
	ctx       context.Context
	filters   []filter
	orders    []orderSpec
	includes  []string
	limit     int
	hasLimit  bool
	offset    int
	hasOffset bool
}

func (q *query[T]) clone() *query[T] {
	next := *q
	next.filters = append([]filter(nil), q.filters...)
	next.orders = append([]orderSpec(nil), q.orders...)
	next.includes = append([]string(nil), q.includes...)

	return &next
}

func (q *query[T]) WhereEq(column string, value any) model.Query[T] {
	next := q.clone()
	next.filters = append(next.filters, filter{kind: filterEq, column: column, value: value})

	return next
}

func (q *query[T]) WhereNe(column string, value any) model.Query[T] {
	next := q.clone()
	next.filters = append(next.filters, filter{kind: filterNe, column: column, value: value})

	return next
}

func (q *query[T]) WhereGt(column string, value any) model.Query[T] {
	next := q.clone()
	next.filters = append(next.filters, filter{kind: filterGt, column: column, value: value})

	return next
}

func (q *query[T]) WhereGe(column string, value any) model.Query[T] {
	next := q.clone()
	next.filters = append(next.filters, filter{kind: filterGe, column: column, value: value})

	return next
}

func (q *query[T]) WhereLt(column string, value any) model.Query[T] {
	next := q.clone()
	next.filters = append(next.filters, filter{kind: filterLt, column: column, value: value})

	return next
}

func (q *query[T]) WhereLe(column string, value any) model.Query[T] {
	next := q.clone()
	next.filters = append(next.filters, filter{kind: filterLe, column: column, value: value})

	return next
}

func (q *query[T]) WhereIn(column string, values ...any) model.Query[T] {
	next := q.clone()
	next.filters = append(next.filters, filter{
		kind:   filterIn,
		column: column,
		values: append([]any(nil), values...),
	})

	return next
}

func (q *query[T]) WhereNotNull(column string) model.Query[T] {
	next := q.clone()
	next.filters = append(next.filters, filter{kind: filterNotNull, column: column})

	return next
}

func (q *query[T]) WhereNull(column string) model.Query[T] {
	next := q.clone()
	next.filters = append(next.filters, filter{kind: filterNull, column: column})

	return next
}

func (q *query[T]) OrderBy(column string) model.Query[T] {
	next := q.clone()
	next.orders = append(next.orders, orderSpec{column: column})

	return next
}

func (q *query[T]) OrderByDesc(column string) model.Query[T] {
	next := q.clone()
	next.orders = append(next.orders, orderSpec{column: column, descending: true})

	return next
}

func (q *query[T]) Latest(columns ...string) model.Query[T] {
	if len(columns) == 0 {
		columns = []string{"created_at"}
	}

	next := q.clone()
	for _, column := range columns {
		next.orders = append(next.orders, orderSpec{column: column, descending: true})
	}

	return next
}

func (q *query[T]) With(relations ...string) model.Query[T] {
	next := q.clone()
	next.includes = append(next.includes, relations...)

	return next
}

func (q *query[T]) Limit(limit int) model.Query[T] {
	next := q.clone()
	next.limit = limit
	next.hasLimit = true

	return next
}

func (q *query[T]) Offset(offset int) model.Query[T] {
	next := q.clone()
	next.offset = offset
	next.hasOffset = true

	return next
}

type compiledQuery struct {
	filters   []exp.Expression
	orders    []exp.OrderedExpression
	includes  map[string]*includeNode
	limit     int
	hasLimit  bool
	offset    int
	hasOffset bool
}

type window struct {
	limit     int
	hasLimit  bool
	offset    int
	hasOffset bool
}

func (q *query[T]) compile() (*compiledQuery, error) {
	compiled := &compiledQuery{
		limit:     q.limit,
		hasLimit:  q.hasLimit,
		offset:    q.offset,
		hasOffset: q.hasOffset,
	}

	for _, f := range q.filters {
		column, err := q.builder.column(f.column)
		if err != nil {
			return nil, err
		}

		expr, err := buildFilter(column.dbColumn, f)
		if err != nil {
			return nil, err
		}

		compiled.filters = append(compiled.filters, expr)
	}

	for _, order := range q.orders {
		column, err := q.builder.column(order.column)
		if err != nil {
			return nil, err
		}

		identifier := goqu.C(column.dbColumn)
		if order.descending {
			compiled.orders = append(compiled.orders, identifier.Desc())
			continue
		}

		compiled.orders = append(compiled.orders, identifier.Asc())
	}

	for _, include := range q.includes {
		if err := q.builder.schema.ValidateQueryRelation(include); err != nil {
			return nil, err
		}
	}

	if len(q.includes) > 0 {
		includes, err := q.builder.includeTree(q.includes)
		if err != nil {
			return nil, err
		}

		compiled.includes = includes
	}

	if compiled.hasLimit && compiled.limit < 0 {
		return nil, errors.Newf(errors.CodeInvalidArgument,
			"modelsql: model %s: limit %d must not be negative",
			q.builder.schema.Name(), compiled.limit)
	}

	if compiled.hasOffset && compiled.offset < 0 {
		return nil, errors.Newf(errors.CodeInvalidArgument,
			"modelsql: model %s: offset %d must not be negative",
			q.builder.schema.Name(), compiled.offset)
	}

	return compiled, nil
}

func buildFilter(column string, f filter) (exp.Expression, error) {
	identifier := goqu.C(column)

	switch f.kind {
	case filterEq:
		return identifier.Eq(f.value), nil
	case filterNe:
		return identifier.Neq(f.value), nil
	case filterGt:
		return identifier.Gt(f.value), nil
	case filterGe:
		return identifier.Gte(f.value), nil
	case filterLt:
		return identifier.Lt(f.value), nil
	case filterLe:
		return identifier.Lte(f.value), nil
	case filterIn:
		if len(f.values) == 0 {
			return goqu.L("1 = 0"), nil
		}

		return identifier.In(f.values...), nil
	case filterNotNull:
		return identifier.IsNotNull(), nil
	case filterNull:
		return identifier.IsNull(), nil
	default:
		return nil, errors.Newf(errors.CodeInternal, "modelsql: unknown filter kind %d", f.kind)
	}
}

func (b *Builder[T]) column(name string) (columnMapping, error) {
	if _, err := b.schema.QueryColumn(name); err != nil {
		return columnMapping{}, err
	}

	column, ok := b.byName[name]
	if !ok {
		return columnMapping{}, errors.Newf(errors.CodeInvalidArgument,
			"modelsql: model %s: query column %q has no db mapping", b.schema.Name(), name)
	}

	return column, nil
}

const maxLimit = int(^uint(0) >> 1)

func (b *Builder[T]) selectDataset(c *compiledQuery, w window) *goqu.SelectDataset {
	dataset := b.qb.From(b.table).Select(b.selected...)
	if len(c.filters) > 0 {
		dataset = dataset.Where(c.filters...)
	}

	if len(c.orders) > 0 {
		dataset = dataset.Order(c.orders...)
	}

	if w.hasLimit {
		if w.limit == 0 {
			dataset = dataset.LimitZero()
		} else {
			dataset = dataset.Limit(uint(w.limit))
		}
	} else if w.hasOffset && w.offset > 0 {
		dataset = dataset.Limit(uint(maxLimit))
	}

	if w.hasOffset && w.offset > 0 {
		dataset = dataset.Offset(uint(w.offset))
	}

	return dataset
}

func (b *Builder[T]) countDataset(c *compiledQuery) *goqu.SelectDataset {
	dataset := b.qb.From(b.table).Select(goqu.COUNT(goqu.Star()))
	if len(c.filters) > 0 {
		dataset = dataset.Where(c.filters...)
	}

	return dataset
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (b *Builder[T]) conn(ctx context.Context) (queryer, error) {
	if active, ok := model.TransactionFromContext(ctx); ok {
		tx, ok := active.(Transaction)
		if !ok {
			return nil, errors.New(errors.CodeInvalidArgument,
				"modelsql: active model transaction is not SQL-backed")
		}

		sqlTx := tx.SQLTx()
		if sqlTx == nil {
			return nil, errors.New(errors.CodeInvalidArgument,
				"modelsql: active SQL transaction has no connection")
		}

		return sqlTx, nil
	}

	return b.db, nil
}

func contextOf(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}

	return ctx
}

func (b *Builder[T]) fetch(ctx context.Context, conn queryer, c *compiledQuery, w window) ([]T, error) {
	sqlText, args, err := b.selectDataset(c, w).Prepared(true).ToSQL()
	if err != nil {
		return nil, fmt.Errorf("modelsql: build select %s: %w", b.schema.Name(), err)
	}

	rows, err := conn.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("modelsql: select %s: %w", b.schema.Name(), err)
	}

	defer func() { _ = rows.Close() }()

	items := make([]T, 0)

	for rows.Next() {
		root, targets := scanTargets[T](b.columns, b.schema.Type())
		if err := rows.Scan(targets...); err != nil {
			return nil, fmt.Errorf("modelsql: scan %s: %w", b.schema.Name(), err)
		}

		items = append(items, root.Interface().(T))
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("modelsql: read %s: %w", b.schema.Name(), err)
	}

	if len(c.includes) > 0 && len(items) > 0 {
		if err := loadQueryIncludes(ctx, conn, b.qb, b.schema, c.includes, items); err != nil {
			return nil, err
		}
	}

	return items, nil
}

func (b *Builder[T]) count(ctx context.Context, conn queryer, c *compiledQuery) (int, error) {
	sqlText, args, err := b.countDataset(c).Prepared(true).ToSQL()
	if err != nil {
		return 0, fmt.Errorf("modelsql: build count %s: %w", b.schema.Name(), err)
	}

	var total int64
	if err := conn.QueryRowContext(ctx, sqlText, args...).Scan(&total); err != nil {
		return 0, fmt.Errorf("modelsql: count %s: %w", b.schema.Name(), err)
	}

	return int(total), nil
}

func (q *query[T]) Get() ([]T, error) {
	compiled, err := q.compile()
	if err != nil {
		return nil, err
	}

	ctx := contextOf(q.ctx)

	conn, err := q.builder.conn(ctx)
	if err != nil {
		return nil, err
	}

	return q.builder.fetch(ctx, conn, compiled, window{
		limit:     compiled.limit,
		hasLimit:  compiled.hasLimit,
		offset:    compiled.offset,
		hasOffset: compiled.hasOffset,
	})
}

func (q *query[T]) First() (T, error) {
	var zero T

	compiled, err := q.compile()
	if err != nil {
		return zero, err
	}

	ctx := contextOf(q.ctx)

	conn, err := q.builder.conn(ctx)
	if err != nil {
		return zero, err
	}

	sqlText, args, err := q.builder.selectDataset(compiled, window{
		limit:     1,
		hasLimit:  true,
		offset:    compiled.offset,
		hasOffset: compiled.hasOffset,
	}).Prepared(true).ToSQL()
	if err != nil {
		return zero, fmt.Errorf("modelsql: build select %s: %w", q.builder.schema.Name(), err)
	}

	root, targets := scanTargets[T](q.builder.columns, q.builder.schema.Type())
	err = conn.QueryRowContext(ctx, sqlText, args...).Scan(targets...)
	if errors.Is(err, sql.ErrNoRows) {
		return zero, errors.Newf(errors.CodeNotFound,
			"modelsql: model %s: no matching row", q.builder.schema.Name())
	}

	if err != nil {
		return zero, fmt.Errorf("modelsql: select %s: %w", q.builder.schema.Name(), err)
	}

	item := root.Interface().(T)
	if len(compiled.includes) > 0 {
		items := []T{item}
		if err := loadQueryIncludes(ctx, conn, q.builder.qb, q.builder.schema, compiled.includes, items); err != nil {
			return zero, err
		}

		item = items[0]
	}

	return item, nil
}

func (q *query[T]) Paginate(limit, offset int) (model.Page[T], error) {
	compiled, err := q.compile()
	if err != nil {
		return model.Page[T]{}, err
	}

	limit, offset = model.NormalizePage(limit, offset)

	ctx := contextOf(q.ctx)

	conn, err := q.builder.conn(ctx)
	if err != nil {
		return model.Page[T]{}, err
	}

	total, err := q.builder.count(ctx, conn, compiled)
	if err != nil {
		return model.Page[T]{}, err
	}

	items, err := q.builder.fetch(ctx, conn, compiled, window{
		limit:     limit,
		hasLimit:  true,
		offset:    offset,
		hasOffset: true,
	})
	if err != nil {
		return model.Page[T]{}, err
	}

	return model.Page[T]{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	}, nil
}

func (q *query[T]) Count() (int, error) {
	compiled, err := q.compile()
	if err != nil {
		return 0, err
	}

	ctx := contextOf(q.ctx)

	conn, err := q.builder.conn(ctx)
	if err != nil {
		return 0, err
	}

	return q.builder.count(ctx, conn, compiled)
}
