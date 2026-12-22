package provider_test

import (
	"context"
	"embed"
	"io/fs"
	"sync"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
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

// Widget is the provider test model projected into Lua.
type Widget struct {
	ID        string    `model:"primary" lua:"widget_id"`
	Name      string    `lua:"name" validate:"required"`
	Secret    string    `lua:"-"`
	CreatedAt time.Time `model:"readonly" lua:"created_at"`
}

type widgetRepo struct {
	mu      sync.Mutex
	records map[string]Widget
}

type fixtureListQuery struct {
	Limit  int
	Offset int
}

type fixtureQuery[T any] struct {
	ctx    context.Context
	list   func(context.Context, fixtureListQuery) ([]T, error)
	get    func(context.Context, any) (T, error)
	filter any
}

func (q *fixtureQuery[T]) Query(ctx context.Context) model.Query[T] { return q }

func (q *fixtureQuery[T]) WhereEq(_ string, value any) model.Query[T] { q.filter = value; return q }
func (q *fixtureQuery[T]) WhereNe(string, any) model.Query[T]         { return q }
func (q *fixtureQuery[T]) WhereGt(string, any) model.Query[T]         { return q }
func (q *fixtureQuery[T]) WhereGe(string, any) model.Query[T]         { return q }
func (q *fixtureQuery[T]) WhereLt(string, any) model.Query[T]         { return q }
func (q *fixtureQuery[T]) WhereLe(string, any) model.Query[T]         { return q }
func (q *fixtureQuery[T]) WhereIn(string, ...any) model.Query[T]      { return q }
func (q *fixtureQuery[T]) WhereNotNull(string) model.Query[T]         { return q }
func (q *fixtureQuery[T]) WhereNull(string) model.Query[T]            { return q }
func (q *fixtureQuery[T]) OrderBy(string) model.Query[T]              { return q }
func (q *fixtureQuery[T]) OrderByDesc(string) model.Query[T]          { return q }
func (q *fixtureQuery[T]) Latest(...string) model.Query[T]            { return q }
func (q *fixtureQuery[T]) With(...string) model.Query[T]              { return q }
func (q *fixtureQuery[T]) Limit(int) model.Query[T]                   { return q }
func (q *fixtureQuery[T]) Offset(int) model.Query[T]                  { return q }
func (q *fixtureQuery[T]) Get() ([]T, error)                          { return q.list(q.ctx, fixtureListQuery{}) }
func (q *fixtureQuery[T]) First() (T, error) {
	var zero T
	if q.get == nil {
		return zero, nil
	}
	return q.get(q.ctx, q.filter)
}
func (q *fixtureQuery[T]) Paginate(limit, offset int) (model.Page[T], error) {
	items, err := q.list(q.ctx, fixtureListQuery{Limit: limit, Offset: offset})
	if err != nil {
		return model.Page[T]{}, err
	}
	return model.Page[T]{Items: items, Total: len(items), Limit: limit, Offset: offset}, nil
}
func (q *fixtureQuery[T]) Count() (int, error) {
	items, err := q.list(q.ctx, fixtureListQuery{})
	return len(items), err
}

func (r *widgetRepo) Query(ctx context.Context) model.Query[Widget] {
	return &fixtureQuery[Widget]{
		ctx:  ctx,
		list: r.List,
		get: func(ctx context.Context, id any) (Widget, error) {
			text, _ := id.(string)
			return r.Get(ctx, text)
		},
	}
}

var _ model.CRUDRepository[Widget, string] = (*widgetRepo)(nil)

func newWidgetRepo() *widgetRepo {
	return &widgetRepo{records: map[string]Widget{}}
}

func (r *widgetRepo) List(_ context.Context, _ fixtureListQuery) ([]Widget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := make([]Widget, 0, len(r.records))
	for _, record := range r.records {
		out = append(out, record)
	}

	return out, nil
}

func (r *widgetRepo) Get(_ context.Context, id string) (Widget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	record, ok := r.records[id]
	if !ok {
		return Widget{}, errors.New(errors.CodeNotFound, "widget missing")
	}

	return record, nil
}

func (r *widgetRepo) Create(_ context.Context, input Widget) (Widget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.records[input.ID] = input

	return input, nil
}

func (r *widgetRepo) Update(_ context.Context, id string, input Widget) (Widget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.records[id] = input

	return input, nil
}

func (r *widgetRepo) Delete(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.records, id)

	return nil
}
