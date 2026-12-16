package model

import "context"

// HookPhase identifies where in the action lifecycle a hook runs.
type HookPhase string

const (
	// HookPhaseBefore runs after any action transaction begins and before
	// repository persistence.
	HookPhaseBefore HookPhase = "before"
	// HookPhaseAfter runs after repository persistence and before commit.
	HookPhaseAfter HookPhase = "after"
	// HookPhaseAfterCommit runs after the transaction commits (or after a
	// non-transactional action completes successfully), outside any
	// transaction.
	HookPhaseAfterCommit HookPhase = "after_commit"
	// HookPhaseAfterRollback runs after a failure has rolled back any open
	// transaction, outside that transaction.
	HookPhaseAfterRollback HookPhase = "after_rollback"
)

// HookCall is the model/action state passed to a lifecycle hook. Before hooks
// may replace Input; after hooks and after_commit may replace Output. The Err
// field is populated for after_rollback hooks.
//
// Hooks inside a transaction must stay short, local, and database-safe: they
// must not perform external I/O (HTTP or LLM/tool calls, queue waits, email).
// Move side effects and domain events to AfterCommit, which runs after the
// transaction has committed, or use AfterRollback for compensating cleanup.
// AfterCommit is the adapter boundary for hex/events or hex/queue publishers;
// model core deliberately imports neither. Transaction is non-nil only for
// hooks inside an active transaction and is always nil for AfterCommit and
// AfterRollback.
type HookCall struct {
	Model       *ModelSchema
	Action      Action
	Phase       HookPhase
	Input       any
	Output      any
	Err         error
	Transaction Transaction
}

// HookFunc is one lifecycle hook callback.
type HookFunc func(ctx context.Context, call *HookCall) error

// Hooks holds optional model-level lifecycle callbacks. Zero-value fields are
// skipped. Store, update, and destroy actions run their kind-specific
// before/after hooks; custom actions and default read actions use BeforeAction
// and AfterAction. AfterCommit and AfterRollback run after the transaction has
// finished, outside the transaction, with HookCall.Transaction nil. They run
// for every action: for read and non-transactional actions they run after
// successful completion or failure respectively because no transaction is
// open.
type Hooks struct {
	// BeforeCreate runs inside the transaction before store persistence.
	BeforeCreate HookFunc
	// AfterCreate runs inside the transaction after store persistence.
	AfterCreate HookFunc
	// BeforeUpdate runs inside the transaction before update persistence.
	BeforeUpdate HookFunc
	// AfterUpdate runs inside the transaction after update persistence.
	AfterUpdate HookFunc
	// BeforeDestroy runs inside the transaction before destroy persistence.
	BeforeDestroy HookFunc
	// AfterDestroy runs inside the transaction after destroy persistence.
	AfterDestroy HookFunc
	// BeforeAction runs before custom actions (inside their transaction when
	// transactional) and default read actions (outside any transaction).
	BeforeAction HookFunc
	// AfterAction runs after custom actions (inside their transaction when
	// transactional) and default read actions (outside any transaction).
	AfterAction HookFunc
	// AfterCommit runs outside the transaction after a successful action.
	AfterCommit HookFunc
	// AfterRollback runs outside the transaction after a failed action.
	AfterRollback HookFunc
}

// WithHooks attaches model lifecycle hooks. Multiple WithHooks options merge
// non-nil callbacks; later options override callbacks for the same field.
func WithHooks(hooks Hooks) Option {
	return func(opts *definitionOptions) {
		opts.hooksSet = true
		mergeHook(&opts.hooks.BeforeCreate, hooks.BeforeCreate)
		mergeHook(&opts.hooks.AfterCreate, hooks.AfterCreate)
		mergeHook(&opts.hooks.BeforeUpdate, hooks.BeforeUpdate)
		mergeHook(&opts.hooks.AfterUpdate, hooks.AfterUpdate)
		mergeHook(&opts.hooks.BeforeDestroy, hooks.BeforeDestroy)
		mergeHook(&opts.hooks.AfterDestroy, hooks.AfterDestroy)
		mergeHook(&opts.hooks.BeforeAction, hooks.BeforeAction)
		mergeHook(&opts.hooks.AfterAction, hooks.AfterAction)
		mergeHook(&opts.hooks.AfterCommit, hooks.AfterCommit)
		mergeHook(&opts.hooks.AfterRollback, hooks.AfterRollback)
	}
}

func mergeHook(target *HookFunc, source HookFunc) {
	if source != nil {
		*target = source
	}
}

func hookLabel(action Action, phase HookPhase) string {
	switch action.Kind {
	case ActionKindStore:
		if phase == HookPhaseBefore {
			return "before_create"
		}

		return "after_create"
	case ActionKindUpdate:
		if phase == HookPhaseBefore {
			return "before_update"
		}

		return "after_update"
	case ActionKindDestroy:
		if phase == HookPhaseBefore {
			return "before_destroy"
		}

		return "after_destroy"
	default:
		if phase == HookPhaseBefore {
			return "before_action"
		}

		return "after_action"
	}
}

func beforeHook(hooks Hooks, kind ActionKind) HookFunc {
	switch kind {
	case ActionKindStore:
		return hooks.BeforeCreate
	case ActionKindUpdate:
		return hooks.BeforeUpdate
	case ActionKindDestroy:
		return hooks.BeforeDestroy
	default:
		return hooks.BeforeAction
	}
}

func afterHook(hooks Hooks, kind ActionKind) HookFunc {
	switch kind {
	case ActionKindStore:
		return hooks.AfterCreate
	case ActionKindUpdate:
		return hooks.AfterUpdate
	case ActionKindDestroy:
		return hooks.AfterDestroy
	default:
		return hooks.AfterAction
	}
}
