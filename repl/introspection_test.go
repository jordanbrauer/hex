package repl_test

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jordanbrauer/hex/repl"
)

// submitAndOutput submits line and returns the model plus the stripped text of
// the last transcript entry (the command output or error).
func submitAndOutput(t *testing.T, m repl.Model, line string) (repl.Model, string) {
	t.Helper()

	before := len(m.Echoes())
	m = submitLine(t, m, line)
	entries := m.Echoes()[before:]
	if len(entries) == 0 {
		t.Fatalf("submit %q appended no transcript entries", line)
	}

	return m, trimLineEndings(stripStyles(entries[len(entries)-1]))
}

// trimLineEndings removes lipgloss's block padding so multiline command output
// compares cleanly.
func trimLineEndings(text string) string {
	lines := strings.Split(text, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t")
	}

	return strings.Join(lines, "\n")
}

func TestIntrospection_modelsListsMergedMetadataDetailsAndErrors(t *testing.T) {
	catalog := testMetadataCatalog()
	browser := repl.NewBrowserRegistry()
	if err := browser.Register(repl.ModelMetadata{
		Name:       "Audit",
		Table:      "audits",
		Collection: "audits",
		Actions: []repl.ActionMetadata{
			{Name: "record", Description: "Write audit entry", Kind: "custom", Transactional: true},
		},
	}); err != nil {
		t.Fatalf("register Audit: %v", err)
	}

	m := repl.New(repl.Options{
		Catalog:   catalog,
		Browser:   browser,
		Evaluator: repl.EchoEvaluator(),
	})

	m, listing := submitAndOutput(t, m, ":models")
	wantListing := strings.Join([]string{
		"Widget — table: widgets  collection: -  actions: 2",
		"User — table: users  collection: -  actions: 1",
		"Audit — table: audits  collection: audits  actions: 1",
	}, "\n")
	if listing != wantListing {
		t.Errorf(":models output =\n%s\nwant\n%s", listing, wantListing)
	}

	if _, again := submitAndOutput(t, m, ":models"); again != listing {
		t.Errorf(":models output is not deterministic:\nfirst:\n%s\nsecond:\n%s", listing, again)
	}

	m, detail := submitAndOutput(t, m, ":models Widget")
	wantDetail := strings.Join([]string{
		"model: Widget",
		"table: widgets",
		"collection: -",
		"actions: 2",
		"  - index  description: List widgets  kind: index  transactional: false",
		"  - store  description: Create widget  kind: store  transactional: true",
	}, "\n")
	if detail != wantDetail {
		t.Errorf(":models Widget output =\n%s\nwant\n%s", detail, wantDetail)
	}

	_, custom := submitAndOutput(t, m, ":models audit")
	wantCustom := strings.Join([]string{
		"model: Audit",
		"table: audits",
		"collection: audits",
		"actions: 1",
		"  - record  description: Write audit entry  kind: custom  transactional: true",
	}, "\n")
	if custom != wantCustom {
		t.Errorf(":models audit output =\n%s\nwant\n%s", custom, wantCustom)
	}

	_, unknown := submitAndOutput(t, m, ":models Nope")
	if !strings.Contains(unknown, `unknown model "Nope"`) || !strings.Contains(unknown, "available: Widget, User, Audit") {
		t.Errorf("unknown model output = %q", unknown)
	}

	_, usage := submitAndOutput(t, m, ":models Widget extra")
	if usage != "usage: :models [model]" {
		t.Errorf("usage output = %q, want usage: :models [model]", usage)
	}
}

func TestIntrospection_modelsHandlesEmptyAndCountsOnlyCatalog(t *testing.T) {
	empty := repl.New(repl.Options{Evaluator: repl.EchoEvaluator()})

	empty, listing := submitAndOutput(t, empty, ":models")
	if listing != "no models registered" {
		t.Errorf("empty :models = %q, want no models registered", listing)
	}

	_, unknown := submitAndOutput(t, empty, ":models Widget")
	if !strings.Contains(unknown, `unknown model "Widget"`) || !strings.Contains(unknown, "no models registered") {
		t.Errorf("empty detail error = %q", unknown)
	}

	countsOnly := repl.New(repl.Options{
		Catalog:   &fakeCatalog{models: 3, actions: 7},
		Evaluator: repl.EchoEvaluator(),
	})

	_, countsListing := submitAndOutput(t, countsOnly, ":models")
	want := "no model metadata available (catalog reports 3 models, 7 actions)"
	if countsListing != want {
		t.Errorf("counts-only :models = %q, want %q", countsListing, want)
	}
}

func TestIntrospection_modelsArgumentCompletionUsesMergedModels(t *testing.T) {
	browser := repl.NewBrowserRegistry()
	if err := browser.Register(repl.ModelMetadata{
		Name:  "Audit",
		Table: "audits",
		Actions: []repl.ActionMetadata{
			{Name: "record", Kind: "custom"},
		},
	}); err != nil {
		t.Fatalf("register Audit: %v", err)
	}

	modelA := repl.New(repl.Options{
		Catalog:   testMetadataCatalog(),
		Browser:   browser,
		Evaluator: repl.EchoEvaluator(),
	})

	modelA = typeString(t, modelA, ":models W")
	modelA = press(t, modelA, tea.KeyTab)
	if got := inputValue(t, modelA, "> "); got != ":models Widget" {
		t.Errorf(":models W completion = %q, want :models Widget", got)
	}

	modelB := repl.New(repl.Options{
		Catalog:   testMetadataCatalog(),
		Browser:   browser,
		Evaluator: repl.EchoEvaluator(),
	})

	modelB = typeString(t, modelB, ":models Au")
	modelB = press(t, modelB, tea.KeyTab)
	if got := inputValue(t, modelB, "> "); got != ":models Audit" {
		t.Errorf(":models Au completion = %q, want :models Audit", got)
	}

	modelC := repl.New(repl.Options{
		Catalog:   testMetadataCatalog(),
		Browser:   browser,
		Evaluator: repl.EchoEvaluator(),
	})

	modelC = typeString(t, modelC, ":models Z")
	modelC = press(t, modelC, tea.KeyTab)
	if got := inputValue(t, modelC, "> "); got != ":models Z" {
		t.Errorf("unknown prefix completion changed input to %q", got)
	}
}

func TestIntrospection_modelsArgumentCompletionFuzzyMatchesRanksAndRespectsCase(t *testing.T) {
	newModel := func() repl.Model {
		browser := repl.NewBrowserRegistry()
		if err := browser.Register(repl.ModelMetadata{Name: "Audit", Table: "audits"}); err != nil {
			t.Fatalf("register Audit: %v", err)
		}

		return repl.New(repl.Options{
			Catalog:   testMetadataCatalog(),
			Browser:   browser,
			Evaluator: repl.EchoEvaluator(),
		})
	}

	for _, tc := range []struct {
		name  string
		input string
		want  string
	}{
		{"middle-of-word Widget fragment", ":models get", ":models Widget"},
		{"middle-of-word Audit fragment", ":models dit", ":models Audit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newModel()
			m = typeString(t, m, tc.input)
			m = press(t, m, tea.KeyTab)

			if got := inputValue(t, m, "> "); got != tc.want {
				t.Errorf("completion = %q, want %q", got, tc.want)
			}
		})
	}

	ranked := newModel()
	ranked = typeString(t, ranked, ":models e")
	ranked = press(t, ranked, tea.KeyTab)
	if got := inputValue(t, ranked, "> "); got != ":models User" {
		t.Fatalf("first fuzzy model completion = %q, want :models User", got)
	}

	ranked = press(t, ranked, tea.KeyTab)
	if got := inputValue(t, ranked, "> "); got != ":models Widget" {
		t.Errorf("second fuzzy model completion = %q, want :models Widget", got)
	}

	ranked = press(t, ranked, tea.KeyShiftTab)
	if got := inputValue(t, ranked, "> "); got != ":models User" {
		t.Errorf("shift-tab fuzzy model completion = %q, want :models User", got)
	}

	caseSensitive := newModel()
	caseSensitive = typeString(t, caseSensitive, ":models widget")
	caseSensitive = press(t, caseSensitive, tea.KeyTab)
	if got := inputValue(t, caseSensitive, "> "); got != ":models widget" {
		t.Errorf("case-mismatched model completion changed input to %q", got)
	}
}

func TestIntrospection_hudListsSegmentsWithoutRendering(t *testing.T) {
	hud := repl.NewHUDRegistry()
	renderCalls := 0

	for _, seg := range []repl.HUDSegment{
		{
			Name:   "provider",
			Order:  -250,
			Align:  repl.HUDAlignLeft,
			Render: func(repl.HUDContext) string { renderCalls++; return "provider" },
		},
		{
			Name:   "custom",
			Order:  5,
			Align:  repl.HUDAlignCenter,
			Update: repl.HUDUpdateOnRender,
			Render: func(repl.HUDContext) string { renderCalls++; return "custom" },
		},
	} {
		if err := hud.Register(seg); err != nil {
			t.Fatalf("register HUD %s: %v", seg.Name, err)
		}
	}

	m := repl.New(repl.Options{
		HUD:       hud,
		Evaluator: repl.EchoEvaluator(),
	})

	m, output := submitAndOutput(t, m, ":hud")
	want := strings.Join([]string{
		"hud: 5 segments",
		"  app  align: left  order: -300  update: change",
		"  provider  align: left  order: -250  update: change",
		"  mode  align: left  order: -200  update: change",
		"  custom  align: center  order: 5  update: render",
		"  catalog  align: right  order: -100  update: change",
	}, "\n")
	if output != want {
		t.Errorf(":hud output =\n%s\nwant\n%s", output, want)
	}

	if renderCalls != 0 {
		t.Errorf(":hud invoked HUD render callbacks %d times, want 0", renderCalls)
	}

	if _, again := submitAndOutput(t, m, ":hud"); again != output {
		t.Errorf(":hud output is not deterministic:\nfirst:\n%s\nsecond:\n%s", output, again)
	}
}

func TestIntrospection_hudManuallyEmptyContextAndUsage(t *testing.T) {
	m := repl.New(repl.Options{Evaluator: repl.EchoEvaluator()})

	empty := m.Commands().Execute(repl.CommandContext{}, ":hud")
	if empty.Err != "" || empty.Output != "hud: no segments" {
		t.Errorf("empty context :hud = %+v, want hud: no segments", empty)
	}

	usage := m.Commands().Execute(repl.CommandContext{}, ":hud extra")
	if usage.Err != "usage: :hud" {
		t.Errorf(":hud extra = %+v, want usage error", usage)
	}
}

func TestIntrospection_keysListsBuiltinsAndRegisteredKeymaps(t *testing.T) {
	keymaps := repl.NewKeymapRegistry()
	m := repl.New(repl.Options{
		Keymaps:   keymaps,
		Evaluator: repl.EchoEvaluator(),
	})

	handler := func(repl.CommandContext) repl.CommandResult { return repl.CommandResult{} }
	if err := m.RegisterKeymap("ctrl-r", handler); err != nil {
		t.Fatalf("RegisterKeymap ctrl-r: %v", err)
	}

	if err := keymaps.Register("alt-z", handler); err != nil {
		t.Fatalf("Register alt-z: %v", err)
	}

	m, output := submitAndOutput(t, m, ":keys")
	for _, want := range []string{
		"built-in controls:",
		"ctrl-o — toggle compact and full-screen views",
		"ctrl-b — toggle the model/action browser panel in full view",
		"ctrl-r — search command history in reverse",
		"tab — complete colon commands and arguments",
		"up — walk command history",
		"down — walk command history",
		"registered keymaps: 2",
	} {
		if !strings.Contains(output, want) {
			t.Errorf(":keys missing %q:\n%s", want, output)
		}
	}

	_, registered, found := strings.Cut(output, "registered keymaps: 2")
	if !found {
		t.Fatalf(":keys missing registered keymap section:\n%s", output)
	}

	altAt := strings.Index(registered, "  alt-z")
	ctrlAt := strings.Index(registered, "  ctrl-r")
	if altAt < 0 || ctrlAt < 0 || altAt >= ctrlAt {
		t.Errorf("registered keymaps not sorted (alt-z before ctrl-r):\n%s", output)
	}

	_, alias := submitAndOutput(t, m, ":keymaps")
	if alias != output {
		t.Errorf(":keymaps alias output differs:\n:keys:\n%s\n:keymaps:\n%s", output, alias)
	}

	_, usage := submitAndOutput(t, m, ":keys extra")
	if usage != "usage: :keys" {
		t.Errorf(":keys extra = %q, want usage: :keys", usage)
	}

	noKeys := repl.New(repl.Options{Evaluator: repl.EchoEvaluator()})
	if _, none := submitAndOutput(t, noKeys, ":keys"); !strings.Contains(none, "registered keymaps: none") {
		t.Errorf("empty :keys missing none state:\n%s", none)
	}
}

func TestHooks_eventCountsAreReadOnlyAndDeterministic(t *testing.T) {
	hooks := repl.NewHookRegistry()

	empty := hooks.EventCounts()
	if got := hookEventNames(empty); got != "start,submit,mode.change,reset,shutdown" {
		t.Fatalf("empty EventCounts order = %s", got)
	}

	for _, item := range empty {
		if item.Subscribers != 0 {
			t.Errorf("empty %s subscribers = %d, want 0", item.Event, item.Subscribers)
		}
	}

	noop := func(repl.HookEvent) error { return nil }
	cancelSubmitA, err := hooks.Subscribe(repl.EventSubmit, noop)
	if err != nil {
		t.Fatalf("Subscribe submit A: %v", err)
	}

	cancelSubmitB, err := hooks.Subscribe(repl.EventSubmit, noop)
	if err != nil {
		t.Fatalf("Subscribe submit B: %v", err)
	}

	cancelZ, err := hooks.Subscribe("z.custom", noop)
	if err != nil {
		t.Fatalf("Subscribe z.custom: %v", err)
	}

	cancelA, err := hooks.Subscribe("a.custom", noop)
	if err != nil {
		t.Fatalf("Subscribe a.custom: %v", err)
	}

	counts := hooks.EventCounts()
	if got := hookEventNames(counts); got != "start,submit,mode.change,reset,shutdown,a.custom,z.custom" {
		t.Errorf("EventCounts order = %s", got)
	}

	byEvent := map[string]int{}
	for _, item := range counts {
		byEvent[item.Event] = item.Subscribers
	}

	if byEvent[repl.EventSubmit] != 2 || byEvent["a.custom"] != 1 || byEvent["z.custom"] != 1 {
		t.Errorf("EventCounts counts = %v, want submit=2 a.custom=1 z.custom=1", byEvent)
	}

	cancelSubmitA()
	cancelSubmitB()
	cancelA()
	cancelZ()

	after := hooks.EventCounts()
	if got := hookEventNames(after); got != "start,submit,mode.change,reset,shutdown" {
		t.Errorf("EventCounts after cancel = %s", got)
	}

	var nilHooks *repl.HookRegistry
	if got := hookEventNames(nilHooks.EventCounts()); got != "start,submit,mode.change,reset,shutdown" {
		t.Errorf("nil EventCounts = %s", got)
	}
}

func TestIntrospection_hooksListsLifecycleAndCustomCounts(t *testing.T) {
	hooks := repl.NewHookRegistry()
	noop := func(repl.HookEvent) error { return nil }

	for range 2 {
		if _, err := hooks.Subscribe(repl.EventSubmit, noop); err != nil {
			t.Fatalf("Subscribe submit: %v", err)
		}
	}

	if _, err := hooks.Subscribe("audit.event", noop); err != nil {
		t.Fatalf("Subscribe audit.event: %v", err)
	}

	if _, err := hooks.Subscribe("z.event", noop); err != nil {
		t.Fatalf("Subscribe z.event: %v", err)
	}

	if _, err := hooks.Subscribe("z.event", noop); err != nil {
		t.Fatalf("Subscribe z.event second: %v", err)
	}

	m := repl.New(repl.Options{
		Hooks:     hooks,
		Evaluator: repl.EchoEvaluator(),
	})

	m, output := submitAndOutput(t, m, ":hooks")
	want := strings.Join([]string{
		"hook events:",
		"  start: 0 subscribers",
		"  submit: 2 subscribers",
		"  mode.change: 0 subscribers",
		"  reset: 0 subscribers",
		"  shutdown: 0 subscribers",
		"  audit.event: 1 subscriber",
		"  z.event: 2 subscribers",
	}, "\n")
	if output != want {
		t.Errorf(":hooks output =\n%s\nwant\n%s", output, want)
	}

	if _, again := submitAndOutput(t, m, ":hooks"); again != output {
		t.Errorf(":hooks output is not deterministic:\nfirst:\n%s\nsecond:\n%s", output, again)
	}

	usage := m.Commands().Execute(repl.CommandContext{}, ":hooks extra")
	if usage.Err != "usage: :hooks" {
		t.Errorf(":hooks extra = %+v, want usage error", usage)
	}
}

func TestIntrospection_envReportsViewAndPanelState(t *testing.T) {
	catalog := &fakeCatalog{models: 3, actions: 7}

	compact := repl.New(repl.Options{
		AppName:   "shop",
		Env:       "test",
		Catalog:   catalog,
		Evaluator: repl.EchoEvaluator(),
	})

	_, compactOut := submitAndOutput(t, compact, ":env")
	for _, want := range []string{
		"app: shop",
		"env: test",
		"mode: default",
		"view: compact",
		"panel: closed",
		"models: 3",
		"actions: 7",
	} {
		if !strings.Contains(compactOut, want) {
			t.Errorf("compact :env missing %q:\n%s", want, compactOut)
		}
	}

	full := repl.New(repl.Options{
		AppName:   "shop",
		ViewMode:  repl.ViewFull,
		Width:     80,
		Height:    12,
		Evaluator: repl.EchoEvaluator(),
	})

	_, fullOut := submitAndOutput(t, full, ":env")
	if !strings.Contains(fullOut, "view: full") || !strings.Contains(fullOut, "panel: closed") {
		t.Errorf("full :env missing closed panel state:\n%s", fullOut)
	}

	keymaps := repl.NewKeymapRegistry()

	var m repl.Model
	m = repl.New(repl.Options{
		Keymaps:   keymaps,
		ViewMode:  repl.ViewFull,
		Width:     80,
		Height:    12,
		Evaluator: repl.EchoEvaluator(),
	})

	if err := keymaps.Register("ctrl-t", func(ctx repl.CommandContext) repl.CommandResult {
		return m.Commands().Execute(ctx, ":env")
	}); err != nil {
		t.Fatalf("register ctrl-t keymap: %v", err)
	}

	m = press(t, m, tea.KeyCtrlB)
	if !m.PanelOpen() {
		t.Fatal("Ctrl+B did not open browser panel")
	}

	newModel, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	m = newModel.(repl.Model)
	entries := m.Echoes()
	if len(entries) == 0 {
		t.Fatal("keymap :env produced no output")
	}

	openOut := stripStyles(entries[len(entries)-1])
	if !strings.Contains(openOut, "view: full") || !strings.Contains(openOut, "panel: open") {
		t.Errorf("open-panel :env missing state:\n%s", openOut)
	}
}

func newReadOnlyFixture(t *testing.T) (repl.Model, *repl.BrowserRegistry, *repl.HUDRegistry, *repl.HookRegistry) {
	t.Helper()

	browser := repl.NewBrowserRegistry()
	if err := browser.Register(repl.ModelMetadata{
		Name:  "Audit",
		Table: "audits",
		Actions: []repl.ActionMetadata{
			{Name: "record", Kind: "custom"},
		},
	}); err != nil {
		t.Fatalf("register Audit: %v", err)
	}

	hud := repl.NewHUDRegistry()
	if err := hud.Register(repl.HUDSegment{
		Name:   "probe",
		Order:  10,
		Align:  repl.HUDAlignRight,
		Render: func(repl.HUDContext) string { return "probe" },
	}); err != nil {
		t.Fatalf("register HUD: %v", err)
	}

	hooks := repl.NewHookRegistry()
	if _, err := hooks.Subscribe(repl.EventSubmit, func(repl.HookEvent) error { return nil }); err != nil {
		t.Fatalf("subscribe submit: %v", err)
	}

	m := repl.New(repl.Options{
		AppName:   "shop",
		Catalog:   testMetadataCatalog(),
		Browser:   browser,
		HUD:       hud,
		Hooks:     hooks,
		Evaluator: repl.EchoEvaluator(),
	})

	if err := m.RegisterKeymap("ctrl-r", func(repl.CommandContext) repl.CommandResult {
		return repl.CommandResult{Output: "r"}
	}); err != nil {
		t.Fatalf("RegisterKeymap: %v", err)
	}

	return m, browser, hud, hooks
}

func TestIntrospection_builtinCommandNamesAreReserved(t *testing.T) {
	commands := repl.NewCommandRegistry()
	handler := func(repl.CommandContext, []string) repl.CommandResult { return repl.CommandResult{} }

	for _, name := range []string{
		"help", "mode", "env", "models", "hud", "keys", "keymaps", "hooks",
		"reset", "quit", "q",
	} {
		if err := commands.Register(repl.Command{Name: name, Handler: handler}); err == nil {
			t.Errorf("Register(%q) succeeded, want reserved-name error", name)
		}
	}

	if err := commands.Register(repl.Command{
		Name:    "custom",
		Aliases: []string{"models"},
		Handler: handler,
	}); err == nil {
		t.Error("alias colliding with a built-in command should fail")
	}

	if _, ok := commands.Lookup("custom"); ok {
		t.Error("rejected alias registration left custom command behind")
	}

	m := repl.New(repl.Options{
		Evaluator: repl.EchoEvaluator(),
		Commands: []repl.Command{
			{Name: "models", Description: "Shadow built-in", Handler: handler},
		},
	})

	cmd, ok := m.Commands().Lookup("models")
	if !ok || cmd.Description != "List cached model metadata and actions" {
		t.Errorf(":models lookup = %+v ok=%v, want built-in untouched", cmd, ok)
	}

	if _, out := submitAndOutput(t, m, ":models"); out != "no models registered" {
		t.Errorf(":models after rejected shadow = %q", out)
	}
}

func TestIntrospection_helpListsNewCommandsAndUsage(t *testing.T) {
	m, _, _, _ := newReadOnlyFixture(t)

	m, helpOut := submitAndOutput(t, m, ":help")
	for _, want := range []string{
		":models [model]",
		":hud",
		":keys (:keymaps)",
		":hooks",
	} {
		if !strings.Contains(helpOut, want) {
			t.Errorf(":help missing %q:\n%s", want, helpOut)
		}
	}

	_, modelHelp := submitAndOutput(t, m, ":help models")
	if !strings.Contains(modelHelp, ":models [model]") || !strings.Contains(modelHelp, "List cached model metadata and actions") {
		t.Errorf(":help models = %q", modelHelp)
	}
}

func TestIntrospection_commandsAreReadOnly(t *testing.T) {
	m, browser, _, hooks := newReadOnlyFixture(t)
	commandNames := commandSnapshots(m.Commands().All())
	modelsBefore := browser.Models()
	segmentsBefore := hudSnapshots(m.HUD().Segments())
	keysBefore := append([]string(nil), m.Keymaps().Keys()...)
	hooksBefore := hooks.EventCounts()

	for _, line := range []string{
		":models",
		":models Widget",
		":hud",
		":keys",
		":keymaps",
		":hooks",
		":env",
	} {
		var out string
		m, out = submitAndOutput(t, m, line)
		if strings.Contains(out, "unknown command") {
			t.Errorf("%s reported unknown command: %s", line, out)
		}
	}

	if got := commandSnapshots(m.Commands().All()); !reflect.DeepEqual(got, commandNames) {
		t.Errorf("introspection commands mutated command registry:\nbefore=%v\nafter=%v", commandNames, got)
	}

	if got := browser.Models(); !reflect.DeepEqual(got, modelsBefore) {
		t.Errorf("introspection commands mutated browser registry:\nbefore=%+v\nafter=%+v", modelsBefore, got)
	}

	if got := hudSnapshots(m.HUD().Segments()); !reflect.DeepEqual(got, segmentsBefore) {
		t.Errorf("introspection commands mutated HUD registry:\nbefore=%+v\nafter=%+v", segmentsBefore, got)
	}

	if got := m.Keymaps().Keys(); !reflect.DeepEqual(got, keysBefore) {
		t.Errorf("introspection commands mutated keymap registry:\nbefore=%v\nafter=%v", keysBefore, got)
	}

	if got := hooks.EventCounts(); !reflect.DeepEqual(got, hooksBefore) {
		t.Errorf("introspection commands mutated hook registry:\nbefore=%+v\nafter=%+v", hooksBefore, got)
	}

	if len(m.History()) != 0 || len(m.Submissions()) != 0 {
		t.Errorf("introspection commands mutated session history/submissions: history=%v submissions=%v", m.History(), m.Submissions())
	}

	if m.CurrentMode() != "" || m.PanelOpen() || m.ViewMode() != repl.ViewCompact {
		t.Errorf("introspection commands mutated session state: mode=%q panel=%v view=%v", m.CurrentMode(), m.PanelOpen(), m.ViewMode())
	}
}

func TestIntrospection_commandNameCompletionIncludesNewCommands(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  string
	}{
		{":hoo", ":hooks"},
		{":hu", ":hud"},
		{":models", ":models"},
		{":key", ":keys"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			m := repl.New(repl.Options{Evaluator: repl.EchoEvaluator()})
			m = typeString(t, m, tc.input)
			m = press(t, m, tea.KeyTab)

			if got := inputValue(t, m, "> "); got != tc.want {
				t.Errorf("completion of prefix = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestIntrospection_concurrentRegistriesAndCommandsAreRaceFree(t *testing.T) {
	browser := repl.NewBrowserRegistry()
	hud := repl.NewHUDRegistry()
	keymaps := repl.NewKeymapRegistry()
	hooks := repl.NewHookRegistry()
	commands := repl.NewCommandRegistry()

	m := repl.New(repl.Options{
		Catalog:         testMetadataCatalog(),
		Browser:         browser,
		HUD:             hud,
		Keymaps:         keymaps,
		Hooks:           hooks,
		CommandRegistry: commands,
		ViewMode:        repl.ViewFull,
		Width:           90,
		Height:          14,
		Evaluator:       repl.EchoEvaluator(),
	})

	start := make(chan struct{})
	errs := make(chan error, 8)

	var wg sync.WaitGroup

	mutateConcurrently(&wg, start, errs, func(i int) error { return mutateRaceBrowser(browser, i) })
	mutateConcurrently(&wg, start, errs, func(i int) error { return mutateRaceHUD(hud, i) })
	mutateConcurrently(&wg, start, errs, func(i int) error { return mutateRaceKeymap(keymaps, i) })
	mutateConcurrently(&wg, start, errs, func(i int) error { return mutateRaceHooks(hooks, i) })
	mutateConcurrently(&wg, start, errs, func(i int) error { return mutateRaceCommand(commands, i) })

	close(start)

	lines := []string{":models", ":hud", ":keys", ":hooks", ":env"}
	for i := range 80 {
		m = submitLine(t, m, lines[i%len(lines)])
		_ = plainView(m)
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	if view := plainView(m); view == "" {
		t.Error("concurrent introspection left empty view")
	}
}

func mutateRaceBrowser(browser *repl.BrowserRegistry, i int) error {
	name := fmt.Sprintf("Race%d", i%4)
	meta := repl.ModelMetadata{
		Name:  name,
		Table: "races",
		Actions: []repl.ActionMetadata{
			{Name: "ping", Description: "Race action", Kind: "custom"},
		},
	}

	if err := browser.Register(meta); err != nil {
		return fmt.Errorf("browser register: %w", err)
	}

	browser.Unregister(name)

	return nil
}

func mutateRaceHUD(hud *repl.HUDRegistry, i int) error {
	name := fmt.Sprintf("race_hud_%d", i%3)
	align := repl.HUDAlignCenter
	if i%2 == 0 {
		align = repl.HUDAlignLeft
	}

	seg := repl.HUDSegment{
		Name:   name,
		Order:  i % 7,
		Align:  align,
		Update: repl.HUDUpdate(i % 2),
		Render: func(repl.HUDContext) string { return "race" },
	}

	hud.Unregister(name)

	if err := hud.Register(seg); err != nil {
		return fmt.Errorf("hud register: %w", err)
	}

	if err := hud.Update(seg); err != nil {
		return fmt.Errorf("hud update: %w", err)
	}

	return nil
}

func mutateRaceKeymap(keymaps *repl.KeymapRegistry, i int) error {
	key := fmt.Sprintf("alt-%c", 'a'+(i%4))
	keymaps.Unregister(key)

	if err := keymaps.Register(key, func(repl.CommandContext) repl.CommandResult {
		return repl.CommandResult{}
	}); err != nil {
		return fmt.Errorf("keymap register: %w", err)
	}

	return nil
}

func mutateRaceHooks(hooks *repl.HookRegistry, i int) error {
	event := fmt.Sprintf("race.event.%d", i%3)
	cancel, err := hooks.Subscribe(event, func(repl.HookEvent) error { return nil })
	if err != nil {
		return fmt.Errorf("hook subscribe: %w", err)
	}

	if i%3 == 0 {
		_, _ = hooks.Subscribe(repl.EventSubmit, func(repl.HookEvent) error { return nil })
	}

	cancel()

	return nil
}

func mutateRaceCommand(commands *repl.CommandRegistry, i int) error {
	name := fmt.Sprintf("racecmd%d", i%3)
	commands.Unregister(name)

	if err := commands.Register(repl.Command{
		Name:        name,
		Description: "Race command",
		Handler: func(repl.CommandContext, []string) repl.CommandResult {
			return repl.CommandResult{Output: "race"}
		},
	}); err != nil {
		return fmt.Errorf("command register: %w", err)
	}

	return nil
}

// mutateConcurrently runs mutate for iterations 0..79 in a goroutine gated by
// start, reporting the first error on errs.
func mutateConcurrently(wg *sync.WaitGroup, start <-chan struct{}, errs chan<- error, mutate func(int) error) {
	wg.Add(1)

	go func() {
		defer wg.Done()

		<-start

		for i := range 80 {
			if err := mutate(i); err != nil {
				errs <- err

				return
			}
		}
	}()
}

func hookEventNames(counts []repl.HookEventCount) string {
	names := make([]string, len(counts))
	for i, item := range counts {
		names[i] = item.Event
	}

	return strings.Join(names, ",")
}

func commandSnapshots(commands []repl.Command) []string {
	out := make([]string, len(commands))
	for i, cmd := range commands {
		out[i] = fmt.Sprintf("%s|%v|%s|%s", cmd.Name, cmd.Aliases, cmd.Usage, cmd.Description)
	}

	return out
}

type hudSnapshot struct {
	name   string
	order  int
	align  repl.HUDAlign
	update repl.HUDUpdate
}

func hudSnapshots(segments []repl.HUDSegment) []hudSnapshot {
	out := make([]hudSnapshot, len(segments))
	for i, seg := range segments {
		out[i] = hudSnapshot{
			name:   seg.Name,
			order:  seg.Order,
			align:  seg.Align,
			update: seg.Update,
		}
	}

	return out
}
