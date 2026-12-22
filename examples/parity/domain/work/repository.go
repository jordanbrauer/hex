package work

import (
	"context"

	hexerrors "github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
)

// ErrNotFound is returned when a Project or Task row does not exist.
var ErrNotFound = hexerrors.New(hexerrors.CodeNotFound, "work item not found")

// ProjectRepository is the persistence port for Project models.
type ProjectRepository interface {
	Query(ctx context.Context) model.Query[Project]
	Create(ctx context.Context, input Project) (Project, error)
	Update(ctx context.Context, id string, input Project) (Project, error)
	Delete(ctx context.Context, id string) error
}

// TaskRepository is the persistence port for Task models.
type TaskRepository interface {
	Query(ctx context.Context) model.Query[Task]
	Create(ctx context.Context, input Task) (Task, error)
	Update(ctx context.Context, id string, input Task) (Task, error)
	Delete(ctx context.Context, id string) error
}
