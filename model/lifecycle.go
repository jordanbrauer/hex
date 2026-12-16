package model

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex/errors"
)

// actionTx tracks the transaction state for one action invocation. An owned
// transaction was opened by this pipeline and is committed or rolled back
// here. Read actions and repositories without Transactor run with no
// transaction at all. Dispatcher actions refuse to start inside an already
// active transaction so after_commit/after_rollback never fire out of order;
// multi-step actions compose via RunInTransaction inside their handler.
type actionTx struct {
	parent context.Context
	ctx    context.Context
	tx     Transaction
	owns   bool
}

// runActionLifecycle runs validation -> policy -> transaction -> before hooks
// -> persistence -> after hooks -> commit -> after_commit/after_rollback.
// Validation and policy run in the dispatcher before this function, so
// invalid or denied calls never open a transaction or run hooks.
//
// Transaction performance: per-write transactions are short, local, DB-only
// units, so BEGIN/COMMIT adds little over a single-row statement/network cost
// while keeping writes atomic. The risks are long transactions (external calls
// or waits inside hooks), hot-write lock contention, and bounded-pool
// exhaustion from slow hooks. Keep in-transaction hooks local, move side
// effects/domain events to AfterCommit, and use ActionSpec.Transactional=false
// (with RunInTransaction for multi-step work) for single-statement, idempotent,
// or bulk actions, or where benchmarks show a real bottleneck.
func runActionLifecycle(ctx context.Context, call ActionCall, handler ExecuteFunc) (any, error) {
	if _, active := TransactionFromContext(ctx); active {
		return nil, errors.New(errors.CodeConflict,
			"model: action cannot run inside an active transaction; use RunInTransaction within the action handler")
	}

	state, err := startActionTransaction(ctx, call)
	if err != nil {
		return nil, runAfterRollback(ctx, call, nil, err)
	}

	hooks := call.Model.hooks
	hook := &HookCall{
		Model:       call.Model,
		Action:      call.Action,
		Phase:       HookPhaseBefore,
		Input:       call.Input,
		Transaction: state.tx,
	}

	if err := invokeHook(state.ctx, hookLabel(call.Action, HookPhaseBefore), beforeHook(hooks, call.Action.Kind), hook); err != nil {
		return nil, abortAction(state, call, hook, err)
	}

	call.Input = hook.Input

	output, err := handler(state.ctx, call)
	if err != nil {
		return nil, abortAction(state, call, hook, err)
	}

	hook.Output = output
	hook.Phase = HookPhaseAfter

	if err := invokeHook(state.ctx, hookLabel(call.Action, HookPhaseAfter), afterHook(hooks, call.Action.Kind), hook); err != nil {
		return nil, abortAction(state, call, hook, err)
	}

	output = hook.Output

	if state.owns {
		if err := state.tx.Commit(state.ctx); err != nil {
			return nil, abortAction(state, call, hook, err)
		}
	}

	commitHook := &HookCall{
		Model:  call.Model,
		Action: call.Action,
		Phase:  HookPhaseAfterCommit,
		Input:  call.Input,
		Output: output,
	}

	if err := invokeHook(contextWithoutTransaction(ctx), string(HookPhaseAfterCommit), hooks.AfterCommit, commitHook); err != nil {
		return nil, err
	}

	return commitHook.Output, nil
}

func startActionTransaction(ctx context.Context, call ActionCall) (actionTx, error) {
	state := actionTx{parent: ctx, ctx: ctx}

	if !call.Action.Transactional || isNilRepository(call.Model.repository) {
		return state, nil
	}

	transactor, ok := call.Model.repository.(Transactor)
	if !ok {
		return state, nil
	}

	txCtx, tx, err := transactor.Begin(ctx)
	if err != nil {
		return state, err
	}

	if tx == nil {
		return state, errors.New(errors.CodeInternal, "model: repository Begin returned nil transaction")
	}

	if txCtx == nil {
		txCtx = ctx
	}

	state.ctx = contextWithTransaction(txCtx, tx)
	state.tx = tx
	state.owns = true

	return state, nil
}

func abortAction(state actionTx, call ActionCall, source *HookCall, cause error) error {
	var rollbackErr error

	if state.owns && state.tx != nil {
		rollbackErr = state.tx.Rollback(state.ctx)
	}

	err := runAfterRollback(state.parent, call, source, cause)

	if rollbackErr != nil {
		return errors.Join(err, rollbackErr)
	}

	return err
}

func runAfterRollback(ctx context.Context, call ActionCall, source *HookCall, cause error) error {
	hook := &HookCall{
		Model:  call.Model,
		Action: call.Action,
		Phase:  HookPhaseAfterRollback,
		Input:  call.Input,
		Err:    cause,
	}

	if source != nil {
		hook.Input = source.Input
		hook.Output = source.Output
	}

	if err := invokeHook(contextWithoutTransaction(ctx), string(HookPhaseAfterRollback), call.Model.hooks.AfterRollback, hook); err != nil {
		return errors.Join(cause, err)
	}

	return cause
}

func invokeHook(ctx context.Context, name string, hook HookFunc, call *HookCall) error {
	if hook == nil {
		return nil
	}

	if err := hook(ctx, call); err != nil {
		return fmt.Errorf("%s hook: %w", name, err)
	}

	return nil
}
