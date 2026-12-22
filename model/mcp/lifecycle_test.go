package modelmcp_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
	modelmcp "github.com/jordanbrauer/hex/model/mcp"
)

func TestAdapter_runsTransactionsAndHooksThroughDispatcher(t *testing.T) {
	t.Run("successful write commits and runs after_commit outside the transaction", func(t *testing.T) {
		repo := newTransactionalWidgetRepo()
		log := &hookLog{}
		catalog := newWidgetCatalog(t, repo, hooksOption(log))
		srv := newMCP()
		mountAdapter(t, srv, catalog, modelmcp.Options{})
		client := connect(t, srv)

		res := callTool(t, client, "widget_store", fixtureArgs(t, "store_arguments.json"))
		if res.IsError {
			t.Fatalf("store error: %s", resultText(t, res))
		}

		begins, commits, rollbacks := repo.counts()
		if begins != 1 || commits != 1 || rollbacks != 0 {
			t.Errorf("tx counts = begin:%d commit:%d rollback:%d, want 1/1/0", begins, commits, rollbacks)
		}

		if !repo.createSawTransaction() {
			t.Error("repository Create did not receive the active transaction in its context")
		}

		assertHookEvents(t, log.snapshot(), []hookEvent{
			{phase: model.HookPhaseBefore, hasTx: true, ctxTx: true},
			{phase: model.HookPhaseAfter, hasTx: true, ctxTx: true},
			{phase: model.HookPhaseAfterCommit, hasTx: false, ctxTx: false},
		})
	})

	t.Run("failed write rolls back and runs after_rollback with the error", func(t *testing.T) {
		repo := newTransactionalWidgetRepo()
		repo.setError("Create", errors.New(errors.CodeInternal, "create failed"))
		log := &hookLog{}
		catalog := newWidgetCatalog(t, repo, hooksOption(log))
		srv := newMCP()
		mountAdapter(t, srv, catalog, modelmcp.Options{})
		client := connect(t, srv)

		res := callTool(t, client, "widget_store", fixtureArgs(t, "store_arguments.json"))
		if !res.IsError {
			t.Fatal("failed store was not a tool error")
		}

		{
			payload := decodeErrorPayload(t, res)
			if payload["code"] != string(errors.CodeInternal) || payload["kind"] != string(errors.KindInternal) {
				t.Errorf("error payload = %v, want internal code/kind", payload)
			}

			if payload["message"] != errors.DefaultInternalMessage {
				t.Errorf("error message = %v, want generic internal message", payload["message"])
			}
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

func TestAdapter_enforcesPolicyBeforeHooksTransactionsAndRepository(t *testing.T) {
	repo := newTransactionalWidgetRepo()
	var seen model.PolicyRequest

	policy := model.PolicyFunc(func(_ context.Context, request model.PolicyRequest) error {
		seen = request

		return errors.New(errors.CodeForbidden, "denied by policy")
	})

	catalog := newWidgetCatalog(t, repo, model.WithPolicy(policy))
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{})
	client := connect(t, srv)

	res := callTool(t, client, "widget_show", map[string]any{"widget_id": "w1"})
	if !res.IsError {
		t.Fatal("policy denial was not a tool error")
	}

	text := resultText(t, res)
	if !strings.Contains(text, "model Widget action show") || !strings.Contains(text, "denied by policy") {
		t.Errorf("policy error = %q", text)
	}

	if seen.Model != "Widget" || seen.Action != "show" || seen.Kind != model.ActionKindShow {
		t.Errorf("policy request = %+v, want Widget/show/show kind", seen)
	}

	policyValue := reflect.ValueOf(seen.Input)
	if policyValue.Kind() != reflect.Struct || policyValue.NumField() == 0 || policyValue.Field(0).String() != "w1" {
		t.Errorf("policy input = %#v, want coerced primary id w1", seen.Input)
	}

	if repo.count("Get") != 0 {
		t.Errorf("repository Get calls = %d, want 0 after policy denial", repo.count("Get"))
	}

	begins, commits, rollbacks := repo.counts()
	if begins != 0 || commits != 0 || rollbacks != 0 {
		t.Errorf("tx counts after policy denial = %d/%d/%d, want 0/0/0", begins, commits, rollbacks)
	}
}
