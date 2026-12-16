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

var _ model.CRUDRepository[Widget, string] = (*widgetRepo)(nil)

func newWidgetRepo() *widgetRepo {
	return &widgetRepo{records: map[string]Widget{}}
}

func (r *widgetRepo) List(_ context.Context, _ model.ListQuery) ([]Widget, error) {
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
