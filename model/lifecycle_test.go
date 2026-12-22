package model_test

import (
	"context"
	"embed"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
)

//go:embed testdata/lifecycle.json
var lifecycleTestdata embed.FS

type lifecycleTx struct {
	repo   *lifecycleRepo
	active bool
}

func (t *lifecycleTx) Commit(ctx context.Context) error {
	t.repo.record("commit")
	t.repo.commits++
	t.active = false
	t.repo.activeTx = nil

	return t.repo.commitErr
}

func (t *lifecycleTx) Rollback(ctx context.Context) error {
	t.repo.record("rollback")
	t.repo.rollbacks++
	t.active = false
	t.repo.activeTx = nil

	return t.repo.rollbackErr
}

type lifecycleRepo struct {
	records     map[string]Record
	events      []string
	txSeen      map[string]bool
	methodErrs  map[string]error
	beginErr    error
	commitErr   error
	rollbackErr error
	begins      int
	commits     int
	rollbacks   int
	activeTx    *lifecycleTx
}

var _ model.CRUDRepository[Record, string] = (*lifecycleRepo)(nil)
var _ model.Transactor = (*lifecycleRepo)(nil)

func newLifecycleRepo() *lifecycleRepo {
	return &lifecycleRepo{
		records:    make(map[string]Record),
		txSeen:     make(map[string]bool),
		methodErrs: make(map[string]error),
	}
}

func (r *lifecycleRepo) record(event string) {
	r.events = append(r.events, event)
}

func (r *lifecycleRepo) recordMethod(ctx context.Context, event, method string) error {
	r.record(event)

	if _, ok := model.TransactionFromContext(ctx); ok {
		r.txSeen[method] = true
	}

	return r.methodErrs[method]
}

func (r *lifecycleRepo) Begin(ctx context.Context) (context.Context, model.Transaction, error) {
	r.record("begin")
	r.begins++

	if r.beginErr != nil {
		return nil, nil, r.beginErr
	}

	if r.activeTx != nil {
		return nil, nil, errors.New(errors.CodeConflict, "nested transaction begin")
	}

	tx := &lifecycleTx{repo: r, active: true}
	r.activeTx = tx

	return ctx, tx, nil
}

func (r *lifecycleRepo) Query(ctx context.Context) model.Query[Record] {
	return newDelegatingQuery(ctx, r.List, func(ctx context.Context, id any) (Record, error) {
		text, _ := id.(string)
		return r.Get(ctx, text)
	})
}

func (r *lifecycleRepo) List(ctx context.Context, _ fixtureListQuery) ([]Record, error) {
	if err := r.recordMethod(ctx, "list", "list"); err != nil {
		return nil, err
	}

	out := make([]Record, 0, len(r.records))
	for _, record := range r.records {
		out = append(out, record)
	}

	return out, nil
}

func (r *lifecycleRepo) Get(ctx context.Context, id string) (Record, error) {
	if err := r.recordMethod(ctx, "get", "get"); err != nil {
		return Record{}, err
	}

	record, ok := r.records[id]
	if !ok {
		return Record{}, errors.New(errors.CodeNotFound, "record not found")
	}

	return record, nil
}

func (r *lifecycleRepo) Create(ctx context.Context, input Record) (Record, error) {
	if err := r.recordMethod(ctx, "create", "create"); err != nil {
		return Record{}, err
	}

	r.records[input.ID] = input

	return input, nil
}

func (r *lifecycleRepo) Update(ctx context.Context, id string, input Record) (Record, error) {
	if err := r.recordMethod(ctx, "update", "update"); err != nil {
		return Record{}, err
	}

	input.ID = id
	r.records[id] = input

	return input, nil
}

func (r *lifecycleRepo) Delete(ctx context.Context, id string) error {
	if err := r.recordMethod(ctx, "delete", "delete"); err != nil {
		return err
	}

	delete(r.records, id)

	return nil
}

type capturedHook struct {
	name        string
	phase       model.HookPhase
	action      string
	input       any
	output      any
	err         error
	transaction model.Transaction
	ctxHasTx    bool
}

type hookRecorder struct {
	repo  *lifecycleRepo
	errs  map[string]error
	calls []capturedHook
}

func newHookRecorder(repo *lifecycleRepo) *hookRecorder {
	return &hookRecorder{repo: repo, errs: make(map[string]error)}
}

func (h *hookRecorder) hook(name string) model.HookFunc {
	return func(ctx context.Context, call *model.HookCall) error {
		h.repo.record(name)

		_, ctxHasTx := model.TransactionFromContext(ctx)
		h.calls = append(h.calls, capturedHook{
			name:        name,
			phase:       call.Phase,
			action:      call.Action.Name,
			input:       call.Input,
			output:      call.Output,
			err:         call.Err,
			transaction: call.Transaction,
			ctxHasTx:    ctxHasTx,
		})

		return h.errs[name]
	}
}

func (h *hookRecorder) hooks() model.Hooks {
	return model.Hooks{
		BeforeCreate:  h.hook("before_create"),
		AfterCreate:   h.hook("after_create"),
		BeforeUpdate:  h.hook("before_update"),
		AfterUpdate:   h.hook("after_update"),
		BeforeDestroy: h.hook("before_destroy"),
		AfterDestroy:  h.hook("after_destroy"),
		BeforeAction:  h.hook("before_action"),
		AfterAction:   h.hook("after_action"),
		AfterCommit:   h.hook("after_commit"),
		AfterRollback: h.hook("after_rollback"),
	}
}

func (h *hookRecorder) find(t *testing.T, name string) capturedHook {
	t.Helper()

	for _, call := range h.calls {
		if call.name == name {
			return call
		}
	}

	t.Fatalf("hook %q did not run; calls = %+v", name, h.calls)

	return capturedHook{}
}

func loadLifecycleFixture(t *testing.T) map[string][]string {
	t.Helper()

	raw, err := lifecycleTestdata.ReadFile("testdata/lifecycle.json")
	if err != nil {
		t.Fatalf("read lifecycle fixture: %v", err)
	}

	var fixture map[string][]string
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("decode lifecycle fixture: %v", err)
	}

	return fixture
}

func lifecycleDispatcher(t *testing.T, repo *lifecycleRepo, hooks model.Hooks, extra ...model.Option) *model.Dispatcher {
	t.Helper()

	opts := []model.Option{
		model.WithRepository(repo),
		model.WithHooks(hooks),
		model.WithAction(model.ActionSpec[PublishInput, PublishOutput]{
			Name: "publish",
			Handler: func(ctx context.Context, input PublishInput) (PublishOutput, error) {
				repo.record("handler")

				return PublishOutput{
					Record:    Record{ID: input.ID, Name: "Published"},
					Published: true,
				}, nil
			},
		}),
	}
	opts = append(opts, extra...)

	return newRecordDispatcher(t, model.Define[Record](opts...))
}

type hookOrderCase struct {
	name     string
	key      string
	action   string
	input    any
	seed     bool
	wantTx   bool
	repoCall string
	wantSeen bool
}

func TestLifecycle_hookOrderMatchesFixture(t *testing.T) {
	fixture := loadLifecycleFixture(t)

	cases := []hookOrderCase{
		{name: "store", key: "store", action: model.ActionStore, input: Record{ID: "r1", Name: "Valid"}, wantTx: true, repoCall: "create", wantSeen: true},
		{name: "update", key: "update", action: model.ActionUpdate, input: Record{ID: "r1", Name: "Updated"}, seed: true, wantTx: true, repoCall: "update", wantSeen: true},
		{name: "destroy", key: "destroy", action: model.ActionDestroy, input: "r1", seed: true, wantTx: true, repoCall: "delete", wantSeen: true},
		{name: "custom", key: "custom", action: "publish", input: PublishInput{ID: "r1", Channel: "email"}, wantTx: true},
		{name: "index", key: "index", action: model.ActionIndex, input: map[string]any{}, repoCall: "list", wantSeen: false},
		{name: "show", key: "show", action: model.ActionShow, input: "r1", seed: true, repoCall: "get", wantSeen: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runHookOrderCase(t, fixture, tc)
		})
	}
}

func runHookOrderCase(t *testing.T, fixture map[string][]string, tc hookOrderCase) {
	t.Helper()

	repo := newLifecycleRepo()
	if tc.seed {
		repo.records["r1"] = Record{ID: "r1", Name: "Seed"}
	}

	recorder := newHookRecorder(repo)
	dispatcher := lifecycleDispatcher(t, repo, recorder.hooks())

	if _, err := dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Record",
		Action: tc.action,
		Input:  tc.input,
	}); err != nil {
		t.Fatalf("Invoke %s: %v", tc.action, err)
	}

	if want := fixture[tc.key]; !reflect.DeepEqual(repo.events, want) {
		t.Errorf("events = %v, want %v", repo.events, want)
	}

	assertHookOrderTx(t, repo, tc)
}

func assertHookOrderTx(t *testing.T, repo *lifecycleRepo, tc hookOrderCase) {
	t.Helper()

	if tc.wantTx {
		if repo.begins != 1 || repo.commits != 1 || repo.rollbacks != 0 {
			t.Errorf("tx counts begin/commit/rollback = %d/%d/%d, want 1/1/0",
				repo.begins, repo.commits, repo.rollbacks)
		}
	} else if repo.begins != 0 || repo.commits != 0 || repo.rollbacks != 0 {
		t.Errorf("read action tx counts = %d/%d/%d, want 0/0/0",
			repo.begins, repo.commits, repo.rollbacks)
	}

	if tc.repoCall != "" && repo.txSeen[tc.repoCall] != tc.wantSeen {
		t.Errorf("repo method %s saw tx = %v, want %v",
			tc.repoCall, repo.txSeen[tc.repoCall], tc.wantSeen)
	}
}

func TestLifecycle_hooksSeeTransactionOnlyInsideTheTransaction(t *testing.T) {
	repo := newLifecycleRepo()
	recorder := newHookRecorder(repo)
	dispatcher := lifecycleDispatcher(t, repo, recorder.hooks())

	if _, err := dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Record",
		Action: model.ActionStore,
		Input:  Record{ID: "r1", Name: "Valid"},
	}); err != nil {
		t.Fatalf("Invoke store: %v", err)
	}

	for _, name := range []string{"before_create", "after_create"} {
		call := recorder.find(t, name)
		if call.transaction == nil || !call.ctxHasTx {
			t.Errorf("%s transaction/ctxHasTx = %v/%v, want active tx", name, call.transaction, call.ctxHasTx)
		}

		if call.phase != model.HookPhaseBefore && call.phase != model.HookPhaseAfter {
			t.Errorf("%s phase = %q", name, call.phase)
		}
	}

	commit := recorder.find(t, "after_commit")
	if commit.transaction != nil || commit.ctxHasTx {
		t.Errorf("after_commit transaction/ctxHasTx = %v/%v, want nil/false", commit.transaction, commit.ctxHasTx)
	}

	if commit.phase != model.HookPhaseAfterCommit {
		t.Errorf("after_commit phase = %q, want after_commit", commit.phase)
	}
}

func TestLifecycle_validationRunsBeforeTransactionAndHooks(t *testing.T) {
	repo := newLifecycleRepo()
	recorder := newHookRecorder(repo)
	dispatcher := lifecycleDispatcher(t, repo, recorder.hooks())

	_, err := dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Record",
		Action: model.ActionStore,
		Input:  Record{ID: "r1", Name: "x"},
	})
	if err == nil {
		t.Fatal("expected validation error")
	}

	if len(repo.events) != 0 {
		t.Errorf("events = %v, want none (no tx, hooks, or persistence)", repo.events)
	}

	if repo.begins != 0 {
		t.Errorf("Begin calls = %d, want 0", repo.begins)
	}

	if _, err := dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Record",
		Action: "publish",
		Input:  PublishInput{ID: "", Channel: "carrier_pigeon"},
	}); err == nil {
		t.Fatal("expected custom validation error")
	}

	if len(repo.events) != 0 || repo.begins != 0 {
		t.Errorf("custom invalid input ran events=%v begins=%d", repo.events, repo.begins)
	}
}

func TestLifecycle_persistenceErrorRollsBackAndRunsAfterRollback(t *testing.T) {
	fixture := loadLifecycleFixture(t)
	repo := newLifecycleRepo()
	repo.methodErrs["create"] = errors.New(errors.CodeConflict, "duplicate record")
	recorder := newHookRecorder(repo)
	dispatcher := lifecycleDispatcher(t, repo, recorder.hooks())

	_, err := dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Record",
		Action: model.ActionStore,
		Input:  Record{ID: "r1", Name: "Valid"},
	})
	if err == nil {
		t.Fatal("expected persistence error")
	}

	if code := errors.CodeOf(err); code != errors.CodeConflict {
		t.Errorf("code = %v, want CodeConflict", code)
	}

	assertModelErrorContext(t, err, "Record", "store")

	if want := fixture["store_rollback"]; !reflect.DeepEqual(repo.events, want) {
		t.Errorf("events = %v, want %v", repo.events, want)
	}

	if repo.rollbacks != 1 || repo.commits != 0 {
		t.Errorf("rollbacks/commits = %d/%d, want 1/0", repo.rollbacks, repo.commits)
	}

	rollback := recorder.find(t, "after_rollback")
	if rollback.transaction != nil || rollback.ctxHasTx {
		t.Errorf("after_rollback transaction/ctxHasTx = %v/%v, want nil/false",
			rollback.transaction, rollback.ctxHasTx)
	}

	if rollback.err == nil || rollback.phase != model.HookPhaseAfterRollback {
		t.Errorf("after_rollback err/phase = %v/%q", rollback.err, rollback.phase)
	}

	if _, ok := recorder.findOptional("after_commit"); ok {
		t.Error("after_commit ran after rollback")
	}
}

func (h *hookRecorder) findOptional(name string) (capturedHook, bool) {
	for _, call := range h.calls {
		if call.name == name {
			return call, true
		}
	}

	return capturedHook{}, false
}

func TestLifecycle_hookErrorsRollBackAndRunAfterRollback(t *testing.T) {
	cases := []struct {
		name       string
		action     string
		input      any
		failHook   string
		wantEvents []string
		wantCode   errors.Code
	}{
		{
			name:       "before hook error",
			action:     model.ActionStore,
			input:      Record{ID: "r1", Name: "Valid"},
			failHook:   "before_create",
			wantEvents: []string{"begin", "before_create", "rollback", "after_rollback"},
			wantCode:   errors.CodeConflict,
		},
		{
			name:       "after hook error",
			action:     model.ActionStore,
			input:      Record{ID: "r1", Name: "Valid"},
			failHook:   "after_create",
			wantEvents: []string{"begin", "before_create", "create", "after_create", "rollback", "after_rollback"},
			wantCode:   errors.CodeConflict,
		},
		{
			name:       "before action error",
			action:     "publish",
			input:      PublishInput{ID: "r1", Channel: "email"},
			failHook:   "before_action",
			wantEvents: []string{"begin", "before_action", "rollback", "after_rollback"},
			wantCode:   errors.CodeConflict,
		},
		{
			name:       "after action error",
			action:     "publish",
			input:      PublishInput{ID: "r1", Channel: "email"},
			failHook:   "after_action",
			wantEvents: []string{"begin", "before_action", "handler", "after_action", "rollback", "after_rollback"},
			wantCode:   errors.CodeConflict,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newLifecycleRepo()
			recorder := newHookRecorder(repo)
			recorder.errs[tc.failHook] = errors.New(errors.CodeConflict, "boom")
			dispatcher := lifecycleDispatcher(t, repo, recorder.hooks())

			_, err := dispatcher.Invoke(context.Background(), model.Invocation{
				Model:  "Record",
				Action: tc.action,
				Input:  tc.input,
			})
			if err == nil {
				t.Fatal("expected hook error")
			}

			if code := errors.CodeOf(err); code != tc.wantCode {
				t.Errorf("code = %v, want %v", code, tc.wantCode)
			}

			if !strings.Contains(err.Error(), tc.failHook) {
				t.Errorf("error %q does not name failing hook %q", err, tc.failHook)
			}

			if !reflect.DeepEqual(repo.events, tc.wantEvents) {
				t.Errorf("events = %v, want %v", repo.events, tc.wantEvents)
			}

			if repo.rollbacks != 1 || repo.commits != 0 {
				t.Errorf("rollbacks/commits = %d/%d, want 1/0", repo.rollbacks, repo.commits)
			}

			rollback := recorder.find(t, "after_rollback")
			if rollback.err == nil {
				t.Error("after_rollback did not receive the failure")
			}
		})
	}
}

func TestLifecycle_commitAndAfterCommitErrorsKeepTheirSemantics(t *testing.T) {
	t.Run("commit error rolls back and runs after_rollback", func(t *testing.T) {
		repo := newLifecycleRepo()
		repo.commitErr = errors.New(errors.CodeUnavailable, "commit failed")
		recorder := newHookRecorder(repo)
		dispatcher := lifecycleDispatcher(t, repo, recorder.hooks())

		_, err := dispatcher.Invoke(context.Background(), model.Invocation{
			Model:  "Record",
			Action: model.ActionStore,
			Input:  Record{ID: "r1", Name: "Valid"},
		})
		if err == nil || errors.CodeOf(err) != errors.CodeUnavailable {
			t.Fatalf("commit error = %v, want CodeUnavailable", err)
		}

		want := []string{"begin", "before_create", "create", "after_create", "commit", "rollback", "after_rollback"}
		if !reflect.DeepEqual(repo.events, want) {
			t.Errorf("events = %v, want %v", repo.events, want)
		}

		if _, ok := recorder.findOptional("after_commit"); ok {
			t.Error("after_commit ran after commit failure")
		}
	})

	t.Run("after_commit error does not roll back a committed transaction", func(t *testing.T) {
		repo := newLifecycleRepo()
		recorder := newHookRecorder(repo)
		recorder.errs["after_commit"] = errors.New(errors.CodeConflict, "side effect failed")
		dispatcher := lifecycleDispatcher(t, repo, recorder.hooks())

		_, err := dispatcher.Invoke(context.Background(), model.Invocation{
			Model:  "Record",
			Action: model.ActionStore,
			Input:  Record{ID: "r1", Name: "Valid"},
		})
		if err == nil || errors.CodeOf(err) != errors.CodeConflict {
			t.Fatalf("after_commit error = %v, want CodeConflict", err)
		}

		want := []string{"begin", "before_create", "create", "after_create", "commit", "after_commit"}
		if !reflect.DeepEqual(repo.events, want) {
			t.Errorf("events = %v, want %v", repo.events, want)
		}

		if repo.rollbacks != 0 {
			t.Errorf("rollbacks = %d, want 0 after commit", repo.rollbacks)
		}

		if _, ok := recorder.findOptional("after_rollback"); ok {
			t.Error("after_rollback ran after after_commit error")
		}
	})
}

func TestLifecycle_customActionOptOutSkipsTransactions(t *testing.T) {
	repo := newLifecycleRepo()
	recorder := newHookRecorder(repo)

	dispatcher := newRecordDispatcher(t, model.Define[Record](
		model.WithoutCRUD(),
		model.WithRepository(repo),
		model.WithHooks(recorder.hooks()),
		model.WithAction(model.ActionSpec[PublishInput, PublishOutput]{
			Name:          "publish",
			Transactional: model.Transactional(false),
			Handler: func(ctx context.Context, input PublishInput) (PublishOutput, error) {
				repo.record("handler")

				if _, ok := model.TransactionFromContext(ctx); ok {
					t.Error("opted-out action handler received a transaction")
				}

				return PublishOutput{Record: Record{ID: input.ID}}, nil
			},
		}),
	))

	if _, err := dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Record",
		Action: "publish",
		Input:  PublishInput{ID: "r1", Channel: "email"},
	}); err != nil {
		t.Fatalf("Invoke publish: %v", err)
	}

	want := []string{"before_action", "handler", "after_action", "after_commit"}
	if !reflect.DeepEqual(repo.events, want) {
		t.Errorf("events = %v, want %v", repo.events, want)
	}

	if repo.begins != 0 || repo.commits != 0 || repo.rollbacks != 0 {
		t.Errorf("tx counts = %d/%d/%d, want 0/0/0", repo.begins, repo.commits, repo.rollbacks)
	}

	for _, name := range []string{"before_action", "after_action", "after_commit"} {
		call := recorder.find(t, name)
		if call.transaction != nil || call.ctxHasTx {
			t.Errorf("%s transaction/ctxHasTx = %v/%v, want nil/false", name, call.transaction, call.ctxHasTx)
		}
	}
}

func TestLifecycle_optOutActionUsesExplicitTransaction(t *testing.T) {
	repo := newLifecycleRepo()
	recorder := newHookRecorder(repo)

	dispatcher := newRecordDispatcher(t, model.Define[Record](
		model.WithoutCRUD(),
		model.WithRepository(repo),
		model.WithHooks(recorder.hooks()),
		model.WithAction(model.ActionSpec[PublishInput, PublishOutput]{
			Name:          "publish",
			Transactional: model.Transactional(false),
			Handler: func(ctx context.Context, input PublishInput) (PublishOutput, error) {
				var out PublishOutput

				err := model.RunInTransaction(ctx, repo, func(txCtx context.Context) error {
					repo.record("handler")

					if _, ok := model.TransactionFromContext(txCtx); !ok {
						t.Error("explicit transaction context has no transaction")
					}

					if _, err := repo.Create(txCtx, Record{ID: input.ID, Name: "First"}); err != nil {
						return err
					}

					_, err := repo.Create(txCtx, Record{ID: input.ID + "-2", Name: "Second"})

					return err
				})
				out.Published = err == nil

				return out, err
			},
		}),
	))

	if _, err := dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Record",
		Action: "publish",
		Input:  PublishInput{ID: "r1", Channel: "email"},
	}); err != nil {
		t.Fatalf("Invoke publish: %v", err)
	}

	want := []string{"before_action", "begin", "handler", "create", "create", "commit", "after_action", "after_commit"}
	if !reflect.DeepEqual(repo.events, want) {
		t.Errorf("events = %v, want %v", repo.events, want)
	}

	if repo.begins != 1 || repo.commits != 1 || repo.rollbacks != 0 {
		t.Errorf("tx counts = %d/%d/%d, want 1/1/0", repo.begins, repo.commits, repo.rollbacks)
	}
}

func TestLifecycle_nestedExplicitTransactionJoinsActionTransaction(t *testing.T) {
	repo := newLifecycleRepo()
	recorder := newHookRecorder(repo)

	dispatcher := newRecordDispatcher(t, model.Define[Record](
		model.WithoutCRUD(),
		model.WithRepository(repo),
		model.WithHooks(recorder.hooks()),
		model.WithAction(model.ActionSpec[PublishInput, PublishOutput]{
			Name:          "publish",
			Transactional: model.Transactional(false),
			Handler: func(ctx context.Context, input PublishInput) (PublishOutput, error) {
				err := model.RunInTransaction(ctx, repo, func(txCtx context.Context) error {
					repo.record("handler")

					if err := model.RunInTransaction(txCtx, repo, func(nested context.Context) error {
						repo.record("nested")

						if _, ok := model.TransactionFromContext(nested); !ok {
							t.Error("nested context has no transaction")
						}

						return nil
					}); err != nil {
						return err
					}

					return errors.New(errors.CodeConflict, "inner failure")
				})
				if err == nil {
					t.Fatal("expected inner failure to abort explicit transaction")
				}

				return PublishOutput{}, err
			},
		}),
	))

	_, err := dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Record",
		Action: "publish",
		Input:  PublishInput{ID: "r1", Channel: "email"},
	})
	if err == nil || errors.CodeOf(err) != errors.CodeConflict {
		t.Fatalf("error = %v, want CodeConflict", err)
	}

	want := []string{"before_action", "begin", "handler", "nested", "rollback", "after_rollback"}
	if !reflect.DeepEqual(repo.events, want) {
		t.Errorf("events = %v, want %v", repo.events, want)
	}

	if repo.begins != 1 || repo.rollbacks != 1 || repo.commits != 0 {
		t.Errorf("tx counts = %d/%d/%d, want 1/1/0", repo.begins, repo.commits, repo.rollbacks)
	}
}

func TestRunInTransaction_directComposition(t *testing.T) {
	repo := newLifecycleRepo()
	ctx := context.Background()

	if err := model.RunInTransaction(ctx, repo, func(txCtx context.Context) error {
		repo.record("work")

		return model.RunInTransaction(txCtx, repo, func(context.Context) error {
			repo.record("nested")

			return nil
		})
	}); err != nil {
		t.Fatalf("RunInTransaction success: %v", err)
	}

	if repo.begins != 1 || repo.commits != 1 || repo.rollbacks != 0 {
		t.Errorf("success tx counts = %d/%d/%d, want 1/1/0", repo.begins, repo.commits, repo.rollbacks)
	}

	want := []string{"begin", "work", "nested", "commit"}
	if !reflect.DeepEqual(repo.events, want) {
		t.Errorf("events = %v, want %v", repo.events, want)
	}

	repo.events = nil

	err := model.RunInTransaction(ctx, repo, func(context.Context) error {
		return errors.New(errors.CodeConflict, "abort")
	})
	if err == nil || errors.CodeOf(err) != errors.CodeConflict {
		t.Fatalf("RunInTransaction error = %v, want CodeConflict", err)
	}

	want = []string{"begin", "rollback"}
	if !reflect.DeepEqual(repo.events, want) {
		t.Errorf("rollback events = %v, want %v", repo.events, want)
	}
}

func TestLifecycle_policyAllowsWithMetadata(t *testing.T) {
	repo := newLifecycleRepo()
	recorder := newHookRecorder(repo)
	ctx := context.WithValue(context.Background(), policyContextKey{}, "marker")

	var got model.PolicyRequest
	var gotCtxValue any
	dispatcher := lifecycleDispatcher(t, repo, recorder.hooks(), model.WithPolicy(model.PolicyFunc(
		func(ctx context.Context, request model.PolicyRequest) error {
			got = request
			gotCtxValue = ctx.Value(policyContextKey{})
			repo.record("policy")

			return nil
		},
	)))

	if _, err := dispatcher.Invoke(ctx, model.Invocation{
		Model:  "Record",
		Action: model.ActionStore,
		Input:  Record{ID: "r1", Name: "Valid"},
	}); err != nil {
		t.Fatalf("Invoke store: %v", err)
	}

	if got.Model != "Record" || got.Action != model.ActionStore || got.Kind != model.ActionKindStore {
		t.Errorf("PolicyRequest = %+v", got)
	}

	if input, ok := got.Input.(Record); !ok || input.ID != "r1" {
		t.Errorf("PolicyRequest.Input = %T %+v", got.Input, got.Input)
	}

	if gotCtxValue != "marker" {
		t.Errorf("policy context value = %v, want marker", gotCtxValue)
	}

	want := []string{"policy", "begin", "before_create", "create", "after_create", "commit", "after_commit"}
	if !reflect.DeepEqual(repo.events, want) {
		t.Errorf("events = %v, want %v", repo.events, want)
	}
}

func TestLifecycle_policyDeniesBeforeTransaction(t *testing.T) {
	repo := newLifecycleRepo()
	recorder := newHookRecorder(repo)
	dispatcher := lifecycleDispatcher(t, repo, recorder.hooks(), model.WithPolicy(model.PolicyFunc(
		func(context.Context, model.PolicyRequest) error {
			repo.record("policy")

			return errors.New(errors.CodeForbidden, "policy denied action")
		},
	)))

	_, err := dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Record",
		Action: model.ActionStore,
		Input:  Record{ID: "r1", Name: "Valid"},
	})
	if err == nil {
		t.Fatal("expected policy denial")
	}

	if code := errors.CodeOf(err); code != errors.CodeForbidden {
		t.Errorf("code = %v, want CodeForbidden", code)
	}

	assertModelErrorContext(t, err, "Record", "store")

	if want := []string{"policy"}; !reflect.DeepEqual(repo.events, want) {
		t.Errorf("events = %v, want %v", repo.events, want)
	}

	if repo.begins != 0 || repo.commits != 0 || repo.rollbacks != 0 {
		t.Errorf("tx counts = %d/%d/%d, want 0/0/0", repo.begins, repo.commits, repo.rollbacks)
	}
}

func TestLifecycle_validationFailureSkipsPolicy(t *testing.T) {
	repo := newLifecycleRepo()
	policyCalls := 0
	dispatcher := lifecycleDispatcher(t, repo, model.Hooks{}, model.WithPolicy(model.PolicyFunc(
		func(context.Context, model.PolicyRequest) error {
			policyCalls++

			return nil
		},
	)))

	if _, err := dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Record",
		Action: model.ActionStore,
		Input:  Record{ID: "r1", Name: "x"},
	}); err == nil {
		t.Fatal("expected validation error")
	}

	if policyCalls != 0 {
		t.Errorf("policy called %d times for invalid input, want 0", policyCalls)
	}

	if len(repo.events) != 0 || repo.begins != 0 {
		t.Errorf("invalid input ran events=%v begins=%d", repo.events, repo.begins)
	}
}

func TestLifecycle_defaultPolicyAllows(t *testing.T) {
	for _, tc := range []struct {
		name string
		opt  []model.Option
	}{
		{name: "no policy option"},
		{name: "nil policy option", opt: []model.Option{model.WithPolicy(nil)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := newLifecycleRepo()
			dispatcher := lifecycleDispatcher(t, repo, model.Hooks{}, tc.opt...)

			if _, err := dispatcher.Invoke(context.Background(), model.Invocation{
				Model:  "Record",
				Action: "publish",
				Input:  PublishInput{ID: "r1", Channel: "email"},
			}); err != nil {
				t.Fatalf("Invoke publish without policy: %v", err)
			}
		})
	}
}

type policyContextKey struct{}

func TestLifecycle_hooksCanReplaceInputAndOutput(t *testing.T) {
	repo := newLifecycleRepo()

	dispatcher := newRecordDispatcher(t, model.Define[Record](
		model.WithRepository(repo),
		model.WithHooks(model.Hooks{
			BeforeCreate: func(_ context.Context, call *model.HookCall) error {
				call.Input = Record{ID: "r1", Name: "FromHook"}
				return nil
			},
			AfterCreate: func(_ context.Context, call *model.HookCall) error {
				record := call.Output.(Record)
				record.Name += "!"
				call.Output = record

				return nil
			},
		}),
	))

	out, err := model.InvokeAs[Record](context.Background(), dispatcher, model.Invocation{
		Model:  "Record",
		Action: model.ActionStore,
		Input:  Record{ID: "r1", Name: "Original"},
	})
	if err != nil {
		t.Fatalf("Invoke store: %v", err)
	}

	if out.Name != "FromHook!" {
		t.Errorf("output Name = %q, want FromHook!", out.Name)
	}

	if repo.records["r1"].Name != "FromHook" {
		t.Errorf("persisted record = %+v", repo.records["r1"])
	}
}

func TestLifecycle_actionInsideActiveTransactionIsRejected(t *testing.T) {
	repo := newLifecycleRepo()
	recorder := newHookRecorder(repo)
	dispatcher := lifecycleDispatcher(t, repo, recorder.hooks())

	err := model.RunInTransaction(context.Background(), repo, func(txCtx context.Context) error {
		_, invokeErr := dispatcher.Invoke(txCtx, model.Invocation{
			Model:  "Record",
			Action: model.ActionStore,
			Input:  Record{ID: "r1", Name: "Valid"},
		})

		return invokeErr
	})
	if err == nil || errors.CodeOf(err) != errors.CodeConflict {
		t.Fatalf("nested action error = %v, want CodeConflict", err)
	}

	if !strings.Contains(err.Error(), "active transaction") {
		t.Errorf("error %q does not explain active transaction rejection", err)
	}

	assertModelErrorContext(t, err, "Record", "store")

	want := []string{"begin", "rollback"}
	if !reflect.DeepEqual(repo.events, want) {
		t.Errorf("events = %v, want %v", repo.events, want)
	}

	if repo.begins != 1 || repo.rollbacks != 1 || repo.commits != 0 {
		t.Errorf("tx counts = %d/%d/%d, want 1/1/0", repo.begins, repo.commits, repo.rollbacks)
	}

	if len(recorder.calls) != 0 {
		t.Errorf("hooks ran for rejected action: %+v", recorder.calls)
	}
}

func TestRunInTransaction_withoutTransactorRunsDirectly(t *testing.T) {
	repo := newRecordRepo()
	called := false

	if err := model.RunInTransaction(context.Background(), repo, func(ctx context.Context) error {
		called = true

		if _, ok := model.TransactionFromContext(ctx); ok {
			t.Error("non-transactor context unexpectedly carries a transaction")
		}

		return nil
	}); err != nil {
		t.Fatalf("RunInTransaction: %v", err)
	}

	if !called {
		t.Error("RunInTransaction did not run function for non-transactor repo")
	}

	if err := model.RunInTransaction(context.Background(), repo, nil); err == nil ||
		errors.CodeOf(err) != errors.CodeInvalidArgument {
		t.Errorf("nil fn error = %v, want CodeInvalidArgument", err)
	}
}
