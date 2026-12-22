package work

import (
	"context"
	"fmt"
	"time"

	"github.com/jordanbrauer/hex/model"
)

// Lifecycle event names emitted after a project or task transaction finishes.
const (
	EventProjectCommitted  = "project.committed"
	EventProjectRolledBack = "project.rolled_back"
	EventTaskCommitted     = "task.committed"
	EventTaskRolledBack    = "task.rolled_back"
)

// ProjectHooks stamps timestamps inside the action transaction and emits
// project events after commit or rollback.
func ProjectHooks(now func() time.Time, emit func(event string, data ...any) error) model.Hooks {
	return hooks[Project]("project", EventProjectCommitted, EventProjectRolledBack, now, emit, func(p *Project, ts time.Time, create bool) {
		if create {
			p.CreatedAt = ts
		}

		p.UpdatedAt = ts
	})
}

// TaskHooks stamps timestamps inside the action transaction and emits task
// events after commit or rollback.
func TaskHooks(now func() time.Time, emit func(event string, data ...any) error) model.Hooks {
	return hooks[Task]("task", EventTaskCommitted, EventTaskRolledBack, now, emit, func(t *Task, ts time.Time, create bool) {
		if create {
			t.CreatedAt = ts
		}

		t.UpdatedAt = ts
	})
}

func hooks[T any](
	label, committed, rolledBack string,
	now func() time.Time,
	emit func(event string, data ...any) error,
	stamp func(*T, time.Time, bool),
) model.Hooks {
	if now == nil {
		now = time.Now
	}

	apply := func(input any, create bool) (any, error) {
		value, ok := input.(T)
		if !ok {
			return nil, fmt.Errorf("work hook: expected %T input, got %T", *new(T), input)
		}

		stamp(&value, now().UTC(), create)

		return value, nil
	}

	return model.Hooks{
		BeforeCreate: func(_ context.Context, call *model.HookCall) error {
			input, err := apply(call.Input, true)
			if err != nil {
				return err
			}

			call.Input = input

			return nil
		},
		BeforeUpdate: func(_ context.Context, call *model.HookCall) error {
			input, err := apply(call.Input, false)
			if err != nil {
				return err
			}

			call.Input = input

			return nil
		},
		AfterCommit: func(_ context.Context, call *model.HookCall) error {
			if emit == nil {
				return nil
			}

			return emit(committed, call.Action.Name)
		},
		AfterRollback: func(_ context.Context, call *model.HookCall) error {
			if emit == nil {
				return nil
			}

			return emit(rolledBack, call.Action.Name, call.Err)
		},
	}
}
