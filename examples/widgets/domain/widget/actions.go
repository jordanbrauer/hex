package widget

import (
	"context"
	"time"

	hexerrors "github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
)

// PublishInput is the custom publish action input. It is shared by the HTTP,
// OpenAPI, and Lua projections through the cached action metadata.
type PublishInput struct {
	WidgetIds []string `httpx:"widget_ids" lua:"widget_ids" validate:"required,min=1"`
	Channel   string   `httpx:"channel" lua:"channel" validate:"required,oneof=email sms"`
}

// PublishOutput is the custom publish action result.
type PublishOutput struct {
	Published []string `httpx:"published" lua:"published"`
	Channel   string   `httpx:"channel" lua:"channel"`
}

// PublishAction returns the custom publish action. The handler updates every
// listed widget through the repository port inside the dispatcher's write
// transaction, so a missing or already-published widget rolls back the whole
// batch.
func PublishAction(repo Repository, now func() time.Time) model.Option {
	if now == nil {
		now = time.Now
	}

	return model.WithAction(model.ActionSpec[PublishInput, PublishOutput]{
		Name:        "publish",
		Description: "Publish one or more widgets",
		Handler: func(ctx context.Context, input PublishInput) (PublishOutput, error) {
			published := make([]string, 0, len(input.WidgetIds))

			for _, id := range input.WidgetIds {
				widget, err := repo.Query(ctx).WhereEq("id", id).First()
				if err != nil {
					return PublishOutput{}, err
				}

				if widget.Status == "published" {
					return PublishOutput{}, hexerrors.Newf(hexerrors.CodeConflict,
						"widget %q is already published", id)
				}

				widget.Status = "published"
				widget.UpdatedAt = now().UTC()

				if _, err := repo.Update(ctx, id, widget); err != nil {
					return PublishOutput{}, err
				}

				published = append(published, id)
			}

			return PublishOutput{
				Published: published,
				Channel:   input.Channel,
			}, nil
		},
	})
}
