package hooks_test

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/site/hooks"
)

// order records the sequence hooks ran in.
type order []string

// addStringFilter registers a filter that appends name to the order and to the
// value, returning the threaded value.
func addStringFilter(t *testing.T, reg *hooks.Registry, name string, priority int, seq *order) {
	t.Helper()

	err := hooks.AddFilter(reg, hooks.MarkdownHTML, priority, func(value string, _ hooks.PageContext) (string, error) {
		*seq = append(*seq, name)

		return value + name, nil
	})
	if err != nil {
		t.Fatalf("AddFilter(%s): %v", name, err)
	}
}

func TestApply_runsFiltersByPriorityThenRegistrationOrder(t *testing.T) {
	reg := hooks.New()

	var seq order

	addStringFilter(t, reg, "a", hooks.DefaultPriority, &seq)
	addStringFilter(t, reg, "b", 5, &seq)
	addStringFilter(t, reg, "c", hooks.DefaultPriority, &seq)
	addStringFilter(t, reg, "d", 1, &seq)

	got, err := hooks.Apply[string](reg, hooks.MarkdownHTML, "", hooks.PageContext{})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}

	// d(1) sorts first, then b(5), then the two default-priority filters
	// a and c in registration order.
	if want := "dbac"; got != want {
		t.Errorf("threaded value = %q, want %q (run order %v)", got, want, seq)
	}

	if want := (order{"d", "b", "a", "c"}); strings.Join(seq, ",") != strings.Join(want, ",") {
		t.Errorf("run order = %v, want %v", seq, want)
	}
}

func TestApply_passesTheTypedContextToEveryFilter(t *testing.T) {
	reg := hooks.New()

	var seen []hooks.PageContext

	err := hooks.AddFilter(reg, hooks.PageTOC, hooks.DefaultPriority, func(toc []hooks.TOCItem, ctx hooks.PageContext) ([]hooks.TOCItem, error) {
		seen = append(seen, ctx)

		return toc, nil
	})
	if err != nil {
		t.Fatalf("AddFilter: %v", err)
	}

	ctx := hooks.PageContext{Page: hooks.Page{Slug: "/guides/x", Title: "X"}}

	if _, err := hooks.Apply[[]hooks.TOCItem](reg, hooks.PageTOC, nil, ctx); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if len(seen) != 1 || seen[0].Slug != ctx.Slug {
		t.Errorf("filter contexts = %+v, want one with slug %q", seen, ctx.Slug)
	}
}

func TestAddFilter_rejectsUnknownNamesAndWrongKinds(t *testing.T) {
	reg := hooks.New()

	noop := func(string, hooks.PageContext) (string, error) { return "", nil }

	if err := hooks.AddFilter(reg, "nope.nope", 1, noop); !errors.Is(err, hooks.ErrUnknownHook) {
		t.Errorf("unknown hook error = %v, want ErrUnknownHook", err)
	}

	if err := hooks.AddFilter(reg, hooks.BuildAfter, 1, noop); !errors.Is(err, hooks.ErrWrongKind) {
		t.Errorf("filter on action hook error = %v, want ErrWrongKind", err)
	}

	if err := hooks.AddAction(reg, hooks.MarkdownHTML, 1, func(hooks.PageContext) error { return nil }); !errors.Is(err, hooks.ErrWrongKind) {
		t.Errorf("action on filter hook error = %v, want ErrWrongKind", err)
	}
}

func TestAddFilter_rejectsMismatchedValueAndContextTypes(t *testing.T) {
	reg := hooks.New()

	// markdown.html takes a string value and a PageContext.
	if err := hooks.AddFilter(reg, hooks.MarkdownHTML, 1, func(bool, hooks.PageContext) (bool, error) {
		return false, nil
	}); err == nil || !strings.Contains(err.Error(), "want string") {
		t.Errorf("wrong value type error = %v, want a want-string rejection", err)
	}

	if err := hooks.AddFilter(reg, hooks.MarkdownHTML, 1, func(string, hooks.SiteContext) (string, error) {
		return "", nil
	}); err == nil || !strings.Contains(err.Error(), "want hooks.PageContext") {
		t.Errorf("wrong context type error = %v, want a PageContext rejection", err)
	}
}

func TestRegisterFilter_rejectsANilFunction(t *testing.T) {
	if err := hooks.New().RegisterFilter(hooks.MarkdownHTML, 1, nil); err == nil {
		t.Error("RegisterFilter(nil) = nil error, want rejection")
	}
}

func TestRegistry_freezesAgainstLateRegistration(t *testing.T) {
	reg := hooks.New()

	if reg.Frozen() {
		t.Fatal("new registry is frozen")
	}

	reg.Freeze()
	reg.Freeze() // idempotent

	if !reg.Frozen() {
		t.Error("Frozen() = false after Freeze")
	}

	err := hooks.AddFilter(reg, hooks.MarkdownHTML, 1, func(string, hooks.PageContext) (string, error) { return "", nil })
	if !errors.Is(err, hooks.ErrFrozen) {
		t.Errorf("AddFilter after Freeze = %v, want ErrFrozen", err)
	}

	err = hooks.AddAction(reg, hooks.BuildAfter, 1, func(hooks.SiteContext) error { return nil })
	if !errors.Is(err, hooks.ErrFrozen) {
		t.Errorf("AddAction after Freeze = %v, want ErrFrozen", err)
	}
}

func TestApply_isStrictAndStopsAtTheFailingFilter(t *testing.T) {
	reg := hooks.New()

	boom := errors.New("boom")

	var ran order

	if err := hooks.AddFilter(reg, hooks.MarkdownHTML, 1, func(string, hooks.PageContext) (string, error) {
		ran = append(ran, "first")

		return "", boom
	}); err != nil {
		t.Fatalf("AddFilter: %v", err)
	}

	addStringFilter(t, reg, "after", 2, &ran)

	got, err := hooks.Apply[string](reg, hooks.MarkdownHTML, "original", hooks.PageContext{})
	if !errors.Is(err, boom) {
		t.Fatalf("Apply error = %v, want the filter's error", err)
	}

	if !strings.Contains(err.Error(), hooks.MarkdownHTML) {
		t.Errorf("Apply error = %v, want the hook name", err)
	}

	if got != "original" {
		t.Errorf("Apply value on failure = %q, want the original value", got)
	}

	if strings.Join(ran, ",") != "first" {
		t.Errorf("filters after the failure ran: %v", ran)
	}
}

func TestApply_rejectsAFilterThatReturnsTheWrongValueType(t *testing.T) {
	reg := hooks.New()

	// The dynamic registration path cannot check types, so invocation does.
	err := reg.RegisterFilter(hooks.MarkdownHTML, 1, func(_, _ any) (any, error) {
		return 42, nil
	})
	if err != nil {
		t.Fatalf("RegisterFilter: %v", err)
	}

	_, err = hooks.Apply[string](reg, hooks.MarkdownHTML, "html", hooks.PageContext{})
	if err == nil || !strings.Contains(err.Error(), "markdown.html value is int, want string") {
		t.Errorf("Apply error = %v, want a wrong-value-type rejection naming the hook", err)
	}
}

func TestApply_emptyRegistryIsAllocationFree(t *testing.T) {
	empty := hooks.New()

	cases := map[string]func() (string, error){
		"nil registry": func() (string, error) {
			return hooks.Apply[string](nil, hooks.MarkdownHTML, "html", hooks.PageContext{})
		},
		"no matching filter": func() (string, error) {
			return hooks.Apply[string](empty, hooks.MarkdownHTML, "html", hooks.PageContext{})
		},
	}

	for name, apply := range cases {
		allocs := testing.AllocsPerRun(100, func() {
			got, err := apply()
			if err != nil || got != "html" {
				t.Fatalf("Apply = %q, %v, want the value unchanged", got, err)
			}
		})
		if allocs != 0 {
			t.Errorf("%s: %v allocations per Apply, want 0", name, allocs)
		}
	}

	if empty.HasFilters(hooks.MarkdownHTML) {
		t.Error("HasFilters on an empty registry = true")
	}

	var nilReg *hooks.Registry

	if nilReg.HasFilters(hooks.MarkdownHTML) || nilReg.HasActions(hooks.BuildAfter) {
		t.Error("nil registry reports hooks")
	}
}

func TestHasFilters_tracksRegistration(t *testing.T) {
	reg := hooks.New()

	if err := hooks.AddFilter(reg, hooks.MarkdownHTML, 1, func(v string, _ hooks.PageContext) (string, error) { return v, nil }); err != nil {
		t.Fatalf("AddFilter: %v", err)
	}

	if !reg.HasFilters(hooks.MarkdownHTML) {
		t.Error("HasFilters(markdown.html) = false after registration")
	}

	if reg.HasFilters(hooks.PageTOC) {
		t.Error("HasFilters(page.toc) = true without a registration")
	}
}

// captureLog redirects slog.Default for the duration of the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer

	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))

	t.Cleanup(func() { slog.SetDefault(prev) })

	return &buf
}

func TestPerform_logsFailuresAndKeepsRunning(t *testing.T) {
	reg := hooks.New()

	var ran order

	if err := hooks.AddAction(reg, hooks.BuildAfter, 1, func(hooks.SiteContext) error {
		ran = append(ran, "fails")

		return errors.New("action boom")
	}); err != nil {
		t.Fatalf("AddAction: %v", err)
	}

	if err := hooks.AddAction(reg, hooks.BuildAfter, 2, func(hooks.SiteContext) error {
		ran = append(ran, "succeeds")

		return nil
	}); err != nil {
		t.Fatalf("AddAction: %v", err)
	}

	logs := captureLog(t)

	hooks.Perform(reg, hooks.BuildAfter, hooks.SiteContext{})

	if strings.Join(ran, ",") != "fails,succeeds" {
		t.Errorf("actions run = %v, want the failing action then the next", ran)
	}

	out := logs.String()
	if !strings.Contains(out, "action failed") || !strings.Contains(out, hooks.BuildAfter) || !strings.Contains(out, "action boom") {
		t.Errorf("action failure not logged with hook and error: %q", out)
	}
}

func TestPerform_runsActionsInPriorityOrder(t *testing.T) {
	reg := hooks.New()

	var seq order

	add := func(name string, priority int) {
		t.Helper()

		if err := hooks.AddAction(reg, hooks.BuildBefore, priority, func(_ hooks.SiteContext) error {
			seq = append(seq, name)

			return nil
		}); err != nil {
			t.Fatalf("AddAction(%s): %v", name, err)
		}
	}

	add("a", 10)
	add("b", 3)
	add("c", 10)

	hooks.Perform(reg, hooks.BuildBefore, hooks.SiteContext{})

	if want := "b,a,c"; strings.Join(seq, ",") != want {
		t.Errorf("action order = %v, want %s", seq, want)
	}
}

func TestDefaultPriority_isTen(t *testing.T) {
	if hooks.DefaultPriority != 10 {
		t.Errorf("DefaultPriority = %d, want 10", hooks.DefaultPriority)
	}
}

func TestCatalogue_coversTheV1Hooks(t *testing.T) {
	want := map[string]hooks.Kind{
		"entry.include":     hooks.FilterKind,
		"entry.frontmatter": hooks.FilterKind,
		"markdown.source":   hooks.FilterKind,
		"markdown.html":     hooks.FilterKind,
		"page.toc":          hooks.FilterKind,
		"page.plaintext":    hooks.FilterKind,
		"entry.finalized":   hooks.FilterKind,
		"site.entries":      hooks.FilterKind,
		"search.document":   hooks.FilterKind,
		"build.before":      hooks.ActionKind,
		"build.after":       hooks.ActionKind,
		"page.rendered":     hooks.ActionKind,
		"serve.started":     hooks.ActionKind,
		"site.reloaded":     hooks.ActionKind,
	}

	got := hooks.Catalogue()

	if len(got) != len(want) {
		t.Fatalf("Catalogue has %d hooks, want %d", len(got), len(want))
	}

	for _, h := range got {
		kind, ok := want[h.Name]
		if !ok {
			t.Errorf("catalogue has unexpected hook %q", h.Name)

			continue
		}

		if h.Kind != kind {
			t.Errorf("%q kind = %v, want %v", h.Name, h.Kind, kind)
		}
	}
}

func TestKind_rendersTheCatalogueNoun(t *testing.T) {
	if got := hooks.FilterKind.String(); got != "filter" {
		t.Errorf("FilterKind = %q, want filter", got)
	}

	if got := hooks.ActionKind.String(); got != "action" {
		t.Errorf("ActionKind = %q, want action", got)
	}
}
