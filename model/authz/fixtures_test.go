package modelauthz_test

import (
	"context"
	"sync"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
)

// Widget exercises the split collection/resource model action mapping.
type Widget struct {
	ID      string `model:"primary"`
	Name    string `validate:"required"`
	OwnerID string
	Tenant  string
}

type widgetRepo struct {
	mu         sync.Mutex
	records    map[string]Widget
	listCalls  int
	getCalls   int
	createCall int
	updateCall int
	deleteCall int
	begins     int
}

var _ model.CRUDRepository[Widget, string] = (*widgetRepo)(nil)
var _ model.Transactor = (*widgetRepo)(nil)

func newWidgetRepo() *widgetRepo {
	return &widgetRepo{records: make(map[string]Widget)}
}

func (r *widgetRepo) List(_ context.Context, _ model.ListQuery) ([]Widget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.listCalls++

	out := make([]Widget, 0, len(r.records))
	for _, record := range r.records {
		out = append(out, record)
	}

	return out, nil
}

func (r *widgetRepo) Get(_ context.Context, id string) (Widget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.getCalls++

	record, ok := r.records[id]
	if !ok {
		return Widget{}, errors.NotFound("widget.not_found", "widget not found").With("id", id)
	}

	return record, nil
}

func (r *widgetRepo) Create(_ context.Context, input Widget) (Widget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.createCall++
	r.records[input.ID] = input

	return input, nil
}

func (r *widgetRepo) Update(_ context.Context, id string, input Widget) (Widget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.updateCall++
	input.ID = id
	r.records[id] = input

	return input, nil
}

func (r *widgetRepo) Delete(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.deleteCall++
	delete(r.records, id)

	return nil
}

func (r *widgetRepo) Begin(ctx context.Context) (context.Context, model.Transaction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.begins++

	return ctx, &widgetTx{}, nil
}

func (r *widgetRepo) counts() (list, get, create, update, deleted, begins int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.listCalls, r.getCalls, r.createCall, r.updateCall, r.deleteCall, r.begins
}

type widgetTx struct{}

func (widgetTx) Commit(context.Context) error   { return nil }
func (widgetTx) Rollback(context.Context) error { return nil }
