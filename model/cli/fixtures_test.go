package modelcli_test

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
	modelcli "github.com/jordanbrauer/hex/model/cli"
)

//go:embed testdata
var fixtureFS embed.FS

func fixtureBytes(t *testing.T, name string) []byte {
	t.Helper()

	data, err := fs.ReadFile(fixtureFS, "testdata/"+name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}

	return data
}

func fixtureString(t *testing.T, name string) string {
	t.Helper()

	return string(fixtureBytes(t, name))
}

func fixtureJSON(t *testing.T, name string, target any) {
	t.Helper()

	decoder := json.NewDecoder(bytes.NewReader(fixtureBytes(t, name)))
	decoder.UseNumber()

	if err := decoder.Decode(target); err != nil {
		t.Fatalf("decode fixture %s: %v", name, err)
	}
}

func decodeJSON(t *testing.T, raw []byte) any {
	t.Helper()

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()

	var out any
	if err := decoder.Decode(&out); err != nil {
		t.Fatalf("decode output JSON: %v\n%s", err, raw)
	}

	return out
}

// WidgetStatus is a named string enum used to exercise enum validation.
type WidgetStatus string

// Priority is a named integer type used to exercise numeric flag parsing.
type Priority int

// Customer is a belongs_to relation target and second catalog model.
type Customer struct {
	ID   string `model:"primary"`
	Name string
}

// Item is a has_many relation target.
type Item struct {
	ID       string `model:"primary" cli:"id"`
	WidgetID string `cli:"widget_id"`
}

// Widget exercises the model tag contract through the CLI adapter.
type Widget struct {
	ID          string       `model:"primary" cli:"widget_id" httpx:"widget_id"`
	Name        string       `cli:"name" query:"name" validate:"required,min=2"`
	PriceCents  int          `cli:"price_cents" query:"price_cents" validate:"min=0"`
	Status      WidgetStatus `cli:"status" query:"state" validate:"oneof=draft published"`
	Secret      string       `cli:"-" json:"leak"`
	Computed    string       `model:"transient" cli:"computed"`
	CreatedAt   time.Time    `model:"readonly" cli:"created_at"`
	CustomerID  string       `cli:"customer_id"`
	Customer    *Customer    `model:"belongs_to=customer_id" cli:"customer"`
	Items       []Item       `model:"has_many=widget_id" cli:"items"`
	DisplayName string       `cli:"label" httpx:"display_name" json:"display_name_json"`
	Blob        []byte       `cli:"blob"`
	Note        *string      `cli:"note"`
	Priority    Priority     `cli:"priority"`
}

// PublishInput is a custom action input with cli names, visibility, and rules.
type PublishInput struct {
	ID          string    `cli:"id" validate:"required"`
	Channel     string    `cli:"channel" validate:"required,oneof=email sms"`
	RequestID   string    `cli:"request_id"`
	DryRun      bool      `cli:"dry_run"`
	Labels      []string  `cli:"labels"`
	ScheduledAt time.Time `cli:"scheduled_at"`
	Toggles     []bool    `cli:"toggles"`
	Secret      string    `cli:"-" json:"leak"`
}

// PublishOutput is a custom action output with a hidden field.
type PublishOutput struct {
	ID          string    `cli:"id"`
	Channel     string    `cli:"channel"`
	Published   bool      `cli:"published"`
	RequestID   string    `cli:"request_id"`
	DryRun      bool      `cli:"dry_run"`
	Labels      []string  `cli:"labels"`
	ScheduledAt time.Time `cli:"scheduled_at"`
	Toggles     []bool    `cli:"toggles"`
	Hidden      string    `cli:"-" json:"hidden_leak"`
}

func publishOption() model.Option {
	return model.WithAction(model.ActionSpec[PublishInput, PublishOutput]{
		Name:        "publish",
		Description: "Publish a widget",
		Handler: func(_ context.Context, input PublishInput) (PublishOutput, error) {
			if input.ID == "conflict" {
				return PublishOutput{}, errors.New(errors.CodeConflict, "already published")
			}

			return PublishOutput{
				ID:          input.ID,
				Channel:     input.Channel,
				Published:   true,
				RequestID:   input.RequestID,
				DryRun:      input.DryRun,
				Labels:      input.Labels,
				ScheduledAt: input.ScheduledAt,
				Toggles:     input.Toggles,
				Hidden:      "do-not-leak",
			}, nil
		},
	})
}

func echoOption() model.Option {
	return model.WithAction(model.ActionSpec[string, string]{
		Name:        "echo",
		Description: "Echo a value",
		Handler: func(_ context.Context, input string) (string, error) {
			return "echo:" + input, nil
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
	createSawTx  bool
	nilList      bool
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

func (r *widgetRepo) createSawTransaction() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.createSawTx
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
	if r.nilList {
		return nil, nil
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

func (r *widgetRepo) Create(ctx context.Context, input Widget) (Widget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := model.TransactionFromContext(ctx); ok {
		r.createSawTx = true
	}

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

type transactionalWidgetRepo struct {
	*widgetRepo

	txMu      sync.Mutex
	begins    int
	commits   int
	rollbacks int
}

var (
	_ model.CRUDRepository[Widget, string] = (*transactionalWidgetRepo)(nil)
	_ model.Transactor                     = (*transactionalWidgetRepo)(nil)
)

func newTransactionalWidgetRepo() *transactionalWidgetRepo {
	return &transactionalWidgetRepo{widgetRepo: newWidgetRepo()}
}

func (r *transactionalWidgetRepo) Begin(ctx context.Context) (context.Context, model.Transaction, error) {
	r.txMu.Lock()
	r.begins++
	r.txMu.Unlock()

	return ctx, &fakeTransaction{repo: r}, nil
}

func (r *transactionalWidgetRepo) counts() (begins, commits, rollbacks int) {
	r.txMu.Lock()
	defer r.txMu.Unlock()

	return r.begins, r.commits, r.rollbacks
}

type fakeTransaction struct {
	repo *transactionalWidgetRepo
}

func (t *fakeTransaction) Commit(context.Context) error {
	t.repo.txMu.Lock()
	t.repo.commits++
	t.repo.txMu.Unlock()

	return nil
}

func (t *fakeTransaction) Rollback(context.Context) error {
	t.repo.txMu.Lock()
	t.repo.rollbacks++
	t.repo.txMu.Unlock()

	return nil
}

type hookEvent struct {
	phase  model.HookPhase
	hasTx  bool
	ctxTx  bool
	hasErr bool
}

type hookLog struct {
	mu     sync.Mutex
	events []hookEvent
}

func (l *hookLog) record(ctx context.Context, call *model.HookCall) error {
	_, ctxTx := model.TransactionFromContext(ctx)

	l.mu.Lock()
	l.events = append(l.events, hookEvent{
		phase:  call.Phase,
		hasTx:  call.Transaction != nil,
		ctxTx:  ctxTx,
		hasErr: call.Err != nil,
	})
	l.mu.Unlock()

	return nil
}

func (l *hookLog) snapshot() []hookEvent {
	l.mu.Lock()
	defer l.mu.Unlock()

	return append([]hookEvent(nil), l.events...)
}

func hooksOption(log *hookLog) model.Option {
	return model.WithHooks(model.Hooks{
		BeforeCreate:  log.record,
		AfterCreate:   log.record,
		AfterCommit:   log.record,
		AfterRollback: log.record,
	})
}

func newWidgetCatalog(t *testing.T, repo any, opts ...model.Option) *model.Catalog {
	t.Helper()

	options := append([]model.Option{model.WithRepository(repo)}, opts...)

	catalog, err := model.NewCatalog(model.Define[Widget](options...))
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	return catalog
}

func newFullCatalog(t *testing.T, repo any, opts ...model.Option) *model.Catalog {
	t.Helper()

	options := append([]model.Option{model.WithRepository(repo)}, opts...)

	catalog, err := model.NewCatalog(
		model.Define[Widget](options...),
		model.Define[Customer](),
	)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	return catalog
}

func newAdapter(t *testing.T, catalog *model.Catalog, opts modelcli.Options) *modelcli.Adapter {
	t.Helper()

	adapter, err := modelcli.New(catalog, opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	return adapter
}

func seededWidget() Widget {
	note := "memo"

	return Widget{
		ID:          "w1",
		Name:        "Sprocket",
		PriceCents:  1200,
		Status:      "draft",
		Secret:      "top-secret",
		Computed:    "server-computed",
		CreatedAt:   time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		CustomerID:  "c1",
		Customer:    &Customer{ID: "c1", Name: "Customer"},
		Items:       []Item{{ID: "i1", WidgetID: "w1"}},
		DisplayName: "Sprocket Display",
		Blob:        []byte("hi"),
		Note:        &note,
		Priority:    2,
	}
}
