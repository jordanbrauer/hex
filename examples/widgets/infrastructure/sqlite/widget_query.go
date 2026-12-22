package sqlite

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex/model"

	"github.com/jordanbrauer/hex/examples/widgets/domain/widget"
)

// Query returns the example's interim read builder over widget.Repository.
// It supports only unfiltered reads and primary-key lookup; TASK-265.5 replaces
// it with modelsql delegation.
func (r *WidgetRepository) Query(ctx context.Context) model.Query[widget.Widget] {
	return &widgetQuery{ctx: ctx, repo: r}
}

type widgetQuery struct {
	ctx          context.Context
	repo         *WidgetRepository
	primaryValue any
	hasPrimary   bool
	err          error
}

func (q *widgetQuery) fail(format string, args ...any) {
	if q.err == nil {
		q.err = fmt.Errorf("widget query shim: "+format, args...)
	}
}

func (q *widgetQuery) WhereEq(column string, value any) model.Query[widget.Widget] {
	if q.err != nil {
		return q
	}
	if column != "id" {
		q.fail("unsupported filter on column %q", column)
		return q
	}
	if q.hasPrimary {
		q.fail("multiple primary-key filters are unsupported")
		return q
	}
	q.hasPrimary = true
	q.primaryValue = value
	return q
}

func (q *widgetQuery) WhereNe(column string, _ any) model.Query[widget.Widget] {
	q.fail("unsupported filter on column %q", column)
	return q
}

func (q *widgetQuery) WhereGt(column string, _ any) model.Query[widget.Widget] {
	q.fail("unsupported filter on column %q", column)
	return q
}

func (q *widgetQuery) WhereGe(column string, _ any) model.Query[widget.Widget] {
	q.fail("unsupported filter on column %q", column)
	return q
}

func (q *widgetQuery) WhereLt(column string, _ any) model.Query[widget.Widget] {
	q.fail("unsupported filter on column %q", column)
	return q
}

func (q *widgetQuery) WhereLe(column string, _ any) model.Query[widget.Widget] {
	q.fail("unsupported filter on column %q", column)
	return q
}

func (q *widgetQuery) WhereIn(column string, _ ...any) model.Query[widget.Widget] {
	q.fail("unsupported filter on column %q", column)
	return q
}

func (q *widgetQuery) WhereNotNull(column string) model.Query[widget.Widget] {
	q.fail("unsupported filter on column %q", column)
	return q
}

func (q *widgetQuery) WhereNull(column string) model.Query[widget.Widget] {
	q.fail("unsupported filter on column %q", column)
	return q
}

func (q *widgetQuery) OrderBy(column string) model.Query[widget.Widget] {
	q.fail("unsupported sort on column %q", column)
	return q
}

func (q *widgetQuery) OrderByDesc(column string) model.Query[widget.Widget] {
	q.fail("unsupported sort on column %q", column)
	return q
}

func (q *widgetQuery) Latest(...string) model.Query[widget.Widget] {
	q.fail("unsupported sort operation")
	return q
}

func (q *widgetQuery) With(...string) model.Query[widget.Widget] {
	q.fail("unsupported include operation")
	return q
}

func (q *widgetQuery) Limit(int) model.Query[widget.Widget] {
	q.fail("unsupported limit operation")
	return q
}

func (q *widgetQuery) Offset(int) model.Query[widget.Widget] {
	q.fail("unsupported offset operation")
	return q
}

func (q *widgetQuery) Get() ([]widget.Widget, error) {
	if q.err != nil {
		return nil, q.err
	}
	if q.hasPrimary {
		q.fail("filtered Get is unsupported; use First for a primary-key lookup")
		return nil, q.err
	}
	return q.repo.list(q.ctx)
}

func (q *widgetQuery) First() (widget.Widget, error) {
	if q.err != nil {
		return widget.Widget{}, q.err
	}
	if !q.hasPrimary {
		q.fail("First requires a primary-key WhereEq filter")
		return widget.Widget{}, q.err
	}
	id, ok := q.primaryValue.(string)
	if !ok {
		q.fail("primary-key value must be string, got %T", q.primaryValue)
		return widget.Widget{}, q.err
	}
	return q.repo.find(q.ctx, id)
}

func (q *widgetQuery) Paginate(limit, offset int) (model.Page[widget.Widget], error) {
	if q.err != nil {
		return model.Page[widget.Widget]{}, q.err
	}
	if q.hasPrimary {
		q.fail("filtered Paginate is unsupported")
		return model.Page[widget.Widget]{}, q.err
	}
	items, err := q.repo.list(q.ctx)
	if err != nil {
		return model.Page[widget.Widget]{}, err
	}
	total := len(items)
	limit, offset = model.NormalizePage(limit, offset)
	if offset > len(items) {
		items = nil
	} else if offset > 0 {
		items = items[offset:]
	}
	if len(items) > limit {
		items = items[:limit]
	}
	return model.Page[widget.Widget]{Items: items, Total: total, Limit: limit, Offset: offset}, nil
}

func (q *widgetQuery) Count() (int, error) {
	if q.err != nil {
		return 0, q.err
	}
	if q.hasPrimary {
		q.fail("filtered Count is unsupported")
		return 0, q.err
	}
	items, err := q.repo.list(q.ctx)
	return len(items), err
}
