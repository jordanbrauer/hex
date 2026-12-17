package repl_test

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jordanbrauer/hex/repl"
)

// fakeCatalog tracks model/action metadata reads without touching a database.
type fakeCatalog struct {
	models  int
	actions int
	calls   int
}

func (c *fakeCatalog) ModelCount() int {
	c.calls++

	return c.models
}

func (c *fakeCatalog) ActionCount() int {
	return c.actions
}

func TestHUD_defaultSegmentsShowAppEnvModeAndCatalogCounts(t *testing.T) {
	catalog := &fakeCatalog{models: 4, actions: 11}

	m := repl.New(repl.Options{
		AppName:   "warehouse",
		Env:       "production",
		Modes:     []repl.Mode{{Name: "teal", Aliases: []string{"tl"}, Prompt: "tl> "}},
		Catalog:   catalog,
		ViewMode:  repl.ViewFull,
		Width:     100,
		Height:    8,
		Evaluator: repl.EchoEvaluator(),
	})

	view := plainView(m)
	for _, want := range []string{
		"app: warehouse",
		"env: production",
		"mode: teal",
		"models: 4",
		"actions: 11",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("full HUD missing %q:\n%s", want, view)
		}
	}
}

func TestHUD_compactHidesHUDAndDoesNotReadCatalog(t *testing.T) {
	catalog := &fakeCatalog{models: 2, actions: 5}

	m := repl.New(repl.Options{
		AppName:   "warehouse",
		Env:       "local",
		Catalog:   catalog,
		Width:     80,
		Height:    10,
		Evaluator: repl.EchoEvaluator(),
	})

	view := plainView(m)
	if strings.Contains(view, "app: warehouse") || strings.Contains(view, "models:") {
		t.Errorf("compact view should hide HUD:\n%s", view)
	}

	if catalog.calls != 0 {
		t.Errorf("compact view should not read catalog metadata, calls = %d", catalog.calls)
	}

	m = press(t, m, tea.KeyCtrlO)
	full := plainView(m)

	if !strings.Contains(full, "models: 2") {
		t.Errorf("full view should show catalog counts:\n%s", full)
	}

	if catalog.calls == 0 {
		t.Errorf("full view should read catalog metadata")
	}

	m = press(t, m, tea.KeyCtrlO)
	if strings.Contains(plainView(m), "models:") {
		t.Errorf("compact toggle should hide HUD again:\n%s", plainView(m))
	}
}

func TestHUD_noCatalogOmitsCounts(t *testing.T) {
	m := repl.New(repl.Options{
		AppName:   "warehouse",
		Env:       "local",
		ViewMode:  repl.ViewFull,
		Width:     80,
		Height:    8,
		Evaluator: repl.EchoEvaluator(),
	})

	view := plainView(m)
	if strings.Contains(view, "models:") || strings.Contains(view, "actions:") {
		t.Errorf("HUD without catalog should omit counts:\n%s", view)
	}
}

func TestHUD_modeSegmentTracksActiveMode(t *testing.T) {
	hud := repl.NewHUDRegistry()
	if err := hud.Register(repl.HUDSegment{
		Name: "mode-probe",
		Render: func(ctx repl.HUDContext) string {
			return "hud-mode: " + ctx.Mode
		},
	}); err != nil {
		t.Fatalf("register HUD probe: %v", err)
	}

	m := repl.New(repl.Options{
		AppName: "warehouse",
		Modes: []repl.Mode{
			{Name: "teal", Aliases: []string{"tl"}, Prompt: "tl> "},
			{Name: "lua", Prompt: "lua> "},
		},
		HUD:       hud,
		ViewMode:  repl.ViewFull,
		Width:     80,
		Height:    8,
		Evaluator: repl.EchoEvaluator(),
	})

	if view := plainView(m); !strings.Contains(view, "hud-mode: teal") {
		t.Fatalf("initial HUD missing hud-mode: teal:\n%s", view)
	}

	m = submitLine(t, m, ":mode lua")

	if view := plainView(m); !strings.Contains(view, "hud-mode: lua") {
		t.Errorf("HUD did not follow mode switch:\n%s", view)
	}

	m = submitLine(t, m, ":mode tl")

	if view := plainView(m); !strings.Contains(view, "hud-mode: teal") {
		t.Errorf("HUD did not follow alias mode switch:\n%s", view)
	}
}

func TestHUD_customRegistryOverridesAndExtendsSegments(t *testing.T) {
	custom := repl.NewHUDRegistry()

	err := custom.Register(repl.HUDSegment{
		Name: "mode",
		Render: func(ctx repl.HUDContext) string {
			return "custom-mode: " + ctx.Mode
		},
	})
	if err != nil {
		t.Fatalf("register override: %v", err)
	}

	err = custom.Register(repl.HUDSegment{
		Name: "widgets",
		Render: func(ctx repl.HUDContext) string {
			return "widgets: 9"
		},
	})
	if err != nil {
		t.Fatalf("register custom: %v", err)
	}

	m := repl.New(repl.Options{
		AppName:   "shop",
		Env:       "local",
		Modes:     []repl.Mode{{Name: "teal", Prompt: "tl> "}},
		HUD:       custom,
		Evaluator: repl.EchoEvaluator(),
	})

	view := strings.Join(strings.Split(plainView(m.SetViewMode(repl.ViewFull)), "\n"), "\n")
	if !strings.Contains(view, "custom-mode: teal") {
		t.Errorf("custom override segment missing:\n%s", view)
	}

	if !strings.Contains(view, "widgets: 9") {
		t.Errorf("custom segment missing:\n%s", view)
	}

	if strings.Count(view, "mode: teal") != 1 {
		t.Errorf("overridden default segment should not also render:\n%s", view)
	}

	if !strings.Contains(view, "app: shop") || !strings.Contains(view, "env: local") {
		t.Errorf("missing built-in segments should be added:\n%s", view)
	}
}

func TestHUD_registryValidationAndRuntimeRegistration(t *testing.T) {
	r := repl.NewHUDRegistry()

	if err := r.Register(repl.HUDSegment{Render: func(repl.HUDContext) string { return "x" }}); err == nil {
		t.Error("empty segment name should fail")
	}

	if err := r.Register(repl.HUDSegment{Name: "x"}); err == nil {
		t.Error("nil segment renderer should fail")
	}

	if err := r.Register(repl.HUDSegment{Name: "x", Render: func(repl.HUDContext) string { return "x" }}); err != nil {
		t.Fatalf("valid segment: %v", err)
	}

	if err := r.Register(repl.HUDSegment{Name: "x", Render: func(repl.HUDContext) string { return "y" }}); err == nil {
		t.Error("duplicate segment name should fail")
	}

	m := repl.New(repl.Options{
		ViewMode:  repl.ViewFull,
		Width:     80,
		Height:    8,
		Evaluator: repl.EchoEvaluator(),
	})

	if err := m.HUD().Register(repl.HUDSegment{
		Name: "runtime",
		Render: func(repl.HUDContext) string {
			return "runtime: ok"
		},
	}); err != nil {
		t.Fatalf("runtime register: %v", err)
	}

	if view := plainView(m); !strings.Contains(view, "runtime: ok") {
		t.Errorf("runtime HUD segment not rendered:\n%s", view)
	}
}

func TestHUD_segmentsOrderAlignDeterministically(t *testing.T) {
	hud := repl.NewHUDRegistry()

	// Register deliberately out of order to prove explicit Order and Align
	// determine placement rather than registration order.
	for _, seg := range []repl.HUDSegment{
		{Name: "right", Order: 5, Align: repl.HUDAlignRight, Render: func(repl.HUDContext) string { return "R" }},
		{Name: "left-late", Order: 20, Align: repl.HUDAlignLeft, Render: func(repl.HUDContext) string { return "L2" }},
		{Name: "center", Order: 0, Align: repl.HUDAlignCenter, Render: func(repl.HUDContext) string { return "C" }},
		{Name: "left-early", Order: -5, Align: repl.HUDAlignLeft, Render: func(repl.HUDContext) string { return "L1" }},
	} {
		if err := hud.Register(seg); err != nil {
			t.Fatalf("register %s: %v", seg.Name, err)
		}
	}

	names := make([]string, 0)
	for _, seg := range hud.Segments() {
		names = append(names, seg.Name)
	}

	if got, want := strings.Join(names, ","), "left-early,left-late,center,right"; got != want {
		t.Errorf("Segments order = %s, want %s", got, want)
	}

	if got, want := hud.Render(repl.HUDContext{}), "L1 | L2 | C | R"; got != want {
		t.Errorf("unconstrained render = %q, want %q", got, want)
	}

	line := plainStyleText(hud.Render(repl.HUDContext{Width: 40}))
	if got, want := len(line), 40; got != want {
		t.Errorf("aligned HUD width = %d, want %d: %q", got, want, line)
	}

	if !strings.HasPrefix(line, "L1 | L2") || !strings.HasSuffix(line, "R") {
		t.Errorf("left/right alignment wrong: %q", line)
	}

	centerAt := strings.Index(line, "C")
	if centerAt != 19 {
		t.Errorf("center segment at %d, want 19: %q", centerAt, line)
	}

	if got, want := hud.Render(repl.HUDContext{Width: 5}), "L1 | L2 | C | R"; got != want {
		t.Errorf("too-narrow fallback = %q, want %q", got, want)
	}
}

// plainStyleText strips ANSI styling from rendered HUD output.
func plainStyleText(text string) string {
	return stripStyles(text)
}

func TestHUD_updateCachingAndInvalidation(t *testing.T) {
	hud := repl.NewHUDRegistry()

	stateCalls := 0
	liveCalls := 0
	state := "one"

	if err := hud.Register(repl.HUDSegment{
		Name: "state",
		Render: func(repl.HUDContext) string {
			stateCalls++

			return "state:" + state
		},
	}); err != nil {
		t.Fatalf("register state: %v", err)
	}

	if err := hud.Register(repl.HUDSegment{
		Name:   "live",
		Order:  10,
		Update: repl.HUDUpdateOnRender,
		Render: func(repl.HUDContext) string {
			liveCalls++

			return "live"
		},
	}); err != nil {
		t.Fatalf("register live: %v", err)
	}

	ctx := repl.HUDContext{AppName: "shop", Mode: "teal", Width: 80}

	if got := hud.Render(ctx); !strings.Contains(got, "state:one") {
		t.Fatalf("first render = %q", got)
	}

	if stateCalls != 1 || liveCalls != 1 {
		t.Fatalf("after first render calls state=%d live=%d, want 1/1", stateCalls, liveCalls)
	}

	// Repeated renders with unchanged context must reuse cached on-change
	// output while on-render segments recompute.
	if got := hud.Render(ctx); !strings.Contains(got, "state:one") {
		t.Fatalf("second render = %q", got)
	}

	if stateCalls != 1 || liveCalls != 2 {
		t.Errorf("cached rerender calls state=%d live=%d, want 1/2", stateCalls, liveCalls)
	}

	// Context changes invalidate cached output deterministically.
	ctx.Mode = "lua"
	_ = hud.Render(ctx)

	if stateCalls != 2 || liveCalls != 3 {
		t.Errorf("mode-change render calls state=%d live=%d, want 2/3", stateCalls, liveCalls)
	}

	// Explicit invalidation recomputes even when the context is unchanged.
	state = "two"
	_ = hud.Render(ctx)

	if stateCalls != 2 {
		t.Errorf("unchanged context should stay cached, state calls = %d", stateCalls)
	}

	hud.Invalidate()

	if got := hud.Render(ctx); !strings.Contains(got, "state:two") {
		t.Errorf("after Invalidate render = %q, want updated state", got)
	}

	if stateCalls != 3 {
		t.Errorf("after Invalidate state calls = %d, want 3", stateCalls)
	}

}

func TestHUD_updateReplaceAndValidation(t *testing.T) {
	hud := repl.NewHUDRegistry()

	if err := hud.Register(repl.HUDSegment{
		Name:   "state",
		Render: func(repl.HUDContext) string { return "original" },
	}); err != nil {
		t.Fatalf("register state: %v", err)
	}

	ctx := repl.HUDContext{Mode: "teal", Width: 80}
	_ = hud.Render(ctx)

	// Update replaces the segment in place, preserves order, and clears cache.
	replacementCalls := 0
	if err := hud.Update(repl.HUDSegment{
		Name:  "state",
		Order: 0,
		Render: func(repl.HUDContext) string {
			replacementCalls++

			return "replaced"
		},
		Align: repl.HUDAlignLeft,
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	if got := hud.Render(ctx); !strings.Contains(got, "replaced") {
		t.Errorf("after Update render = %q", got)
	}

	if replacementCalls != 1 {
		t.Errorf("replacement calls = %d, want 1", replacementCalls)
	}

	if err := hud.Update(repl.HUDSegment{Name: "missing", Render: func(repl.HUDContext) string { return "" }}); err == nil {
		t.Error("Update on unknown segment should fail")
	}

	if err := hud.Register(repl.HUDSegment{Name: "bad-align", Align: repl.HUDAlign(99), Render: func(repl.HUDContext) string { return "" }}); err == nil {
		t.Error("invalid alignment should fail registration")
	}

	if err := hud.Register(repl.HUDSegment{Name: "bad-update", Update: repl.HUDUpdate(99), Render: func(repl.HUDContext) string { return "" }}); err == nil {
		t.Error("invalid update policy should fail registration")
	}
}

func TestHUD_componentInvalidatesCacheOnLifecycleEvents(t *testing.T) {
	hud := repl.NewHUDRegistry()

	state := "before"
	calls := 0
	if err := hud.Register(repl.HUDSegment{
		Name: "provider",
		Render: func(repl.HUDContext) string {
			calls++

			return "provider:" + state
		},
	}); err != nil {
		t.Fatalf("register provider segment: %v", err)
	}

	m := repl.New(repl.Options{
		HUD:       hud,
		ViewMode:  repl.ViewFull,
		Width:     80,
		Height:    8,
		Evaluator: repl.EchoEvaluator(),
	})

	if view := plainView(m); !strings.Contains(view, "provider:before") {
		t.Fatalf("first full render missing provider segment:\n%s", view)
	}

	if calls != 1 {
		t.Fatalf("provider render calls = %d, want 1", calls)
	}

	// Rendering again without session changes stays cached.
	_ = plainView(m)

	if calls != 1 {
		t.Errorf("rerender without changes calls = %d, want 1", calls)
	}

	// A lifecycle event invalidates cached provider segments.
	state = "after-submit"
	m = submitLine(t, m, "hello")

	if view := plainView(m); !strings.Contains(view, "provider:after-submit") {
		t.Errorf("submit did not invalidate HUD cache:\n%s", view)
	}

	if calls != 2 {
		t.Errorf("provider render calls after submit = %d, want 2", calls)
	}
}
