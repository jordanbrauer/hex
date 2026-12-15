package lua_test

import (
	"testing"

	"github.com/jordanbrauer/hex/site/lua"
)

func TestBlocksClone_keepsHandlersAndIsolatesRegistrations(t *testing.T) {
	blocks := lua.NewBlocks()
	blocks.Register("greeting", func(ctx lua.BlockContext) (string, error) {
		return "original:" + ctx.Args, nil
	})

	clone := blocks.Clone()
	if clone == nil {
		t.Fatal("Clone() = nil")
	}

	clone.Register("greeting", func(ctx lua.BlockContext) (string, error) {
		return "clone:" + ctx.Args, nil
	})
	clone.Register("extra", func(lua.BlockContext) (string, error) {
		return "extra", nil
	})

	originalFn, _ := blocks.Handler("greeting")
	got, err := originalFn(lua.BlockContext{Args: "hi"})
	if err != nil || got != "original:hi" {
		t.Errorf("original handler after clone change = %q, %v; want original:hi", got, err)
	}

	if _, ok := blocks.Handler("extra"); ok {
		t.Error("clone registration leaked into the original registry")
	}

	cloneFn, _ := clone.Handler("greeting")
	got, err = cloneFn(lua.BlockContext{Args: "hi"})
	if err != nil || got != "clone:hi" {
		t.Errorf("clone handler = %q, %v; want clone:hi", got, err)
	}
}
