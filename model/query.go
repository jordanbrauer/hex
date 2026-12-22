package model

import (
	"context"
	"strings"

	"github.com/jordanbrauer/hex/errors"
)

// DefaultPageLimit is the limit Paginate applies when the caller passes a
// non-positive limit.
const DefaultPageLimit = 20

// MaxPageLimit is the largest page size Paginate will return.
const MaxPageLimit = 100

// Page is the single public read-result type for model reads. It carries one
// page of items plus the total matching count and the normalized limit/offset
// that produced this page.
type Page[T any] struct {
	Items  []T
	Total  int
	Limit  int
	Offset int
}

// NormalizePage clamps a caller-supplied limit/offset pair to the model page
// defaults: limit defaults to 20 and is capped at 100, offset defaults to 0.
// Repository query implementations and the default index handler share it so
// Page metadata is consistent across adapters.
func NormalizePage(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = DefaultPageLimit
	}

	if limit > MaxPageLimit {
		limit = MaxPageLimit
	}

	if offset < 0 {
		offset = 0
	}

	return limit, offset
}

// Query is the transport-neutral, chainable read builder returned by a
// repository port's Query(ctx) method. Builder calls accumulate filters,
// ordering, relation includes, and paging; terminals execute and return rows
// or a Page. Query is repository/adapter/custom-handler DX only: it is never
// an action input or a surface contract.
//
// Column names are canonical model field names and relation names are the
// declared model relation names (dotted paths such as "comments.user" are
// allowed). Implementations validate accumulated column and relation names
// against the cached ModelSchema at the terminal and return an error instead
// of panicking.
type Query[T any] interface {
	WhereEq(column string, value any) Query[T]
	WhereNe(column string, value any) Query[T]
	WhereGt(column string, value any) Query[T]
	WhereGe(column string, value any) Query[T]
	WhereLt(column string, value any) Query[T]
	WhereLe(column string, value any) Query[T]
	WhereIn(column string, values ...any) Query[T]
	WhereNotNull(column string) Query[T]
	WhereNull(column string) Query[T]

	OrderBy(column string) Query[T]
	OrderByDesc(column string) Query[T]
	Latest(column ...string) Query[T]

	With(relations ...string) Query[T]
	Limit(limit int) Query[T]
	Offset(offset int) Query[T]

	Get() ([]T, error)
	First() (T, error)
	Paginate(limit, offset int) (Page[T], error)
	Count() (int, error)
}

// Querier is the read capability of a model repository port: it exposes a
// fresh Query[T] bound to the call context. The model package checks this
// capability structurally at registration.
type Querier[T any] interface {
	Query(ctx context.Context) Query[T]
}

// QueryColumn returns the persisted schema field named column. It is the
// shared validation seam for query builders: unknown, transient, and relation
// fields are rejected with an invalid-argument error.
func (s *ModelSchema) QueryColumn(column string) (Field, error) {
	if s == nil {
		return Field{}, errors.New(errors.CodeInvalidArgument, "model: nil schema")
	}

	field, ok := s.Field(column)
	if !ok {
		return Field{}, errors.Newf(errors.CodeInvalidArgument,
			"model %s: unknown query column %q", s.Name(), column)
	}

	if !field.Persisted {
		return Field{}, errors.Newf(errors.CodeInvalidArgument,
			"model %s: query column %q is not persisted", s.Name(), column)
	}

	return field, nil
}

// ValidateQueryRelation validates a relation include path against the
// declared belongs_to/has_many/many_to_many fields. Dotted paths recurse into
// the relation target's schema; unknown or malformed paths return an
// invalid-argument error.
func (s *ModelSchema) ValidateQueryRelation(path string) error {
	if s == nil {
		return errors.New(errors.CodeInvalidArgument, "model: nil schema")
	}

	if path == "" {
		return errors.Newf(errors.CodeInvalidArgument,
			"model %s: empty relation include path", s.Name())
	}

	parts := strings.Split(path, ".")
	current := s

	for i, part := range parts {
		if part == "" {
			return errors.Newf(errors.CodeInvalidArgument,
				"model %s: malformed relation include path %q", s.Name(), path)
		}

		field, ok := current.Field(part)
		if !ok {
			return errors.Newf(errors.CodeInvalidArgument,
				"model %s: relation %q in include path %q is not declared",
				s.Name(), part, path)
		}

		if field.Relation == nil {
			return errors.Newf(errors.CodeInvalidArgument,
				"model %s: field %q in include path %q is not a relation",
				s.Name(), part, path)
		}

		if i == len(parts)-1 {
			break
		}

		next, err := reflectSchema(field.Relation.Target, definitionOptions{})
		if err != nil {
			return errors.Newf(errors.CodeInvalidArgument,
				"model %s: relation %q target %s cannot be reflected: %v",
				s.Name(), part, field.Relation.Target, err)
		}

		current = next
	}

	return nil
}

// QueryableFields returns copies of the fields allowlisted by an explicit
// query tag, in declaration order. The list is default deny: fields without a
// visible query tag are omitted.
func (s *ModelSchema) QueryableFields() []Field {
	out := make([]Field, 0)

	for i := range s.fields {
		field := s.fields[i]
		if field.Query.Visible && field.Persisted {
			out = append(out, cloneField(field))
		}
	}

	return out
}

// QueryField looks up a query-allowlisted field by its query surface name.
func (s *ModelSchema) QueryField(name string) (Field, bool) {
	for i := range s.fields {
		field := s.fields[i]
		if field.Query.Visible && field.Persisted && field.Query.Name == name {
			return cloneField(field), true
		}
	}

	return Field{}, false
}
