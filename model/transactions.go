package model

import (
	"context"

	"github.com/jordanbrauer/hex/errors"
)

// Transaction represents an in-flight repository transaction opened by a
// Transactor. Implementations route repository operations through the
// transaction and finalise it with a successful Commit or a Rollback. The
// action pipeline calls Rollback defensively after a failed Commit, so
// implementations should treat a Rollback on a closed transaction as a no-op.
type Transaction interface {
	// Commit flushes the transaction's work and closes it.
	Commit(ctx context.Context) error
	// Rollback discards the transaction's work and closes it.
	Rollback(ctx context.Context) error
}

// Transactor is the optional transactional capability of a repository port.
// Repositories that implement Transactor participate in the action pipeline's
// automatic write transactions: transactional write actions call Begin, pass
// the returned context through hooks and handlers, and call Commit on success
// or Rollback on failure. Repositories that do not implement Transactor run in
// autocommit mode with no BEGIN/COMMIT calls.
type Transactor interface {
	// Begin opens a transaction and returns the context repository operations
	// must use to join it. When the returned context is nil the original is
	// used. The model layer binds the returned Transaction so
	// TransactionFromContext can find it.
	Begin(ctx context.Context) (context.Context, Transaction, error)
}

type transactionContextKey struct{}

type noTransaction struct{}

func contextWithTransaction(ctx context.Context, tx Transaction) context.Context {
	return context.WithValue(ctx, transactionContextKey{}, tx)
}

// contextWithoutTransaction masks any model transaction on ctx so
// after_commit and after_rollback hooks always observe a transaction-free
// context, even when an outer caller passed in a transaction context.
func contextWithoutTransaction(ctx context.Context) context.Context {
	return context.WithValue(ctx, transactionContextKey{}, noTransaction{})
}

// TransactionFromContext returns the active repository transaction bound to
// ctx by the action pipeline or RunInTransaction. Repository adapters use it
// to route their operations onto the active transaction. It returns nil and
// false when no transaction is active, including inside after_commit and
// after_rollback hooks.
func TransactionFromContext(ctx context.Context) (Transaction, bool) {
	if ctx == nil {
		return nil, false
	}

	tx, ok := ctx.Value(transactionContextKey{}).(Transaction)
	if !ok || tx == nil {
		return nil, false
	}

	return tx, true
}

// RunInTransaction runs fn inside a repository transaction. If ctx already
// carries an active transaction (an enclosing action pipeline or outer
// RunInTransaction), fn joins it and the outer owner decides commit or
// rollback. The active transaction is one per context, so nested calls for
// another repository in the same context join the same transaction. Otherwise
// repo is asked to Begin when it implements Transactor;
// success commits and an error rolls back. Repositories without Transactor
// run fn directly in autocommit mode. Use it from multi-step custom actions,
// especially actions that opted out with Transactional(false), as the
// explicit repository transaction escape hatch.
func RunInTransaction(ctx context.Context, repo any, fn func(ctx context.Context) error) error {
	if fn == nil {
		return errors.New(errors.CodeInvalidArgument, "model: nil transaction function")
	}

	if ctx == nil {
		ctx = context.Background()
	}

	if _, ok := TransactionFromContext(ctx); ok {
		return fn(ctx)
	}

	if isNilRepository(repo) {
		return fn(ctx)
	}

	transactor, ok := repo.(Transactor)
	if !ok {
		return fn(ctx)
	}

	txCtx, tx, err := transactor.Begin(ctx)
	if err != nil {
		return err
	}

	if tx == nil {
		return errors.New(errors.CodeInternal, "model: repository Begin returned nil transaction")
	}

	if txCtx == nil {
		txCtx = ctx
	}

	txCtx = contextWithTransaction(txCtx, tx)

	if fnErr := fn(txCtx); fnErr != nil {
		return rollbackTransaction(txCtx, tx, fnErr)
	}

	if err := tx.Commit(txCtx); err != nil {
		return rollbackTransaction(txCtx, tx, err)
	}

	return nil
}

func rollbackTransaction(ctx context.Context, tx Transaction, cause error) error {
	if rollbackErr := tx.Rollback(ctx); rollbackErr != nil {
		return errors.Join(cause, rollbackErr)
	}

	return cause
}
