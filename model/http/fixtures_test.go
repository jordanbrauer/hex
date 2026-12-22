package modelhttp_test

import (
	"context"
	"embed"
	"io/fs"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
)

//go:embed testdata
var fixtureFS embed.FS

func fixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := fs.ReadFile(fixtureFS, "testdata/"+name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}

	return data
}

// WidgetStatus is a named string enum used to exercise enum schemas.
type WidgetStatus string

// Customer is a belongs_to relation target.
type Customer struct {
	ID   string `model:"primary" httpx:"id"`
	Name string `httpx:"name"`
}

// Item is a has_many relation target.
type Item struct {
	ID       string `model:"primary" httpx:"id"`
	WidgetID string `httpx:"widget_id"`
}

// Widget exercises the model tag contract through the HTTP/OpenAPI adapter.
type Widget struct {
	ID          string       `model:"primary" httpx:"widget_id"`
	Name        string       `httpx:"name" query:"name" validate:"required,min=2"`
	PriceCents  int          `query:"price_cents" validate:"min=0"`
	Status      WidgetStatus `query:"state" validate:"oneof=draft published"`
	Secret      string       `httpx:"-" json:"leak"`
	Computed    string       `model:"transient" httpx:"computed"`
	CreatedAt   time.Time    `model:"readonly" httpx:"created_at"`
	CustomerID  string       `httpx:"customer_id"`
	Customer    *Customer    `model:"belongs_to=customer_id" httpx:"customer"`
	Items       []Item       `model:"has_many=widget_id" httpx:"items"`
	DisplayName string       `httpx:"display_name" json:"display_name_json"`
}

// PublishInput is a custom action input with body, header, and query fields.
type PublishInput struct {
	ID        string `httpx:"id" validate:"required"`
	Channel   string `httpx:"channel" validate:"required,oneof=email sms"`
	RequestID string `httpx:"header:X-Request-Id"`
	DryRun    bool   `httpx:"query:dry_run"`
}

// PublishOutput is a custom action output.
type PublishOutput struct {
	ID          string `httpx:"id"`
	Channel     string `httpx:"channel"`
	Published   bool   `httpx:"published"`
	RequestID   string `httpx:"request_id"`
	RequestedBy string `httpx:"requested_by"`
}

type actorContextKey struct{}

func publishOption() model.Option {
	return model.WithAction(model.ActionSpec[PublishInput, PublishOutput]{
		Name:        "publish",
		Description: "Publish a widget",
		Handler: func(ctx context.Context, input PublishInput) (PublishOutput, error) {
			if input.ID == "conflict" {
				return PublishOutput{}, errors.New(errors.CodeConflict, "already published")
			}

			actor, _ := ctx.Value(actorContextKey{}).(string)

			return PublishOutput{
				ID:          input.ID,
				Channel:     input.Channel,
				Published:   true,
				RequestID:   input.RequestID,
				RequestedBy: actor,
			}, nil
		},
	})
}

// ArchiveInput exercises custom action path parameter binding.
type ArchiveInput struct {
	WidgetID string `httpx:"path:widget_id" validate:"required"`
}

// ArchiveOutput is the archive action output.
type ArchiveOutput struct {
	WidgetID string `httpx:"widget_id"`
	Archived bool   `httpx:"archived"`
}

func archiveOption() model.Option {
	return model.WithAction(model.ActionSpec[ArchiveInput, ArchiveOutput]{
		Name:        "archive",
		Description: "Archive a widget",
		Handler: func(_ context.Context, input ArchiveInput) (ArchiveOutput, error) {
			return ArchiveOutput{WidgetID: input.WidgetID, Archived: true}, nil
		},
	})
}

func pingOption() model.Option {
	return model.WithAction(model.ActionSpec[struct{}, struct{}]{
		Name: "ping",
		Handler: func(context.Context, struct{}) (struct{}, error) {
			return struct{}{}, nil
		},
	})
}

type fixtureListQuery struct {
	Limit   int
	Offset  int
	Filters map[string]any
	Sorts   []string
	Include []string
}

type widgetRepo struct {
	mu           sync.Mutex
	records      map[string]Widget
	listQuery    fixtureListQuery
	showQuery    fixtureListQuery
	calls        map[string]int
	errs         map[string]error
	lastUpdateID string
}

type fixtureQuery[T any] struct {
	ctx     context.Context
	list    func(context.Context, fixtureListQuery) ([]T, error)
	get     func(context.Context, any, fixtureListQuery) (T, error)
	filter  any
	filters map[string]any
	sorts   []string
	include []string
}

func (q *fixtureQuery[T]) Query(ctx context.Context) model.Query[T] { return q }

func (q *fixtureQuery[T]) WhereEq(column string, value any) model.Query[T] {
	if q.filters == nil {
		q.filters = make(map[string]any)
	}
	q.filters[column] = value
	q.filter = value

	return q
}
func (q *fixtureQuery[T]) WhereNe(string, any) model.Query[T]    { return q }
func (q *fixtureQuery[T]) WhereGt(string, any) model.Query[T]    { return q }
func (q *fixtureQuery[T]) WhereGe(string, any) model.Query[T]    { return q }
func (q *fixtureQuery[T]) WhereLt(string, any) model.Query[T]    { return q }
func (q *fixtureQuery[T]) WhereLe(string, any) model.Query[T]    { return q }
func (q *fixtureQuery[T]) WhereIn(string, ...any) model.Query[T] { return q }
func (q *fixtureQuery[T]) WhereNotNull(string) model.Query[T]    { return q }
func (q *fixtureQuery[T]) WhereNull(string) model.Query[T]       { return q }
func (q *fixtureQuery[T]) OrderBy(column string) model.Query[T] {
	q.sorts = append(q.sorts, column)

	return q
}
func (q *fixtureQuery[T]) OrderByDesc(column string) model.Query[T] {
	q.sorts = append(q.sorts, "-"+column)

	return q
}
func (q *fixtureQuery[T]) Latest(...string) model.Query[T] { return q }
func (q *fixtureQuery[T]) With(relations ...string) model.Query[T] {
	q.include = append(q.include, relations...)

	return q
}
func (q *fixtureQuery[T]) Limit(int) model.Query[T]  { return q }
func (q *fixtureQuery[T]) Offset(int) model.Query[T] { return q }
func (q *fixtureQuery[T]) query() fixtureListQuery {
	return fixtureListQuery{
		Filters: q.filters,
		Sorts:   append([]string(nil), q.sorts...),
		Include: append([]string(nil), q.include...),
	}
}
func (q *fixtureQuery[T]) Get() ([]T, error) { return q.list(q.ctx, q.query()) }
func (q *fixtureQuery[T]) First() (T, error) {
	var zero T
	if q.get == nil {
		return zero, nil
	}
	return q.get(q.ctx, q.filter, q.query())
}
func (q *fixtureQuery[T]) Paginate(limit, offset int) (model.Page[T], error) {
	query := q.query()
	query.Limit = limit
	query.Offset = offset
	items, err := q.list(q.ctx, query)
	if err != nil {
		return model.Page[T]{}, err
	}
	return model.Page[T]{Items: items, Total: len(items), Limit: limit, Offset: offset}, nil
}
func (q *fixtureQuery[T]) Count() (int, error) {
	items, err := q.list(q.ctx, q.query())
	return len(items), err
}

func (r *widgetRepo) Query(ctx context.Context) model.Query[Widget] {
	return &fixtureQuery[Widget]{
		ctx:  ctx,
		list: r.List,
		get: func(ctx context.Context, id any, query fixtureListQuery) (Widget, error) {
			r.mu.Lock()
			r.showQuery = query
			r.mu.Unlock()

			text, _ := id.(string)
			return r.Get(ctx, text)
		},
	}
}

var _ model.CRUDRepository[Widget, string] = (*widgetRepo)(nil)

func newWidgetRepo() *widgetRepo {
	return &widgetRepo{
		records: make(map[string]Widget),
		calls:   make(map[string]int),
		errs:    make(map[string]error),
	}
}

func (r *widgetRepo) count(method string) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.calls[method]
}

func (r *widgetRepo) showQuerySnapshot() fixtureListQuery {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.showQuery
}

func (r *widgetRepo) setError(method string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.errs[method] = err
}

func (r *widgetRepo) callLocked(method string) error {
	r.calls[method]++

	return r.errs[method]
}

func (r *widgetRepo) List(_ context.Context, query fixtureListQuery) ([]Widget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.listQuery = query
	if err := r.callLocked("List"); err != nil {
		return nil, err
	}

	keys := make([]string, 0, len(r.records))
	for id := range r.records {
		keys = append(keys, id)
	}

	sort.Strings(keys)
	out := make([]Widget, 0, len(keys))
	for _, id := range keys {
		out = append(out, r.records[id])
	}

	return out, nil
}

func (r *widgetRepo) Get(_ context.Context, id string) (Widget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.callLocked("Get"); err != nil {
		return Widget{}, err
	}

	record, ok := r.records[id]
	if !ok {
		return Widget{}, errors.New(errors.CodeNotFound, "widget missing")
	}

	return record, nil
}

func (r *widgetRepo) Create(_ context.Context, input Widget) (Widget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.callLocked("Create"); err != nil {
		return Widget{}, err
	}

	r.records[input.ID] = input

	return input, nil
}

func (r *widgetRepo) Update(_ context.Context, id string, input Widget) (Widget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.callLocked("Update"); err != nil {
		return Widget{}, err
	}

	r.lastUpdateID = id
	// Preserve server-owned fields the HTTP body cannot set.
	if existing, ok := r.records[id]; ok {
		input.CreatedAt = existing.CreatedAt
	}

	r.records[id] = input

	return input, nil
}

func (r *widgetRepo) Delete(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.callLocked("Delete"); err != nil {
		return err
	}

	delete(r.records, id)

	return nil
}
