package hooks_test

import (
	"errors"
	"testing"

	"github.com/jordanbrauer/hex/site/hooks"
)

func TestRegistryClone_preservesOrderAndStaysWritableAfterFreeze(t *testing.T) {
	registry := hooks.New()

	if err := hooks.AddFilter(registry, hooks.MarkdownHTML, 5, func(html string, _ hooks.PageContext) (string, error) {
		return html + "first;", nil
	}); err != nil {
		t.Fatalf("AddFilter: %v", err)
	}

	if err := hooks.AddFilter(registry, hooks.MarkdownHTML, 10, func(html string, _ hooks.PageContext) (string, error) {
		return html + "second;", nil
	}); err != nil {
		t.Fatalf("AddFilter: %v", err)
	}

	registry.Freeze()

	clone := registry.Clone()
	if clone == nil || clone.Frozen() {
		t.Fatal("Clone() must return a writable registry even when the source is frozen")
	}

	if err := hooks.AddFilter(clone, hooks.MarkdownHTML, 1, func(html string, _ hooks.PageContext) (string, error) {
		return html + "zero;", nil
	}); err != nil {
		t.Fatalf("AddFilter on clone: %v", err)
	}

	out, err := hooks.Apply[string](clone, hooks.MarkdownHTML, "", hooks.PageContext{})
	if err != nil {
		t.Fatalf("Apply on clone: %v", err)
	}

	if out != "zero;first;second;" {
		t.Errorf("clone filter order = %q, want zero;first;second;", out)
	}

	out, err = hooks.Apply[string](registry, hooks.MarkdownHTML, "", hooks.PageContext{})
	if err != nil {
		t.Fatalf("Apply on original: %v", err)
	}

	if out != "first;second;" {
		t.Errorf("original registry changed through clone: %q", out)
	}

	if err := hooks.AddFilter(registry, hooks.MarkdownHTML, 1, func(html string, _ hooks.PageContext) (string, error) {
		return html, nil
	}); !errors.Is(err, hooks.ErrFrozen) {
		t.Errorf("AddFilter on frozen original = %v, want ErrFrozen", err)
	}
}
