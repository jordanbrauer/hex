package modelcli_test

import (
	"bytes"
	"context"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
	modelcli "github.com/jordanbrauer/hex/model/cli"
)

func executeCLI(
	t *testing.T,
	catalog *model.Catalog,
	opts modelcli.Options,
	args ...string,
) (string, error) {
	t.Helper()

	adapter := newAdapter(t, catalog, opts)
	root := &cobra.Command{
		Use:           "app",
		SilenceErrors: true,
		SilenceUsage:  true,
	}

	if err := adapter.Mount(root); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	var out bytes.Buffer

	root.SetOut(&out)
	root.SetErr(io.Discard)
	root.SetArgs(args)

	err := root.Execute()

	return out.String(), err
}

func outputMap(t *testing.T, stdout string) map[string]any {
	t.Helper()

	decoded, ok := decodeJSON(t, []byte(stdout)).(map[string]any)
	if !ok {
		t.Fatalf("output is not a JSON object: %s", stdout)
	}

	return decoded
}

func TestAdapter_indexEncodesNilItemsAsEmptyArray(t *testing.T) {
	repo := newWidgetRepo()
	repo.nilList = true
	catalog := newWidgetCatalog(t, repo, publishOption(), echoOption(), pingOption())

	stdout, err := executeCLI(t, catalog, modelcli.Options{}, "widgets", "index")
	if err != nil {
		t.Fatalf("index: %v", err)
	}

	items, ok := outputMap(t, stdout)["items"].([]any)
	if !ok || len(items) != 0 {
		t.Fatalf("items = %#v, want empty JSON array; output=%s", outputMap(t, stdout)["items"], stdout)
	}
}

func TestAdapter_dispatchesModelActionsThroughCLI(t *testing.T) {
	t.Run("index flags bind primitive params and project CLI surface", testCLIIndex)
	t.Run("show positional argument and JSON projection", testCLIShow)
	t.Run("store flags bind typed model input", testCLIStore)
	t.Run("update uses primary argument and flags", testCLIUpdate)
	t.Run("destroy returns empty JSON object", testCLIDestroy)
	t.Run("custom struct action flags and bool projection", testCLICustomStruct)
	t.Run("custom scalar action positional argument", testCLICustomScalar)
	t.Run("custom empty action", testCLICustomEmpty)
}

func testCLIIndex(t *testing.T) {
	repo := newWidgetRepo()
	repo.records["w1"] = seededWidget()
	catalog := newWidgetCatalog(t, repo, publishOption(), echoOption(), pingOption())

	stdout, err := executeCLI(t, catalog, modelcli.Options{},
		"widgets", "index",
		"--limit", "2",
		"--offset", "1",
		"--filter", "state=draft",
		"--filter", "price_cents=1200",
		"--filter", "name=Sprocket",
		"--sort=-name",
		"--sort=price_cents",
		"--include", "customer",
		"--include", "items",
	)
	if err != nil {
		t.Fatalf("index: %v", err)
	}

	want := fixtureListQuery{
		Limit:  2,
		Offset: 1,
		Filters: map[string]any{
			"name":        "Sprocket",
			"price_cents": 1200,
			"status":      WidgetStatus("draft"),
		},
		Sorts:   []string{"-name", "price_cents"},
		Include: []string{"customer", "items"},
	}
	if !reflect.DeepEqual(repo.listQuery, want) {
		t.Errorf("list query = %+v, want %+v", repo.listQuery, want)
	}

	assertJSONFixture(t, stdout, "outputs/index.json")
}

func testCLIShow(t *testing.T) {
	repo := newWidgetRepo()
	repo.records["w1"] = seededWidget()
	catalog := newWidgetCatalog(t, repo, publishOption(), echoOption(), pingOption())

	stdout, err := executeCLI(t, catalog, modelcli.Options{}, "widgets", "show", "w1", "--include", "customer", "--include", "items")
	if err != nil {
		t.Fatalf("show: %v", err)
	}

	assertJSONFixture(t, stdout, "outputs/show.json")

	showQuery := repo.showQuerySnapshot()
	if !reflect.DeepEqual(showQuery.Include, []string{"customer", "items"}) {
		t.Errorf("show include = %v, want [customer items]", showQuery.Include)
	}

	if strings.Contains(stdout, "top-secret") || strings.Contains(stdout, "leak") || strings.Contains(stdout, "display_name_json") {
		t.Errorf("show output leaked hidden/generic-tag field: %s", stdout)
	}
}

func testCLIStore(t *testing.T) {
	repo := newWidgetRepo()
	catalog := newWidgetCatalog(t, repo, publishOption(), echoOption(), pingOption())

	stdout, err := executeCLI(t, catalog, modelcli.Options{},
		"widgets", "store",
		"--widget_id", "w2",
		"--name", "Gear",
		"--price_cents", "500",
		"--status", "published",
		"--customer_id", "c1",
		"--label", "Gear Label",
		"--blob", "aGk=",
		"--note", "memo",
		"--priority", "3",
	)
	if err != nil {
		t.Fatalf("store: %v", err)
	}

	stored, ok := repo.records["w2"]
	if !ok {
		t.Fatalf("repo records = %v, want w2", repo.records)
	}

	if stored.ID != "w2" || stored.Name != "Gear" || stored.PriceCents != 500 ||
		stored.Status != "published" || stored.CustomerID != "c1" ||
		stored.DisplayName != "Gear Label" || stored.Priority != 3 {
		t.Errorf("stored widget = %+v", stored)
	}

	if string(stored.Blob) != "hi" {
		t.Errorf("stored blob = %q, want hi", stored.Blob)
	}

	if stored.Note == nil || *stored.Note != "memo" {
		t.Errorf("stored note = %v, want memo", stored.Note)
	}

	if stored.Secret != "" || stored.Computed != "" || !stored.CreatedAt.IsZero() {
		t.Errorf("readonly/hidden/transient fields were bound: %+v", stored)
	}

	out := outputMap(t, stdout)
	if out["widget_id"] != "w2" || out["name"] != "Gear" || out["label"] != "Gear Label" || out["blob"] != "aGk=" {
		t.Errorf("store output = %v", out)
	}
}

func testCLIUpdate(t *testing.T) {
	repo := newWidgetRepo()
	repo.records["w1"] = seededWidget()
	catalog := newWidgetCatalog(t, repo, publishOption(), echoOption(), pingOption())

	stdout, err := executeCLI(t, catalog, modelcli.Options{},
		"widgets", "update", "w1",
		"--name", "Updated",
		"--price_cents", "1500",
		"--status", "published",
		"--customer_id", "c1",
		"--label", "Updated Display",
	)
	if err != nil {
		t.Fatalf("update: %v", err)
	}

	if repo.lastUpdateID != "w1" {
		t.Errorf("update id = %q, want w1", repo.lastUpdateID)
	}

	out := outputMap(t, stdout)
	if out["widget_id"] != "w1" || out["name"] != "Updated" || out["status"] != "published" {
		t.Errorf("update output = %v", out)
	}

	if out["note"] != nil {
		t.Errorf("update note = %v, want null when flag omitted", out["note"])
	}
}

func testCLIDestroy(t *testing.T) {
	repo := newWidgetRepo()
	repo.records["w2"] = seededWidget()
	catalog := newWidgetCatalog(t, repo, publishOption(), echoOption(), pingOption())

	stdout, err := executeCLI(t, catalog, modelcli.Options{}, "widgets", "destroy", "w2")
	if err != nil {
		t.Fatalf("destroy: %v", err)
	}

	if repo.count("Delete") != 1 {
		t.Errorf("Delete calls = %d, want 1", repo.count("Delete"))
	}

	if got := outputMap(t, stdout); len(got) != 0 {
		t.Errorf("destroy output = %v, want empty object", got)
	}
}

func testCLICustomStruct(t *testing.T) {
	repo := newWidgetRepo()
	catalog := newWidgetCatalog(t, repo, publishOption(), echoOption(), pingOption())

	stdout, err := executeCLI(t, catalog, modelcli.Options{},
		"widgets", "publish",
		"--id", "w1",
		"--channel", "email",
		"--request_id", "req-1",
		"--dry_run",
		"--labels", "alpha",
		"--labels", "beta",
		"--scheduled_at", "2026-02-03T04:05:06Z",
		"--toggles", "true",
		"--toggles", "false",
	)
	if err != nil {
		t.Fatalf("publish: %v", err)
	}

	assertJSONFixture(t, stdout, "outputs/publish.json")
}

func testCLICustomScalar(t *testing.T) {
	repo := newWidgetRepo()
	catalog := newWidgetCatalog(t, repo, publishOption(), echoOption(), pingOption())

	stdout, err := executeCLI(t, catalog, modelcli.Options{}, "widgets", "echo", "hello")
	if err != nil {
		t.Fatalf("echo: %v", err)
	}

	if got := decodeJSON(t, []byte(stdout)); got != "echo:hello" {
		t.Errorf("echo output = %v, want echo:hello", got)
	}
}

func testCLICustomEmpty(t *testing.T) {
	repo := newWidgetRepo()
	catalog := newWidgetCatalog(t, repo, publishOption(), echoOption(), pingOption())

	stdout, err := executeCLI(t, catalog, modelcli.Options{}, "widgets", "ping")
	if err != nil {
		t.Fatalf("ping: %v", err)
	}

	if got := outputMap(t, stdout); len(got) != 0 {
		t.Errorf("ping output = %v, want empty object", got)
	}
}

func assertJSONFixture(t *testing.T, stdout, name string) {
	t.Helper()

	var want any
	fixtureJSON(t, name, &want)

	got := decodeJSON(t, []byte(stdout))
	if !reflect.DeepEqual(got, want) {
		t.Errorf("output = %v, want fixture %s = %v", got, name, want)
	}
}

func TestAdapter_mapsValidationTypedAndBindErrors(t *testing.T) {
	t.Run("validation errors include model/action and fields", func(t *testing.T) {
		repo := newWidgetRepo()
		catalog := newWidgetCatalog(t, repo, publishOption())

		_, err := executeCLI(t, catalog, modelcli.Options{},
			"widgets", "store",
			"--widget_id", "w1",
			"--name=",
			"--price_cents", "-5",
			"--status", "archived",
		)
		assertErrorContains(t, err, "model Widget action store", "validation failed", "name", "price_cents", "status")

		if errors.CodeOf(err) != errors.CodeInvalidArgument {
			t.Errorf("validation error code = %q, want invalid_argument", errors.CodeOf(err))
		}

		if repo.count("Create") != 0 {
			t.Errorf("Create calls = %d, want 0 on validation failure", repo.count("Create"))
		}

		_, err = executeCLI(t, catalog, modelcli.Options{}, "widgets", "publish", "--id", "w1", "--channel", "fax")
		assertErrorContains(t, err, "model Widget action publish", "validation failed", "channel")
	})

	t.Run("typed model and repository errors propagate", func(t *testing.T) {
		repo := newWidgetRepo()
		catalog := newWidgetCatalog(t, repo, publishOption())

		_, err := executeCLI(t, catalog, modelcli.Options{}, "widgets", "show", "missing")
		assertErrorContains(t, err, "model Widget action show", "widget missing")

		if errors.CodeOf(err) != errors.CodeNotFound {
			t.Errorf("show error code = %q, want not_found", errors.CodeOf(err))
		}

		_, err = executeCLI(t, catalog, modelcli.Options{}, "widgets", "publish", "--id", "conflict", "--channel", "email")
		assertErrorContains(t, err, "model Widget action publish", "already published")

		if errors.CodeOf(err) != errors.CodeConflict {
			t.Errorf("publish error code = %q, want conflict", errors.CodeOf(err))
		}
	})

	t.Run("flag and argument bind errors carry context", func(t *testing.T) {
		repo := newWidgetRepo()
		catalog := newWidgetCatalog(t, repo, publishOption())

		_, err := executeCLI(t, catalog, modelcli.Options{}, "widgets", "show")
		assertErrorContains(t, err, "model Widget action show", `argument "widget_id" is required`)

		_, err = executeCLI(t, catalog, modelcli.Options{}, "widgets", "store", "--widget_id", "w1", "--price_cents", "many")
		assertErrorContains(t, err, "model Widget action store", `flag "price_cents"`, "invalid integer")

		_, err = executeCLI(t, catalog, modelcli.Options{}, "widgets", "store", "--widget_id", "w1", "--blob", "not-base64")
		assertErrorContains(t, err, "model Widget action store", `flag "blob"`, "invalid base64")

		_, err = executeCLI(t, catalog, modelcli.Options{}, "widgets", "publish", "--id", "w1", "--channel", "email", "--dry_run=maybe")
		assertErrorContains(t, err, "model Widget action publish", `flag "dry_run"`, "invalid boolean")

		_, err = executeCLI(t, catalog, modelcli.Options{}, "widgets", "publish", "--id", "w1", "--channel", "email", "--scheduled_at", "tomorrow")
		assertErrorContains(t, err, "model Widget action publish", `flag "scheduled_at"`, "invalid RFC 3339 time")

		_, err = executeCLI(t, catalog, modelcli.Options{}, "widgets", "index", "--filter", "secret=x")
		assertErrorContains(t, err, "model Widget action index", `flag "filter"`, "not allowlisted")

		_, err = executeCLI(t, catalog, modelcli.Options{}, "widgets", "index", "--filter", "price_cents=many")
		assertErrorContains(t, err, "model Widget action index", `flag "filter"`, "invalid integer")

		_, err = executeCLI(t, catalog, modelcli.Options{}, "widgets", "index", "--sort=secret")
		assertErrorContains(t, err, "model Widget action index", `flag "sort"`, "not allowlisted")

		_, err = executeCLI(t, catalog, modelcli.Options{}, "widgets", "index", "--include", "missing")
		assertErrorContains(t, err, "model Widget action index", `flag "include"`)

		_, err = executeCLI(t, catalog, modelcli.Options{}, "widgets", "show", "w1", "--include", "missing")
		assertErrorContains(t, err, "model Widget action show", `flag "include"`)

		if repo.count("Create") != 0 {
			t.Errorf("Create calls = %d, want 0 on bind failure", repo.count("Create"))
		}
	})
}

func assertErrorContains(t *testing.T, err error, parts ...string) {
	t.Helper()

	if err == nil {
		t.Fatalf("expected error containing %v, got nil", parts)
	}

	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error = %q, want substring %q", err.Error(), part)
		}
	}
}

type cycleNode struct {
	Name string     `cli:"name"`
	Self *cycleNode `cli:"self"`
}

func TestAdapter_rejectsCyclicOutput(t *testing.T) {
	action := model.WithAction(model.ActionSpec[struct{}, *cycleNode]{
		Name: "cycle",
		Handler: func(context.Context, struct{}) (*cycleNode, error) {
			node := &cycleNode{Name: "loop"}
			node.Self = node

			return node, nil
		},
	})
	catalog := newWidgetCatalog(t, newWidgetRepo(), action)

	_, err := executeCLI(t, catalog, modelcli.Options{}, "widgets", "cycle")
	assertErrorContains(t, err, "model Widget action cycle", "cyclic value")
}

func TestAdapter_usesSharedDispatcherHooksTransactionsAndPolicy(t *testing.T) {
	t.Run("shared dispatcher interceptor sees CLI invocations", testCLISharedDispatcher)
	t.Run("successful write commits and runs after_commit outside the transaction", testCLISuccessfulCommit)
	t.Run("failed write rolls back and runs after_rollback with the error", testCLIFailedRollback)
	t.Run("policy denial stops before repository and transactions", testCLIPolicyDenial)
}

func testCLISharedDispatcher(t *testing.T) {
	repo := newWidgetRepo()
	repo.records["w1"] = seededWidget()
	catalog := newWidgetCatalog(t, repo)

	var seen model.ActionCall

	interceptor := model.InterceptorFunc(func(ctx context.Context, call model.ActionCall, next model.ExecuteFunc) (any, error) {
		seen = call

		return next(ctx, call)
	})

	dispatcher, err := model.NewDispatcher(catalog, model.WithInterceptor(interceptor))
	if err != nil {
		t.Fatalf("NewDispatcher: %v", err)
	}

	if _, err := executeCLI(t, catalog, modelcli.Options{Dispatcher: dispatcher}, "widgets", "show", "w1"); err != nil {
		t.Fatalf("show: %v", err)
	}

	if seen.Model == nil || seen.Model.Name() != "Widget" || seen.Action.Name != "show" {
		t.Errorf("interceptor call = %+v, want Widget/show", seen)
	}
}

func testCLISuccessfulCommit(t *testing.T) {
	repo := newTransactionalWidgetRepo()
	log := &hookLog{}
	catalog := newWidgetCatalog(t, repo, hooksOption(log))

	_, err := executeCLI(t, catalog, modelcli.Options{},
		"widgets", "store",
		"--widget_id", "w1",
		"--name", "Sprocket",
		"--price_cents", "1200",
		"--status", "draft",
	)
	if err != nil {
		t.Fatalf("store: %v", err)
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
}

func testCLIFailedRollback(t *testing.T) {
	repo := newTransactionalWidgetRepo()
	repo.setError("Create", errors.New(errors.CodeInternal, "create failed"))
	log := &hookLog{}
	catalog := newWidgetCatalog(t, repo, hooksOption(log))

	_, err := executeCLI(t, catalog, modelcli.Options{},
		"widgets", "store",
		"--widget_id", "w1",
		"--name", "Sprocket",
		"--price_cents", "1200",
		"--status", "draft",
	)
	assertErrorContains(t, err, "model Widget action store", "create failed")

	begins, commits, rollbacks := repo.counts()
	if begins != 1 || commits != 0 || rollbacks != 1 {
		t.Errorf("tx counts = begin:%d commit:%d rollback:%d, want 1/0/1", begins, commits, rollbacks)
	}

	assertHookEvents(t, log.snapshot(), []hookEvent{
		{phase: model.HookPhaseBefore, hasTx: true, ctxTx: true},
		{phase: model.HookPhaseAfterRollback, hasTx: false, ctxTx: false, hasErr: true},
	})
}

func testCLIPolicyDenial(t *testing.T) {
	repo := newTransactionalWidgetRepo()
	repo.records["w1"] = seededWidget()

	var seen model.PolicyRequest

	policy := model.PolicyFunc(func(_ context.Context, request model.PolicyRequest) error {
		seen = request

		return errors.New(errors.CodeForbidden, "denied by policy")
	})

	catalog := newWidgetCatalog(t, repo, model.WithPolicy(policy))

	_, err := executeCLI(t, catalog, modelcli.Options{}, "widgets", "show", "w1")
	assertErrorContains(t, err, "model Widget action show", "denied by policy")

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
