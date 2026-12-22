// Package factories holds the application's model factories. Each factory is
// ordinary app-owned code: it builds typed model values with deterministic
// gofakeit defaults and persists them through the domain repository.
package factories

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/brianvoe/gofakeit/v7"

	"github.com/jordanbrauer/hex/examples/widgets/domain/widget"
)

// DefaultWidgetSeed is the deterministic gofakeit seed used when no
// WithWidgetSeed or WithWidgetFaker option is supplied.
const DefaultWidgetSeed uint64 = 1

// CreateFunc persists one widget value. It matches widget.Repository.Create
// and lets callers inject a custom persistence boundary.
type CreateFunc func(ctx context.Context, input widget.Widget) (widget.Widget, error)

// WidgetOption customizes a WidgetFactory.
type WidgetOption func(*WidgetFactory)

// WithWidgetSeed sets the gofakeit seed used by the factory's faker. The faker
// is rebuilt from the seed after options are applied, so deterministic
// Definition and Make output depends only on the seed and call order.
func WithWidgetSeed(seed uint64) WidgetOption {
	return func(f *WidgetFactory) {
		f.seed = seed
		f.faker = nil
	}
}

// WithWidgetFaker replaces the factory's seeded faker with faker. A nil faker
// is ignored so the default seeded faker stays in place.
func WithWidgetFaker(faker *gofakeit.Faker) WidgetOption {
	return func(f *WidgetFactory) {
		if faker != nil {
			f.faker = faker
		}
	}
}

// WithWidgetCreate overrides how Create persists values, for example to wrap
// the repository call or use a custom create function.
func WithWidgetCreate(create CreateFunc) WidgetOption {
	return func(f *WidgetFactory) {
		f.create = create
	}
}

// WidgetFactory builds widget.Widget values with seeded fake defaults and
// persists them through the widget repository port. Fluent methods return a
// configured copy; the copy shares the faker and unique sequence so Count and
// State chains stay deterministic and IDs stay unique. The ID sequence is per
// factory instance: repeated factory runs with the same seed against a
// persistent database reuse IDs, so use a distinct seed or explicit IDs there.
type WidgetFactory struct {
	seed   uint64
	faker  *gofakeit.Faker
	create CreateFunc
	count  int
	states []func(*widget.Widget)
	seq    *widgetSequence
}

type widgetSequence struct {
	n uint64
}

// NewWidgetFactory returns a WidgetFactory for repo. With no options it uses
// DefaultWidgetSeed and count 1. A nil repository is allowed for Make-only
// fixtures; Create then fails unless WithWidgetCreate supplies a create func.
func NewWidgetFactory(repo widget.Repository, opts ...WidgetOption) *WidgetFactory {
	f := &WidgetFactory{
		seed:  DefaultWidgetSeed,
		count: 1,
		seq:   &widgetSequence{},
	}

	if repo != nil {
		f.create = repo.Create
	}

	for _, opt := range opts {
		if opt != nil {
			opt(f)
		}
	}

	if f.faker == nil {
		f.faker = gofakeit.New(f.seed)
	}

	return f
}

// Definition returns the factory's generated widget defaults. Explicit values
// set here or by states win over generated defaults when Make completes the
// value. The identity and timestamps stay zero here; Make fills them only when
// they are still zero.
func (f *WidgetFactory) Definition() widget.Widget {
	return widget.Widget{
		Name:       f.faker.ProductName(),
		PriceCents: f.faker.IntRange(100, 100000),
		Status:     f.faker.RandomString([]string{"draft", "published"}),
		Secret:     f.faker.Password(true, true, true, true, false, 16),
	}
}

// State returns a copy of the factory with mutators appended. Mutators run
// after Definition and can override any generated field.
func (f *WidgetFactory) State(mutators ...func(*widget.Widget)) *WidgetFactory {
	clone := f.clone()
	clone.states = append(clone.states, mutators...)

	return clone
}

// Draft returns a copy of the factory whose widgets are seeded as drafts.
func (f *WidgetFactory) Draft() *WidgetFactory {
	return f.State(func(w *widget.Widget) {
		w.Status = "draft"
	})
}

// Published returns a copy of the factory whose widgets are seeded as
// published.
func (f *WidgetFactory) Published() *WidgetFactory {
	return f.State(func(w *widget.Widget) {
		w.Status = "published"
	})
}

// Count returns a copy of the factory configured to build n values. A
// non-positive count builds no values.
func (f *WidgetFactory) Count(n int) *WidgetFactory {
	clone := f.clone()
	if n < 0 {
		n = 0
	}

	clone.count = n

	return clone
}

// Make builds count unpersisted widgets. Each item comes from Definition with
// states applied; an empty ID gets the next unique sequence ID and zero
// timestamps are stamped with the current UTC time.
func (f *WidgetFactory) Make() []widget.Widget {
	items := make([]widget.Widget, 0, f.count)

	for range f.count {
		value := f.Definition()

		for _, mutate := range f.states {
			if mutate != nil {
				mutate(&value)
			}
		}

		f.complete(&value)
		items = append(items, value)
	}

	return items
}

// Create builds count widgets and persists each through the repository or
// injected create func, returning the persisted values in creation order.
func (f *WidgetFactory) Create(ctx context.Context) ([]widget.Widget, error) {
	if f.create == nil {
		return nil, errors.New("factories: widget create func is nil")
	}

	items := f.Make()
	created := make([]widget.Widget, 0, len(items))

	for _, item := range items {
		persisted, err := f.create(ctx, item)
		if err != nil {
			return nil, fmt.Errorf("factories: create widget: %w", err)
		}

		created = append(created, persisted)
	}

	return created, nil
}

func (f *WidgetFactory) clone() *WidgetFactory {
	clone := *f
	clone.states = append([]func(*widget.Widget){}, f.states...)

	return &clone
}

func (f *WidgetFactory) complete(value *widget.Widget) {
	if value.ID == "" {
		value.ID = f.nextID()
	}

	now := time.Now().UTC()
	if value.CreatedAt.IsZero() {
		value.CreatedAt = now
	}

	if value.UpdatedAt.IsZero() {
		value.UpdatedAt = value.CreatedAt
	}
}

func (f *WidgetFactory) nextID() string {
	f.seq.n++

	return fmt.Sprintf("widget-%d-%04d", f.seed, f.seq.n)
}
