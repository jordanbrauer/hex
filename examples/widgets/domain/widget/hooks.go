package widget

import (
	"context"
	"fmt"
	"time"

	"github.com/jordanbrauer/hex/model"
)

// Lifecycle event names emitted by the Widget hooks after a transaction has
// finished. Subscribers run outside the transaction so side effects never
// hold a database lock.
const (
	EventCommitted  = "widget.committed"
	EventRolledBack = "widget.rolled_back"
)

// Hooks returns the Widget model's lifecycle hooks. BeforeCreate and
// BeforeUpdate stamp timestamps inside the action transaction; AfterCommit
// and AfterRollback publish events outside it.
func Hooks(now func() time.Time, emit func(event string, data ...any) error) model.Hooks {
	if now == nil {
		now = time.Now
	}

	stamp := func(input any, create bool) (any, error) {
		widget, ok := input.(Widget)
		if !ok {
			return nil, fmt.Errorf("widget hook: expected Widget input, got %T", input)
		}

		timestamp := now().UTC()
		if create {
			widget.CreatedAt = timestamp
		}

		widget.UpdatedAt = timestamp

		return widget, nil
	}

	return model.Hooks{
		BeforeCreate: func(_ context.Context, call *model.HookCall) error {
			input, err := stamp(call.Input, true)
			if err != nil {
				return err
			}

			call.Input = input

			return nil
		},
		BeforeUpdate: func(_ context.Context, call *model.HookCall) error {
			input, err := stamp(call.Input, false)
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

			return emit(EventCommitted, call.Action.Name)
		},
		AfterRollback: func(_ context.Context, call *model.HookCall) error {
			if emit == nil {
				return nil
			}

			return emit(EventRolledBack, call.Action.Name, call.Err)
		},
	}
}
