package model

import "context"

// Creator is the create capability of a model repository port.
type Creator[T any] interface {
	Create(ctx context.Context, input T) (T, error)
}

// Updater is the update capability of a model repository port.
type Updater[T any, ID any] interface {
	Update(ctx context.Context, id ID, input T) (T, error)
}

// Deleter is the delete capability of a model repository port.
type Deleter[ID any] interface {
	Delete(ctx context.Context, id ID) error
}

// CRUDRepository combines the default CRUD repository capabilities. Domain
// packages can declare their own port by embedding these capabilities or by
// writing matching method signatures directly. Reads use the Query(ctx)
// model.Query[T] builder and returns Page[T]/T rather than the legacy List/Get
// signatures.
type CRUDRepository[T any, ID any] interface {
	Querier[T]
	Creator[T]
	Updater[T, ID]
	Deleter[ID]
}

// WithRepository attaches a domain repository port implementation to the model
// definition. It requires Define[T]; ReflectType rejects it because it cannot
// type-check Query[T]. At registration the enabled default actions are checked
// against the port's capabilities and missing capabilities fail fast. The
// model package never imports persistence adapters; the domain owns the port.
func WithRepository(repo any) Option {
	return func(opts *definitionOptions) {
		opts.repository = repo
		opts.repositorySet = true
	}
}
