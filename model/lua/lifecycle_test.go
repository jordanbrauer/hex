package modellua_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/jordanbrauer/hex/errors"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/model"
	modellua "github.com/jordanbrauer/hex/model/lua"
)

func TestAdapter_runsTransactionsAndHooksThroughDispatcher(t *testing.T) {
	t.Run("successful write commits and runs after_commit outside transaction", func(t *testing.T) {
		repo := newTransactionalWidgetRepo()
		log := &hookLog{}
		catalog := newWidgetCatalog(t, repo, hooksOption(log))
		env := newLuaEnv(t, catalog, modellua.Options{})

		if err := env.ExecString(fixture(t, "store.lua"), "store.lua"); err != nil {
			t.Fatalf("store.lua: %v", err)
		}

		begins, commits, rollbacks := repo.counts()
		if begins != 1 || commits != 1 || rollbacks != 0 {
			t.Errorf("tx counts = begin:%d commit:%d rollback:%d, want 1/1/0", begins, commits, rollbacks)
		}

		if !repo.createSawTransaction() {
			t.Error("repository Create did not receive the active transaction")
		}

		assertHookEvents(t, log.snapshot(), []hookEvent{
			{phase: model.HookPhaseBefore, hasTx: true, ctxTx: true},
			{phase: model.HookPhaseAfter, hasTx: true, ctxTx: true},
			{phase: model.HookPhaseAfterCommit, hasTx: false, ctxTx: false},
		})
	})

	t.Run("failed write rolls back and runs after_rollback", func(t *testing.T) {
		repo := newTransactionalWidgetRepo()
		repo.setError("Create", errors.New(errors.CodeInternal, "create failed"))
		log := &hookLog{}
		catalog := newWidgetCatalog(t, repo, hooksOption(log))
		env := newLuaEnv(t, catalog, modellua.Options{})

		if err := env.ExecString(fixture(t, "error_rollback.lua"), "error_rollback.lua"); err != nil {
			t.Fatalf("error_rollback.lua: %v", err)
		}

		begins, commits, rollbacks := repo.counts()
		if begins != 1 || commits != 0 || rollbacks != 1 {
			t.Errorf("tx counts = begin:%d commit:%d rollback:%d, want 1/0/1", begins, commits, rollbacks)
		}

		if !repo.createSawTransaction() {
			t.Error("repository Create did not receive the active transaction before failing")
		}

		assertHookEvents(t, log.snapshot(), []hookEvent{
			{phase: model.HookPhaseBefore, hasTx: true, ctxTx: true},
			{phase: model.HookPhaseAfterRollback, hasTx: false, ctxTx: false, hasErr: true},
		})
	})
}

func TestAdapter_enforcesPolicyBeforeHooksTransactionsAndRepository(t *testing.T) {
	repo := newTransactionalWidgetRepo()
	seedW1(repo.widgetRepo)
	var seen model.PolicyRequest

	policy := model.PolicyFunc(func(_ context.Context, request model.PolicyRequest) error {
		seen = request

		return errors.New(errors.CodeForbidden, "denied by policy")
	})

	log := &hookLog{}
	catalog := newWidgetCatalog(t, repo, model.WithPolicy(policy), hooksOption(log))
	env := newLuaEnv(t, catalog, modellua.Options{})

	if err := env.ExecString(fixture(t, "error_denied.lua"), "error_denied.lua"); err != nil {
		t.Fatalf("error_denied.lua: %v", err)
	}

	if seen.Model != "Widget" || seen.Action != "show" || seen.Kind != model.ActionKindShow {
		t.Errorf("policy request = %+v, want Widget/show/show kind", seen)
	}

	policyValue := reflect.ValueOf(seen.Input)
	if policyValue.Kind() != reflect.Struct || policyValue.NumField() == 0 || policyValue.Field(0).String() != "w1" {
		t.Errorf("policy input = %#v, want w1", seen.Input)
	}

	if repo.count("Get") != 0 {
		t.Errorf("repository Get calls = %d after policy denial, want 0", repo.count("Get"))
	}

	begins, commits, rollbacks := repo.counts()
	if begins != 0 || commits != 0 || rollbacks != 0 {
		t.Errorf("tx counts after policy denial = %d/%d/%d, want 0/0/0", begins, commits, rollbacks)
	}

	if events := log.snapshot(); len(events) != 0 {
		t.Errorf("hook events after policy denial = %+v, want none", events)
	}
}

func TestAdapter_usesProvidedSharedDispatcher(t *testing.T) {
	repo := newWidgetRepo()
	seedW1(repo)
	catalog := newWidgetCatalog(t, repo)

	var seen []string

	dispatcher, err := model.NewDispatcher(catalog, model.WithInterceptor(
		model.InterceptorFunc(func(ctx context.Context, call model.ActionCall, next model.ExecuteFunc) (any, error) {
			seen = append(seen, call.Model.Name()+"."+call.Action.Name)

			return next(ctx, call)
		}),
	))
	if err != nil {
		t.Fatalf("NewDispatcher: %v", err)
	}

	adapter := newAdapter(t, catalog, modellua.Options{Dispatcher: dispatcher})
	module, ok := adapter.Module("Widget")
	if !ok {
		t.Fatal("adapter has no Widget module")
	}

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := module.Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	if err := env.ExecString(fixture(t, "show.lua"), "show.lua"); err != nil {
		t.Fatalf("show.lua: %v", err)
	}

	if len(seen) != 1 || seen[0] != "Widget.show" {
		t.Errorf("intercepted calls = %v, want [Widget.show]", seen)
	}
}

func assertHookEvents(t *testing.T, got, want []hookEvent) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("hook events = %+v, want %+v", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Errorf("hook event %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}
