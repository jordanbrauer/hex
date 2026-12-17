package provider_test

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jordanbrauer/hex/env"
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	"github.com/jordanbrauer/hex/model"
	modelprovider "github.com/jordanbrauer/hex/model/provider"
	"github.com/jordanbrauer/hex/repl"
	replprovider "github.com/jordanbrauer/hex/repl/provider"
)

func submitProviderCommand(t *testing.T, m repl.Model, line string) (repl.Model, string) {
	t.Helper()

	for _, r := range line {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(repl.Model)
	}

	before := len(m.Echoes())
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(repl.Model)
	entries := m.Echoes()[before:]
	if len(entries) == 0 {
		t.Fatalf("submit %q appended no transcript entries", line)
	}

	return m, stripANSI(entries[len(entries)-1])
}

func TestProvider_componentIntrospectionUsesSharedRegistries(t *testing.T) {
	provider := replprovider.Repl(
		replprovider.WithAppName("shop"),
		replprovider.WithHooks(fixtureSub(t, "testdata/hooks")),
	)

	app := bootedApp(t, env.Test,
		&luaprovider.Provider{},
		&modelprovider.Provider{Models: []model.Definition{model.Define[fixtureWidget]()}},
		&uiContributionProvider{},
		provider,
	)

	opts, err := serviceOf(t, app).ComponentOptions("")
	if err != nil {
		t.Fatalf("ComponentOptions: %v", err)
	}

	m := sizeModel(t, repl.New(opts), 110, 24)

	m, hudOut := submitProviderCommand(t, m, ":hud")
	for _, want := range []string{
		"  app  align: left  order: -300  update: change",
		"  mode  align: left  order: -200  update: change",
		"  fixture_hud  align: left  order: 0  update: change",
		"  teal_hud  align: left  order: 0  update: change",
		"  framework_hud  align: center  order: -50  update: change",
		"  catalog  align: right  order: -100  update: change",
	} {
		if !strings.Contains(hudOut, want) {
			t.Errorf("provider :hud missing %q:\n%s", want, hudOut)
		}
	}

	order := []string{"app", "mode", "fixture_hud", "teal_hud", "framework_hud", "catalog"}
	last := -1
	for _, name := range order {
		at := strings.Index(hudOut, "  "+name+"  ")
		if at <= last {
			t.Errorf("provider :hud segment %s out of deterministic order:\n%s", name, hudOut)
		}

		last = at
	}

	m, modelsOut := submitProviderCommand(t, m, ":models")
	for _, want := range []string{
		"fixtureWidget",
		"Plugin — table: plugins  collection: -  actions: 1",
	} {
		if !strings.Contains(modelsOut, want) {
			t.Errorf("provider :models missing %q:\n%s", want, modelsOut)
		}
	}

	_, pluginOut := submitProviderCommand(t, m, ":models Plugin")
	if !strings.Contains(pluginOut, "description: Ping plugin") ||
		!strings.Contains(pluginOut, "kind: custom") ||
		!strings.Contains(pluginOut, "transactional: false") {
		t.Errorf("provider :models Plugin detail wrong:\n%s", pluginOut)
	}

	m, keysOut := submitProviderCommand(t, m, ":keys")
	for _, want := range []string{
		"ctrl-o — toggle compact and full-screen views",
		"ctrl-b — toggle the model/action browser panel in full view",
		"registered keymaps: 1",
		"  ctrl-r",
	} {
		if !strings.Contains(keysOut, want) {
			t.Errorf("provider :keys missing %q:\n%s", want, keysOut)
		}
	}

	m, hooksOut := submitProviderCommand(t, m, ":hooks")
	for _, want := range []string{
		"start: 0 subscribers",
		"submit: 1 subscriber",
		"shutdown: 0 subscribers",
	} {
		if !strings.Contains(hooksOut, want) {
			t.Errorf("provider :hooks missing %q:\n%s", want, hooksOut)
		}
	}

	_, envOut := submitProviderCommand(t, m, ":env")
	for _, want := range []string{
		"app: shop",
		"env: test",
		"mode: teal",
		"view: compact",
		"panel: closed",
		"models: 1",
	} {
		if !strings.Contains(envOut, want) {
			t.Errorf("provider :env missing %q:\n%s", want, envOut)
		}
	}
}
