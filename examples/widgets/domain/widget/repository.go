package widget

import (
	"context"

	hexerrors "github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
)

// ErrNotFound is returned when a Widget row does not exist.
var ErrNotFound = hexerrors.New(hexerrors.CodeNotFound, "widget not found")

// Repository is the persistence port for Widget models. Infrastructure
// adapters implement it; the domain package never imports them.
type Repository interface {
	List(ctx context.Context, query model.ListQuery) ([]Widget, error)
	Get(ctx context.Context, id string) (Widget, error)
	Create(ctx context.Context, input Widget) (Widget, error)
	Update(ctx context.Context, id string, input Widget) (Widget, error)
	Delete(ctx context.Context, id string) error
}
