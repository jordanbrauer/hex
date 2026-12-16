package model

import "context"

// ListQuery is the transport-neutral input for the default index action. The
// first slice keeps it intentionally small; filtering/pagination DSLs remain
// adapter or future work.
type ListQuery struct {
	Limit  int
	Offset int
}

// Lister is the read-list capability of a model repository port. The model
// package defines the capability contract structurally; domain packages remain
// free to declare their own port interface with matching methods.
type Lister[T any] interface {
	List(ctx context.Context, query ListQuery) ([]T, error)
}

// Getter is the single-record read capability of a model repository port.
type Getter[T any, ID any] interface {
	Get(ctx context.Context, id ID) (T, error)
}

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
// writing matching method signatures directly.
type CRUDRepository[T any, ID any] interface {
	Lister[T]
	Getter[T, ID]
	Creator[T]
	Updater[T, ID]
	Deleter[ID]
}

// WithRepository attaches a domain repository port implementation to the model
// definition. At registration the enabled default actions are checked against
// the port's capabilities and missing capabilities fail fast. The model package
// never imports persistence adapters; the domain owns the port.
func WithRepository(repo any) Option {
	return func(opts *definitionOptions) {
		opts.repository = repo
		opts.repositorySet = true
	}
}
