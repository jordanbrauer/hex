package modelcli_test

import (
	"context"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/jordanbrauer/hex/model"
	modelcli "github.com/jordanbrauer/hex/model/cli"
)

type treeFixture struct {
	Groups map[string]groupFixture `json:"groups"`
}

type groupFixture struct {
	Short   string                   `json:"short"`
	Order   []string                 `json:"order"`
	Actions map[string]actionFixture `json:"actions"`
}

type actionFixture struct {
	Use   string   `json:"use"`
	Flags []string `json:"flags"`
}

func TestAdapter_buildsCommandTreeFromFixture(t *testing.T) {
	catalog := newFullCatalog(t, newWidgetRepo(), publishOption(), echoOption(), pingOption())
	adapter := newAdapter(t, catalog, modelcli.Options{})

	var want treeFixture
	fixtureJSON(t, "tree.json", &want)

	groups := adapter.Groups()
	if len(groups) != 2 {
		t.Fatalf("Groups len = %d, want 2", len(groups))
	}

	for i, modelName := range []string{"Widget", "Customer"} {
		group, ok := adapter.Group(modelName)
		if !ok {
			t.Fatalf("Group(%s) missing", modelName)
		}

		if groups[i] != group {
			t.Errorf("Groups()[%d] is not Group(%s)", i, modelName)
		}

		assertGroupAgainstFixture(t, group, want.Groups[group.Name()])
	}

	// Groups returns a defensive copy.
	groups[0] = nil
	if adapter.Groups()[0] == nil {
		t.Error("mutating Groups() result mutated the adapter")
	}

	publish, ok := adapter.Command("Widget", "publish")
	if !ok || publish.Name() != "publish" {
		t.Errorf("Command(Widget, publish) = %v (ok=%v), want publish", publish, ok)
	}
}

func assertGroupAgainstFixture(t *testing.T, group *cobra.Command, want groupFixture) {
	t.Helper()

	if group.Short != want.Short {
		t.Errorf("%s Short = %q, want %q", group.Name(), group.Short, want.Short)
	}

	gotOrder := make([]string, 0, len(group.Commands()))
	for _, cmd := range group.Commands() {
		gotOrder = append(gotOrder, cmd.Name())

		expected, ok := want.Actions[cmd.Name()]
		if !ok {
			t.Errorf("%s has unexpected action command %q", group.Name(), cmd.Name())

			continue
		}

		if cmd.Use != expected.Use {
			t.Errorf("%s %s Use = %q, want %q", group.Name(), cmd.Name(), cmd.Use, expected.Use)
		}

		if cmd.Short == "" {
			t.Errorf("%s %s has empty Short", group.Name(), cmd.Name())
		}

		gotFlags := flagNames(cmd)
		wantFlags := append([]string{}, expected.Flags...)
		sort.Strings(wantFlags)
		sort.Strings(gotFlags)

		if !reflect.DeepEqual(gotFlags, wantFlags) {
			t.Errorf("%s %s flags = %v, want %v", group.Name(), cmd.Name(), gotFlags, wantFlags)
		}
	}

	if !reflect.DeepEqual(gotOrder, want.Order) {
		t.Errorf("%s action order = %v, want %v", group.Name(), gotOrder, want.Order)
	}
}

func flagNames(cmd *cobra.Command) []string {
	names := make([]string, 0)
	cmd.Flags().VisitAll(func(flag *pflag.Flag) {
		names = append(names, flag.Name)
	})

	return names
}

func TestAdapter_derivesFlagsArgsAndHelpFromCLITags(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo(), publishOption(), echoOption(), pingOption())
	adapter := newAdapter(t, catalog, modelcli.Options{})
	group, _ := adapter.Group("Widget")

	store, _ := adapter.Command("Widget", "store")
	if store.Flags().Lookup("secret") != nil {
		t.Error("store exposes cli:\"-\" hidden secret")
	}

	for _, hidden := range []string{"display_name", "display_name_json", "computed", "created_at", "customer", "items"} {
		if store.Flags().Lookup(hidden) != nil {
			t.Errorf("store exposes non-writable/hidden flag %q", hidden)
		}
	}

	for _, name := range []string{"widget_id", "name", "price_cents", "status", "customer_id", "label", "blob", "note", "priority"} {
		if store.Flags().Lookup(name) == nil {
			t.Errorf("store missing flag %q", name)
		}
	}

	assertFlagType(t, store, "price_cents", "int")
	assertFlagType(t, store, "blob", "base64")
	assertFlagType(t, store, "note", "string")

	index, _ := adapter.Command("Widget", "index")
	for _, name := range []string{"filter", "sort", "include"} {
		if index.Flags().Lookup(name) == nil {
			t.Errorf("index missing flag %q", name)
		}
	}

	show, _ := adapter.Command("Widget", "show")
	if show.Flags().Lookup("include") == nil {
		t.Error("show missing flag include")
	}

	update, _ := adapter.Command("Widget", "update")
	if update.Flags().Lookup("widget_id") != nil {
		t.Error("update exposes primary id flag; it belongs in the positional argument")
	}

	if update.Use != "update <widget_id>" {
		t.Errorf("update Use = %q, want update <widget_id>", update.Use)
	}

	publish, _ := adapter.Command("Widget", "publish")
	if publish.Short != "Publish a widget" {
		t.Errorf("publish Short = %q, want Publish a widget", publish.Short)
	}

	dryRun := publish.Flags().Lookup("dry_run")
	if dryRun == nil || dryRun.Value.Type() != "bool" || dryRun.NoOptDefVal != "true" {
		t.Errorf("publish dry_run flag = %#v, want bare bool flag", dryRun)
	}

	if publish.Flags().Lookup("secret") != nil {
		t.Error("publish exposes cli:\"-\" hidden secret")
	}

	echo, _ := adapter.Command("Widget", "echo")
	if echo.Use != "echo <value>" {
		t.Errorf("echo Use = %q, want echo <value>", echo.Use)
	}

	ping, _ := adapter.Command("Widget", "ping")
	if ping.Use != "ping" || len(flagNames(ping)) != 0 {
		t.Errorf("ping = %q flags=%v, want no args/flags", ping.Use, flagNames(ping))
	}

	assertUsageErrors(t, adapter, group)
}

func assertFlagType(t *testing.T, cmd *cobra.Command, flagName, wantType string) {
	t.Helper()

	flag := cmd.Flags().Lookup(flagName)
	if flag == nil {
		t.Fatalf("%s missing flag %q", cmd.Name(), flagName)
	}

	if got := flag.Value.Type(); got != wantType {
		t.Errorf("%s flag %q type = %q, want %q", cmd.Name(), flagName, got, wantType)
	}
}

func assertUsageErrors(t *testing.T, adapter *modelcli.Adapter, _ *cobra.Command) {
	t.Helper()

	show, _ := adapter.Command("Widget", "show")
	if err := show.Args(show, nil); err == nil ||
		!strings.Contains(err.Error(), `argument "widget_id" is required`) {
		t.Errorf("show missing-arg error = %v, want argument widget_id required", err)
	}

	if err := show.Args(show, []string{"w1", "extra"}); err == nil ||
		!strings.Contains(err.Error(), "expected 1 argument") {
		t.Errorf("show extra-arg error = %v, want expected 1 argument", err)
	}

	index, _ := adapter.Command("Widget", "index")
	if err := index.Args(index, []string{"unexpected"}); err == nil ||
		!strings.Contains(err.Error(), "unexpected argument") {
		t.Errorf("index extra-arg error = %v, want unexpected argument", err)
	}

	if !strings.Contains(show.CommandPath(), "widgets show") {
		t.Errorf("show CommandPath = %q", show.CommandPath())
	}
}

func TestAdapter_filtersDisabledUnselectedAndCustomOnlyActions(t *testing.T) {
	t.Run("disabled model action is absent", testDisabledCLIAction)
	t.Run("action whitelist filters commands", testCLIActionWhitelist)
	t.Run("custom action with no defaults", testCLICustomActionOnly)
	t.Run("model whitelist filters groups", testCLIModelWhitelist)
	t.Run("group and action names can be overridden", testCLINameOverrides)
}

func testDisabledCLIAction(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo(), model.DisableActions(model.ActionDestroy))
	adapter := newAdapter(t, catalog, modelcli.Options{})

	if _, ok := adapter.Command("Widget", "destroy"); ok {
		t.Error("disabled destroy action registered")
	}

	if _, ok := adapter.Command("Widget", "show"); !ok {
		t.Error("enabled show action missing")
	}
}

func testCLIActionWhitelist(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo(), publishOption())
	adapter := newAdapter(t, catalog, modelcli.Options{
		Actions: map[string][]string{"Widget": {"index", "publish"}},
	})

	group, _ := adapter.Group("Widget")
	if got := len(group.Commands()); got != 2 {
		t.Fatalf("widgets commands = %d, want 2", got)
	}

	for _, name := range []string{"index", "publish"} {
		if _, ok := adapter.Command("Widget", name); !ok {
			t.Errorf("selected action %s missing", name)
		}
	}
}

func testCLICustomActionOnly(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo(), model.WithoutCRUD(), publishOption())
	adapter := newAdapter(t, catalog, modelcli.Options{})

	group, _ := adapter.Group("Widget")
	if got := len(group.Commands()); got != 1 {
		t.Fatalf("widgets commands = %d, want 1", got)
	}

	if _, ok := adapter.Command("Widget", "publish"); !ok {
		t.Error("custom publish action missing")
	}
}

func testCLIModelWhitelist(t *testing.T) {
	catalog := newFullCatalog(t, newWidgetRepo(), publishOption())
	adapter := newAdapter(t, catalog, modelcli.Options{Models: []string{"Widget"}})

	if len(adapter.Groups()) != 1 {
		t.Fatalf("Groups len = %d, want 1", len(adapter.Groups()))
	}

	if _, ok := adapter.Group("Customer"); ok {
		t.Error("unselected customer group present")
	}
}

func testCLINameOverrides(t *testing.T) {
	catalog := newFullCatalog(t, newWidgetRepo(), publishOption())
	adapter := newAdapter(t, catalog, modelcli.Options{
		GroupNames: map[string]string{"Widget": "inventory"},
		ActionNames: map[string]map[string]string{
			"Widget": {"publish": "send", "show": "get"},
		},
	})

	group, ok := adapter.Group("Widget")
	if !ok || group.Name() != "inventory" {
		t.Fatalf("Group(Widget) = %v, want inventory", group)
	}

	for _, commandName := range []string{"get", "send"} {
		found := false
		for _, cmd := range group.Commands() {
			if cmd.Name() == commandName {
				found = true
			}
		}

		if !found {
			t.Errorf("overridden command %q missing", commandName)
		}
	}

	show, ok := adapter.Command("Widget", "show")
	if !ok || show.Name() != "get" {
		t.Errorf("Command(Widget, show) = %v, want get", show)
	}

	publish, ok := adapter.Command("Widget", "publish")
	if !ok || publish.Name() != "send" || publish.Use != "send" {
		t.Errorf("Command(Widget, publish) = %v, want send", publish)
	}

	customer, _ := adapter.Group("Customer")
	if customer.Name() != "customers" {
		t.Errorf("Customer group = %q, want customers", customer.Name())
	}
}

type unsupportedInput struct {
	Labels map[string]string `cli:"labels"`
}

func TestNew_rejectsInvalidSelectionsOverridesAndInputs(t *testing.T) {
	t.Run("nil catalog", testNewNilCatalog)
	t.Run("disabled action selection", testNewDisabledActionSelection)
	t.Run("unknown model selection", testNewUnknownModelSelection)
	t.Run("unselected action selection", testNewUnselectedActionSelection)
	t.Run("unselected action name override", testNewUnselectedActionOverride)
	t.Run("unselected group name override", testNewUnselectedGroupOverride)
	t.Run("duplicate action command names", testNewDuplicateActionNames)
	t.Run("duplicate group names", testNewDuplicateGroupNames)
	t.Run("invalid override names", testNewInvalidOverrideNames)
	t.Run("unknown override models and disabled action names", testNewUnknownOverrideModels)
	t.Run("unsupported flag input type", testNewUnsupportedFlagInput)
}

func expectNewError(t *testing.T, catalog *model.Catalog, opts modelcli.Options, want string) {
	t.Helper()

	if _, err := modelcli.New(catalog, opts); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("New error = %v, want %s", err, want)
	}
}

func testNewNilCatalog(t *testing.T) {
	if _, err := modelcli.New(nil, modelcli.Options{}); err == nil {
		t.Error("nil catalog did not fail")
	}
}

func testNewDisabledActionSelection(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo(), model.DisableActions(model.ActionDestroy))
	expectNewError(t, catalog, modelcli.Options{
		Actions: map[string][]string{"Widget": {"destroy"}},
	}, "not enabled")
}

func testNewUnknownModelSelection(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo())
	expectNewError(t, catalog, modelcli.Options{Models: []string{"Missing"}}, "unknown model")
}

func testNewUnselectedActionSelection(t *testing.T) {
	catalog := newFullCatalog(t, newWidgetRepo())
	expectNewError(t, catalog, modelcli.Options{
		Models:  []string{"Widget"},
		Actions: map[string][]string{"Customer": {"index"}},
	}, "unselected")
}

func testNewUnselectedActionOverride(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo())
	expectNewError(t, catalog, modelcli.Options{
		Actions:     map[string][]string{"Widget": {"index"}},
		ActionNames: map[string]map[string]string{"Widget": {"show": "get"}},
	}, "unselected")
}

func testNewUnselectedGroupOverride(t *testing.T) {
	catalog := newFullCatalog(t, newWidgetRepo())
	expectNewError(t, catalog, modelcli.Options{
		Models:     []string{"Widget"},
		GroupNames: map[string]string{"Customer": "clients"},
	}, "unselected")
}

func testNewDuplicateActionNames(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo())
	expectNewError(t, catalog, modelcli.Options{
		ActionNames: map[string]map[string]string{"Widget": {"show": "store"}},
	}, "used by both")
}

func testNewDuplicateGroupNames(t *testing.T) {
	catalog := newFullCatalog(t, newWidgetRepo())
	expectNewError(t, catalog, modelcli.Options{
		GroupNames: map[string]string{"Widget": "customers"},
	}, "used by both")
}

func testNewInvalidOverrideNames(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo())
	expectNewError(t, catalog, modelcli.Options{
		GroupNames: map[string]string{"Widget": "-bad"},
	}, "must not start")
	expectNewError(t, catalog, modelcli.Options{
		ActionNames: map[string]map[string]string{"Widget": {"show": "bad name"}},
	}, "unsupported character")
}

func testNewUnknownOverrideModels(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo(), model.DisableActions(model.ActionDestroy))
	expectNewError(t, catalog, modelcli.Options{
		GroupNames: map[string]string{"Missing": "missing"},
	}, "unknown model")
	expectNewError(t, catalog, modelcli.Options{
		ActionNames: map[string]map[string]string{"Missing": {"show": "get"}},
	}, "unknown model")
	expectNewError(t, catalog, modelcli.Options{
		ActionNames: map[string]map[string]string{"Widget": {"destroy": "remove"}},
	}, "not enabled")
}

func testNewUnsupportedFlagInput(t *testing.T) {
	action := model.WithAction(model.ActionSpec[unsupportedInput, struct{}]{
		Name: "label",
		Handler: func(context.Context, unsupportedInput) (struct{}, error) {
			return struct{}{}, nil
		},
	})
	catalog := newWidgetCatalog(t, newWidgetRepo(), action)
	expectNewError(t, catalog, modelcli.Options{}, "unsupported type")
}
