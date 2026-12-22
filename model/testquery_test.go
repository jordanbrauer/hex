package model_test

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex/model"
)

type fixtureListQuery struct {
	Limit  int
	Offset int
}

type delegatingQuery[T any] struct {
	ctx    context.Context
	list   func(context.Context, fixtureListQuery) ([]T, error)
	get    func(context.Context, any) (T, error)
	filter any
	err    error
}

func newDelegatingQuery[T any](
	ctx context.Context,
	list func(context.Context, fixtureListQuery) ([]T, error),
	get func(context.Context, any) (T, error),
) *delegatingQuery[T] {
	return &delegatingQuery[T]{ctx: ctx, list: list, get: get}
}

func (q *delegatingQuery[T]) schema() *model.ModelSchema {
	schema, err := model.Define[T]().Schema()
	if err != nil {
		q.err = err
		return nil
	}
	return schema
}

func (q *delegatingQuery[T]) WhereEq(column string, value any) model.Query[T] {
	q.filter = value
	return q
}

func (q *delegatingQuery[T]) WhereNe(column string, value any) model.Query[T]     { return q }
func (q *delegatingQuery[T]) WhereGt(column string, value any) model.Query[T]     { return q }
func (q *delegatingQuery[T]) WhereGe(column string, value any) model.Query[T]     { return q }
func (q *delegatingQuery[T]) WhereLt(column string, value any) model.Query[T]     { return q }
func (q *delegatingQuery[T]) WhereLe(column string, value any) model.Query[T]     { return q }
func (q *delegatingQuery[T]) WhereIn(column string, values ...any) model.Query[T] { return q }
func (q *delegatingQuery[T]) WhereNotNull(column string) model.Query[T]           { return q }
func (q *delegatingQuery[T]) WhereNull(column string) model.Query[T]              { return q }
func (q *delegatingQuery[T]) OrderBy(column string) model.Query[T]                { return q }
func (q *delegatingQuery[T]) OrderByDesc(column string) model.Query[T]            { return q }
func (q *delegatingQuery[T]) Latest(column ...string) model.Query[T]              { return q }
func (q *delegatingQuery[T]) With(relations ...string) model.Query[T]             { return q }
func (q *delegatingQuery[T]) Limit(limit int) model.Query[T]                      { return q }
func (q *delegatingQuery[T]) Offset(offset int) model.Query[T]                    { return q }

func (q *delegatingQuery[T]) Get() ([]T, error) {
	if q.err != nil {
		return nil, q.err
	}
	return q.list(q.ctx, fixtureListQuery{})
}

func (q *delegatingQuery[T]) First() (T, error) {
	var zero T
	if q.err != nil {
		return zero, q.err
	}
	if q.get == nil {
		return zero, fmt.Errorf("no get function")
	}
	return q.get(q.ctx, q.filter)
}

func (q *delegatingQuery[T]) Paginate(limit, offset int) (model.Page[T], error) {
	if q.err != nil {
		return model.Page[T]{}, q.err
	}
	items, err := q.list(q.ctx, fixtureListQuery{Limit: limit, Offset: offset})
	if err != nil {
		return model.Page[T]{}, err
	}
	return model.Page[T]{Items: items, Total: len(items), Limit: limit, Offset: offset}, nil
}

func (q *delegatingQuery[T]) Count() (int, error) {
	if q.err != nil {
		return 0, q.err
	}
	items, err := q.list(q.ctx, fixtureListQuery{})
	return len(items), err
}
